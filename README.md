# quotes

A small web dashboard for keeping an eye on a portfolio of stocks, indices, currencies and other tickers, using market data from [Yahoo Finance](https://finance.yahoo.com).

- A list of your tickers with the current price and change since the last close, refreshed every minute
- A details pane for the selected ticker with a price chart (1 day to 5 years) and the day's figures: open, high/low, volume, market cap
- Add any symbol Yahoo Finance knows (e.g. `AAPL`, `^FTSE`, `EURUSD=X`, `GC=F`) and remove tickers from the dashboard
- The portfolio is saved in a local SQLite database
- Follows the system light / dark theme

## Requirements

- Go 1.27 or later
- A C compiler (e.g. gcc), since the SQLite driver uses cgo

## Install and run

```sh
git clone https://github.com/jnb666/quotes.git
cd quotes
go install ./cmd/quotes
quotes
```

Then open http://localhost:8080. To run without installing, use `go run ./cmd/quotes`.

### Options

| Flag    | Default          | Description                            |
|---------|------------------|----------------------------------------|
| `-addr` | `localhost:8080` | Address the web server listens on      |
| `-db`   | `quotes.db`      | SQLite database holding the portfolio  |

A new database starts with the S&P 500 (`^GSPC`).

## API

The dashboard is a plain HTML/JavaScript page using these JSON endpoints:

| Method   | Path                              | Description                                                    |
|----------|-----------------------------------|----------------------------------------------------------------|
| `GET`    | `/api/quotes`                     | Current quotes for every ticker in the portfolio               |
| `GET`    | `/api/history/{symbol}?range=1mo` | Price history; range is one of `1d 5d 1mo 3mo 6mo 1y 5y`       |
| `GET`    | `/api/portfolio`                  | List of portfolio symbols                                      |
| `POST`   | `/api/portfolio`                  | Add a ticker, body `{"symbol": "AAPL"}`                        |
| `DELETE` | `/api/portfolio/{symbol}`         | Remove a ticker                                                |

Symbols in paths must be URL-encoded, e.g. `/api/history/%5EGSPC`.

## Development

```sh
go test            # all tests, including ones that call Yahoo Finance
go test -short     # offline tests only
staticcheck ./...
```

The front end files in `assets/` are embedded in the binary, so rebuild after changing them.

## Notes

Market data comes from Yahoo Finance's unofficial API via [yfinance-api](https://github.com/FrostBreker/yfinance-api). It isn't supported by Yahoo and may change or break without notice. Prices may be delayed, so don't rely on them for trading.

## License

[MIT](LICENSE)
