package quotes

import (
	"slices"
	"testing"
)

// Tests marked with skipNetwork call the live Yahoo Finance API. Skip them with `go test -short`.
func skipNetwork(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping network test in short mode")
	}
}

func TestGetQuote(t *testing.T) {
	skipNetwork(t)
	for _, sym := range []string{"AAPL", "^GSPC"} {
		q, err := GetQuote(sym)
		if err != nil {
			t.Fatal(err)
		}
		if q.Symbol != sym {
			t.Errorf("symbol = %q, want %q", q.Symbol, sym)
		}
		if q.Name == "" {
			t.Errorf("%s: missing name", sym)
		}
		if q.Price <= 0 || q.PrevClose <= 0 {
			t.Errorf("%s: invalid price %v or previous close %v", sym, q.Price, q.PrevClose)
		}
		t.Logf("%s (%s) %s: price %.2f, prev close %.2f, change %+.2f (%+.2f%%)",
			q.Symbol, q.Name, q.Currency, q.Price, q.PrevClose, q.Change, q.ChangePct)
	}
}

func TestGetHistory(t *testing.T) {
	skipNetwork(t)
	for rng := range Ranges {
		prices, err := GetHistory("^GSPC", rng, "")
		if err != nil {
			t.Fatalf("range %s: %v", rng, err)
		}
		if len(prices) < 2 {
			t.Fatalf("range %s: got %d prices", rng, len(prices))
		}
		for i := 1; i < len(prices); i++ {
			if !prices[i].Time.After(prices[i-1].Time) {
				t.Fatalf("range %s: prices not sorted at %d: %v, %v", rng, i, prices[i-1].Time, prices[i].Time)
			}
		}
		t.Logf("range %s: %d prices from %v to %v", rng, len(prices), prices[0].Time, prices[len(prices)-1].Time)
	}
	if _, err := GetHistory("^GSPC", "2w", ""); err == nil {
		t.Error("expected error for unsupported range")
	}
}

func TestSearch(t *testing.T) {
	skipNetwork(t)
	tests := []struct{ query, want string }{
		{"apple", "AAPL"},    // by name
		{"msft", "MSFT"},     // by symbol, any case
		{"s&p 500", "^GSPC"}, // index
	}
	for _, tc := range tests {
		results, err := Search(tc.query, 8)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(results, func(r SearchResult) bool { return r.Symbol == tc.want }) {
			t.Errorf("search %q: %s not in results %+v", tc.query, tc.want, results)
		}
		if len(results) > 8 {
			t.Errorf("search %q: got %d results, want at most 8", tc.query, len(results))
		}
		t.Logf("search %q: %+v", tc.query, results)
	}
	results, err := Search("zzqqxxnotarealthing", 8)
	if err != nil || len(results) != 0 {
		t.Errorf("search for nonsense = %+v, %v; want no results", results, err)
	}
}

func TestServiceLive(t *testing.T) {
	skipNetwork(t)
	store, _ := openTestStore(t)
	s := NewService(store)

	quotes, err := s.Quotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Quote == nil || quotes[0].Quote.Price <= 0 {
		t.Fatalf("quotes: unexpected result %+v", quotes)
	}

	prices, err := s.History("^GSPC", "1mo")
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) < 10 {
		t.Fatalf("history: got %d prices", len(prices))
	}
}
