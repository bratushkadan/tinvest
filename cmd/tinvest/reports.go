package main

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"tinvest"
)

type operationRow struct {
	Account           string                `json:"account"`
	Date              time.Time             `json:"date"`
	ID                string                `json:"id"`
	ParentOperationID string                `json:"parentOperationId"`
	Type              tinvest.OperationType `json:"type"`
	Ticker            string                `json:"ticker"`
	InstrumentUID     string                `json:"instrumentUid"`
	FIGI              string                `json:"figi"`
	Currency          string                `json:"currency"`
	Amount            string                `json:"amount"`
}

type tradeRow struct {
	operationRow
	QuantityDone  int64  `json:"quantityDone,string"`
	Price         string `json:"price,omitempty"`
	PriceCurrency string `json:"priceCurrency,omitempty"`
}

type payoutRow struct {
	operationRow
	Taxes       []operationRow `json:"taxes"`
	Destination string         `json:"destination"`
}

type reportItems[T any] struct {
	Accounts []string `json:"accounts,omitempty"`
	Items    []T      `json:"items"`
}

type taxTotals struct {
	Withheld string `json:"withheld"`
	Credited string `json:"credited"`
	NetPaid  string `json:"netPaid"`
}

type taxReport struct {
	reportItems[operationRow]
	Totals map[string]taxTotals `json:"totals"`
}

type payoutReport struct {
	reportItems[payoutRow]
	UnmatchedTaxes []operationRow       `json:"unmatchedTaxes"`
	Totals         map[string]taxTotals `json:"totals"`
}

type taxSums struct {
	withheld big.Int
	credited big.Int
}

func operationTypes(command string) []tinvest.OperationType {
	switch command {
	case "payouts":
		return append(tinvest.IncomeTypes(),
			tinvest.OperationTypeDividendTax, tinvest.OperationTypeDividendTaxProgressive,
			tinvest.OperationTypeBondTax, tinvest.OperationTypeBondTaxProgressive,
			tinvest.OperationTypeTaxCorrectionCoupon,
		)
	case "taxes":
		return tinvest.TaxTypes()
	case "trades":
		return tinvest.TradeTypes()
	case "fees":
		return tinvest.BrokerFeeTypes()
	case "deposits":
		return []tinvest.OperationType{tinvest.OperationTypeInput}
	case "withdrawals":
		return []tinvest.OperationType{tinvest.OperationTypeOutput}
	case "operations":
		return nil
	default:
		return nil
	}
}

func operationReport(command string, ops []tinvest.Operation, accounts ...string) (any, error) {
	types := operationTypes(command)
	acceptAll := command == "operations"
	if types == nil && !acceptAll {
		return nil, fmt.Errorf("unknown operation report %q", command)
	}

	items := make([]operationRow, 0)
	trades := make([]tradeRow, 0)
	payouts := make([]payoutRow, 0)
	payoutTaxes := make([]operationRow, 0)
	sums := make(map[string]*taxSums)
	incomeTypes := tinvest.IncomeTypes()
	for _, op := range ops {
		if !acceptAll && !slices.Contains(types, op.Type) {
			continue
		}
		currency := strings.ToUpper(strings.TrimSpace(op.Payment.Currency))
		if currency == "" {
			return nil, fmt.Errorf("operation %q (%s) is missing payment currency", op.ID, op.Type)
		}
		payment := moneyNano(op.Payment)
		row := operationRow{
			Account: op.BrokerAccountID, Date: op.Date, ID: op.ID, ParentOperationID: op.ParentOperationID,
			Type: op.Type, Ticker: op.Ticker, InstrumentUID: op.InstrumentUID,
			FIGI: op.FIGI, Currency: currency, Amount: decimalNano(payment),
		}
		switch command {
		case "trades":
			trade := tradeRow{operationRow: row, QuantityDone: op.QuantityDone}
			priceCurrency := strings.ToUpper(strings.TrimSpace(op.Price.Currency))
			if priceCurrency != "" || op.Price.Units != 0 || op.Price.Nano != 0 {
				trade.Price = decimalNano(moneyNano(op.Price))
				trade.PriceCurrency = priceCurrency
			}
			trades = append(trades, trade)
		case "payouts":
			if slices.Contains(incomeTypes, op.Type) {
				payout := payoutRow{
					operationRow: row,
					Taxes:        make([]operationRow, 0),
					Destination:  payoutDestination(op.Type),
				}
				payouts = append(payouts, payout)
				continue
			}
			payoutTaxes = append(payoutTaxes, row)
			addTax(sums, currency, payment)
		case "taxes":
			items = append(items, row)
			addTax(sums, currency, payment)
		case "fees", "deposits", "withdrawals", "operations":
			items = append(items, row)
		}
	}

	switch command {
	case "trades":
		return reportItems[tradeRow]{accounts, trades}, nil
	case "payouts":
		unmatched := attachPayoutTaxes(payouts, payoutTaxes)
		return payoutReport{reportItems[payoutRow]{accounts, payouts}, unmatched, formatTaxTotals(sums)}, nil
	case "taxes":
		return taxReport{reportItems[operationRow]{accounts, items}, formatTaxTotals(sums)}, nil
	default:
		return reportItems[operationRow]{accounts, items}, nil
	}
}

