package tinvest

import (
	"encoding/json"
	"testing"
)

func TestMoney(t *testing.T) {
	const payload = `{"currency":"rub","units":"-9007199254740993","nano":-1}`
	wantQuotation := Quotation{Units: -9007199254740993, Nano: -1}
	wantMoney := MoneyValue{Currency: "rub", Units: wantQuotation.Units, Nano: wantQuotation.Nano}

	var money MoneyValue
	if err := json.Unmarshal([]byte(payload), &money); err != nil || money != wantMoney {
		t.Fatalf("money = %+v, error = %v", money, err)
	}
	var quotation Quotation
	if err := json.Unmarshal([]byte(payload), &quotation); err != nil || quotation != wantQuotation {
		t.Fatalf("quotation = %+v, error = %v", quotation, err)
	}
	data, err := json.Marshal(money)
	if err != nil || string(data) != payload {
		t.Fatalf("encoded money = %s, error = %v", data, err)
	}
}
