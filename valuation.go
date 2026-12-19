package tinvest

import (
	"context"
	"errors"
	"time"
)

// ClosingQuote reports the last trade close, in percentage points for bonds.
type ClosingQuote struct {
	Time  time.Time
	Close Quotation
}

// LastClose returns the latest daily candle in the 90 days up to end.
func (c *Client) LastClose(ctx context.Context, uid string, end time.Time) (ClosingQuote, error) {
	var response struct{ Candles []ClosingQuote }
	req := map[string]any{"instrumentId": uid, "from": end.AddDate(0, 0, -90).UTC(), "to": end.UTC(), "interval": "CANDLE_INTERVAL_DAY"}
	if err := c.post(ctx, "MarketDataService/GetCandles", req, &response); err != nil {
		return ClosingQuote{}, err
	}
	var last ClosingQuote
	for _, v := range response.Candles {
		if v.Time.After(last.Time) && !v.Time.After(end) {
			last = v
		}
	}
	if last.Time.IsZero() {
		return last, errors.New("нет цены закрытия за 90 дней")
	}
	return last, nil
}

// BondTerms contains the outstanding nominal and accrued interest on one date.
type BondTerms struct {
	Currency string
	Nominal  Quotation
	Accrued  Quotation
}

// BondTermsOn uses the historical nominal, including for redeemed bonds.
func (c *Client) BondTermsOn(ctx context.Context, uid string, date time.Time) (BondTerms, error) {
	var bond struct {
		Instrument struct{ InitialNominal MoneyValue }
	}
	var series struct {
		AccruedInterests []struct {
			Date           time.Time
			Value, Nominal Quotation
		}
	}
	if err := c.post(ctx, "InstrumentsService/BondBy", map[string]string{"id": uid, "idType": "INSTRUMENT_ID_TYPE_UID"}, &bond); err != nil {
		return BondTerms{}, err
	}
	start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	req := map[string]any{"instrumentId": uid, "from": start.AddDate(0, 0, -1), "to": start.AddDate(0, 0, 1)}
	if err := c.post(ctx, "InstrumentsService/GetAccruedInterests", req, &series); err != nil {
		return BondTerms{}, err
	}
	for _, v := range series.AccruedInterests {
		if v.Date.Equal(start) {
			return BondTerms{bond.Instrument.InitialNominal.Currency, v.Nominal, v.Value}, nil
		}
	}
	return BondTerms{}, errors.New("нет номинала и НКД на дату")
}
