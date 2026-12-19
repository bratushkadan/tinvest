package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"tinvest"
)

func TestCashflowOperationTypes(t *testing.T) {
	for command, want := range map[string][]tinvest.OperationType{
		"deposits":    {tinvest.OperationTypeInput},
		"withdrawals": {tinvest.OperationTypeOutput},
		"operations":  nil,
	} {
		if got := operationTypes(command); !reflect.DeepEqual(got, want) {
			t.Errorf("%s operation types = %v, want %v", command, got, want)
		}
	}
}

func TestDepositAndWithdrawalReports(t *testing.T) {
	deposit := reportOperation("dep-1", tinvest.OperationTypeInput, "rub", 1000, 500_000_000)
	deposit.BrokerAccountID = "account-1"
	deposit.Date = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	withdrawal := reportOperation("wd-1", tinvest.OperationTypeOutput, "usd", -50, -250_000_000)
	withdrawal.BrokerAccountID = "account-1"
	withdrawal.Date = time.Date(2026, 5, 2, 11, 0, 0, 0, time.UTC)
	other := reportOperation("div-1", tinvest.OperationTypeDividend, "rub", 5, 0)
	ops := []tinvest.Operation{deposit, withdrawal, other}

	for _, tc := range []struct {
		command string
		want    operationRow
	}{
		{
			"deposits",
			operationRow{
				Account: "account-1", Date: deposit.Date, ID: "dep-1",
				Type: tinvest.OperationTypeInput, Currency: "RUB", Amount: "1000.5",
			},
		},
		{
			"withdrawals",
			operationRow{
				Account: "account-1", Date: withdrawal.Date, ID: "wd-1",
				Type: tinvest.OperationTypeOutput, Currency: "USD", Amount: "-50.25",
			},
		},
	} {
		result, err := operationReport(tc.command, ops, "account-1")
		if err != nil {
			t.Fatal(err)
		}
		report, ok := result.(reportItems[operationRow])
		if !ok {
			t.Fatalf("%s report type = %T", tc.command, result)
		}
		if !reflect.DeepEqual(report.Accounts, []string{"account-1"}) {
			t.Errorf("%s accounts = %v", tc.command, report.Accounts)
		}
		if len(report.Items) != 1 || !reflect.DeepEqual(report.Items[0], tc.want) {
			t.Errorf("%s items = %+v, want [%+v]", tc.command, report.Items, tc.want)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"taxes"`) || strings.Contains(string(data), `"totals"`) {
			t.Errorf("%s report has payout/tax fields: %s", tc.command, data)
		}
	}
}

func TestOperationsReportAcceptsAllSuppliedTypes(t *testing.T) {
	ops := []tinvest.Operation{
		reportOperation("dep", tinvest.OperationTypeInput, "rub", 10, 0),
		reportOperation("wd", tinvest.OperationTypeOutput, "rub", -5, 0),
		reportOperation("fee", tinvest.OperationTypeBrokerFee, "rub", 0, -1),
		reportOperation("future", tinvest.OperationType("OPERATION_TYPE_FUTURE"), "rub", 3, 0),
	}
	result, err := operationReport("operations", ops, "account-1")
	if err != nil {
		t.Fatal(err)
	}
	report, ok := result.(reportItems[operationRow])
	if !ok {
		t.Fatalf("operations report type = %T", result)
	}
	if !reflect.DeepEqual(report.Accounts, []string{"account-1"}) || len(report.Items) != len(ops) {
		t.Fatalf("operations report = %+v", report)
	}
	for i, want := range ops {
		if report.Items[i].ID != want.ID || report.Items[i].Type != want.Type {
			t.Errorf("item %d = %+v, want operation %q (%s)", i, report.Items[i], want.ID, want.Type)
		}
	}
}

func TestCashflowReportsRejectMissingPaymentCurrency(t *testing.T) {
	for _, tc := range []struct {
		command string
		kind    tinvest.OperationType
	}{
		{"deposits", tinvest.OperationTypeInput},
		{"withdrawals", tinvest.OperationTypeOutput},
		{"operations", tinvest.OperationTypeBrokerFee},
	} {
		ops := []tinvest.Operation{reportOperation("missing", tc.kind, "  ", 1, 0)}
		result, err := operationReport(tc.command, ops)
		if result != nil || err == nil || !strings.Contains(err.Error(), "missing payment currency") {
			t.Errorf("%s with missing currency returned (%v, %v)", tc.command, result, err)
		}
	}
}

func TestPayoutDestinations(t *testing.T) {
	ops := []tinvest.Operation{
		reportOperation("div", tinvest.OperationTypeDividend, "usd", 1, 0),
		reportOperation("ext", tinvest.OperationTypeDivExt, "usd", 2, 0),
		reportOperation("transfer", tinvest.OperationTypeDividendTransfer, "usd", 3, 0),
		reportOperation("coupon", tinvest.OperationTypeCoupon, "usd", 4, 0),
	}
	result, err := operationReport("payouts", ops)
	if err != nil {
		t.Fatal(err)
	}
	report := result.(payoutReport)
	want := map[string]string{
		"div":      "brokerage",
		"ext":      "external",
		"transfer": "unknown",
		"coupon":   "brokerage",
	}
	if len(report.Items) != len(want) {
		t.Fatalf("payouts = %+v, want %d items", report.Items, len(want))
	}
	for _, item := range report.Items {
		if got, ok := want[item.ID]; !ok || item.Destination != got {
			t.Errorf("payout %q destination = %q, want %q", item.ID, item.Destination, got)
		}
	}
	if got := payoutDestination(tinvest.OperationType("OPERATION_TYPE_FUTURE")); got != "unknown" {
		t.Errorf("unknown payout destination = %q", got)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Items []struct {
			ID          string `json:"id"`
			Destination string `json:"destination"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != len(want) {
		t.Fatalf("decoded payout items = %+v", decoded.Items)
	}
	for _, item := range decoded.Items {
		if item.Destination != want[item.ID] {
			t.Errorf("JSON payout %q destination = %q, want %q", item.ID, item.Destination, want[item.ID])
		}
	}
}
