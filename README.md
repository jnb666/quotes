# quotes

A small desktop dashboard app for keeping an eye on a portfolio of stocks, indices, currencies and other tickers, using market data from [Yahoo Finance](https://finance.yahoo.com).

- A list of your tickers with the current price and change since the last close, refreshed every minute
- A details pane for the selected ticker with a price chart (1 day to 5 years) and the day's figures: open, high/low, volume, market cap
- A daily price table (open, high, low, close, volume) for the same ranges, which you can open in your spreadsheet app or save as a CSV file
- Add tickers by searching for a company, index or currency by name or symbol (e.g. `apple`, `ftse`, `EURUSD=X`), and remove them from the dashboard
- Light or dark theme, or follow the system setting
- The portfolio and settings are saved in a local SQLite database

## Requirements

The app is built with [Wails v3](https://v3.wails.io/), which runs the HTML/JavaScript front end in the platform's own webview and calls Go code directly from it. To build it you need:

- [Go 1.26 or later](https://go.dev/dl)
- npm
- the `wails3` CLI
- the platform's webview development packages

## Install and run

### From source

Install the `wails3` CLI and check the other requirements with:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 doctor
```

On Debian/Ubuntu the webview packages are `libgtk-4-dev` and `libwebkitgtk-6.0-dev`. The build uses Wails' new Wake build engine, which is still experimental in Wails v3.1, so it has to be switched on with `WAILS_EXP_USE_WAKE`. Then build and run:

```sh
export WAILS_EXP_USE_WAKE=1
cd desktop
wails3 build
bin/quotes
```

`wails3 dev` runs the app with live reload of the front end.

### Building for every platform

The build turns cgo off, so Wails v3.1 uses its experimental pure-Go backends on Linux and macOS. That means you can build for all three platforms from any of them, with no C compiler and no webview development packages:

```sh
wails3 build all
```

The builds go in `desktop/bin/<os>-<arch>/`: Linux (amd64), macOS (Apple silicon, as `quotes.app`) and Windows (amd64). The Linux build still needs the GTK 4 and WebKitGTK 6 libraries installed to run.

### Options

| Flag       | Default                                    | Description                           |
|------------|--------------------------------------------|---------------------------------------|
| `-db`      | `quotes/quotes.db` in the user config dir  | SQLite database holding the portfolio |
| `-version` |                                            | Print the version and exit            |

The user config dir is `~/.config` on Linux (or `$XDG_CONFIG_HOME`), `~/Library/Application Support` on macOS and `%AppData%` on Windows. A new database starts with the S&P 500 (`^GSPC`).

## Development

```sh
go test            # all tests, including ones that call Yahoo Finance
go test -short     # offline tests only
staticcheck ./...  # the quotes package; desktop/ is a separate Go module
```

The Go side is the `quotes` package in the repository root. Its `Service` type is bound to the front end, and its methods are what `desktop/frontend/src/app.js` calls through the bindings that Wails generates in `desktop/frontend/bindings`. The `desktop/` directory holds the Wails project: `main.go`, the front end and the build configuration.

## Notes

Market data comes from Yahoo Finance's unofficial API via [yfinance-api](https://github.com/FrostBreker/yfinance-api). It isn't supported by Yahoo and may change or break without notice. Prices may be delayed, so don't rely on them for trading.

## License

[MIT](LICENSE)
