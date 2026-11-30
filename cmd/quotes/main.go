// Command quotes runs the market data dashboard web server.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/jnb666/quotes"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dbPath := flag.String("db", "quotes.db", "SQLite database holding the portfolio")
	flag.Parse()

	store, err := quotes.OpenStore(*dbPath)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	defer store.Close()

	slog.Info("starting dashboard", "url", "http://"+*addr, "db", *dbPath)
	if err := http.ListenAndServe(*addr, quotes.NewServer(store)); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
