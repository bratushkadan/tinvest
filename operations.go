package tinvest

import (
	"context"
	"errors"
	"strings"
	"time"
)

// OperationType is the API's symbolic name for an operation type.
type OperationType string

const (
	OperationTypeInput  OperationType = "OPERATION_TYPE_INPUT"
	OperationTypeOutput OperationType = "OPERATION_TYPE_OUTPUT"

	OperationTypeBuy          OperationType = "OPERATION_TYPE_BUY"
	OperationTypeSell         OperationType = "OPERATION_TYPE_SELL"
	OperationTypeBuyCard      OperationType = "OPERATION_TYPE_BUY_CARD"
	OperationTypeSellCard     OperationType = "OPERATION_TYPE_SELL_CARD"
	OperationTypeBuyMargin    OperationType = "OPERATION_TYPE_BUY_MARGIN"
	OperationTypeSellMargin   OperationType = "OPERATION_TYPE_SELL_MARGIN"
	OperationTypeDeliveryBuy  OperationType = "OPERATION_TYPE_DELIVERY_BUY"
	OperationTypeDeliverySell OperationType = "OPERATION_TYPE_DELIVERY_SELL"

	OperationTypeBrokerFee OperationType = "OPERATION_TYPE_BROKER_FEE"

	OperationTypeDividend         OperationType = "OPERATION_TYPE_DIVIDEND"
	OperationTypeDivExt           OperationType = "OPERATION_TYPE_DIV_EXT"
	OperationTypeDividendTransfer OperationType = "OPERATION_TYPE_DIVIDEND_TRANSFER"
	OperationTypeCoupon           OperationType = "OPERATION_TYPE_COUPON"

	OperationTypeBondTax                  OperationType = "OPERATION_TYPE_BOND_TAX"
	OperationTypeTax                      OperationType = "OPERATION_TYPE_TAX"
	OperationTypeDividendTax              OperationType = "OPERATION_TYPE_DIVIDEND_TAX"
	OperationTypeTaxCorrection            OperationType = "OPERATION_TYPE_TAX_CORRECTION"
	OperationTypeBenefitTax               OperationType = "OPERATION_TYPE_BENEFIT_TAX"
	OperationTypeTaxProgressive           OperationType = "OPERATION_TYPE_TAX_PROGRESSIVE"
	OperationTypeBondTaxProgressive       OperationType = "OPERATION_TYPE_BOND_TAX_PROGRESSIVE"
	OperationTypeDividendTaxProgressive   OperationType = "OPERATION_TYPE_DIVIDEND_TAX_PROGRESSIVE"
	OperationTypeBenefitTaxProgressive    OperationType = "OPERATION_TYPE_BENEFIT_TAX_PROGRESSIVE"
	OperationTypeTaxCorrectionProgressive OperationType = "OPERATION_TYPE_TAX_CORRECTION_PROGRESSIVE"
	OperationTypeTaxREPOProgressive       OperationType = "OPERATION_TYPE_TAX_REPO_PROGRESSIVE"
	OperationTypeTaxREPO                  OperationType = "OPERATION_TYPE_TAX_REPO"
	OperationTypeTaxREPOHold              OperationType = "OPERATION_TYPE_TAX_REPO_HOLD"
	OperationTypeTaxREPORefund            OperationType = "OPERATION_TYPE_TAX_REPO_REFUND"
	OperationTypeTaxREPOHoldProgressive   OperationType = "OPERATION_TYPE_TAX_REPO_HOLD_PROGRESSIVE"
	OperationTypeTaxREPORefundProgressive OperationType = "OPERATION_TYPE_TAX_REPO_REFUND_PROGRESSIVE"
	OperationTypeTaxCorrectionCoupon      OperationType = "OPERATION_TYPE_TAX_CORRECTION_COUPON"
)

// TradeTypes returns the types for purchases and sales of instruments.
func TradeTypes() []OperationType {
	return []OperationType{
		OperationTypeBuy, OperationTypeSell, OperationTypeBuyCard, OperationTypeSellCard,
		OperationTypeBuyMargin, OperationTypeSellMargin, OperationTypeDeliveryBuy, OperationTypeDeliverySell,
	}
}

// BrokerFeeTypes returns the type for brokerage fees charged on trades.
func BrokerFeeTypes() []OperationType {
	return []OperationType{OperationTypeBrokerFee}
}

// IncomeTypes returns the types for dividends and coupons.
func IncomeTypes() []OperationType {
	return []OperationType{OperationTypeDividend, OperationTypeDivExt, OperationTypeDividendTransfer, OperationTypeCoupon}
}

