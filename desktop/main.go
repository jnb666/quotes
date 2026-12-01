// Command quotes is the market data dashboard desktop app, built with Wails.
// The front end in frontend/ calls the bound quotes.Service directly.
package main

import (
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/jnb666/quotes"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The front end, built into frontend/dist by `wails3 build`.
//
//go:embed all:frontend/dist
var assets embed.FS

// The app icon, also used for the packaged app (see wails.yaml). Linux shows
// it as the window icon.
//
//go:embed assets/appicon.png
var icon []byte

func main() {
	dbPath := flag.String("db", "", "SQLite database holding the portfolio (default quotes/quotes.db in the user config dir)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("quotes", version)
		return
	}
	if err := run(*dbPath); err != nil {
		slog.Error("quotes", "err", err)
		os.Exit(1)
	}
}

func run(dbPath string) error {
	if dbPath == "" {
		path, err := quotes.DefaultDBPath()
		if err != nil {
			return fmt.Errorf("find config dir; use -db to set the database path: %w", err)
		}
		dbPath = path
	}
	store, err := quotes.OpenStore(dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer store.Close()
	slog.Info("starting", "version", version, "db", dbPath)

	svc := quotes.NewService(store)
	app := application.New(application.Options{
		Name:        "Quotes",
		Description: "Market data dashboard",
		Icon:        icon,
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Quotes",
		Width:  1200,
		Height: 800,
		URL:    "/",
	})

	svc.SaveFile = func(name string) (string, error) {
		return app.Dialog.SaveFile().
			SetFilename(name).
			AddFilter("CSV files", "*.csv").
			CanCreateDirectories(true).
			AttachToWindow(win).
			PromptForSingleSelection()
	}
	svc.OpenFile = app.Browser.OpenFile // xdg-open, open or start for the file's default app

	return app.Run()
}
