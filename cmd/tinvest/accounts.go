package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"tinvest"
)

type namedAccount struct {
	Alias string `json:"account"`
	tinvest.Account
}

// Assign the same aliases to a given set of accounts regardless of API order.
// Only the explicit accounts command returns raw account identifiers.
func listAccounts(ctx context.Context, client *tinvest.Client) ([]namedAccount, error) {
	all, err := client.GetAccounts(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(all, func(a, b tinvest.Account) int { return cmp.Compare(a.ID, b.ID) })
	accounts := make([]namedAccount, 0, len(all))
	for i, a := range all {
		if !validID(a.ID) || (i > 0 && a.ID == all[i-1].ID) {
			return nil, errors.New("GetAccounts вернул пустой, некорректный или повторяющийся ID счёта")
		}
		accounts = append(accounts, namedAccount{fmt.Sprintf("account-%d", i+1), a})
	}
	return accounts, nil
}

type portfolioItem struct {
	Account   string `json:"account"`
	Portfolio struct {
		*tinvest.Portfolio
		AccountID string `json:"accountId,omitempty"` // hide the embedded accountId
	} `json:"portfolio"`
}

func accountReport(ctx context.Context, client *tinvest.Client, command, accountID string, from, to time.Time, opt historyOptions) (any, error) {
	accounts := []namedAccount{{"selected", tinvest.Account{ID: accountID}}}
	if accountID == "" || command == "accounts" || opt.allTime || opt.kind != "" {
		all, err := listAccounts(ctx, client)
		if opt.kind != "" {
			all = slices.DeleteFunc(all, func(a namedAccount) bool { return a.Type != opt.kind })
		}
		if err != nil || command == "accounts" {
			return all, err
		}
		accounts = nil
		for _, a := range all {
			if accountID != "" {
				if a.ID != accountID {
					continue
				}
				a.Alias = "selected"
			}
			if a.Status == "ACCOUNT_STATUS_NEW" || a.AccessLevel == "ACCOUNT_ACCESS_LEVEL_NO_ACCESS" {
				continue
			}
			if command == "portfolio" && a.Status == "ACCOUNT_STATUS_CLOSED" {
				continue
			}
			if command != "portfolio" && (a.OpenedDate.After(to) || (a.Status == "ACCOUNT_STATUS_CLOSED" && !a.ClosedDate.IsZero() && a.ClosedDate.Before(from))) {
				continue
			}
			accounts = append(accounts, a)
		}
	}
	if len(accounts) == 0 {
		return nil, errors.New("нет доступных счетов для этого запроса")
	}
	if command == "portfolio" {
		return portfolios(ctx, client, accounts)
	}

	var operations []tinvest.Operation
	var aliases []string
	types := operationTypes(command)
	if command == "operations" {
		types = opt.types
	}
	for _, a := range accounts {
		aliases = append(aliases, a.Alias)
		start, end := from, to
		if opt.allTime {
			start = a.OpenedDate
			if start.IsZero() {
				return nil, fmt.Errorf("%s: нет даты открытия", a.Alias)
			}
			if a.Status == "ACCOUNT_STATUS_CLOSED" && !a.ClosedDate.IsZero() && a.ClosedDate.Before(end) {
				end = a.ClosedDate
			}
		}
		rows, err := loadHistory(ctx, client, a.ID, start, end, types)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.Alias, err)
		}
		for i := range rows {
			rows[i].BrokerAccountID = a.Alias
		}
		operations = append(operations, rows...)
	}
	slices.SortStableFunc(operations, func(a, b tinvest.Operation) int { return b.Date.Compare(a.Date) })
	return operationReport(command, operations, aliases...)
}

func portfolios(ctx context.Context, client *tinvest.Client, accounts []namedAccount) (any, error) {
	result := struct {
		Items   []portfolioItem   `json:"items"`
		Skipped map[string]string `json:"skipped,omitempty"`
	}{Items: []portfolioItem{}, Skipped: make(map[string]string)}
	for _, a := range accounts {
		if a.Type == "ACCOUNT_TYPE_INVEST_BOX" {
			result.Skipped[a.Alias] = "GetPortfolio недоступен для Инвесткопилки"
			continue
		}
		p, err := client.GetPortfolio(ctx, a.ID)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.Alias, err)
		}
		item := portfolioItem{Account: a.Alias}
		item.Portfolio.Portfolio = p
		result.Items = append(result.Items, item)
	}
	return result, nil
}
