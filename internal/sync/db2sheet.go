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

type DB2SheetResult struct {
	Synced int
	Failed int
}

func DB2Sheet(ctx context.Context, db *sql.DB, client *sheets.Client) (DB2SheetResult, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT transaction_id, rsvp_data FROM bali_rsvp WHERE is_synced = 0`,
	)
	if err != nil {
		return DB2SheetResult{}, fmt.Errorf("query unsynced rows: %w", err)
	}
	defer rows.Close()

	var result DB2SheetResult
	for rows.Next() {
		var txID string
		var rsvpDataJSON []byte
		if err := rows.Scan(&txID, &rsvpDataJSON); err != nil {
			return result, fmt.Errorf("scan row: %w", err)
		}

		var fields map[string]string
		if err := json.Unmarshal(rsvpDataJSON, &fields); err != nil {
			log.Printf("skip %s: invalid rsvp_data JSON: %v", txID, err)
			result.Failed++
			continue
		}

		fields["transaction_id"] = txID

		if err := client.AppendRow(Bali.Key, fields); err != nil {
			log.Printf("skip %s: append to sheet failed: %v", txID, err)
			result.Failed++
			continue
		}

		now := time.Now().UTC()
		if _, err := db.ExecContext(ctx,
			`UPDATE bali_rsvp SET is_synced = 1, updated_at = ? WHERE transaction_id = ?`,
			now, txID,
		); err != nil {
			log.Printf("warning: appended %s to sheet but failed to mark synced: %v", txID, err)
			result.Failed++
			continue
		}

		result.Synced++
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("iterate rows: %w", err)
	}

	return result, nil
}
