package tinvest

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Asset is a catalog entry with its associated instruments.
type Asset struct {
	UID         string            `json:"uid"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Instruments []AssetInstrument `json:"instruments"`
}

// AssetFull is the detailed record for an asset.
type AssetFull struct {
	UID           string            `json:"uid"`
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	NameBrief     string            `json:"nameBrief"`
	Description   string            `json:"description"`
	DeletedAt     time.Time         `json:"deletedAt"`
	RequiredTests []string          `json:"requiredTests"`
	Currency      *AssetCurrency    `json:"currency"`
	Security      *AssetSecurity    `json:"security"`
	GosRegCode    string            `json:"gosRegCode"`
	CFI           string            `json:"cfi"`
	CodeNSD       string            `json:"codeNsd"`
	Status        string            `json:"status"`
	Brand         *Brand            `json:"brand"`
	UpdatedAt     time.Time         `json:"updatedAt"`
	BRCode        string            `json:"brCode"`
	BRCodeName    string            `json:"brCodeName"`
	Instruments   []AssetInstrument `json:"instruments"`
}

// AssetCurrency identifies the base currency of a currency asset.
type AssetCurrency struct {
	BaseCurrency string `json:"baseCurrency"`
}

// AssetSecurity identifies the security represented by an asset.
type AssetSecurity struct {
	ISIN           string `json:"isin"`
	Type           string `json:"type"`
	InstrumentKind string `json:"instrumentKind"`
}

// Brand is the issuer branding attached to an asset.
type Brand struct {
	UID               string `json:"uid"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	Info              string `json:"info"`
	Company           string `json:"company"`
	Sector            string `json:"sector"`
	CountryOfRisk     string `json:"countryOfRisk"`
	CountryOfRiskName string `json:"countryOfRiskName"`
}

// AssetInstrument identifies a tradable instrument associated with an asset.
type AssetInstrument struct {
	UID            string           `json:"uid"`
	FIGI           string           `json:"figi"`
	InstrumentType string           `json:"instrumentType"`
	Ticker         string           `json:"ticker"`
	ClassCode      string           `json:"classCode"`
	Links          []InstrumentLink `json:"links"`
	InstrumentKind string           `json:"instrumentKind"`
	PositionUID    string           `json:"positionUid"`
}

// InstrumentLink describes a relationship to another instrument.
type InstrumentLink struct {
	Type          string `json:"type"`
	InstrumentUID string `json:"instrumentUid"`
}

// GetAssets lists assets in the instrument catalog.
func (c *Client) GetAssets(ctx context.Context) ([]Asset, error) {
	var response struct {
		Assets []Asset `json:"assets"`
	}
	if err := c.post(ctx, "InstrumentsService/GetAssets", struct{}{}, &response); err != nil {
		return nil, err
	}
	return response.Assets, nil
}

// GetAssetBy reads the detailed record for an asset UID.
func (c *Client) GetAssetBy(ctx context.Context, id string) (*AssetFull, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("tinvest: asset ID is required")
	}
	request := struct {
		ID string `json:"id"`
	}{ID: id}
	var response struct {
		Asset *AssetFull `json:"asset"`
	}
	if err := c.post(ctx, "InstrumentsService/GetAssetBy", request, &response); err != nil {
		return nil, err
	}
	if response.Asset == nil || strings.TrimSpace(response.Asset.UID) == "" {
		return nil, errors.New("tinvest: GetAssetBy response is missing the asset UID")
	}
	return response.Asset, nil
}

// Dividend is a dividend payment event per unit of the instrument.
type Dividend struct {
	DividendNet  MoneyValue `json:"dividendNet"`
	PaymentDate  time.Time  `json:"paymentDate"`
	DeclaredDate time.Time  `json:"declaredDate"`
	LastBuyDate  time.Time  `json:"lastBuyDate"`
	DividendType string     `json:"dividendType"`
	RecordDate   time.Time  `json:"recordDate"`
	Regularity   string     `json:"regularity"`
	ClosePrice   MoneyValue `json:"closePrice"`
	YieldValue   Quotation  `json:"yieldValue"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// Coupon is a scheduled coupon payment event per bond.
type Coupon struct {
	FIGI            string     `json:"figi"`
	CouponDate      time.Time  `json:"couponDate"`
	CouponNumber    int64      `json:"couponNumber,string"`
	FixDate         time.Time  `json:"fixDate"`
	PayOneBond      MoneyValue `json:"payOneBond"`
	CouponType      string     `json:"couponType"`
	CouponStartDate time.Time  `json:"couponStartDate"`
	CouponEndDate   time.Time  `json:"couponEndDate"`
	CouponPeriod    int32      `json:"couponPeriod"`
}

type calendarRequest struct {
	InstrumentID string    `json:"instrumentId"`
	From         time.Time `json:"from"`
	To           time.Time `json:"to"`
}

func newCalendarRequest(instrumentID string, from, to time.Time) (calendarRequest, error) {
	if strings.TrimSpace(instrumentID) == "" {
		return calendarRequest{}, errors.New("tinvest: instrument ID is required")
	}
	if err := validatePeriod(from, to); err != nil {
		return calendarRequest{}, err
	}
	return calendarRequest{InstrumentID: instrumentID, From: from.UTC(), To: to.UTC()}, nil
}

// GetDividends lists dividend events by record date for an instrument UID or FIGI.
func (c *Client) GetDividends(ctx context.Context, instrumentID string, from, to time.Time) ([]Dividend, error) {
	request, err := newCalendarRequest(instrumentID, from, to)
	if err != nil {
		return nil, err
	}
	var response struct {
		Dividends []Dividend `json:"dividends"`
	}
	if err := c.post(ctx, "InstrumentsService/GetDividends", request, &response); err != nil {
		return nil, err
	}
	return response.Dividends, nil
}

// GetBondCoupons lists bond coupon events by payment date for an instrument UID or FIGI.
func (c *Client) GetBondCoupons(ctx context.Context, instrumentID string, from, to time.Time) ([]Coupon, error) {
	request, err := newCalendarRequest(instrumentID, from, to)
	if err != nil {
		return nil, err
	}
	var response struct {
		Events []Coupon `json:"events"`
	}
	if err := c.post(ctx, "InstrumentsService/GetBondCoupons", request, &response); err != nil {
		return nil, err
	}
	return response.Events, nil
}
