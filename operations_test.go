package tinvest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetOperations(t *testing.T) {
	from := time.Date(2026, 12, 1, 11, 30, 0, 123000000, time.FixedZone("UTC+03", 3*60*60))
	to := from.Add(24 * time.Hour)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != contractPath+"OperationsService/GetOperationsByCursor" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		want := map[string]any{
			"accountId": "account-1", "from": "2026-12-01T08:30:00.123Z", "to": "2026-12-02T08:30:00.123Z",
			"state": "OPERATION_STATE_EXECUTED", "limit": float64(1000), "withoutCommissions": false, "withoutTrades": false,
			"operationTypes": []any{"OPERATION_TYPE_BUY", "OPERATION_TYPE_BROKER_FEE"},
		}
		switch requests.Add(1) {
		case 1:
			_, _ = w.Write([]byte(`{
			  "hasNext":true,"nextCursor":"second-page","items":[{
			    "id":"operation-1","parentOperationId":"parent-1","type":"OPERATION_TYPE_BUY","state":"OPERATION_STATE_EXECUTED",
			    "assetUid":"asset-1","instrumentUid":"instrument-1","figi":"FIGI1","ticker":"CO",
			    "date":"2026-12-01T09:00:00.123456789Z",
			    "payment":{"currency":"rub","units":"-9007199254740993","nano":-7},
			    "price":{"currency":"rub","units":"51","nano":4},
			    "commission":{"currency":"rub","units":"-1","nano":-3},
			    "quantity":"9007199254740993","quantityRest":"3","quantityDone":"9007199254740990",
			    "tradesInfo":{"trades":[{
			      "num":"fill-1","date":"2026-12-01T09:00:01Z","quantity":"9007199254740990",
			      "price":{"currency":"rub","units":"51","nano":4},
			      "yield":{"currency":"rub","units":"2","nano":5},
			      "yieldRelative":{"units":"3","nano":6}
			    }]}
			  }]
			}`))
		case 2:
			want["cursor"] = "second-page"
			_, _ = w.Write([]byte(`{"hasNext":false,"nextCursor":"second-page","items":[{
			  "id":"operation-1","parentOperationId":"operation-1","type":"OPERATION_TYPE_BROKER_FEE","state":"OPERATION_STATE_EXECUTED",
			  "payment":{"currency":"rub","units":"-1","nano":-3}
			}]}`))
		default:
			t.Error("requested a page after hasNext=false")
			w.WriteHeader(http.StatusBadRequest)
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("request = %#v, want %#v", body, want)
		}
	}))
	t.Cleanup(server.Close)
	client, err := NewClient("test-token", WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	operations, err := client.GetOperations(context.Background(), "account-1", from, to, OperationTypeBuy, OperationTypeBrokerFee)
	if err != nil || len(operations) != 2 || requests.Load() != 2 {
		t.Fatalf("operations = %+v, error = %v, requests = %d", operations, err, requests.Load())
	}
	trade, fee := operations[0], operations[1]
	if trade.ID != "operation-1" || trade.ParentOperationID != "parent-1" ||
		trade.Type != OperationTypeBuy || trade.State != "OPERATION_STATE_EXECUTED" ||
		trade.AssetUID != "asset-1" || trade.InstrumentUID != "instrument-1" ||
		trade.FIGI != "FIGI1" || trade.Ticker != "CO" ||
		trade.Date != time.Date(2026, 12, 1, 9, 0, 0, 123456789, time.UTC) ||
		trade.Payment != (MoneyValue{Currency: "rub", Units: -9007199254740993, Nano: -7}) ||
		trade.Price != (MoneyValue{Currency: "rub", Units: 51, Nano: 4}) ||
		trade.Commission != (MoneyValue{Currency: "rub", Units: -1, Nano: -3}) ||
		trade.Quantity != 9007199254740993 || trade.QuantityRest != 3 || trade.QuantityDone != 9007199254740990 {
		t.Errorf("trade = %+v", trade)
	}
	if fee.ID != trade.ID || fee.ParentOperationID != trade.ID || fee.Type != OperationTypeBrokerFee ||
		fee.Payment != (MoneyValue{Currency: "rub", Units: -1, Nano: -3}) {
		t.Errorf("fee = %+v", fee)
	}
	if trade.TradesInfo == nil || len(trade.TradesInfo.Trades) != 1 {
		t.Fatalf("trades info = %+v", trade.TradesInfo)
	}
	fill := trade.TradesInfo.Trades[0]
	if fill.Num != "fill-1" || fill.Date != time.Date(2026, 12, 1, 9, 0, 1, 0, time.UTC) ||
		fill.Quantity != trade.QuantityDone || fill.Price != trade.Price ||
		fill.Yield != (MoneyValue{Currency: "rub", Units: 2, Nano: 5}) ||
		fill.YieldRelative != (Quotation{Units: 3, Nano: 6}) {
		t.Errorf("fill = %+v", fill)
	}
}

