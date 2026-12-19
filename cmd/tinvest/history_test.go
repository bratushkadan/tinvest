package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tinvest"
)

func TestHistoryAllTime(t *testing.T) {
	var windows [][2]time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAccounts") {
			_, _ = fmt.Fprint(w, `{"accounts":[{"id":"other","type":"ACCOUNT_TYPE_TINKOFF"},{"id":"offline-account","type":"ACCOUNT_TYPE_TINKOFF_IIS","status":"ACCOUNT_STATUS_CLOSED","openedDate":"2022-01-01T00:00:00Z","closedDate":"2023-02-01T00:00:00Z"}]}`)
			return
		}
		var q struct {
			From, To       time.Time
			AccountID      string
			OperationTypes []string
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		if q.AccountID != "offline-account" || !slices.Equal(q.OperationTypes, []string{"OPERATION_TYPE_INPUT", "OPERATION_TYPE_DIV_EXT"}) {
			t.Errorf("request %+v", q)
		}
		windows = append(windows, [2]time.Time{q.From, q.To})
		_, _ = fmt.Fprint(w, `{"items":[{"type":"OPERATION_TYPE_INPUT","payment":{"currency":"rub","units":"12345"}},{"type":"OPERATION_TYPE_SELL"}]}`)
	}))
	defer srv.Close()
	var out bytes.Buffer
	err := run(context.Background(), []string{"operations", "--all-time", "--type", "input,OPERATION_TYPE_DIV_EXT", "--type", "INPUT", "--account-type", "iis", "--redact-amounts"}, testEnv, &out, tinvest.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) != 2 || windows[0][0].Format(time.DateOnly) != "2022-01-01" || windows[1][1].Format(time.DateOnly) != "2023-02-01" || windows[1][0].Sub(windows[0][1]) != time.Nanosecond {
		t.Fatal(windows)
	}
	if strings.Count(out.String(), "OPERATION_TYPE_INPUT") != 2 || strings.Contains(out.String(), "12345") || strings.Contains(out.String(), "offline-account") || !strings.Contains(out.String(), "selected") {
		t.Fatal(out.String())
	}
}

func TestPrivateHistoryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	var out bytes.Buffer
	row := map[string]any{"amount": "secret", "price": "secret", "quantityDone": "secret", "destination": "external", "taxes": []any{map[string]string{"amount": "secret"}}}
	report := map[string]any{"items": []any{row}, "unmatchedTaxes": []any{row}, "totals": map[string]string{"netPaid": "secret"}}
	if err := writeReport(&out, path, report, true); err != nil {
		t.Fatal(err)
	}
	if err := writeReport(&out, path, report, false); err == nil {
		t.Fatal("overwrote report")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe file permissions", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || out.Len() != 0 || bytes.Contains(data, []byte("secret")) || !bytes.Contains(data, []byte("external")) {
		t.Fatal("unsafe output", err)
	}
}

func TestInvalidHistoryOptions(t *testing.T) {
	for _, args := range [][]string{{"deposits", "--all-time", "--from", "2022-01-01"}, {"operations", "--type", "INPUT,", "--all-time"}, {"withdrawals", "--account-type", "bad", "--all-time"}, {"portfolio", "--redact-amounts"}} {
		if err := run(context.Background(), args, func(string) string { t.Fatal("unexpected environment lookup"); return "" }, &bytes.Buffer{}); err == nil {
			t.Error(args)
		}
	}
}
