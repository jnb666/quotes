package quotes

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// newTestService returns a service backed by a temporary database and fake
// market data, which knows every symbol except those starting with "X".
func newTestService(t *testing.T) *Service {
	t.Helper()
	store, _ := openTestStore(t)
	s := NewService(store)
	s.getQuote = func(sym string) (Quote, error) {
		if strings.HasPrefix(sym, "X") {
			return Quote{}, errors.New("no info found for symbol: " + sym)
		}
		return Quote{Symbol: sym, Name: sym + " Inc.", Price: 110, PrevClose: 100, Change: 10, ChangePct: 10}, nil
	}
	s.search = func(q string, max int) ([]SearchResult, error) {
		if q == "fail" {
			return nil, errors.New("search failed")
		}
		return []SearchResult{{Symbol: strings.ToUpper(q), Name: q + " Inc.", Exchange: "NASDAQ", Type: "Equity"}}, nil
	}
	s.getHistory = func(sym, rng, interval string) ([]Price, error) {
		t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		if interval == "1d" {
			return []Price{
				{Time: t0, Open: 99, High: 101.5, Low: 98, Close: 100, Volume: 1000},
				{Time: t0.AddDate(0, 0, 1), Open: 100, High: 111, Low: 100, Close: 110, Volume: 2000},
			}, nil
		}
		return []Price{{Time: t0, Close: 100}, {Time: t0.AddDate(0, 0, 1), Close: 110}}, nil
	}
	return s
}

// checkErr checks that err is non-nil and its message contains want.
func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want one containing %q", want)
	} else if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err, want)
	}
}

func checkPortfolio(t *testing.T, s *Service, want ...string) {
	t.Helper()
	got, err := s.Portfolio()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("portfolio %q, want %q", got, want)
	}
}

func TestServiceQuotesAndHistory(t *testing.T) {
	s := newTestService(t)

	quotes, err := s.Quotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Symbol != "^GSPC" || quotes[0].Quote == nil || quotes[0].Quote.Price != 110 {
		t.Errorf("unexpected quotes %+v", quotes)
	}

	for _, rng := range []string{"", "5y"} {
		prices, err := s.History("^GSPC", rng)
		if err != nil || len(prices) != 2 || prices[1].Close != 110 {
			t.Errorf("History(%q) = %+v, %v", rng, prices, err)
		}
	}
	_, err = s.History("^GSPC", "2w")
	checkErr(t, err, "unsupported range")
	_, err = s.History("AAPL", "")
	checkErr(t, err, "unknown ticker")
}

func TestServiceQuoteError(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Add("MSFT"); err != nil {
		t.Fatal(err)
	}
	// A failing ticker gets an error without failing the others.
	s.getQuote = func(sym string) (Quote, error) {
		if sym == "MSFT" {
			return Quote{}, errors.New("rate limited")
		}
		return Quote{Symbol: sym}, nil
	}
	quotes, err := s.Quotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 2 || quotes[0].Quote == nil || quotes[1].Quote != nil || quotes[1].Error != "rate limited" {
		t.Errorf("unexpected quotes %+v", quotes)
	}
}

func TestServiceDaily(t *testing.T) {
	s := newTestService(t)

	prices, err := s.Daily("^GSPC", "3mo")
	if err != nil || len(prices) != 2 || prices[0].High != 101.5 {
		t.Errorf("Daily = %+v, %v", prices, err)
	}
	_, err = s.Daily("^GSPC", "2w")
	checkErr(t, err, "unsupported range")
	_, err = s.Daily("AAPL", "")
	checkErr(t, err, "unknown ticker")
}

