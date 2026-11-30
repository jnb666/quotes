package quotes

import (
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

//go:embed assets
var assets embed.FS

// Server serves the dashboard front end and its JSON API.
//
//	GET    /api/quotes                    current quotes for all portfolio tickers
//	GET    /api/history/{symbol}?range=R  price history, R is a key of Ranges (default 1mo)
//	GET    /api/daily/{symbol}?range=R    daily open/high/low/close/volume over range R;
//	                                      add format=csv to download it as a CSV file
//	GET    /api/portfolio                 list of portfolio symbols
//	POST   /api/portfolio                 add a ticker: body {"symbol": "AAPL"}, returns its QuoteResult
//	DELETE /api/portfolio/{symbol}        remove a ticker
//	GET    /api/search?q=Q                tickers matching Q, for autocomplete
type Server struct {
	store *Store
	mux   *http.ServeMux

	// Quote, History and Search fetch market data; they default to GetQuote,
	// GetHistory and Search and can be replaced in tests.
	Quote   func(symbol string) (Quote, error)
	History func(symbol, rng, interval string) ([]Price, error)
	Search  func(query string, max int) ([]SearchResult, error)
}

// Limits for /api/search.
const (
	maxSearchQuery   = 50
	maxSearchResults = 8
)

// NewServer returns a dashboard server for the portfolio held in store.
func NewServer(store *Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux(), Quote: GetQuote, History: GetHistory, Search: Search}
	static, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(static))
	s.mux.HandleFunc("GET /api/quotes", s.handleQuotes)
	s.mux.HandleFunc("GET /api/history/{symbol}", s.handleHistory)
	s.mux.HandleFunc("GET /api/daily/{symbol}", s.handleDaily)
	s.mux.HandleFunc("GET /api/portfolio", s.handlePortfolio)
	s.mux.HandleFunc("POST /api/portfolio", s.handleAdd)
	s.mux.HandleFunc("DELETE /api/portfolio/{symbol}", s.handleRemove)
	s.mux.HandleFunc("GET /api/search", s.handleSearch)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// QuoteResult is one entry of the /api/quotes response.
type QuoteResult struct {
	Symbol string `json:"symbol"`
	Quote  *Quote `json:"quote,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) handleQuotes(w http.ResponseWriter, r *http.Request) {
	tickers, err := s.store.Tickers()
	if err != nil {
		serverError(w, "list tickers", err)
		return
	}
	results := make([]QuoteResult, len(tickers))
	var wg sync.WaitGroup
	for i, sym := range tickers {
		wg.Go(func() {
			results[i].Symbol = sym
			q, err := s.Quote(sym)
			if err != nil {
				slog.Error("get quote", "symbol", sym, "err", err)
				results[i].Error = err.Error()
				return
			}
			results[i].Quote = &q
		})
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	sym, rng, prices, ok := s.history(w, r, "")
	if ok {
		writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "range": rng, "prices": prices})
	}
}

func (s *Server) handleDaily(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "unsupported format: "+format)
		return
	}
	sym, rng, prices, ok := s.history(w, r, "1d")
	if !ok {
		return
	}
	if format == "csv" {
		writeCSV(w, sym+"-"+rng+".csv", prices)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "range": rng, "prices": prices})
}

// history fetches prices for the symbol in the request path over the range in
// its query (default 1mo) at the given interval ("" for the range's default).
// On failure it writes an error response and returns ok false.
func (s *Server) history(w http.ResponseWriter, r *http.Request, interval string) (sym, rng string, prices []Price, ok bool) {
	sym = r.PathValue("symbol")
	if !s.inPortfolio(w, sym) {
		return
	}
	rng = r.URL.Query().Get("range")
	if rng == "" {
		rng = "1mo"
	}
	if _, valid := Ranges[rng]; !valid {
		writeError(w, http.StatusBadRequest, "unsupported range: "+rng)
		return
	}
	prices, err := s.History(sym, rng, interval)
	if err != nil {
		slog.Error("get history", "symbol", sym, "range", rng, "interval", interval, "err", err)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	return sym, rng, prices, true
}

// writeCSV writes daily prices as a CSV attachment named filename.
func writeCSV(w http.ResponseWriter, filename string, prices []Price) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	cw := csv.NewWriter(w)
	cw.Write([]string{"Date", "Open", "High", "Low", "Close", "Volume"})
	// Yahoo's prices are single precision; formatting as such avoids noise digits.
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 32) }
	for _, p := range prices {
		cw.Write([]string{p.Time.Format("2006-01-02"), f(p.Open), f(p.High), f(p.Low), f(p.Close), strconv.FormatInt(p.Volume, 10)})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		slog.Error("write csv", "err", err)
	}
}

func (s *Server) handlePortfolio(w http.ResponseWriter, r *http.Request) {
	tickers, err := s.store.Tickers()
	if err != nil {
		serverError(w, "list tickers", err)
		return
	}
	writeJSON(w, http.StatusOK, tickers)
}

func (s *Server) handleAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol string `json:"symbol"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sym, err := NormalizeSymbol(req.Symbol)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if ok, err := s.store.HasTicker(sym); err != nil {
		serverError(w, "check ticker", err)
		return
	} else if ok {
		writeError(w, http.StatusConflict, sym+" is already in the portfolio")
		return
	}
	// Only accept symbols that Yahoo Finance knows about.
	q, err := s.Quote(sym)
	if err != nil {
		slog.Info("add ticker: lookup failed", "symbol", sym, "err", err)
		writeError(w, http.StatusUnprocessableEntity, "no market data found for "+sym)
		return
	}
	if err := s.store.AddTicker(sym); err != nil {
		if errors.Is(err, ErrExists) {
			writeError(w, http.StatusConflict, sym+" is already in the portfolio")
			return
		}
		serverError(w, "add ticker", err)
		return
	}
	slog.Info("added ticker", "symbol", sym)
	writeJSON(w, http.StatusCreated, QuoteResult{Symbol: sym, Quote: &q})
}

func (s *Server) handleRemove(w http.ResponseWriter, r *http.Request) {
	sym := r.PathValue("symbol")
	if err := s.store.RemoveTicker(sym); err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "unknown ticker: "+sym)
			return
		}
		serverError(w, "remove ticker", err)
		return
	}
	slog.Info("removed ticker", "symbol", sym)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, []SearchResult{})
		return
	}
	if len(q) > maxSearchQuery {
		writeError(w, http.StatusBadRequest, "search query too long")
		return
	}
	results, err := s.Search(q, maxSearchResults)
	if err != nil {
		slog.Error("search", "query", q, "err", err)
		writeError(w, http.StatusBadGateway, "symbol search failed")
		return
	}
	writeJSON(w, http.StatusOK, results)
}

// inPortfolio reports whether sym is in the portfolio, writing an error
// response if it is not.
func (s *Server) inPortfolio(w http.ResponseWriter, sym string) bool {
	ok, err := s.store.HasTicker(sym)
	if err != nil {
		serverError(w, "check ticker", err)
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "unknown ticker: "+sym)
	}
	return ok
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func serverError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
