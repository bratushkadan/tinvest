package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"tinvest"
)

func TestAccountDiscovery(t *testing.T) {
	const accounts = `{"accounts":[
		{"id":"private-B","status":"ACCOUNT_STATUS_CLOSED","closedDate":"2026-05-03T00:00:00Z","accessLevel":"ACCOUNT_ACCESS_LEVEL_READ_ONLY"},
		{"id":"private-A","status":"ACCOUNT_STATUS_OPEN","closedDate":"1970-01-01T00:00:00Z","accessLevel":"ACCOUNT_ACCESS_LEVEL_FULL_ACCESS"},
		{"id":"private-C","status":"ACCOUNT_STATUS_OPEN","accessLevel":"ACCOUNT_ACCESS_LEVEL_NO_ACCESS"},
		{"id":"private-D","status":"ACCOUNT_STATUS_CLOSED","closedDate":"2025-12-01T00:00:00Z"},
		{"id":"private-E","status":"ACCOUNT_STATUS_NEW"},
		{"id":"private-F","status":"ACCOUNT_STATUS_OPEN","type":"ACCOUNT_TYPE_INVEST_BOX","openedDate":"2026-11-01T00:00:00Z"}
	]}`
	for _, tc := range []struct {
		command        string
		override, fail bool
		want           []string
	}{
		{"accounts", false, false, nil},
		{"portfolio", true, false, []string{"private-A"}},
		{"taxes", false, false, []string{"private-A", "private-B"}},
		{"payouts", true, false, []string{"private-A", "private-B"}},
		{"taxes", false, true, []string{"private-A", "private-B"}},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Status, AccountID string }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				switch strings.TrimPrefix(r.URL.Path, "/tinkoff.public.invest.api.contract.v1.") {
				case "UsersService/GetAccounts":
					if req.Status != "ACCOUNT_STATUS_ALL" {
						t.Errorf("status %q", req.Status)
					}
					_, _ = fmt.Fprint(w, accounts)
				case "OperationsService/GetPortfolio":
					calls = append(calls, req.AccountID)
					_, _ = fmt.Fprint(w, `{"accountId":"private-A","positions":[]}`)
				case "OperationsService/GetOperationsByCursor":
					calls = append(calls, req.AccountID)
					if tc.fail && req.AccountID == "private-B" {
						w.WriteHeader(http.StatusForbidden)
						return
					}
					_, _ = fmt.Fprint(w, `{"items":[{"id":"same","date":"2026-04-01T09:00:00Z","type":"OPERATION_TYPE_COUPON","payment":{"units":"100","currency":"rub"}},{"id":"tax","parentOperationId":"same","date":"2026-04-02T09:00:00Z","type":"OPERATION_TYPE_BOND_TAX","payment":{"units":"-13","currency":"rub"}}]}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			args := []string{tc.command}
			if tc.override {
				args = append(args, "--all-accounts")
			}
			if tc.command == "taxes" || tc.command == "payouts" {
				args = append(args, "--from", "2026-04-01", "--to", "2026-04-30")
			}
			var out bytes.Buffer
			err := run(context.Background(), args, func(k string) string {
				if k == "TINVEST_ACCOUNT_ID" && !tc.override {
					return ""
				}
				return testEnv(k)
			}, &out, tinvest.WithBaseURL(srv.URL))
			srv.Close()
			if !slices.Equal(calls, tc.want) {
				t.Fatalf("queries %v, want %v", calls, tc.want)
			}
			if tc.fail {
				if err == nil || !strings.Contains(err.Error(), "account-2") || out.Len() != 0 {
					t.Fatalf("partial report: %v %s", err, &out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.command == "accounts" {
				var a []namedAccount
				if err := json.Unmarshal(out.Bytes(), &a); err != nil || len(a) != 6 || a[0].ID != "private-A" || a[0].Alias != "account-1" {
					t.Fatalf("accounts %s", &out)
				}
				return
			}
			if strings.Contains(out.String(), "private-") {
				t.Fatalf("raw account id: %s", &out)
			}
			if tc.command == "portfolio" {
				if !strings.Contains(out.String(), `"skipped"`) || !strings.Contains(out.String(), `"account-6"`) {
					t.Fatalf("portfolio %s", &out)
				}
				return
			}
			var report payoutReport
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(report.Accounts, []string{"account-1", "account-2"}) || len(report.Items) != 2 || report.Totals["RUB"].NetPaid != "26" {
				t.Fatalf("report %s", &out)
			}
			if tc.command == "payouts" {
				for _, p := range report.Items {
					if len(p.Taxes) != 1 || p.Taxes[0].Account != p.Account {
						t.Fatalf("tax attributed incorrectly %+v", p)
					}
				}
			}
		})
	}
}

func TestUnusableAccountList(t *testing.T) {
	for _, body := range []string{`{"accounts":[]}`, `{"accounts":[{"id":"a"},{"id":"a"}]}`, `{"accounts":[{}]}`, `{"accounts":[{"id":"a","accessLevel":"ACCOUNT_ACCESS_LEVEL_NO_ACCESS"}]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/GetAccounts") {
				t.Error("unexpected portfolio request")
			}
			_, _ = fmt.Fprint(w, body)
		}))
		var out bytes.Buffer
		err := run(context.Background(), []string{"portfolio", "--all-accounts"}, testEnv, &out, tinvest.WithBaseURL(srv.URL))
		srv.Close()
		if err == nil || out.Len() != 0 {
			t.Errorf("invalid account list %s accepted", body)
		}
	}
}
