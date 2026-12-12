package main

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"tinvest"
)

func reportOperation(id string, kind tinvest.OperationType, currency string, units int64, nano int32) tinvest.Operation {
	return tinvest.Operation{
		ID: id, Type: kind, Payment: tinvest.MoneyValue{Currency: currency, Units: units, Nano: nano},
	}
}

func TestOperationTypes(t *testing.T) {
	payoutTaxTypes := []tinvest.OperationType{
		tinvest.OperationTypeDividendTax, tinvest.OperationTypeDividendTaxProgressive,
		tinvest.OperationTypeBondTax, tinvest.OperationTypeBondTaxProgressive,
		tinvest.OperationTypeTaxCorrectionCoupon,
	}
	for command, want := range map[string][]tinvest.OperationType{
		"payouts": append(tinvest.IncomeTypes(), payoutTaxTypes...),
		"taxes":   tinvest.TaxTypes(),
		"trades":  tinvest.TradeTypes(),
		"fees":    tinvest.BrokerFeeTypes(),
		"invalid": nil,
	} {
		if got := operationTypes(command); !reflect.DeepEqual(got, want) {
			t.Errorf("%s operation types = %v, want %v", command, got, want)
		}
	}
}

func TestTaxReportExactTotals(t *testing.T) {
	ops := []tinvest.Operation{
		reportOperation("large1", tinvest.OperationTypeBenefitTax, "rub", math.MinInt64, -999_999_999),
		reportOperation("large2", tinvest.OperationTypeTaxProgressive, "RUB", math.MinInt64, -1),
		reportOperation("refund", tinvest.OperationTypeTaxREPORefundProgressive, "Rub", 0, 500_000_001),
		reportOperation("partial", tinvest.OperationTypeBondTax, "usd", 0, -100_000_000),
		reportOperation("correction", tinvest.OperationTypeTaxCorrectionCoupon, "USD", 1, 0),
		reportOperation("zero", tinvest.OperationTypeTax, "eur", 0, 0),
		reportOperation("ignored", tinvest.OperationTypeCoupon, "", 0, 0),
	}
	result, err := operationReport("taxes", ops)
	if err != nil {
		t.Fatal(err)
	}
	report := result.(taxReport)
	want := map[string]taxTotals{
		"RUB": {"18446744073709551617", "0.500000001", "18446744073709551616.499999999"},
		"USD": {"0.1", "1", "-0.9"},
		"EUR": {"0", "0", "0"},
	}
	if !reflect.DeepEqual(report.Totals, want) {
		t.Errorf("totals = %v, want %v", report.Totals, want)
	}
	if len(report.Items) != 6 {
		t.Fatalf("got %d tax rows, want 6", len(report.Items))
	}
	if got := report.Items[0].Amount; got != "-9223372036854775808.999999999" {
		t.Errorf("first amount = %q", got)
	}
	if got := report.Items[3].Amount; got != "-0.1" {
		t.Errorf("fractional amount = %q", got)
	}
}

