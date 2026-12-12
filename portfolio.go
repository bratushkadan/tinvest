package tinvest

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Portfolio contains the positions and valuation of an account.
type Portfolio struct {
	AccountID             string                     `json:"accountId"`
	Positions             []PortfolioPosition        `json:"positions"`
	VirtualPositions      []VirtualPortfolioPosition `json:"virtualPositions"`
	TotalAmountShares     MoneyValue                 `json:"totalAmountShares"`
	TotalAmountBonds      MoneyValue                 `json:"totalAmountBonds"`
	TotalAmountETF        MoneyValue                 `json:"totalAmountEtf"`
	TotalAmountCurrencies MoneyValue                 `json:"totalAmountCurrencies"`
	TotalAmountFutures    MoneyValue                 `json:"totalAmountFutures"`
	TotalAmountOptions    MoneyValue                 `json:"totalAmountOptions"`
	TotalAmountSP         MoneyValue                 `json:"totalAmountSp"`
	TotalAmountPortfolio  MoneyValue                 `json:"totalAmountPortfolio"`
	ExpectedYield         Quotation                  `json:"expectedYield"`
	DailyYield            MoneyValue                 `json:"dailyYield"`
	DailyYieldRelative    Quotation                  `json:"dailyYieldRelative"`
}

// PortfolioPosition contains an instrument's quantity, valuation, and identifiers.
type PortfolioPosition struct {
	FIGI                     string     `json:"figi"`
	InstrumentType           string     `json:"instrumentType"`
	InstrumentUID            string     `json:"instrumentUid"`
	PositionUID              string     `json:"positionUid"`
	Ticker                   string     `json:"ticker"`
	ClassCode                string     `json:"classCode"`
	Quantity                 Quotation  `json:"quantity"`
	AveragePositionPrice     MoneyValue `json:"averagePositionPrice"`
	AveragePositionPriceFIFO MoneyValue `json:"averagePositionPriceFifo"`
	AveragePositionPricePT   Quotation  `json:"averagePositionPricePt"`
	CurrentPrice             MoneyValue `json:"currentPrice"`
	ExpectedYield            Quotation  `json:"expectedYield"`
	ExpectedYieldFIFO        Quotation  `json:"expectedYieldFifo"`
	CurrentNKD               MoneyValue `json:"currentNkd"`
	QuantityLots             Quotation  `json:"quantityLots"`
	Blocked                  bool       `json:"blocked"`
	BlockedLots              Quotation  `json:"blockedLots"`
	VarMargin                MoneyValue `json:"varMargin"`
	DailyYield               MoneyValue `json:"dailyYield"`
}

// VirtualPortfolioPosition is an expiring position granted by the broker.
type VirtualPortfolioPosition struct {
	FIGI                     string     `json:"figi"`
	InstrumentType           string     `json:"instrumentType"`
	InstrumentUID            string     `json:"instrumentUid"`
	PositionUID              string     `json:"positionUid"`
	Ticker                   string     `json:"ticker"`
	ClassCode                string     `json:"classCode"`
	Quantity                 Quotation  `json:"quantity"`
	AveragePositionPrice     MoneyValue `json:"averagePositionPrice"`
	AveragePositionPriceFIFO MoneyValue `json:"averagePositionPriceFifo"`
	CurrentPrice             MoneyValue `json:"currentPrice"`
	ExpectedYield            Quotation  `json:"expectedYield"`
	ExpectedYieldFIFO        Quotation  `json:"expectedYieldFifo"`
	ExpireDate               time.Time  `json:"expireDate"`
	DailyYield               MoneyValue `json:"dailyYield"`
}

// GetPortfolio reads the current portfolio for an account.
func (c *Client) GetPortfolio(ctx context.Context, accountID string) (*Portfolio, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, errors.New("tinvest: account ID is required")
	}
	request := struct {
		AccountID string `json:"accountId"`
	}{AccountID: accountID}
	var portfolio Portfolio
	if err := c.post(ctx, "OperationsService/GetPortfolio", request, &portfolio); err != nil {
		return nil, err
	}
	return &portfolio, nil
}
