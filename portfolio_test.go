package tinvest

import (
	"context"
	"testing"
)

func TestGetPortfolio(t *testing.T) {
	client := methodClient(t, "OperationsService/GetPortfolio", `{"accountId":"account-1"}`,
		`{"accountId":"account-1","totalAmountPortfolio":{"currency":"rub","units":"10000","nano":4},"positions":[{"figi":"FIGI1","instrumentUid":"instrument-1","positionUid":"position-1","ticker":"CO","quantity":{"units":"-9007199254740993","nano":-1},"averagePositionPrice":{"currency":"rub","units":"118","nano":9},"currentPrice":{"currency":"rub","units":"125","nano":5}}]}`)
	portfolio, err := client.GetPortfolio(context.Background(), "account-1")
	if err != nil || portfolio == nil || portfolio.AccountID != "account-1" ||
		portfolio.TotalAmountPortfolio != (MoneyValue{Currency: "rub", Units: 10000, Nano: 4}) ||
		len(portfolio.Positions) != 1 {
		t.Fatalf("portfolio = %+v, error = %v", portfolio, err)
	}
	position := portfolio.Positions[0]
	if position.InstrumentUID != "instrument-1" || position.PositionUID != "position-1" || position.Ticker != "CO" ||
		position.Quantity != (Quotation{Units: -9007199254740993, Nano: -1}) ||
		position.AveragePositionPrice != (MoneyValue{Currency: "rub", Units: 118, Nano: 9}) ||
		position.CurrentPrice != (MoneyValue{Currency: "rub", Units: 125, Nano: 5}) {
		t.Fatalf("position = %+v", position)
	}
}
