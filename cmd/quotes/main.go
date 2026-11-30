// Command quotes runs the market data dashboard web server and opens it in
// the default browser, or just runs the server with -headless.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"

	"github.com/jnb666/quotes"
	"github.com/pkg/browser"
)

// version is set at build time by build.sh.
var version = "dev"

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dbPath := flag.String("db", "", "SQLite database holding the portfolio (default quotes/quotes.db in the user config dir)")
	headless := flag.Bool("headless", false, "run the server without opening the dashboard in a browser")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("quotes", version)
		return
	}

	if *dbPath == "" {
		path, err := quotes.DefaultDBPath()
		if err != nil {
			slog.Error("find config dir; use -db to set the database path", "err", err)
			os.Exit(1)
		}
		*dbPath = path
	}

	store, err := quotes.OpenStore(*dbPath)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	defer store.Close()

	// Listen before opening the browser so the page is ready when it loads.
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	url := dashboardURL(*addr, ln.Addr().(*net.TCPAddr).Port)
	slog.Info("starting dashboard", "version", version, "url", url, "db", *dbPath)
	if !*headless {
		if err := browser.OpenURL(url); err != nil {
			slog.Warn("could not open browser; open the URL yourself", "url", url, "err", err)
		}
	}
	if err := http.Serve(ln, quotes.NewServer(store)); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// dashboardURL returns the URL to browse to for a server listening on addr,
// using localhost if it listens on all interfaces.
func dashboardURL(addr string, port int) string {
	host, _, _ := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}
