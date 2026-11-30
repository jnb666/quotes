# quotes

A small web dashboard for keeping an eye on a portfolio of stocks, indices, currencies and other tickers, using market data from [Yahoo Finance](https://finance.yahoo.com).

- A list of your tickers with the current price and change since the last close, refreshed every minute
- A details pane for the selected ticker with a price chart (1 day to 5 years) and the day's figures: open, high/low, volume, market cap
- A daily price table (open, high, low, close, volume) for the same ranges, with a link to download it as CSV
- Add tickers by searching for a company, index or currency by name or symbol (e.g. `apple`, `ftse`, `EURUSD=X`), and remove them from the dashboard
- The portfolio is saved in a local SQLite database
- Follows the system light / dark theme

## Install and run

### From a release

Download the archive for your system from the [releases page](https://github.com/jnb666/quotes/releases): Linux (amd64), macOS (Apple silicon) or Windows (amd64). Extract it and run `quotes` (`quotes.exe` on Windows). The dashboard opens in your default browser.

The binaries aren't signed. On macOS, if it is blocked as coming from an unidentified developer, run `xattr -d com.apple.quarantine quotes` once. On Windows, choose "More info" then "Run anyway" if SmartScreen warns about it.

### From source

Needs Go 1.27 or later (no C compiler is required):

```sh
go install github.com/jnb666/quotes/cmd/quotes@latest
quotes
```

From a clone of this repository you can also run it with `go run ./cmd/quotes`.

### Options

| Flag        | Default          | Description                            |
|-------------|------------------|----------------------------------------|
| `-addr`     | `localhost:8080` | Address the web server listens on      |
| `-db`       | `quotes/quotes.db` in the user config dir | SQLite database holding the portfolio |
| `-headless` | off              | Just run the server; don't open the dashboard in a browser. Browse to http://localhost:8080 yourself |
| `-version`  |                  | Print the version and exit             |

The user config dir is `~/.config` on Linux (or `$XDG_CONFIG_HOME`), `~/Library/Application Support` on macOS and `%AppData%` on Windows. A new database starts with the S&P 500 (`^GSPC`).

## API

The dashboard is a plain HTML/JavaScript page using these JSON endpoints:

| Method   | Path                              | Description                                                    |
|----------|-----------------------------------|----------------------------------------------------------------|
| `GET`    | `/api/quotes`                     | Current quotes for every ticker in the portfolio               |
| `GET`    | `/api/history/{symbol}?range=1mo` | Price history; range is one of `1d 5d 1mo 3mo 6mo 1y 5y`       |
| `GET`    | `/api/daily/{symbol}?range=1mo`   | Daily OHLCV prices; add `&format=csv` to download as CSV       |
| `GET`    | `/api/portfolio`                  | List of portfolio symbols                                      |
| `POST`   | `/api/portfolio`                  | Add a ticker, body `{"symbol": "AAPL"}`                        |
| `DELETE` | `/api/portfolio/{symbol}`         | Remove a ticker                                                |
| `GET`    | `/api/search?q=apple`             | Up to 8 tickers matching a name or symbol                      |

Symbols in paths must be URL-encoded, e.g. `/api/history/%5EGSPC`.

## Development

```sh
go test            # all tests, including ones that call Yahoo Finance
go test -short     # offline tests only
staticcheck ./...
```

The front end files in `assets/` are embedded in the binary, so rebuild after changing them.

### Releases

`build.sh` cross-compiles release archives for Linux/amd64, macOS/arm64 and Windows/amd64 into `dist/`, with a checksums file. To publish a release with the [GitHub CLI](https://cli.github.com):

```sh
git tag v1.0.0 && git push origin v1.0.0
./build.sh v1.0.0
gh release create v1.0.0 dist/* --generate-notes
```

## Notes

Market data comes from Yahoo Finance's unofficial API via [yfinance-api](https://github.com/FrostBreker/yfinance-api). It isn't supported by Yahoo and may change or break without notice. Prices may be delayed, so don't rely on them for trading.

## License

[MIT](LICENSE)
