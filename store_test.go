package quotes

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func checkTickers(t *testing.T, s *Store, want ...string) {
	t.Helper()
	got, err := s.Tickers()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("tickers = %q, want %q", got, want)
	}
}

func TestStoreDefaults(t *testing.T) {
	s, _ := openTestStore(t)
	checkTickers(t, s, DefaultTickers...)
}

func TestStoreCreatesDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "test.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("database not created: %v", err)
	}
	checkTickers(t, s, DefaultTickers...)
}

func TestDefaultDBPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-config")
	t.Setenv("HOME", "/tmp/home")
	path, err := DefaultDBPath()
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := os.UserConfigDir()
	if want := filepath.Join(dir, "quotes", "quotes.db"); path != want {
		t.Errorf("DefaultDBPath() = %q, want %q", path, want)
	}
}

func TestStoreAddRemove(t *testing.T) {
	s, _ := openTestStore(t)
	for _, sym := range []string{"aapl", " MSFT ", "EURUSD=X"} {
		if err := s.AddTicker(sym); err != nil {
			t.Fatalf("add %q: %v", sym, err)
		}
	}
	checkTickers(t, s, "^GSPC", "AAPL", "MSFT", "EURUSD=X")

	if ok, err := s.HasTicker("MSFT"); err != nil || !ok {
		t.Errorf("HasTicker(MSFT) = %v, %v", ok, err)
	}
	if err := s.AddTicker("AAPL"); !errors.Is(err, ErrExists) {
		t.Errorf("duplicate add: err = %v, want ErrExists", err)
	}
	if err := s.AddTicker("bad symbol!"); !errors.Is(err, ErrBadSymbol) {
		t.Errorf("bad symbol: err = %v, want ErrBadSymbol", err)
	}

	if err := s.RemoveTicker("MSFT"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTicker("MSFT"); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove missing: err = %v, want ErrNotFound", err)
	}
	if ok, _ := s.HasTicker("MSFT"); ok {
		t.Error("MSFT still present after remove")
	}
	checkTickers(t, s, "^GSPC", "AAPL", "EURUSD=X")

	// New tickers go to the end even after the last one was removed.
	if err := s.RemoveTicker("EURUSD=X"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTicker("GOOG"); err != nil {
		t.Fatal(err)
	}
	checkTickers(t, s, "^GSPC", "AAPL", "GOOG")
}

func TestStorePersists(t *testing.T) {
	s, path := openTestStore(t)
	if err := s.AddTicker("AAPL"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTicker("^GSPC"); err != nil {
		t.Fatal(err)
	}
	s.Close()

	// Reopening must keep the changes and not re-seed the removed default.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	checkTickers(t, s2, "AAPL")

	// An emptied portfolio stays empty too.
	if err := s2.RemoveTicker("AAPL"); err != nil {
		t.Fatal(err)
	}
	s2.Close()
	s3, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	checkTickers(t, s3)
}

func TestStoreSettings(t *testing.T) {
	s, path := openTestStore(t)
	check := func(s *Store, key, want string) {
		t.Helper()
		got, err := s.Setting(key)
		if err != nil || got != want {
			t.Errorf("Setting(%q) = %q, %v; want %q", key, got, err, want)
		}
	}
	check(s, "theme", "")
	for _, v := range []string{"dark", "light"} {
		if err := s.SetSetting("theme", v); err != nil {
			t.Fatal(err)
		}
		check(s, "theme", v)
	}
	s.Close()

	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	check(s2, "theme", "light")
}

func TestNormalizeSymbol(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"aapl", "AAPL", true},
		{" ^gspc ", "^GSPC", true},
		{"BRK-B", "BRK-B", true},
		{"VOD.L", "VOD.L", true},
		{"GC=F", "GC=F", true},
		{"", "", false},
		{"A B", "", false},
		{"../etc", "", false},
		{"ABCDEFGHIJKLMNOPQRSTU", "", false},
	}
	for _, tc := range tests {
		got, err := NormalizeSymbol(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("NormalizeSymbol(%q) = %q, %v; want %q, ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}
