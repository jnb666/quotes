package quotes

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// DefaultTickers is the portfolio a new database starts with.
var DefaultTickers = []string{"^GSPC"}

var (
	ErrExists     = errors.New("ticker already in portfolio")
	ErrNotFound   = errors.New("ticker not in portfolio")
	ErrBadSymbol  = errors.New("invalid ticker symbol")
	symbolPattern = regexp.MustCompile(`^[A-Z0-9^.=\-]{1,20}$`)
)

// NormalizeSymbol trims and upper-cases a ticker symbol, returning ErrBadSymbol
// if it contains characters that never appear in Yahoo symbols.
func NormalizeSymbol(sym string) (string, error) {
	sym = strings.ToUpper(strings.TrimSpace(sym))
	if !symbolPattern.MatchString(sym) {
		return "", fmt.Errorf("%w: %q", ErrBadSymbol, sym)
	}
	return sym, nil
}

// Store persists the portfolio and user settings in a SQLite database.
type Store struct {
	db *sql.DB
}

// Schema migrations, indexed by the version they upgrade from. The database's
// PRAGMA user_version records how many have been applied.
var migrations = []func(*sql.Tx) error{
	func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE portfolio (
			symbol   TEXT PRIMARY KEY,
			position INTEGER NOT NULL,
			added    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`)
		if err != nil {
			return err
		}
		for i, sym := range DefaultTickers {
			if _, err := tx.Exec(`INSERT INTO portfolio (symbol, position) VALUES (?, ?)`, sym, i); err != nil {
				return err
			}
		}
		return nil
	},
	func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`)
		return err
	},
}

// DefaultDBPath returns the default database location, quotes/quotes.db in
// the user's config directory (e.g. ~/.config/quotes/quotes.db on Linux).
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "quotes", "quotes.db"), nil
}

// OpenStore opens (creating if needed) the database at path and brings its
// schema up to date. A new database is seeded with DefaultTickers. Missing
// parent directories are created.
func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	// A plain path rather than a file: URI, so Windows paths work as is.
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer at a time; a single connection avoids "database is locked".
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open store %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	for ; version < len(migrations); version++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err := migrations[version](tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", version+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Tickers returns the portfolio symbols in the order they were added.
func (s *Store) Tickers() ([]string, error) {
	rows, err := s.db.Query(`SELECT symbol FROM portfolio ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tickers := []string{}
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		tickers = append(tickers, sym)
	}
	return tickers, rows.Err()
}

// HasTicker reports whether sym is in the portfolio.
func (s *Store) HasTicker(sym string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM portfolio WHERE symbol = ?`, sym).Scan(&n)
	return n > 0, err
}

// AddTicker appends sym to the end of the portfolio. It returns ErrExists if
// it is already present.
func (s *Store) AddTicker(sym string) error {
	sym, err := NormalizeSymbol(sym)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO portfolio (symbol, position)
		VALUES (?, (SELECT COALESCE(MAX(position), -1) + 1 FROM portfolio))`, sym)
	var serr *sqlite.Error
	if errors.As(err, &serr) && serr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
		return fmt.Errorf("%w: %s", ErrExists, sym)
	}
	return err
}

// RemoveTicker deletes sym from the portfolio. It returns ErrNotFound if it
// is not present.
func (s *Store) RemoveTicker(sym string) error {
	res, err := s.db.Exec(`DELETE FROM portfolio WHERE symbol = ?`, sym)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, sym)
	}
	return nil
}

// Setting returns the value of a user setting, or "" if it has not been set.
func (s *Store) Setting(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SetSetting sets a user setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
