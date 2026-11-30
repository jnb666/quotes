package quotes

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// newTestServer returns a server backed by a temporary database and fake
// market data, which knows every symbol except those starting with "X".
func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, _ := openTestStore(t)
	s := NewServer(store)
	s.Quote = func(sym string) (Quote, error) {
		if strings.HasPrefix(sym, "X") {
			return Quote{}, errors.New("no info found for symbol: " + sym)
		}
		return Quote{Symbol: sym, Name: sym + " Inc.", Price: 110, PrevClose: 100, Change: 10, ChangePct: 10}, nil
	}
	s.Search = func(q string, max int) ([]SearchResult, error) {
		if q == "fail" {
			return nil, errors.New("search failed")
		}
		return []SearchResult{{Symbol: strings.ToUpper(q), Name: q + " Inc.", Exchange: "NASDAQ", Type: "Equity"}}, nil
	}
	s.History = func(sym, rng, interval string) ([]Price, error) {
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

func request(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func checkResponse(t *testing.T, w *httptest.ResponseRecorder, status int, contains string) {
	t.Helper()
	if w.Code != status {
		t.Errorf("status %d, want %d: %s", w.Code, status, w.Body)
	}
	if !strings.Contains(w.Body.String(), contains) {
		t.Errorf("body %q does not contain %q", w.Body, contains)
	}
}

func portfolio(t *testing.T, h http.Handler) []string {
	t.Helper()
	w := request(t, h, "GET", "/api/portfolio", "")
	var tickers []string
	if err := json.Unmarshal(w.Body.Bytes(), &tickers); err != nil {
		t.Fatalf("decode portfolio %q: %v", w.Body, err)
	}
	return tickers
}

var gspc = url.PathEscape("^GSPC")

func TestServerStatic(t *testing.T) {
	s := newTestServer(t)
	checkResponse(t, request(t, s, "GET", "/", ""), http.StatusOK, "<title>Quotes</title>")
	checkResponse(t, request(t, s, "GET", "/app.js", ""), http.StatusOK, "loadQuotes")
}

func TestServerQuotesAndHistory(t *testing.T) {
	s := newTestServer(t)

	w := request(t, s, "GET", "/api/quotes", "")
	checkResponse(t, w, http.StatusOK, `"price":110`)
	var quotes []QuoteResult
	if err := json.Unmarshal(w.Body.Bytes(), &quotes); err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Symbol != "^GSPC" || quotes[0].Quote == nil {
		t.Errorf("unexpected quotes %s", w.Body)
	}

	checkResponse(t, request(t, s, "GET", "/api/history/"+gspc, ""), http.StatusOK, `"range":"1mo"`)
	checkResponse(t, request(t, s, "GET", "/api/history/"+gspc+"?range=5y", ""), http.StatusOK, `"close":110`)
	checkResponse(t, request(t, s, "GET", "/api/history/"+gspc+"?range=2w", ""), http.StatusBadRequest, "unsupported range")
	checkResponse(t, request(t, s, "GET", "/api/history/AAPL", ""), http.StatusNotFound, "unknown ticker")
}

func TestServerDaily(t *testing.T) {
	s := newTestServer(t)

	checkResponse(t, request(t, s, "GET", "/api/daily/"+gspc+"?range=3mo", ""), http.StatusOK, `"high":101.5`)
	checkResponse(t, request(t, s, "GET", "/api/daily/"+gspc+"?range=2w", ""), http.StatusBadRequest, "unsupported range")
	checkResponse(t, request(t, s, "GET", "/api/daily/"+gspc+"?format=xml", ""), http.StatusBadRequest, "unsupported format")
	checkResponse(t, request(t, s, "GET", "/api/daily/AAPL?format=csv", ""), http.StatusNotFound, "unknown ticker")

	w := request(t, s, "GET", "/api/daily/"+gspc+"?range=3mo&format=csv", "")
	want := "Date,Open,High,Low,Close,Volume\n" +
		"2026-01-01,99,101.5,98,100,1000\n" +
		"2026-01-02,100,111,100,110,2000\n"
	checkResponse(t, w, http.StatusOK, want)
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("Content-Type %q, want text/csv", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "^GSPC-3mo.csv") {
		t.Errorf("Content-Disposition %q", cd)
	}
}

func TestServerPortfolio(t *testing.T) {
	s := newTestServer(t)
	if got := portfolio(t, s); !slices.Equal(got, []string{"^GSPC"}) {
		t.Fatalf("initial portfolio %q", got)
	}

	// Add, with symbol normalization; the response carries the new quote.
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":" aapl "}`), http.StatusCreated, `"name":"AAPL Inc."`)
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":"MSFT"}`), http.StatusCreated, `"symbol":"MSFT"`)
	if got := portfolio(t, s); !slices.Equal(got, []string{"^GSPC", "AAPL", "MSFT"}) {
		t.Fatalf("portfolio after add %q", got)
	}

	// The new ticker shows up in quotes and its history can be fetched.
	checkResponse(t, request(t, s, "GET", "/api/quotes", ""), http.StatusOK, `"symbol":"MSFT"`)
	checkResponse(t, request(t, s, "GET", "/api/history/MSFT", ""), http.StatusOK, `"symbol":"MSFT"`)

	// Rejected adds leave the portfolio unchanged.
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":"AAPL"}`), http.StatusConflict, "already in the portfolio")
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":"XYZ"}`), http.StatusUnprocessableEntity, "no market data")
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":"no spaces"}`), http.StatusBadRequest, "invalid ticker")
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `not json`), http.StatusBadRequest, "invalid request")
	checkResponse(t, request(t, s, "POST", "/api/portfolio", `{"symbol":"`+strings.Repeat("A", 2000)+`"}`), http.StatusBadRequest, "invalid request")
	if got := portfolio(t, s); !slices.Equal(got, []string{"^GSPC", "AAPL", "MSFT"}) {
		t.Fatalf("portfolio after rejected adds %q", got)
	}

	// Remove.
	w := request(t, s, "DELETE", "/api/portfolio/"+gspc, "")
	if w.Code != http.StatusNoContent {
		t.Errorf("delete: status %d: %s", w.Code, w.Body)
	}
	checkResponse(t, request(t, s, "DELETE", "/api/portfolio/"+gspc, ""), http.StatusNotFound, "unknown ticker")
	checkResponse(t, request(t, s, "GET", "/api/history/"+gspc, ""), http.StatusNotFound, "unknown ticker")
	if got := portfolio(t, s); !slices.Equal(got, []string{"AAPL", "MSFT"}) {
		t.Fatalf("portfolio after delete %q", got)
	}
}

func TestServerSearch(t *testing.T) {
	s := newTestServer(t)
	checkResponse(t, request(t, s, "GET", "/api/search?q=apple", ""), http.StatusOK, `[{"symbol":"APPLE","name":"apple Inc.","exchange":"NASDAQ","type":"Equity"}]`)
	checkResponse(t, request(t, s, "GET", "/api/search?q=+", ""), http.StatusOK, "[]")
	checkResponse(t, request(t, s, "GET", "/api/search", ""), http.StatusOK, "[]")
	checkResponse(t, request(t, s, "GET", "/api/search?q="+strings.Repeat("a", 51), ""), http.StatusBadRequest, "too long")
	checkResponse(t, request(t, s, "GET", "/api/search?q=fail", ""), http.StatusBadGateway, "search failed")
}