func TestPayoutReportAssociatesOnlyExplicitCompatibleTaxes(t *testing.T) {
	dividend := reportOperation("dividend", tinvest.OperationTypeDividendTransfer, "usd", 8, 0)
	dividend.InstrumentUID, dividend.FIGI, dividend.Ticker = "instrument", "figi", "TICK"
	coupon := reportOperation("coupon", tinvest.OperationTypeCoupon, "rub", 5, 0)
	duplicate := reportOperation("duplicate", tinvest.OperationTypeDividend, "usd", 1, 0)
	otherDuplicate := reportOperation("duplicate", tinvest.OperationTypeCoupon, "rub", 1, 0)
	tax := func(id, parent string, kind tinvest.OperationType, currency string, nano int32) tinvest.Operation {
		op := reportOperation(id, kind, currency, 0, nano)
		op.ParentOperationID = parent
		return op
	}
	mismatchedUID := tax("wrong-uid", "dividend", tinvest.OperationTypeDividendTax, "usd", -1)
	mismatchedUID.InstrumentUID = "other"
	mismatchedFIGI := tax("wrong-figi", "dividend", tinvest.OperationTypeDividendTaxProgressive, "usd", -2)
	mismatchedFIGI.InstrumentUID, mismatchedFIGI.FIGI = dividend.InstrumentUID, "other"
	ops := []tinvest.Operation{
		tax("withholding", "dividend", tinvest.OperationTypeDividendTaxProgressive, "USD", -100_000_000),
		tax("correction", "coupon", tinvest.OperationTypeTaxCorrectionCoupon, "RUB", 200_000_000),
		tax("missing-parent", "", tinvest.OperationTypeDividendTax, "usd", -3),
		tax("ambiguous", "duplicate", tinvest.OperationTypeDividendTax, "usd", -4),
		tax("unknown-parent", "nonexistent", tinvest.OperationTypeBondTaxProgressive, "rub", -5),
		tax("wrong-currency", "dividend", tinvest.OperationTypeDividendTax, "eur", -6),
		tax("wrong-type", "coupon", tinvest.OperationTypeDividendTax, "rub", -7),
		mismatchedUID, mismatchedFIGI,
		tax("unrelated", "dividend", tinvest.OperationTypeTaxCorrection, "", -8),
		dividend, coupon, duplicate, otherDuplicate,
	}
	result, err := operationReport("payouts", ops)
	if err != nil {
		t.Fatal(err)
	}
	report := result.(payoutReport)
	if len(report.Items) != 4 || len(report.Items[0].Taxes) != 1 || len(report.Items[1].Taxes) != 1 {
		t.Fatalf("unexpected payout rows: %+v", report.Items)
	}
	if report.Items[0].Taxes[0].ID != "withholding" || report.Items[1].Taxes[0].ID != "correction" {
		t.Errorf("unexpected tax links: %+v", report.Items)
	}
	if len(report.Items[2].Taxes) != 0 || len(report.Items[3].Taxes) != 0 {
		t.Errorf("duplicate payout IDs have linked taxes: %+v", report.Items[2:])
	}
	wantIDs := []string{"missing-parent", "ambiguous", "unknown-parent", "wrong-currency", "wrong-type", "wrong-uid", "wrong-figi"}
	var ids []string
	for _, row := range report.UnmatchedTaxes {
		ids = append(ids, row.ID)
	}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("unmatched = %v, want %v", ids, wantIDs)
	}
	wantTotals := map[string]taxTotals{
		"USD": {"0.10000001", "0", "0.10000001"},
		"RUB": {"0.000000012", "0.2", "-0.199999988"},
		"EUR": {"0.000000006", "0", "0.000000006"},
	}
	if !reflect.DeepEqual(report.Totals, wantTotals) {
		t.Errorf("totals = %v, want %v", report.Totals, wantTotals)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"taxes":[]`) || strings.Contains(string(data), `"net":`) {
		t.Errorf("unexpected payout JSON: %s", data)
	}
}

func TestPayoutTaxesMatchWithinEachAccount(t *testing.T) {
	first := reportOperation("shared", tinvest.OperationTypeDividend, "usd", 1, 0)
	first.BrokerAccountID = "account-1"
	second := first
	second.BrokerAccountID = "account-2"
	firstTax := reportOperation("first-tax", tinvest.OperationTypeDividendTax, "USD", 0, -100_000_000)
	firstTax.BrokerAccountID, firstTax.ParentOperationID = first.BrokerAccountID, first.ID
	secondTax := reportOperation("second-tax", tinvest.OperationTypeDividendTax, "USD", 0, -200_000_000)
	secondTax.BrokerAccountID, secondTax.ParentOperationID = second.BrokerAccountID, second.ID
	orphan := reportOperation("orphan", tinvest.OperationTypeDividendTax, "USD", 0, -300_000_000)
	orphan.BrokerAccountID, orphan.ParentOperationID = "account-3", first.ID

	result, err := operationReport("payouts", []tinvest.Operation{first, second, firstTax, secondTax, orphan})
	if err != nil {
		t.Fatal(err)
	}
	report := result.(payoutReport)
	if len(report.Items) != 2 {
		t.Fatalf("payouts = %+v, want two items", report.Items)
	}
	for i, want := range []tinvest.Operation{firstTax, secondTax} {
		item := report.Items[i]
		if item.Account != want.BrokerAccountID || len(item.Taxes) != 1 ||
			item.Taxes[0].Account != want.BrokerAccountID || item.Taxes[0].ID != want.ID {
			t.Errorf("account %q payout = %+v", want.BrokerAccountID, item)
		}
	}
	if got := report.UnmatchedTaxes; len(got) != 1 || got[0].ID != orphan.ID {
		t.Errorf("unmatched = %+v, want %q", got, orphan.ID)
	}
	if got, want := report.Totals["USD"], (taxTotals{"0.6", "0", "0.6"}); got != want {
		t.Errorf("USD totals = %+v, want %+v", got, want)
	}
}

func TestTradeAndFeeReportJSON(t *testing.T) {
	trade := reportOperation("trade", tinvest.OperationTypeBuyMargin, "usd", -12, -3)
	trade.Date = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	trade.ParentOperationID = "parent"
	trade.BrokerAccountID = "account-1"
	trade.InstrumentUID, trade.FIGI, trade.Ticker = "instrument", "figi", "TICK"
	trade.QuantityDone = math.MaxInt64
	trade.Price = tinvest.MoneyValue{Currency: "eur", Units: math.MaxInt64, Nano: 999_999_999}
	fee := reportOperation("fee", tinvest.OperationTypeBrokerFee, "usd", 0, -123)
	missingPrice := reportOperation("no-price", tinvest.OperationTypeSellCard, "usd", 1, 0)
	ops := []tinvest.Operation{trade, fee, missingPrice}
	for command, want := range map[string]string{
		"trades": `{"items":[{"account":"account-1","date":"2026-01-02T03:04:05Z","id":"trade","parentOperationId":"parent","type":"OPERATION_TYPE_BUY_MARGIN","ticker":"TICK","instrumentUid":"instrument","figi":"figi","currency":"USD","amount":"-12.000000003","quantityDone":"9223372036854775807","price":"9223372036854775807.999999999","priceCurrency":"EUR"},{"account":"","date":"0001-01-01T00:00:00Z","id":"no-price","parentOperationId":"","type":"OPERATION_TYPE_SELL_CARD","ticker":"","instrumentUid":"","figi":"","currency":"USD","amount":"1","quantityDone":"0"}]}`,
		"fees":   `{"items":[{"account":"","date":"0001-01-01T00:00:00Z","id":"fee","parentOperationId":"","type":"OPERATION_TYPE_BROKER_FEE","ticker":"","instrumentUid":"","figi":"","currency":"USD","amount":"-0.000000123"}]}`,
	} {
		result, err := operationReport(command, ops)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(data); got != want {
			t.Errorf("%s JSON = %s, want %s", command, got, want)
		}
	}
}

func TestEmptyOperationReports(t *testing.T) {
	for command, want := range map[string]string{
		"payouts": `{"items":[],"unmatchedTaxes":[],"totals":{}}`,
		"taxes":   `{"items":[],"totals":{}}`,
		"trades":  `{"items":[]}`,
		"fees":    `{"items":[]}`,
	} {
		result, err := operationReport(command, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Errorf("%s JSON = %s, want %s", command, data, want)
		}
	}
}

func TestOperationReportRejectsMissingPaymentCurrency(t *testing.T) {
	for _, command := range []string{"payouts", "taxes", "trades", "fees"} {
		for _, kind := range operationTypes(command) {
			ops := []tinvest.Operation{reportOperation("missing", kind, "  ", 0, 0)}
			result, err := operationReport(command, ops)
			if result != nil || err == nil || !strings.Contains(err.Error(), "missing payment currency") {
				t.Errorf("%s with %s currency missing returned (%v, %v)", command, kind, result, err)
			}
		}
	}
	result, err := operationReport("invalid", nil)
	if result != nil || err == nil {
		t.Errorf("invalid report returned (%v, %v)", result, err)
	}
}