func TestGetOperationsPaginationErrors(t *testing.T) {
	const firstPage = `{"hasNext":true,"nextCursor":"second-page","items":[{"id":"operation-1"}]}`
	const secondPage = `{"hasNext":true,"nextCursor":"third-page"}`
	for _, test := range []struct {
		name        string
		pages       []string
		errorText   string
		wantsStatus int
	}{
		{"empty cursor", []string{firstPage, `{"hasNext":true,"nextCursor":""}`}, "empty next cursor", 0},
		{"repeated cursor", []string{firstPage, firstPage}, "repeated next cursor", 0},
		{"cursor cycle", []string{firstPage, secondPage, firstPage}, "repeated next cursor", 0},
		{"second page HTTP failure", []string{firstPage, "test-token"}, "HTTP 502", http.StatusBadGateway},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				page := int(requests.Add(1))
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
				}
				if _, ok := body["operationTypes"]; ok {
					t.Error("an unfiltered request included operationTypes")
				}
				if page > len(test.pages) {
					t.Error("too many requests")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if page == len(test.pages) && test.wantsStatus != 0 {
					w.WriteHeader(test.wantsStatus)
				}
				_, _ = w.Write([]byte(test.pages[page-1]))
			}))
			t.Cleanup(server.Close)
			client, err := NewClient("test-token", WithBaseURL(server.URL))
			if err != nil {
				t.Fatal(err)
			}
			from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			operations, err := client.GetOperations(context.Background(), "account-1", from, from.Add(time.Hour))
			if operations != nil || err == nil || !strings.Contains(err.Error(), test.errorText) ||
				strings.Contains(err.Error(), "test-token") || int(requests.Load()) != len(test.pages) {
				t.Fatalf("operations = %+v, error = %v, requests = %d", operations, err, requests.Load())
			}
			if test.wantsStatus != 0 {
				var apiError *APIError
				if !errors.As(err, &apiError) || apiError.StatusCode != test.wantsStatus {
					t.Errorf("error = %v, want APIError with status %d", err, test.wantsStatus)
				}
			}
		})
	}
}

func TestGetOperationsValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("sent a request for invalid input")
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)
	client, err := NewClient("test-token", WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	for _, test := range []struct {
		id       string
		from, to time.Time
	}{
		{"", from, to},
		{" ", from, to},
		{"account-1", time.Time{}, to},
		{"account-1", from, time.Time{}},
		{"account-1", from, from},
		{"account-1", to, from},
	} {
		operations, err := client.GetOperations(context.Background(), test.id, test.from, test.to)
		if operations != nil || err == nil {
			t.Errorf("input %+v gave %+v, %v", test, operations, err)
		}
	}
}

func TestOperationTypes(t *testing.T) {
	for _, test := range []struct {
		name string
		get  func() []OperationType
		want []string
	}{
		{"trades", TradeTypes, []string{"BUY", "SELL", "BUY_CARD", "SELL_CARD", "BUY_MARGIN", "SELL_MARGIN", "DELIVERY_BUY", "DELIVERY_SELL"}},
		{"broker fees", BrokerFeeTypes, []string{"BROKER_FEE"}},
		{"income", IncomeTypes, []string{"DIVIDEND", "DIV_EXT", "DIVIDEND_TRANSFER", "COUPON"}},
		{"taxes", TaxTypes, []string{
			"BOND_TAX", "TAX", "DIVIDEND_TAX", "TAX_CORRECTION", "BENEFIT_TAX", "TAX_PROGRESSIVE",
			"BOND_TAX_PROGRESSIVE", "DIVIDEND_TAX_PROGRESSIVE", "BENEFIT_TAX_PROGRESSIVE", "TAX_CORRECTION_PROGRESSIVE",
			"TAX_REPO_PROGRESSIVE", "TAX_REPO", "TAX_REPO_HOLD", "TAX_REPO_REFUND", "TAX_REPO_HOLD_PROGRESSIVE",
			"TAX_REPO_REFUND_PROGRESSIVE", "TAX_CORRECTION_COUPON",
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			types := test.get()
			if len(types) != len(test.want) {
				t.Fatalf("types = %v, want %d entries", types, len(test.want))
			}
			for _, suffix := range test.want {
				want := OperationType("OPERATION_TYPE_" + suffix)
				if !slices.Contains(types, want) {
					t.Errorf("types = %v, missing %s", types, want)
				}
			}
			original := types[0]
			types[0] = ""
			if test.get()[0] != original {
				t.Error("mutating results affected later calls")
			}
		})
	}
}
