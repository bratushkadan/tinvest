package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tinvest"
)

func TestVersionAndInvalidDateOffline(t *testing.T) {
	noEnv := func(string) string { t.Fatal("unexpected credentials access"); return "" }
	for _, arg := range []string{"-v", "--version", "version"} {
		var out bytes.Buffer
		if err := run(context.Background(), []string{arg}, noEnv, &out); err != nil || !strings.HasPrefix(out.String(), "tinvest ") {
			t.Fatal(arg, err)
		}
	}
	for _, date := range []string{"", "2024-02-31", "2999-01-01"} {
		if err := run(context.Background(), []string{"portfolio-value", "--as-of", date}, noEnv, &bytes.Buffer{}); err == nil {
			t.Fatal("accepted", date)
		}
	}
}

func TestPortfolioValueCLI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAccounts") {
			_, _ = fmt.Fprint(w, `{"accounts":[{"id":"offline-account","type":"ACCOUNT_TYPE_TINKOFF"},{"id":"secret","type":"ACCOUNT_TYPE_TINKOFF_IIS"},{"id":"old","type":"ACCOUNT_TYPE_TINKOFF","status":"ACCOUNT_STATUS_CLOSED"},{"id":"other","type":"ACCOUNT_TYPE_INVEST_BOX"}]}`)
			return
		}
		var req struct{ AccountID string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		switch req.AccountID {
		case "offline-account":
			_, _ = fmt.Fprint(w, `{"totalAmountPortfolio":{"units":"12","nano":999999999,"currency":"rub"}}`)
		case "secret":
			_, _ = fmt.Fprint(w, `{"totalAmountPortfolio":{"units":"2","nano":2,"currency":"RUB"}}`)
		default:
			t.Error("unexpected account")
		}
	}))
	defer srv.Close()
	for _, tc := range []struct {
		flags string
		count int
		want  string
	}{
		{"", 1, "12.999999999"}, {"--all-accounts", 2, "15.000000001"}, {"--all-accounts --account-type iis", 1, "2.000000002"}, {"--all-accounts --redact-amounts", 2, ""},
	} {
		var out bytes.Buffer
		args := append([]string{"portfolio-value"}, strings.Fields(tc.flags)...)
		if err := run(context.Background(), args, testEnv, &out, tinvest.WithBaseURL(srv.URL)); err != nil {
			t.Fatal(err)
		}
		var got valuation
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Estimated || got.Total != tc.want || len(got.Items) != tc.count || strings.Contains(out.String(), "secret") || tc.want == "" && strings.Contains(out.String(), "totalAmountPortfolio") {
			t.Fatal(out.String())
		}
	}
}

func TestHistoricalValue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAccounts"):
			_, _ = fmt.Fprint(w, `{"accounts":[{"id":"offline-account","type":"ACCOUNT_TYPE_TINKOFF","openedDate":"2021-01-01T00:00:00Z","closedDate":"2021-04-01T00:00:00Z","status":"ACCOUNT_STATUS_CLOSED"}]}`)
		case strings.HasSuffix(r.URL.Path, "/GetOperationsByCursor"):
			_, _ = fmt.Fprint(w, `{"items":[
 {"type":"OPERATION_TYPE_INPUT","payment":{"currency":"rub","units":"100"},"date":"2021-01-02T00:00:00Z"},
 {"type":"OPERATION_TYPE_BUY","ticker":"TEST","instrumentUid":"x","instrumentType":"bond","quantityDone":"1","payment":{"currency":"rub","units":"-100"},"date":"2021-01-02T02:00:00Z"},
 {"type":"OPERATION_TYPE_SELL","ticker":"TEST","instrumentUid":"x","instrumentType":"bond","quantityDone":"1","payment":{"currency":"rub","units":"100"},"date":"2021-01-31T21:00:00Z"},
 {"type":"OPERATION_TYPE_OUTPUT","payment":{"currency":"rub","units":"-100"},"date":"2021-02-02T00:00:00Z"}]}`)
		case strings.HasSuffix(r.URL.Path, "/GetCandles"):
			_, _ = fmt.Fprint(w, `{"candles":[{"time":"2021-02-01T00:00:00Z","close":{"units":"9"}},{"time":"2021-01-29T00:00:00Z","close":{"units":"95"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/BondBy"):
			_, _ = fmt.Fprint(w, `{"instrument":{"initialNominal":{"currency":"rub"}}}`)
		case strings.HasSuffix(r.URL.Path, "/GetAccruedInterests"):
			_, _ = fmt.Fprint(w, `{"accruedInterests":[{"date":"2021-01-31T00:00:00Z","nominal":{"units":"100"},"value":{"units":"3"}}]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	var out bytes.Buffer
	if err := run(context.Background(), []string{"portfolio-value", "--as-of", "2021-01-31"}, testEnv, &out, tinvest.WithBaseURL(srv.URL)); err != nil {
		t.Fatal(err)
	}
	var got valuation
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || !got.Estimated || got.AsOf != "2021-01-31" || got.Total != "98" {
		t.Fatal(out.String())
	}
}

func TestReconciliationAndExternalPayout(t *testing.T) {
	at := time.Now()
	m := newMarket(context.Background(), nil, at)
	ops := []tinvest.Operation{
		{Date: at, Type: tinvest.OperationTypeDivExt, InstrumentUID: "test", Payment: tinvest.MoneyValue{Units: 10, Currency: "rub"}},
		{Date: at, Type: tinvest.OperationTypeDividendTax, InstrumentUID: "test", Payment: tinvest.MoneyValue{Units: -1, Currency: "rub"}},
	}
	v, err := m.estimate(ops, nil)
	if err != nil || v.Sign() != 0 {
		t.Fatal(err)
	}
	ops[1].InstrumentUID = "other"
	if _, err = m.estimate(ops, nil); err == nil {
		t.Fatal("mismatched ledger accepted")
	}
}

func TestRateAtDate(t *testing.T) {
	rate, err := parseUSD(strings.NewReader(`<?xml version="1.0" encoding="windows-1251"?><ValCurs><Record Date="02.05.2024"><Value>10,5</Value><Nominal>1</Nominal></Record><Record Date="01.05.2024"><Value>20,5</Value><Nominal>2</Nominal></Record></ValCurs>`), time.Date(2024, 5, 1, 0, 0, 0, 0, moscow))
	if err != nil || rate.FloatString(2) != "10.25" {
		t.Fatal(err)
	}
}
