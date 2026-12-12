package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"tinvest"
)

func testEnv(name string) string {
	switch name {
	case "TINVEST_TOKEN":
		return "offline-token"
	case "TINVEST_ACCOUNT_ID":
		return "offline-account"
	default:
		return ""
	}
}

func TestCLIRoutes(t *testing.T) {
	dates := []string{"--from", "2026-03-29", "--to", "2026-03-29", "--tz", "Europe/Berlin"}
	for _, tc := range []struct {
		command, method, response string
		flags                     []string
		want                      string
		dates, account            bool
	}{
		{"assets", "InstrumentsService/GetAssets", `{"assets":[{"uid":"asset"}]}`, nil, `"total": 1`, false, false},
		{"asset", "InstrumentsService/GetAssetBy", `{"asset":{"uid":"asset"}}`, []string{"--id", "asset"}, `"uid": "asset"`, false, false},
		{"portfolio", "OperationsService/GetPortfolio", `{"accountId":"offline-account","positions":[]}`, nil, `"positions": []`, false, true},
		{"dividends", "InstrumentsService/GetDividends", `{"dividends":[]}`, []string{"--instrument", "FIGI"}, "[]", true, false},
		{"coupons", "InstrumentsService/GetBondCoupons", `{"events":[]}`, []string{"--instrument", "FIGI"}, "[]", true, false},
		{"payouts", "OperationsService/GetOperationsByCursor", `{"items":[]}`, nil, "", true, true},
		{"taxes", "OperationsService/GetOperationsByCursor", `{"items":[]}`, nil, "", true, true},
		{"trades", "OperationsService/GetOperationsByCursor", `{"items":[]}`, nil, "", true, true},
		{"fees", "OperationsService/GetOperationsByCursor", `{"items":[]}`, nil, "", true, true},
	} {
		t.Run(tc.command, func(t *testing.T) {
			accountID := ""
			if tc.account {
				accountID = "offline-account"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/rest/tinkoff.public.invest.api.contract.v1."+tc.method {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if auth := r.Header.Get("Authorization"); auth != "Bearer offline-token" {
					t.Errorf("authorization = %q", auth)
				}
				var body struct {
					AccountID      string                  `json:"accountId"`
					ID             string                  `json:"id"`
					InstrumentID   string                  `json:"instrumentId"`
					From           string                  `json:"from"`
					To             string                  `json:"to"`
					OperationTypes []tinvest.OperationType `json:"operationTypes"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
				}
				if body.AccountID != accountID {
					t.Errorf("account = %q, want %q", body.AccountID, accountID)
				}
				if tc.command == "asset" && body.ID != "asset" {
					t.Errorf("asset ID = %q", body.ID)
				}
				if tc.command == "dividends" || tc.command == "coupons" {
					if body.InstrumentID != "FIGI" {
						t.Errorf("instrument = %q", body.InstrumentID)
					}
				}
				if tc.dates && (body.From != "2026-03-28T23:00:00Z" || body.To != "2026-03-29T21:59:59.999999999Z") {
					t.Errorf("range = %s through %s", body.From, body.To)
				}
				if tc.dates && tc.account && !reflect.DeepEqual(body.OperationTypes, operationTypes(tc.command)) {
					t.Errorf("operation types = %v", body.OperationTypes)
				}
				_, _ = w.Write([]byte(tc.response))
			}))
			defer server.Close()

			args := append([]string{tc.command}, tc.flags...)
			if tc.dates {
				args = append(args, dates...)
			}
			getenv := func(name string) string {
				if name == "TINVEST_ACCOUNT_ID" {
					return accountID
				}
				return testEnv(name)
			}
			var out bytes.Buffer
			if err := run(context.Background(), args, getenv, &out, tinvest.WithBaseURL(server.URL+"/rest")); err != nil {
				t.Fatal(err)
			}
			if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.want) {
				t.Errorf("output = %s, want JSON containing %q", &out, tc.want)
			}
			if tc.command == "portfolio" && !strings.Contains(out.String(), `"account": "selected"`) {
				t.Errorf("portfolio is missing its account alias: %s", &out)
			}
			if strings.Contains(out.String(), "offline-token") || strings.Contains(out.String(), "offline-account") {
				t.Error("output contains credentials")
			}
		})
	}
}

func TestCLIHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"asset", "--help"}} {
		var out bytes.Buffer
		readEnv := func(name string) string {
			t.Fatalf("help read %s", name)
			return ""
		}
		if err := run(context.Background(), args, readEnv, &out); err != nil {
			t.Fatal(err)
		}
		for _, term := range []string{"Использование", "accounts", "--all-accounts", "TINVEST_ACCOUNT_ID"} {
			if !strings.Contains(out.String(), term) {
				t.Errorf("help missing %q: %s", term, &out)
			}
		}
	}
}

func TestCLIRejectsInvalidInputBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		missingEnv string
		want       string
	}{
		{[]string{"unknown"}, "", "неизвестная команда"},
		{[]string{"assets", "--access-token", "forbidden"}, "", "flag provided"},
		{[]string{"assets", "--base-url", "http://invalid"}, "", "flag provided"},
		{[]string{"assets", "--limit", "bad"}, "", "-limit"},
		{[]string{"assets", "--limit", "-1"}, "", "--limit"},
		{[]string{"assets", "--offset", "-1"}, "", "--offset"},
		{[]string{"portfolio", "unexpected"}, "", "лишние позиционные"},
		{[]string{"portfolio", "--account", "not-from-env"}, "", "flag provided"},
		{[]string{"portfolio", "--help", "unexpected"}, "", "лишние позиционные"},
		{[]string{"asset"}, "", "--id"},
		{[]string{"asset", "--id", "invalid value"}, "", "--id"},
		{[]string{"payouts"}, "", "--from"},
		{[]string{"taxes", "--from", "2026-12-01"}, "", "--to"},
		{[]string{"trades", "--from", "2026-12-01T00:00:00Z", "--to", "2026-12-01"}, "", "--from"},
		{[]string{"fees", "--from", "2026-12-02", "--to", "2026-12-01"}, "", "не раньше"},
		{[]string{"dividends", "--from", "2026-12-01", "--to", "2026-12-01"}, "", "--instrument"},
		{[]string{"coupons", "--instrument", "FIGI", "--from", "2026-12-01", "--to", "2026-12-01", "--tz", "Antarctica/Invalid"}, "", "--tz"},
		{[]string{"assets"}, "TINVEST_TOKEN", "TINVEST_TOKEN"},
		{[]string{"portfolio"}, "TINVEST_ACCOUNT_ID", "TINVEST_ACCOUNT_ID"},
		{[]string{"accounts", "--all-accounts"}, "", "flag provided"},
		{[]string{"dividends", "--all-accounts"}, "", "flag provided"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("invalid input reached the server")
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer server.Close()
			readEnv := func(name string) string {
				if name == tc.missingEnv {
					if name == "TINVEST_ACCOUNT_ID" {
						return "invalid ID"
					}
					return ""
				}
				return testEnv(name)
			}
			var out bytes.Buffer
			err := run(context.Background(), tc.args, readEnv, &out, tinvest.WithBaseURL(server.URL))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("output on error = %s", &out)
			}
		})
	}
}

func TestCLIServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "sensitive response body", http.StatusForbidden)
	}))
	defer server.Close()
	var out bytes.Buffer
	err := run(context.Background(), []string{"assets"}, testEnv, &out, tinvest.WithBaseURL(server.URL))
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "sensitive response body") {
		t.Errorf("error = %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("output on error = %s", &out)
	}
}

func TestFilterAssets(t *testing.T) {
	assets := []tinvest.Asset{
		{UID: "ID-First", Name: "Газпром"},
		{UID: "ID-Second", Instruments: []tinvest.AssetInstrument{{UID: "instrument-uid", Ticker: "GAZP", FIGI: "BBG123"}}},
		{UID: "other", Name: "Другой"},
	}
	for _, tc := range []struct {
		query                string
		limit, offset, total int
		want                 []string
	}{
		{"гАз", 0, 0, 1, []string{"ID-First"}},
		{"gAzP", 1, 0, 1, []string{"ID-Second"}},
		{"bbg123", 1, 0, 1, []string{"ID-Second"}},
		{"MENT-uid", 1, 0, 1, []string{"ID-Second"}},
		{"id-", 1, 1, 2, []string{"ID-Second"}},
		{"id-", 0, 0, 2, []string{"ID-First", "ID-Second"}},
		{"id-", 1, 10, 2, []string{}},
		{"missing", 1, 0, 0, []string{}},
	} {
		page := filterAssets(assets, tc.query, tc.limit, tc.offset)
		got := make([]string, 0, len(page.Items))
		for _, asset := range page.Items {
			got = append(got, asset.UID)
		}
		if page.Total != tc.total || page.Offset != tc.offset || page.Items == nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("query %q offset %d limit %d returned %+v", tc.query, tc.offset, tc.limit, page)
		}
	}
}

func TestDateRangeMidnightShift(t *testing.T) {
	start, end, err := dateRange("2018-11-04", "2018-11-04", "America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	if start.Format(time.RFC3339Nano) != "2018-11-04T03:00:00Z" || end.Format(time.RFC3339Nano) != "2018-11-05T01:59:59.999999999Z" {
		t.Errorf("range = %s through %s", start, end)
	}
}