func TestServiceSaveCSV(t *testing.T) {
	s := newTestService(t)
	_, err := s.SaveCSV("^GSPC", "3mo")
	checkErr(t, err, "not supported")

	dir := t.TempDir()
	var suggested string
	s.SaveFile = func(name string) (string, error) {
		suggested = name
		return filepath.Join(dir, "out.csv"), nil
	}
	path, err := s.SaveCSV("^GSPC", "3mo")
	if err != nil {
		t.Fatal(err)
	}
	if suggested != "^GSPC-3mo.csv" {
		t.Errorf("suggested name %q", suggested)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "Date,Open,High,Low,Close,Volume\n" +
		"2026-01-01,99,101.5,98,100,1000\n" +
		"2026-01-02,100,111,100,110,2000\n"
	if string(data) != want {
		t.Errorf("csv %q, want %q", data, want)
	}

	// Cancelling the dialog writes nothing.
	s.SaveFile = func(string) (string, error) { return "", nil }
	if path, err := s.SaveCSV("^GSPC", ""); path != "" || err != nil {
		t.Errorf("cancelled SaveCSV = %q, %v", path, err)
	}

	_, err = s.SaveCSV("AAPL", "")
	checkErr(t, err, "unknown ticker")
}

func TestServiceOpenCSV(t *testing.T) {
	s := newTestService(t)
	_, err := s.OpenCSV("^GSPC", "3mo")
	checkErr(t, err, "not supported")

	var opened string
	s.OpenFile = func(path string) error {
		opened = path
		return nil
	}
	path, err := s.OpenCSV("^GSPC", "3mo")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
	if opened != path || filepath.Base(path) != "^GSPC-3mo.csv" {
		t.Errorf("opened %q, returned %q", opened, path)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "Date,Open,High,Low,Close,Volume\n2026-01-01,") {
		t.Errorf("csv %q, %v", data, err)
	}

	s.OpenFile = func(string) error { return errors.New("no handler") }
	_, err = s.OpenCSV("^GSPC", "3mo")
	checkErr(t, err, "no handler")
	_, err = s.OpenCSV("AAPL", "")
	checkErr(t, err, "unknown ticker")
}

func TestServiceTheme(t *testing.T) {
	s := newTestService(t)
	if theme, err := s.Theme(); err != nil || theme != "system" {
		t.Errorf("default Theme = %q, %v", theme, err)
	}
	for _, want := range Themes {
		if err := s.SetTheme(want); err != nil {
			t.Fatal(err)
		}
		if theme, err := s.Theme(); err != nil || theme != want {
			t.Errorf("Theme = %q, %v; want %q", theme, err, want)
		}
	}
	checkErr(t, s.SetTheme("purple"), "unknown theme")
}

func TestServicePortfolio(t *testing.T) {
	s := newTestService(t)
	checkPortfolio(t, s, "^GSPC")

	// Add, with symbol normalization; the result carries the new quote.
	r, err := s.Add(" aapl ")
	if err != nil || r.Symbol != "AAPL" || r.Quote == nil || r.Quote.Name != "AAPL Inc." {
		t.Errorf("Add = %+v, %v", r, err)
	}
	if _, err := s.Add("MSFT"); err != nil {
		t.Error(err)
	}
	checkPortfolio(t, s, "^GSPC", "AAPL", "MSFT")

	// The new ticker shows up in quotes and its history can be fetched.
	quotes, _ := s.Quotes()
	if len(quotes) != 3 || quotes[2].Symbol != "MSFT" {
		t.Errorf("quotes after add %+v", quotes)
	}
	if _, err := s.History("MSFT", ""); err != nil {
		t.Error(err)
	}

	// Rejected adds leave the portfolio unchanged.
	_, err = s.Add("AAPL")
	checkErr(t, err, "already in the portfolio")
	_, err = s.Add("XYZ")
	checkErr(t, err, "no market data")
	_, err = s.Add("no spaces")
	checkErr(t, err, "invalid ticker")
	checkPortfolio(t, s, "^GSPC", "AAPL", "MSFT")

	// Remove.
	if err := s.Remove("^GSPC"); err != nil {
		t.Error(err)
	}
	checkErr(t, s.Remove("^GSPC"), "unknown ticker")
	_, err = s.History("^GSPC", "")
	checkErr(t, err, "unknown ticker")
	checkPortfolio(t, s, "AAPL", "MSFT")
}

func TestServiceSearch(t *testing.T) {
	s := newTestService(t)
	got, err := s.Search("apple")
	want := []SearchResult{{Symbol: "APPLE", Name: "apple Inc.", Exchange: "NASDAQ", Type: "Equity"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Search = %+v, %v", got, err)
	}
	for _, q := range []string{"", " "} {
		if got, err := s.Search(q); err != nil || got == nil || len(got) != 0 {
			t.Errorf("Search(%q) = %#v, %v", q, got, err)
		}
	}
	_, err = s.Search(strings.Repeat("a", 51))
	checkErr(t, err, "too long")
	_, err = s.Search("fail")
	checkErr(t, err, "search failed")
}
