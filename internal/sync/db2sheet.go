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

// DB2Sheet appends the site's unsynced database rows to its sheet tab and marks
// each one synced. Row-level failures are logged and counted rather than
// returned: one unparseable row must not strand every row behind it.
func DB2Sheet(ctx context.Context, db *sql.DB, client *sheets.Client, site Site) (DB2SheetResult, error) {
	// site.Table is interpolated rather than bound because table names cannot be
	// query parameters. Safe only because it comes from a compiled-in Site.
	query := fmt.Sprintf(`SELECT transaction_id, rsvp_data FROM %s WHERE is_synced = 0`, site.Table)
	markSynced := fmt.Sprintf(`UPDATE %s SET is_synced = 1, updated_at = ? WHERE transaction_id = ?`, site.Table)

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return DB2SheetResult{}, fmt.Errorf("query unsynced %s rows: %w", site.Table, err)
	}
	defer rows.Close()

	var result DB2SheetResult
	for rows.Next() {
		var txID string
		var rsvpDataJSON []byte
		if err := rows.Scan(&txID, &rsvpDataJSON); err != nil {
			return result, fmt.Errorf("scan %s row: %w", site.Table, err)
		}

		var fields map[string]string
		if err := json.Unmarshal(rsvpDataJSON, &fields); err != nil {
			log.Printf("%s: skip %s: invalid rsvp_data JSON: %v", site.Key, txID, err)
			result.Failed++
			continue
		}

		fields["transaction_id"] = txID

		if err := client.AppendRow(site.Key, fields); err != nil {
			log.Printf("%s: skip %s: append to sheet failed: %v", site.Key, txID, err)
			result.Failed++
			continue
		}

		now := time.Now().UTC()
		if _, err := db.ExecContext(ctx, markSynced, now, txID); err != nil {
			log.Printf("%s: warning: appended %s to sheet but failed to mark synced: %v", site.Key, txID, err)
			result.Failed++
			continue
		}

		result.Synced++
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("iterate %s rows: %w", site.Table, err)
	}

	return result, nil
}
