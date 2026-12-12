package tinvest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func methodClient(t *testing.T, serviceMethod, request, response string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != contractPath+serviceMethod {
			t.Errorf("path = %q", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != request {
			t.Errorf("body = %s, error = %v, want %s", body, err, request)
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	client, err := NewClient("test-token", WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestGetAssets(t *testing.T) {
	client := methodClient(t, "InstrumentsService/GetAssets", `{}`,
		`{"assets":[{"uid":"asset-1","type":"ASSET_TYPE_SECURITY","name":"Company","instruments":[{"uid":"instrument-1","figi":"FIGI1","ticker":"CO","classCode":"TQBR","positionUid":"position-1","links":[{"type":"linked","instrumentUid":"instrument-2"}]}]}]}`)
	assets, err := client.GetAssets(context.Background())
	if err != nil || len(assets) != 1 || assets[0].UID != "asset-1" || len(assets[0].Instruments) != 1 {
		t.Fatalf("assets = %+v, error = %v", assets, err)
	}
	instrument := assets[0].Instruments[0]
	if instrument.UID != "instrument-1" || instrument.FIGI != "FIGI1" ||
		instrument.ClassCode != "TQBR" || instrument.PositionUID != "position-1" ||
		len(instrument.Links) != 1 || instrument.Links[0].InstrumentUID != "instrument-2" {
		t.Fatalf("instrument = %+v", instrument)
	}
}

func TestGetAssetBy(t *testing.T) {
	client := methodClient(t, "InstrumentsService/GetAssetBy", `{"id":"asset-1"}`,
		`{"asset":{"uid":"asset-1","description":"A company","status":"active","cfi":"CFI","gosRegCode":"REG","codeNsd":"NSD","security":{"isin":"ISIN1"},"instruments":[{"uid":"instrument-1"}]}}`)
	asset, err := client.GetAssetBy(context.Background(), "asset-1")
	if err != nil || asset == nil || asset.UID != "asset-1" || asset.Description != "A company" ||
		asset.Status != "active" || asset.CFI != "CFI" || asset.GosRegCode != "REG" ||
		asset.CodeNSD != "NSD" || asset.Security == nil || asset.Security.ISIN != "ISIN1" ||
		len(asset.Instruments) != 1 || asset.Instruments[0].UID != "instrument-1" {
		t.Fatalf("asset = %+v, error = %v", asset, err)
	}
	t.Run("missing or malformed asset", func(t *testing.T) {
		for _, body := range []string{`{}`, `{"asset":null}`, `{"asset":{}}`, `{"asset":[]}`} {
			client := methodClient(t, "InstrumentsService/GetAssetBy", `{"id":"asset-1"}`, body)
			asset, err := client.GetAssetBy(context.Background(), "asset-1")
			if err == nil || asset != nil {
				t.Errorf("body %s: asset = %+v, error = %v", body, asset, err)
			}
		}
	})
}

func TestCalendar(t *testing.T) {
	from := time.Date(2026, 12, 1, 11, 30, 0, 123000000, time.FixedZone("UTC+03", 3*60*60))
	to := from.Add(24 * time.Hour)
	const request = `{"instrumentId":"instrument-1","from":"2026-12-01T08:30:00.123Z","to":"2026-12-02T08:30:00.123Z"}`

	t.Run("dividends", func(t *testing.T) {
		client := methodClient(t, "InstrumentsService/GetDividends", request,
			`{"dividends":[{"dividendNet":{"currency":"rub","units":"9007199254740993","nano":1},"recordDate":"2026-12-01T09:30:00.123Z","paymentDate":"2026-12-12T00:00:00Z","closePrice":{"currency":"rub","units":"125","nano":10},"yieldValue":{"units":"1","nano":22}}]}`)
		dividends, err := client.GetDividends(context.Background(), "instrument-1", from, to)
		if err != nil || len(dividends) != 1 {
			t.Fatalf("dividends = %+v, error = %v", dividends, err)
		}
		dividend := dividends[0]
		if dividend.RecordDate != from.UTC().Add(time.Hour) ||
			dividend.PaymentDate != time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) ||
			dividend.DividendNet != (MoneyValue{Currency: "rub", Units: 9007199254740993, Nano: 1}) ||
			dividend.ClosePrice.Nano != 10 || dividend.YieldValue.Nano != 22 {
			t.Fatalf("dividend = %+v", dividend)
		}
	})
	t.Run("coupons", func(t *testing.T) {
		client := methodClient(t, "InstrumentsService/GetBondCoupons", request,
			`{"events":[{"figi":"FIGI1","couponDate":"2026-12-02T08:30:00.123Z","couponNumber":"8","couponType":"COUPON_TYPE_CONSTANT","payOneBond":{"currency":"rub","units":"9","nano":5}}]}`)
		coupons, err := client.GetBondCoupons(context.Background(), "instrument-1", from, to)
		if err != nil || len(coupons) != 1 {
			t.Fatalf("coupons = %+v, error = %v", coupons, err)
		}
		coupon := coupons[0]
		if coupon.FIGI != "FIGI1" || coupon.CouponDate != to.UTC() || coupon.CouponNumber != 8 ||
			coupon.CouponType != "COUPON_TYPE_CONSTANT" || coupon.PayOneBond != (MoneyValue{Currency: "rub", Units: 9, Nano: 5}) {
			t.Fatalf("coupon = %+v", coupon)
		}
	})
}

func TestMethodValidation(t *testing.T) {
	client := methodClient(t, "", "", "")
	ctx := context.Background()
	now := time.Now()
	later := now.Add(time.Hour)
	if _, err := client.GetAssetBy(ctx, " "); err == nil {
		t.Error("GetAssetBy accepted a blank ID")
	}
	if _, err := client.GetPortfolio(ctx, ""); err == nil {
		t.Error("GetPortfolio accepted a blank ID")
	}
	for _, test := range []struct {
		id       string
		from, to time.Time
	}{
		{"", now, later},
		{"instrument-1", time.Time{}, later},
		{"instrument-1", now, time.Time{}},
		{"instrument-1", later, now},
		{"instrument-1", now, now},
	} {
		if _, err := client.GetDividends(ctx, test.id, test.from, test.to); err == nil {
			t.Errorf("GetDividends accepted %+v", test)
		}
		if _, err := client.GetBondCoupons(ctx, test.id, test.from, test.to); err == nil {
			t.Errorf("GetBondCoupons accepted %+v", test)
		}
	}
}
