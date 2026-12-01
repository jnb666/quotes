package quotes

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Service provides the dashboard's market data and portfolio operations. Its
// exported methods are bound by Wails so the front end can call them directly
// from JavaScript; an error return rejects the JavaScript promise with the
// error's message.
type Service struct {
	store *Store

	// SaveFile asks the user where to save a file, suggesting name, and returns
	// the chosen path, or "" if they cancelled. The desktop app sets it to show
	// a native save dialog; SaveCSV fails if it is nil.
	SaveFile func(name string) (string, error)

	// OpenFile opens a file in the default app for its type. The desktop app
	// sets it; OpenCSV fails if it is nil.
	OpenFile func(path string) error

	// getQuote, getHistory and search fetch market data; they default to
	// GetQuote, GetHistory and Search and are replaced in tests.
	getQuote   func(symbol string) (Quote, error)
	getHistory func(symbol, rng, interval string) ([]Price, error)
	search     func(query string, max int) ([]SearchResult, error)
}

// Limits for Search.
const (
	maxSearchQuery   = 50
	maxSearchResults = 8
)

// NewService returns a service for the portfolio held in store.
func NewService(store *Store) *Service {
	return &Service{store: store, getQuote: GetQuote, getHistory: GetHistory, search: Search}
}

// QuoteResult is the quote for one portfolio ticker, or the error fetching it.
type QuoteResult struct {
	Symbol string `json:"symbol"`
	Quote  *Quote `json:"quote,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Quotes returns current quotes for every ticker in the portfolio, in
// portfolio order. A ticker whose quote can't be fetched gets an Error instead
// of failing the whole call.
func (s *Service) Quotes() ([]QuoteResult, error) {
	tickers, err := s.store.Tickers()
	if err != nil {
		return nil, fmt.Errorf("list tickers: %w", err)
	}
	results := make([]QuoteResult, len(tickers))
	var wg sync.WaitGroup
	for i, sym := range tickers {
		wg.Go(func() {
			results[i].Symbol = sym
			q, err := s.getQuote(sym)
			if err != nil {
				slog.Error("get quote", "symbol", sym, "err", err)
				results[i].Error = err.Error()
				return
			}
			results[i].Quote = &q
		})
	}
	wg.Wait()
	return results, nil
}

// History returns prices for a portfolio ticker over chart range rng (a key of
// Ranges, default 1mo) at the range's default interval.
func (s *Service) History(symbol, rng string) ([]Price, error) {
	return s.history(symbol, rng, "")
}

// Daily returns daily open/high/low/close/volume prices for a portfolio
// ticker over chart range rng (default 1mo).
func (s *Service) Daily(symbol, rng string) ([]Price, error) {
	return s.history(symbol, rng, "1d")
}

func (s *Service) history(symbol, rng, interval string) ([]Price, error) {
	if err := s.checkInPortfolio(symbol); err != nil {
		return nil, err
	}
	if rng == "" {
		rng = "1mo"
	}
	if _, ok := Ranges[rng]; !ok {
		return nil, errors.New("unsupported range: " + rng)
	}
	prices, err := s.getHistory(symbol, rng, interval)
	if err != nil {
		slog.Error("get history", "symbol", symbol, "range", rng, "interval", interval, "err", err)
		return nil, err
	}
	return prices, nil
}

// SaveCSV asks the user where to save the daily prices for a portfolio ticker
// over range rng and writes them there as CSV. It returns the path written, or
// "" if the user cancelled.
func (s *Service) SaveCSV(symbol, rng string) (string, error) {
	if s.SaveFile == nil {
		return "", errors.New("saving files is not supported")
	}
	return s.writeCSVFile(symbol, rng, s.SaveFile)
}

// OpenCSV writes the daily prices for a portfolio ticker over range rng to a
// CSV file in a temporary directory and opens it in the default app for CSV
// files, such as a spreadsheet. It returns the path written.
func (s *Service) OpenCSV(symbol, rng string) (string, error) {
	if s.OpenFile == nil {
		return "", errors.New("opening files is not supported")
	}
	path, err := s.writeCSVFile(symbol, rng, func(name string) (string, error) {
		dir := filepath.Join(os.TempDir(), "quotes")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		return filepath.Join(dir, name), nil
	})
	if err != nil {
		return "", err
	}
	if err := s.OpenFile(path); err != nil {
		return "", fmt.Errorf("open %s: %w", path, err)
	}
	return path, nil
}

// writeCSVFile writes the daily prices for symbol over range rng (default
// 1mo) as CSV to the path that choose returns for the suggested file name. If
// choose returns "" it writes nothing and returns "".
func (s *Service) writeCSVFile(symbol, rng string, choose func(name string) (string, error)) (string, error) {
	if rng == "" {
		rng = "1mo"
	}
	prices, err := s.Daily(symbol, rng)
	if err != nil {
		return "", err
	}
	path, err := choose(symbol + "-" + rng + ".csv")
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = WriteCSV(f, prices)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	slog.Info("wrote csv", "symbol", symbol, "range", rng, "path", path)
	return path, nil
}

// WriteCSV writes daily prices as CSV with a Date,Open,High,Low,Close,Volume header.
func WriteCSV(w io.Writer, prices []Price) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"Date", "Open", "High", "Low", "Close", "Volume"})
	// Yahoo's prices are single precision; formatting as such avoids noise digits.
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 32) }
	for _, p := range prices {
		cw.Write([]string{p.Time.Format("2006-01-02"), f(p.Open), f(p.High), f(p.Low), f(p.Close), strconv.FormatInt(p.Volume, 10)})
	}
	cw.Flush()
	return cw.Error()
}

// Portfolio returns the portfolio's symbols in order.
func (s *Service) Portfolio() ([]string, error) {
	return s.store.Tickers()
}

// Add adds a ticker to the end of the portfolio after checking that Yahoo
// Finance returns a quote for it, and returns that quote.
func (s *Service) Add(symbol string) (QuoteResult, error) {
	sym, err := NormalizeSymbol(symbol)
	if err != nil {
		return QuoteResult{}, err
	}
	if ok, err := s.store.HasTicker(sym); err != nil {
		return QuoteResult{}, fmt.Errorf("check ticker: %w", err)
	} else if ok {
		return QuoteResult{}, errors.New(sym + " is already in the portfolio")
	}
	// Only accept symbols that Yahoo Finance knows about.
	q, err := s.getQuote(sym)
	if err != nil {
		slog.Info("add ticker: lookup failed", "symbol", sym, "err", err)
		return QuoteResult{}, errors.New("no market data found for " + sym)
	}
	if err := s.store.AddTicker(sym); err != nil {
		if errors.Is(err, ErrExists) {
			return QuoteResult{}, errors.New(sym + " is already in the portfolio")
		}
		return QuoteResult{}, fmt.Errorf("add ticker: %w", err)
	}
	slog.Info("added ticker", "symbol", sym)
	return QuoteResult{Symbol: sym, Quote: &q}, nil
}

// Remove removes a ticker from the portfolio.
func (s *Service) Remove(symbol string) error {
	if err := s.store.RemoveTicker(symbol); err != nil {
		if errors.Is(err, ErrNotFound) {
			return errors.New("unknown ticker: " + symbol)
		}
		return fmt.Errorf("remove ticker: %w", err)
	}
	slog.Info("removed ticker", "symbol", symbol)
	return nil
}

// Search returns up to 8 tickers matching a name or symbol, for the
// add-ticker autocomplete. A blank query matches nothing.
func (s *Service) Search(query string) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchResult{}, nil
	}
	if len(q) > maxSearchQuery {
		return nil, errors.New("search query too long")
	}
	results, err := s.search(q, maxSearchResults)
	if err != nil {
		slog.Error("search", "query", q, "err", err)
		return nil, errors.New("symbol search failed")
	}
	return results, nil
}

// Themes are the values Theme returns and SetTheme accepts: follow the system
// setting, or always use light or dark.
var Themes = []string{"system", "light", "dark"}

// Theme returns the user's colour theme, one of Themes; "system" if unset.
func (s *Service) Theme() (string, error) {
	theme, err := s.store.Setting("theme")
	if err != nil {
		return "", fmt.Errorf("get theme: %w", err)
	}
	if !slices.Contains(Themes, theme) {
		return "system", nil
	}
	return theme, nil
}

// SetTheme saves the user's colour theme, which must be one of Themes.
func (s *Service) SetTheme(theme string) error {
	if !slices.Contains(Themes, theme) {
		return errors.New("unknown theme: " + theme)
	}
	if err := s.store.SetSetting("theme", theme); err != nil {
		return fmt.Errorf("set theme: %w", err)
	}
	return nil
}

// checkInPortfolio returns an error if symbol is not in the portfolio.
func (s *Service) checkInPortfolio(symbol string) error {
	ok, err := s.store.HasTicker(symbol)
	if err != nil {
		return fmt.Errorf("check ticker: %w", err)
	}
	if !ok {
		return errors.New("unknown ticker: " + symbol)
	}
	return nil
}
