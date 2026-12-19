package main

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"tinvest"
)

type valuation struct {
	AsOf      string         `json:"asOf"`
	Estimated bool           `json:"estimated"`
	Currency  string         `json:"currency"`
	Items     []accountValue `json:"items"`
	Total     string         `json:"totalAmountPortfolio,omitempty"`
}

type accountValue struct {
	Alias string `json:"account"`
	Kind  string `json:"accountType"`
	Value string `json:"totalAmountPortfolio,omitempty"`
}

func portfolioValue(ctx context.Context, c *tinvest.Client, id, kind string, end time.Time, redact bool) (valuation, error) {
	now := time.Now().UTC()
	report := valuation{Currency: "RUB", AsOf: now.Format(time.RFC3339Nano), Estimated: !end.IsZero()}
	if report.Estimated {
		report.AsOf = end.In(moscow).Format(time.DateOnly)
	}
	accounts, err := listAccounts(ctx, c)
	if err != nil {
		return valuation{}, err
	}
	total := new(big.Int)
	market := newMarket(ctx, c, end)
	for _, a := range accounts {
		if id != "" && a.ID != id || kind != "" && a.Type != kind {
			continue
		}
		label := ""
		switch a.Type {
		case "ACCOUNT_TYPE_TINKOFF":
			label = "brokerage"
		case "ACCOUNT_TYPE_TINKOFF_IIS":
			label = "iis"
		default:
			continue
		}
		if a.Status == "ACCOUNT_STATUS_NEW" {
			continue
		}
		closed := a.Status == "ACCOUNT_STATUS_CLOSED"
		if !report.Estimated && closed {
			continue
		}
		if report.Estimated {
			if a.OpenedDate.IsZero() || closed && a.ClosedDate.IsZero() {
				return valuation{}, errors.New("нет дат действия счёта")
			}
			if a.OpenedDate.After(end) || closed && !a.ClosedDate.After(end) {
				continue
			}
		}
		if id != "" {
			a.Alias = "selected"
		}
		if a.AccessLevel == "ACCOUNT_ACCESS_LEVEL_NO_ACCESS" {
			return valuation{}, fmt.Errorf("%s: нет доступа для полной оценки", a.Alias)
		}
		var value *big.Int
		var port *tinvest.Portfolio
		if !closed {
			port, err = c.GetPortfolio(ctx, a.ID)
			if err != nil {
				return valuation{}, fmt.Errorf("%s: %w", a.Alias, err)
			}
			if !strings.EqualFold(port.TotalAmountPortfolio.Currency, "rub") {
				return valuation{}, errors.New("нет рублёвой стоимости портфеля")
			}
			value = moneyNano(port.TotalAmountPortfolio)
		}
		if report.Estimated {
			until := now
			if closed {
				until = a.ClosedDate
			}
			ops, err := loadHistory(ctx, c, a.ID, a.OpenedDate, until, nil)
			if err != nil {
				return valuation{}, fmt.Errorf("%s: %w", a.Alias, err)
			}
			value, err = market.estimate(ops, port)
			if err != nil {
				return valuation{}, fmt.Errorf("%s: %w", a.Alias, err)
			}
		}
		item := accountValue{Alias: a.Alias, Kind: label}
		if !redact {
			item.Value = decimalNano(value)
		}
		report.Items = append(report.Items, item)
		total.Add(total, value)
	}
	if len(report.Items) == 0 {
		return valuation{}, errors.New("нет подходящих брокерских счетов или ИИС на указанную дату")
	}
	if !redact {
		report.Total = decimalNano(total)
	}
	return report, nil
}
