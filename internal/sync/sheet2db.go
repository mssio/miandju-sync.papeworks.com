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
	Inserted        int
	SkippedExisting int
	SkippedNoTxID   int
	Failed          int
}

// Sheet2DB imports the site's sheet rows into its table, skipping rows that have
// no transaction_id and rows already present. transaction_id is the idempotency
// key, which is why every sheet tab carries one.
func Sheet2DB(ctx context.Context, db *sql.DB, client *sheets.Client, site Site) (Sheet2DBResult, error) {
	rows, err := client.FetchRows(site.Key)
	if err != nil {
		return Sheet2DBResult{}, fmt.Errorf("fetch %s sheet rows: %w", site.Key, err)
	}

	// site.Table is interpolated rather than bound because table names cannot be
	// query parameters. Safe only because it comes from a compiled-in Site.
	existsQuery := fmt.Sprintf(`SELECT 1 FROM %s WHERE transaction_id = ? LIMIT 1`, site.Table)
	insertQuery := fmt.Sprintf(
		`INSERT INTO %s (transaction_id, rsvp_data, is_synced, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`,
		site.Table,
	)

	dataKeys := site.RsvpDataKeys()

	var result Sheet2DBResult
	for _, row := range rows {
		txID := row["transaction_id"]
		if txID == "" {
			result.SkippedNoTxID++
			continue
		}

		var exists int
		err := db.QueryRowContext(ctx, existsQuery, txID).Scan(&exists)
		if err == nil {
			result.SkippedExisting++
			continue
		}
		if err != sql.ErrNoRows {
			return result, fmt.Errorf("check %s transaction_id %s: %w", site.Table, txID, err)
		}

		rsvpData := make(map[string]string, len(dataKeys))
		for _, key := range dataKeys {
			rsvpData[key] = row[key]
		}

		dataJSON, err := json.Marshal(rsvpData)
		if err != nil {
			log.Printf("%s: skip %s: marshal rsvp_data failed: %v", site.Key, txID, err)
			result.Failed++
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

		if _, err := db.ExecContext(ctx, insertQuery, txID, dataJSON, createdAt, now); err != nil {
			log.Printf("%s: skip %s: insert failed: %v", site.Key, txID, err)
			result.Failed++
			continue
		}

		result.Inserted++
	}

	return result, nil
}
