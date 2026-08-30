package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"papeworks/miandju-sync/internal/config"
	"papeworks/miandju-sync/internal/db"
	"papeworks/miandju-sync/internal/sheets"
	"papeworks/miandju-sync/internal/sync"
)

// RSVP Google Sheets sync CLI. See CLAUDE.md for architecture and invariants,
// AGENTS.md for sheet layouts and the webhook contract, README.md for setup.
//
// Usage:
//
//	go run . --config /path/to/config.env --direction db2sheet
//	go run . --config /path/to/config.env --direction sheet2db --site <key>
//
// Exit codes: 0 success, 1 a site failed to sync, 2 bad usage.
func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "path to .env config file (required)")
	direction := flag.String("direction", "", "sync direction: db2sheet or sheet2db (required)")
	siteName := flag.String("site", "all", "site to sync: "+sync.SiteKeysHelp())
	flag.Parse()

	if *configPath == "" {
		log.Print("missing required --config flag")
		return 2
	}
	if *direction != "db2sheet" && *direction != "sheet2db" {
		log.Print("missing or invalid --direction flag (must be db2sheet or sheet2db)")
		return 2
	}
	targets, err := sync.Lookup(*siteName)
	if err != nil {
		log.Printf("invalid --site flag: %v", err)
		return 2
	}

	cfg, err := config.LoadFromFile(*configPath)
	if err != nil {
		log.Printf("load config: %v", err)
		return 1
	}

	database, err := db.Open(cfg)
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer database.Close()

	client := sheets.NewClient(cfg.GoogleSheetsWebhookURL, cfg.GoogleSheetsSecret)
	ctx := context.Background()

	// One site's failure must neither stop the others nor hide their results.
	// This runs on a schedule, so partial success stays visible on stdout while
	// the exit code still reports that something went wrong.
	failed := false
	for _, site := range targets {
		switch *direction {
		case "db2sheet":
			result, err := sync.DB2Sheet(ctx, database, client, site)
			if err != nil {
				log.Printf("db2sheet %s: %v", site.Key, err)
				failed = true
				continue
			}
			fmt.Fprintf(os.Stdout, "db2sheet %s complete: synced=%d failed=%d\n",
				site.Key, result.Synced, result.Failed)
			if result.Failed > 0 {
				failed = true
			}
		case "sheet2db":
			result, err := sync.Sheet2DB(ctx, database, client, site)
			if err != nil {
				log.Printf("sheet2db %s: %v", site.Key, err)
				failed = true
				continue
			}
			fmt.Fprintf(os.Stdout, "sheet2db %s complete: inserted=%d skipped_existing=%d skipped_no_transaction_id=%d failed=%d\n",
				site.Key, result.Inserted, result.SkippedExisting, result.SkippedNoTxID, result.Failed)
			if result.Failed > 0 {
				failed = true
			}
		}
	}

	if failed {
		return 1
	}
	return 0
}
