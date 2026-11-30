// Package quotes retrieves market data from finance.yahoo.com and serves a
// web dashboard to monitor a portfolio of tickers.
package quotes

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	yfinance "github.com/FrostBreker/yfinance-api"
)

// The yfinance client shares cookie / crumb state between calls without any
// locking, so all requests to it are serialized.
var yahooMu sync.Mutex

// Quote is a snapshot of the current market data for a ticker.
type Quote struct {
	Symbol      string    `json:"symbol"`
	Name        string    `json:"name"`
	QuoteType   string    `json:"quoteType"`
	Exchange    string    `json:"exchange"`
	Currency    string    `json:"currency"`
	MarketState string    `json:"marketState"`
	Price       float64   `json:"price"`
	PrevClose   float64   `json:"prevClose"`
	Change      float64   `json:"change"`
	ChangePct   float64   `json:"changePct"`
	Open        float64   `json:"open"`
	DayHigh     float64   `json:"dayHigh"`
	DayLow      float64   `json:"dayLow"`
	Volume      float64   `json:"volume"`
	MarketCap   float64   `json:"marketCap,omitempty"`
	Time        time.Time `json:"time"`
}

// GetQuote fetches the current quote for symbol.
func GetQuote(symbol string) (Quote, error) {
	yahooMu.Lock()
	info, err := yfinance.NewTicker(symbol).FetchInformation()
	yahooMu.Unlock()
	if err != nil {
		return Quote{}, fmt.Errorf("quote %s: %w", symbol, err)
	}
	if info.RegularMarketPrice == nil {
		return Quote{}, fmt.Errorf("quote %s: no market price", symbol)
	}
	q := Quote{
		Symbol:      info.Symbol,
		Name:        info.LongName,
		QuoteType:   info.QuoteType,
		Exchange:    info.ExchangeName,
		Currency:    info.Currency,
		MarketState: info.MarketState,
		Price:       raw(info.RegularMarketPrice),
		PrevClose:   raw(info.RegularMarketPreviousClose),
		Open:        raw(info.RegularMarketOpen),
		DayHigh:     raw(info.RegularMarketDayHigh),
		DayLow:      raw(info.RegularMarketDayLow),
		Volume:      raw(info.RegularMarketVolume),
		MarketCap:   raw(info.MarketCap),
		Time:        time.Unix(info.RegularMarketTime, 0).UTC(),
	}
	if q.Name == "" {
		q.Name = info.ShortName
	}
	if q.PrevClose > 0 {
		q.Change = q.Price - q.PrevClose
		q.ChangePct = 100 * q.Change / q.PrevClose
	}
	return q, nil
}

func raw(v *yfinance.PriceValue) float64 {
	if v == nil {
		return 0
	}
	return v.Raw
}

// Price is one point of historical OHLCV data.
type Price struct {
	Time   time.Time `json:"time"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume int64     `json:"volume"`
}

// Ranges maps each supported history range to the sample interval used for it.
var Ranges = map[string]string{
	"1d":  "5m",
	"5d":  "30m",
	"1mo": "1d",
	"3mo": "1d",
	"6mo": "1d",
	"1y":  "1d",
	"5y":  "1wk",
}

// GetHistory fetches historical prices for symbol over the given range (a key
// of Ranges), sorted by time. Points with no closing price are dropped.
func GetHistory(symbol, rng string) ([]Price, error) {
	interval, ok := Ranges[rng]
	if !ok {
		return nil, fmt.Errorf("history %s: unsupported range %q", symbol, rng)
	}
	yahooMu.Lock()
	data, err := yfinance.NewTicker(symbol).FetchHistoricalData(rng, interval, "", "")
	yahooMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("history %s: %w", symbol, err)
	}
	prices := make([]Price, 0, len(data))
	for key, d := range data {
		if d.Close == nil {
			continue
		}
		// The library keys points by local time, either a date or a date and time.
		layout := "2006-01-02"
		if strings.Contains(key, " ") {
			layout = "2006-01-02 15:04:05"
		}
		t, err := time.ParseInLocation(layout, key, time.Local)
		if err != nil {
			return nil, fmt.Errorf("history %s: bad timestamp %q: %w", symbol, key, err)
		}
		p := Price{Time: t, Close: *d.Close}
		if d.Open != nil {
			p.Open = *d.Open
		}
		if d.High != nil {
			p.High = *d.High
		}
		if d.Low != nil {
			p.Low = *d.Low
		}
		if d.Volume != nil {
			p.Volume = *d.Volume
		}
		prices = append(prices, p)
	}
	sort.Slice(prices, func(i, j int) bool { return prices[i].Time.Before(prices[j].Time) })
	return prices, nil
}
