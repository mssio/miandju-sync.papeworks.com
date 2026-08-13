package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"papeworks/miandju-sync/internal/sheets"
)

type Sheet2DBResult struct {
	Inserted            int
	SkippedExisting     int
	SkippedNoTxID       int
}

func Sheet2DB(ctx context.Context, db *sql.DB, client *sheets.Client) (Sheet2DBResult, error) {
	rows, err := client.FetchRows()
	if err != nil {
		return Sheet2DBResult{}, fmt.Errorf("fetch sheet rows: %w", err)
	}

	var result Sheet2DBResult
	for _, row := range rows {
		txID := row["transaction_id"]
		if txID == "" {
			result.SkippedNoTxID++
			continue
		}

		var exists int
		err := db.QueryRowContext(ctx,
			`SELECT 1 FROM bali_rsvp WHERE transaction_id = ? LIMIT 1`,
			txID,
		).Scan(&exists)
		if err == nil {
			result.SkippedExisting++
			continue
		}
		if err != sql.ErrNoRows {
			return result, fmt.Errorf("check transaction_id %s: %w", txID, err)
		}

		rsvpData := make(map[string]string, len(RsvpDataKeys))
		for _, key := range RsvpDataKeys {
			rsvpData[key] = row[key]
		}

		dataJSON, err := json.Marshal(rsvpData)
		if err != nil {
			log.Printf("skip %s: marshal rsvp_data failed: %v", txID, err)
			continue
		}

		now := time.Now().UTC()
		createdAt := now
		if submittedAt := row["submitted_at"]; submittedAt != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, submittedAt); err == nil {
				createdAt = parsed.UTC()
			} else if parsed, err := time.Parse(time.RFC3339, submittedAt); err == nil {
				createdAt = parsed.UTC()
			}
		}

		if _, err := db.ExecContext(ctx,
			`INSERT INTO bali_rsvp (transaction_id, rsvp_data, is_synced, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`,
			txID, dataJSON, createdAt, now,
		); err != nil {
			log.Printf("skip %s: insert failed: %v", txID, err)
			continue
		}

		result.Inserted++
	}

	return result, nil
}
