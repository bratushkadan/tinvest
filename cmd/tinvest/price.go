package main

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"tinvest"
)

func (m *market) price(i tinvest.Operation) (*big.Rat, error) {
	uid := i.InstrumentUID
	if v := m.prices[uid]; v != nil {
		return v, nil
	}
	quote, err := m.client.LastClose(m.ctx, uid, m.end)
	if err != nil {
		return nil, err
	}
	v := rational(quote.Close)
	if v.Sign() <= 0 {
		return nil, errors.New("нет положительной котировки")
	}
	if i.InstrumentType == "bond" {
		b, err := m.client.BondTermsOn(m.ctx, uid, m.end.In(moscow))
		if err != nil {
			return nil, err
		}
		nominal := rational(b.Nominal)
		if nominal.Sign() <= 0 {
			return nil, errors.New("нет действующего номинала")
		}
		v.Mul(v, nominal).Quo(v, big.NewRat(100, 1))
		switch strings.ToUpper(b.Currency) {
		case "RUB":
		case "USD":
			if m.usd == nil {
				m.usd, err = usdRate(m.ctx, m.end.In(moscow))
				if err != nil {
					return nil, err
				}
			}
			v.Mul(v, m.usd)
		default:
			return nil, errors.New("нет курса валюты номинала")
		}
		v.Add(v, rational(b.Accrued))
	}
	m.prices[uid] = v
	return v, nil
}

// The central bank receives only a public date. Never reuse the broker client.
func usdRate(ctx context.Context, day time.Time) (*big.Rat, error) {
	url := "https://www.cbr.ru/scripts/XML_dynamic.asp?date_req1=" + day.AddDate(0, 0, -20).Format("02/01/2006") + "&date_req2=" + day.Format("02/01/2006") + "&VAL_NM_RQ=R01235"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != 200 {
		return nil, errors.New("курс ЦБ недоступен")
	}
	return parseUSD(io.LimitReader(response.Body, 1<<20), day)
}

func parseUSD(r io.Reader, day time.Time) (*big.Rat, error) {
	var series struct {
		Records []struct {
			Date           string `xml:"Date,attr"`
			Value, Nominal string
		} `xml:"Record"`
	}
	dec := xml.NewDecoder(r)
	// XML_dynamic contains ASCII dates and decimal fields in a Windows-1251 document.
	dec.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		if !strings.EqualFold(label, "windows-1251") {
			return nil, errors.New("неизвестная кодировка ЦБ")
		}
		return r, nil
	}
	if err := dec.Decode(&series); err != nil {
		return nil, errors.New("ошибка чтения курсов ЦБ")
	}
	var latest time.Time
	var result *big.Rat
	for _, row := range series.Records {
		d, err := time.Parse("02.01.2006", row.Date)
		if err != nil || !d.After(latest) || d.Format(time.DateOnly) > day.Format(time.DateOnly) {
			continue
		}
		rate, ok := new(big.Rat).SetString(strings.ReplaceAll(row.Value, ",", "."))
		n, valid := new(big.Rat).SetString(row.Nominal)
		if !ok || !valid || rate.Sign() <= 0 || n.Sign() <= 0 {
			return nil, errors.New("некорректный курс ЦБ")
		}
		latest, result = d, rate.Quo(rate, n)
	}
	if result == nil {
		return nil, errors.New("нет курса USD на дату")
	}
	return result, nil
}
