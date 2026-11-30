# CLAUDE.md

## Project overview

Module `github.com/jnb666/quotes` (package `quotes`) is a go package to retrieve market data from finance.yahoo.com. It provides a web based dashboard to monitor the status of a portfolio of tickers. This should provide a list of tickers with current price, change since last close and description. Selecting a given ticker opens the details pane with a chart of recent prices (or a table of daily open/high/low/close, downloadable as CSV) and additional information about the stock, index etc. The user will have the option to add or delete new tickers via the web interface.

## Tech stack

Use the standard go toolchain for the core logic. 
- net/http module to provide the web server using REST + JSON endpoints to serve data
- github.com/FrostBreker/yfinance-api module to fetch market data
- plain Javascript and CSS for the web front end
- SQLite to store user preferences (the portfolio) via modernc.org/sqlite (pure Go, no cgo)
- github.com/pkg/browser to open the dashboard in the default browser

## Project organization

Relative to the project root:
- /       		: main quotes module and unit tests
- /cmd/quotes	: web server main app
- /assets 		: static files (HTML, JS etc.)
- /build.sh		: cross-compiles release archives into /dist (git-ignored)

## Architecture

- `quotes.go`: `GetQuote` and `GetHistory` wrap the yfinance library and return the package's own `Quote` / `Price` types. `Ranges` maps each supported chart range to its default sample interval; `GetHistory(symbol, rng, interval)` uses that when `interval` is empty.
- `store.go`: `Store` keeps the portfolio in SQLite (`portfolio` table, ordered by `position`).
  - Schema changes are appended to `migrations`; `PRAGMA user_version` records how many have been applied. Never edit an existing migration.
  - A new database is seeded with `DefaultTickers` (`^GSPC`) in the first migration, so a portfolio the user empties stays empty.
  - `NormalizeSymbol` upper-cases symbols and rejects characters Yahoo never uses.
- `server.go`: `NewServer(store)` is an `http.Handler` serving the JSON API and the front end:
  - `GET /api/quotes` returns current quotes for all portfolio tickers; a failed ticker gets an `error` field instead of failing the whole response.
  - `GET /api/history/{symbol}?range=R` returns prices for chart range `R` (default `1mo`). It only accepts tickers in the portfolio.
  - `GET /api/daily/{symbol}?range=R` returns daily (`1d` interval) prices for range `R`, whatever its chart interval. `&format=csv` returns them as a CSV attachment (`Date,Open,High,Low,Close,Volume`) instead of JSON.
  - `GET /api/search?q=Q` returns up to 8 `SearchResult`s for the add-ticker autocomplete.
  - `GET /api/portfolio` lists the symbols. `POST /api/portfolio` with `{"symbol":"AAPL"}` adds one, after checking that Yahoo returns a quote for it, and responds with that quote. `DELETE /api/portfolio/{symbol}` removes one.
  - `Server.Quote`, `Server.History` and `Server.Search` default to the package functions `GetQuote`, `GetHistory` and `Search`. Tests swap in fakes (see `newTestServer` in `server_test.go`) so the API can be tested offline.
- `/assets` is embedded into the binary with `//go:embed`, so asset changes need a rebuild. The front end is a single page in `assets/app.js`, and the chart is hand-drawn SVG (no JS libraries). The details pane toggles between the chart and the daily table; the range buttons apply to both.
- `cmd/quotes`: flags `-addr` (default `localhost:8080`), `-db` (default `DefaultDBPath()`, i.e. `quotes/quotes.db` under `os.UserConfigDir()`; `OpenStore` creates missing directories), `-headless` and `-version`. It listens first, then opens the dashboard URL in the default browser unless `-headless` is set (a failure to open is only a warning). `main.version` is set by `build.sh` via `-ldflags -X`. Market data is fetched live on each request, not cached; performance has been fine without it.
- The SQLite driver is `modernc.org/sqlite` (driver name `sqlite`, pragmas set with `_pragma=` in the DSN), so builds use `CGO_ENABLED=0` and cross-compile without C toolchains. The DSN is a plain path, not a `file:` URI, so Windows paths work.
- `build.sh [VERSION]` builds `linux/amd64`, `darwin/arm64` (named `macos`) and `windows/amd64` archives plus a checksums file into `dist/`. VERSION defaults to `git describe --tags --always --dirty`. Publishing is done separately with `gh release create`.

Library quirks:
- The yfinance client shares cookie/crumb state without locking, so every call goes through `yahooMu`. Don't call the library directly.
- The library has no search function. `Search` calls Yahoo's `/v1/finance/search` endpoint itself, through the library's exported `Client.Get` so Yahoo's cookie and crumb are handled.
- `FetchHistoricalData` returns a map keyed by local-time date strings. `GetHistory` parses the keys back into `time.Time`, drops points with no close (e.g. the current partial bar) and sorts by time.

## Commands

- Build: `go install ./...`
- Test all: `go test` (tests hit the live Yahoo Finance API; use `go test -short` to skip network tests)
- Single test: `go test -run '^TestName$'`
- Vet: `staticcheck ./...`
- Format: `gofmt -w .`
- Check JS syntax: `node --check assets/app.js`
- Release archives: `./build.sh v1.2.3`

## Development process

This is just an initial draft for the app. If more info is needed then ask the user to clarify before proceeding. Keep this file up to data with the current spec as you go.
