package main

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"tinvest"
)

var moscow = time.FixedZone("MSK", 3*3600)

type market struct {
	ctx    context.Context
	client *tinvest.Client
	end    time.Time
	prices map[string]*big.Rat
	usd    *big.Rat
}

func newMarket(ctx context.Context, c *tinvest.Client, end time.Time) *market {
	return &market{ctx: ctx, client: c, end: end, prices: map[string]*big.Rat{}}
}

func rational(v tinvest.Quotation) *big.Rat {
	return new(big.Rat).SetFrac(moneyNano(tinvest.MoneyValue{Units: v.Units, Nano: v.Nano}), big.NewInt(nanoPerUnit))
}

type ledger struct {
	cash  big.Int
	units map[string]*big.Rat
}

func newLedger() ledger { return ledger{units: map[string]*big.Rat{}} }

// Normalize trades to the basis of split-adjusted candles.
func splitFactor(ticker, date string) *big.Rat {
	switch {
	case ticker == "TRNFP" && date < "2024-02-21", ticker == "GMKN" && date < "2024-04-08":
		return big.NewRat(100, 1)
	case ticker == "PLZL" && date < "2025-03-27", ticker == "T" && date < "2026-04-17":
		return big.NewRat(10, 1)
	case ticker == "VTBR" && date < "2024-07-15":
		return big.NewRat(1, 5000)
	}
	return big.NewRat(1, 1)
}

func symbol(t string) string {
	if t == "US87238U2033" || t == "TCSG" {
		return "T"
	}
	return t
}

func (l ledger) matches(p *tinvest.Portfolio) bool {
	if p == nil {
		return l.cash.Sign() == 0 && len(l.units) == 0
	}
	if l.cash.Cmp(moneyNano(p.TotalAmountCurrencies)) != 0 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range p.Positions {
		if v.InstrumentType == "currency" {
			if !strings.EqualFold(v.CurrentPrice.Currency, "rub") {
				return false
			}
			continue
		}
		k := symbol(v.Ticker)
		if seen[k] || l.units[k] == nil || l.units[k].Cmp(rational(v.Quantity)) != 0 {
			return false
		}
		seen[k] = true
	}
	return len(seen) == len(l.units)
}

type payoutKey struct {
	uid string
	at  int64
}

func keyOf(o tinvest.Operation) payoutKey { return payoutKey{o.InstrumentUID, o.Date.UnixNano()} }

func (l *ledger) apply(o tinvest.Operation, external map[payoutKey]bool) error {
	typ := strings.TrimPrefix(string(o.Type), "OPERATION_TYPE_")
	switch typ {
	case "DIV_EXT":
		return nil
	case "DIVIDEND_TAX", "DIVIDEND_TAX_PROGRESSIVE":
		if external[keyOf(o)] {
			return nil
		}
	case "BUY", "SELL", "BUY_CARD", "INPUT_SECURITIES", "OUTPUT_SECURITIES", "BOND_REPAYMENT_FULL":
		k := symbol(o.Ticker)
		if k == "" || (o.InstrumentType != "share" && o.InstrumentType != "bond" && o.InstrumentType != "etf") {
			return errors.New("неподдерживаемый инструмент")
		}
		if typ == "BOND_REPAYMENT_FULL" {
			delete(l.units, k)
		} else {
			if o.QuantityDone <= 0 {
				return errors.New("нет исполненного количества")
			}
			n := splitFactor(k, o.Date.In(moscow).Format(time.DateOnly))
			n.Mul(n, big.NewRat(o.QuantityDone, 1))
			if typ == "SELL" || typ == "OUTPUT_SECURITIES" {
				n.Neg(n)
			}
			if prev := l.units[k]; prev != nil {
				n.Add(n, prev)
			}
			l.units[k] = n
			if n.Sign() == 0 {
				delete(l.units, k)
			}
		}
		if strings.HasSuffix(typ, "_SECURITIES") {
			return nil
		}
	case "INPUT", "OUTPUT", "BROKER_FEE", "SERVICE_FEE", "DIVIDEND", "COUPON", "BOND_TAX", "BOND_TAX_PROGRESSIVE", "TAX", "TAX_CORRECTION", "TAX_PROGRESSIVE", "BOND_REPAYMENT":
	default:
		return fmt.Errorf("неподдерживаемый тип операции %s", o.Type)
	}
	if !strings.EqualFold(o.Payment.Currency, "rub") {
		return errors.New("ожидалась операция в RUB")
	}
	l.cash.Add(&l.cash, moneyNano(o.Payment))
	return nil
}

func (m *market) estimate(ops []tinvest.Operation, p *tinvest.Portfolio) (*big.Int, error) {
	slices.SortStableFunc(ops, func(a, b tinvest.Operation) int { return a.Date.Compare(b.Date) })
	external := map[payoutKey]bool{}
	instruments := map[string]tinvest.Operation{}
	for _, o := range ops {
		if o.Type == tinvest.OperationTypeDivExt && o.InstrumentUID != "" {
			external[keyOf(o)] = true
		}
		if o.InstrumentUID != "" && (o.ClassCode == "TQBR" || o.InstrumentType == "bond" || o.InstrumentType == "etf") {
			instruments[symbol(o.Ticker)] = o
		}
	}
	past, now := newLedger(), newLedger()
	for _, o := range ops {
		if o.Date.IsZero() {
			return nil, errors.New("нет даты операции")
		}
		if err := now.apply(o, external); err != nil {
			return nil, err
		}
		if !o.Date.After(m.end) {
			if err := past.apply(o, external); err != nil {
				return nil, err
			}
		}
	}
	if !now.matches(p) {
		return nil, errors.New("история не совпадает с текущими позициями или остатком денег")
	}
	total := new(big.Rat).SetFrac(&past.cash, big.NewInt(nanoPerUnit))
	for k, n := range past.units {
		// Depositary receipts retained at zero alongside replacement shares.
		if k == "AGRO" && past.units["RAGR"] != nil {
			continue
		}
		if n.Sign() < 0 {
			return nil, errors.New("короткие позиции не поддерживаются")
		}
		i, ok := instruments[k]
		if !ok {
			return nil, fmt.Errorf("%s: нет биржевого инструмента", k)
		}
		price, err := m.price(i)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		total.Add(total, new(big.Rat).Mul(n, price))
	}
	nano := total.Mul(total, big.NewRat(nanoPerUnit, 1))
	v, _ := new(big.Int).SetString(nano.FloatString(0), 10)
	return v, nil
}
