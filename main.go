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

// RSVP Google Sheets sync CLI.
//
// Setup:
//  1. Sheet row 1: headers A–W (column W = "Transaction ID"); row 2 blank.
//  2. Deploy google-scripts/rsvp.gs as a web app (Anyone access).
//  3. Set Script property GOOGLE_SHEETS_SECRET to match config.
//  4. Create config.env with DATABASE_* and GOOGLE_SHEETS_* keys.
//
// Usage:
//
//	go run . --config /path/to/config.env --direction db2sheet
//	go run . --config /path/to/config.env --direction sheet2db
func main() {
	configPath := flag.String("config", "", "path to .env config file (required)")
	direction := flag.String("direction", "", "sync direction: db2sheet or sheet2db (required)")
	flag.Parse()

	if *configPath == "" {
		log.Fatal("missing required --config flag")
	}
	if *direction != "db2sheet" && *direction != "sheet2db" {
		log.Fatal("missing or invalid --direction flag (must be db2sheet or sheet2db)")
	}

	cfg, err := config.LoadFromFile(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	database, err := db.Open(cfg)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()

	client := sheets.NewClient(cfg.GoogleSheetsWebhookURL, cfg.GoogleSheetsSecret)
	ctx := context.Background()

	switch *direction {
	case "db2sheet":
		result, err := sync.DB2Sheet(ctx, database, client)
		if err != nil {
			log.Fatalf("db2sheet: %v", err)
		}
		fmt.Fprintf(os.Stdout, "db2sheet complete: synced=%d failed=%d\n", result.Synced, result.Failed)
	case "sheet2db":
		result, err := sync.Sheet2DB(ctx, database, client)
		if err != nil {
			log.Fatalf("sheet2db: %v", err)
		}
		fmt.Fprintf(os.Stdout, "sheet2db complete: inserted=%d skipped_existing=%d skipped_no_transaction_id=%d\n",
			result.Inserted, result.SkippedExisting, result.SkippedNoTxID)
	}
}