// TaxTypes returns the types for tax withholding, refunds, and corrections.
func TaxTypes() []OperationType {
	return []OperationType{
		OperationTypeBondTax, OperationTypeTax, OperationTypeDividendTax, OperationTypeTaxCorrection,
		OperationTypeBenefitTax, OperationTypeTaxProgressive, OperationTypeBondTaxProgressive,
		OperationTypeDividendTaxProgressive, OperationTypeBenefitTaxProgressive, OperationTypeTaxCorrectionProgressive,
		OperationTypeTaxREPOProgressive, OperationTypeTaxREPO, OperationTypeTaxREPOHold, OperationTypeTaxREPORefund,
		OperationTypeTaxREPOHoldProgressive, OperationTypeTaxREPORefundProgressive, OperationTypeTaxCorrectionCoupon,
	}
}

// Operation is a record of an executed account operation.
type Operation struct {
	Cursor            string           `json:"cursor"`
	BrokerAccountID   string           `json:"brokerAccountId"`
	ID                string           `json:"id"`
	ParentOperationID string           `json:"parentOperationId"`
	Name              string           `json:"name"`
	Date              time.Time        `json:"date"`
	Type              OperationType    `json:"type"`
	Description       string           `json:"description"`
	State             string           `json:"state"`
	InstrumentUID     string           `json:"instrumentUid"`
	AssetUID          string           `json:"assetUid"`
	FIGI              string           `json:"figi"`
	InstrumentType    string           `json:"instrumentType"`
	InstrumentKind    string           `json:"instrumentKind"`
	PositionUID       string           `json:"positionUid"`
	Ticker            string           `json:"ticker"`
	ClassCode         string           `json:"classCode"`
	Payment           MoneyValue       `json:"payment"`
	Price             MoneyValue       `json:"price"`
	Commission        MoneyValue       `json:"commission"`
	Yield             MoneyValue       `json:"yield"`
	YieldRelative     Quotation        `json:"yieldRelative"`
	AccruedInt        MoneyValue       `json:"accruedInt"`
	Quantity          int64            `json:"quantity,string"`
	QuantityRest      int64            `json:"quantityRest,string"`
	QuantityDone      int64            `json:"quantityDone,string"`
	CancelDateTime    time.Time        `json:"cancelDateTime"`
	CancelReason      string           `json:"cancelReason"`
	TradesInfo        *OperationTrades `json:"tradesInfo"`
	ChildOperations   []ChildOperation `json:"childOperations"`
}

// OperationTrades contains the fills reported for an operation.
type OperationTrades struct {
	Trades []OperationTrade `json:"trades"`
}

// OperationTrade is an individual fill reported for an operation.
type OperationTrade struct {
	Num           string     `json:"num"`
	Date          time.Time  `json:"date"`
	Quantity      int64      `json:"quantity,string"`
	Price         MoneyValue `json:"price"`
	Yield         MoneyValue `json:"yield"`
	YieldRelative Quotation  `json:"yieldRelative"`
}

// ChildOperation is a related payment for an instrument.
type ChildOperation struct {
	InstrumentUID string     `json:"instrumentUid"`
	Payment       MoneyValue `json:"payment"`
}

// GetOperations reads all pages of partially or fully executed operations for
// an account. With no types specified, the API returns all operation types.
func (c *Client) GetOperations(ctx context.Context, accountID string, from, to time.Time, types ...OperationType) ([]Operation, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, errors.New("tinvest: account ID is required")
	}
	if err := validatePeriod(from, to); err != nil {
		return nil, err
	}

	request := struct {
		AccountID          string          `json:"accountId"`
		From               time.Time       `json:"from"`
		To                 time.Time       `json:"to"`
		Cursor             string          `json:"cursor,omitempty"`
		Limit              int             `json:"limit"`
		OperationTypes     []OperationType `json:"operationTypes,omitempty"`
		State              string          `json:"state"`
		WithoutCommissions bool            `json:"withoutCommissions"`
		WithoutTrades      bool            `json:"withoutTrades"`
	}{
		AccountID:      accountID,
		From:           from.UTC(),
		To:             to.UTC(),
		Limit:          1000,
		OperationTypes: types,
		State:          "OPERATION_STATE_EXECUTED",
	}
	var operations []Operation
	seen := make(map[string]struct{})
	for {
		var page struct {
			HasNext    bool        `json:"hasNext"`
			NextCursor string      `json:"nextCursor"`
			Items      []Operation `json:"items"`
		}
		if err := c.post(ctx, "OperationsService/GetOperationsByCursor", request, &page); err != nil {
			return nil, err
		}
		operations = append(operations, page.Items...)
		if !page.HasNext {
			return operations, nil
		}
		if strings.TrimSpace(page.NextCursor) == "" {
			return nil, errors.New("tinvest: GetOperationsByCursor returned an empty next cursor")
		}
		if _, alreadySeen := seen[page.NextCursor]; alreadySeen {
			return nil, errors.New("tinvest: GetOperationsByCursor returned a repeated next cursor")
		}
		seen[page.NextCursor] = struct{}{}
		request.Cursor = page.NextCursor
	}
}