func payoutDestination(kind tinvest.OperationType) string {
	switch kind {
	case tinvest.OperationTypeDivExt:
		return "external"
	case tinvest.OperationTypeDividend, tinvest.OperationTypeCoupon:
		return "brokerage"
	default:
		return "unknown"
	}
}

func attachPayoutTaxes(payouts []payoutRow, taxes []operationRow) []operationRow {
	type payoutKey struct {
		account string
		id      string
	}
	payoutsByID := make(map[payoutKey][]int)
	for i, payout := range payouts {
		if strings.TrimSpace(payout.ID) != "" {
			key := payoutKey{payout.Account, payout.ID}
			payoutsByID[key] = append(payoutsByID[key], i)
		}
	}
	unmatched := make([]operationRow, 0)
	for _, tax := range taxes {
		parents := payoutsByID[payoutKey{tax.Account, tax.ParentOperationID}]
		if len(parents) == 1 {
			payout := &payouts[parents[0]]
			if matchesPayoutTax(payout.operationRow, tax) {
				payout.Taxes = append(payout.Taxes, tax)
				continue
			}
		}
		unmatched = append(unmatched, tax)
	}
	return unmatched
}

func matchesPayoutTax(payout, tax operationRow) bool {
	if payout.Currency != tax.Currency ||
		conflictingID(payout.InstrumentUID, tax.InstrumentUID) ||
		conflictingID(payout.FIGI, tax.FIGI) {
		return false
	}
	switch tax.Type {
	case tinvest.OperationTypeDividendTax, tinvest.OperationTypeDividendTaxProgressive:
		return payout.Type == tinvest.OperationTypeDividend ||
			payout.Type == tinvest.OperationTypeDivExt ||
			payout.Type == tinvest.OperationTypeDividendTransfer
	case tinvest.OperationTypeBondTax, tinvest.OperationTypeBondTaxProgressive, tinvest.OperationTypeTaxCorrectionCoupon:
		return payout.Type == tinvest.OperationTypeCoupon
	default:
		return false
	}
}

func conflictingID(first, second string) bool {
	return first != "" && second != "" && first != second
}

const nanoPerUnit = 1_000_000_000

func moneyNano(money tinvest.MoneyValue) *big.Int {
	value := big.NewInt(money.Units)
	value.Mul(value, big.NewInt(nanoPerUnit))
	return value.Add(value, big.NewInt(int64(money.Nano)))
}

func decimalNano(value *big.Int) string {
	var magnitude, fractional big.Int
	magnitude.Abs(value)
	magnitude.QuoRem(&magnitude, big.NewInt(nanoPerUnit), &fractional)
	decimal := magnitude.String()
	if fractional.Sign() != 0 {
		decimal += "." + strings.TrimRight(fmt.Sprintf("%09d", fractional.Int64()), "0")
	}
	if value.Sign() < 0 {
		return "-" + decimal
	}
	return decimal
}

func addTax(totals map[string]*taxSums, currency string, value *big.Int) {
	sums := totals[currency]
	if sums == nil {
		sums = &taxSums{}
		totals[currency] = sums
	}
	if value.Sign() < 0 {
		sums.withheld.Sub(&sums.withheld, value)
	} else {
		sums.credited.Add(&sums.credited, value)
	}
}

func formatTaxTotals(sums map[string]*taxSums) map[string]taxTotals {
	totals := make(map[string]taxTotals, len(sums))
	for currency, sum := range sums {
		net := new(big.Int).Sub(&sum.withheld, &sum.credited)
		totals[currency] = taxTotals{
			Withheld: decimalNano(&sum.withheld),
			Credited: decimalNano(&sum.credited),
			NetPaid:  decimalNano(net),
		}
	}
	return totals
}
