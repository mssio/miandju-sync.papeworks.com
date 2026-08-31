# AGENTS.md — miandju-sync

One-shot CLI syncing RSVP rows between MySQL and Google Sheets for two wedding sites.
Config, sheet layout and webhook reference. For architecture and the rules about
changing it, see [CLAUDE.md](./CLAUDE.md).

| Site | Key | Table | Sheet tab | Columns |
|------|-----|-------|-----------|---------|
| Bali | `bali` | `bali_rsvp` | `Bali` | A–W |
| Japan | `japan` | `japan_rsvp` | `Japan` | A–G |

## Run

```bash
go run . --config /path/to/config.env --direction db2sheet
go run . --config /path/to/config.env --direction sheet2db --site japan
```

| Flag | Required | Values | Default |
|------|----------|--------|---------|
| `--config` | yes | path to a `.env` file | — |
| `--direction` | yes | `db2sheet`, `sheet2db` | — |
| `--site` | no | `bali`, `japan`, `all` | `all` |

Exit codes: `0` success, `1` a site failed to sync, `2` bad usage.

Output is one line per site on stdout; per-row problems go to stderr via `log`:

```
db2sheet bali complete: synced=3 failed=0
db2sheet japan complete: synced=1 failed=0
sheet2db japan complete: inserted=5 skipped_existing=2 skipped_no_transaction_id=1 failed=0
```

## Config keys

Standard `.env` format (`KEY=VALUE`). All six are required; startup fails listing any
that are missing.

| Key | Description |
|-----|-------------|
| `DATABASE_HOST` | MySQL host |
| `DATABASE_USERNAME` | MySQL user |
| `DATABASE_PASSWORD` | MySQL password |
| `DATABASE_NAME` | MySQL database name |
| `GOOGLE_SHEETS_SECRET` | Shared secret; must equal the Apps Script property of the same name |
| `GOOGLE_SHEETS_WEBHOOK_URL` | Deployed web app URL — one URL serves both sites |

## Tables

Both tables are owned by miandju-api; this tool only reads them and sets `is_synced`.

| Column | Type | Notes |
|--------|------|-------|
| `id` | bigint | auto-increment PK |
| `transaction_id` | varchar(22) | 21-char nanoid; the idempotency key |
| `rsvp_data` | json | site-specific keys, see below |
| `is_synced` | tinyint(1) | `0` on insert by the API; set to `1` by `db2sheet` |
| `created_at` / `updated_at` | datetime | UTC |

## Sheet layout

Both tabs: row 1 headers, row 2 blank, data from row 3.

### `Bali` — columns A–W

| Col | Key | Col | Key |
|-----|-----|-----|-----|
| A | `submitted_at` | M | `shuttle_panggih_manten` |
| B | `rsvp_token` | N | `vow_exchange` |
| C | `guest_count` | O | `shuttle_vow_exchange` |
| D | `guest_1_name` | P | `dinner_reception` |
| E | `guest_2_name` | Q | `shuttle_dinner_reception` |
| F | `phone` | R | `bringing_kids` |
| G | `hotel` | S | `kids_ages` |
| H | `other_hotel` | T | `guest_1_main_course` |
| I | `unable_to_attend` | U | `guest_2_main_course` |
| J | `welcome_dinner` | V | `dietary_restrictions` |
| K | `shuttle_welcome_dinner` | W | `transaction_id` |
| L | `panggih_manten` | | |

### `Japan` — columns A–G

| Col | Key | Header |
|-----|-----|--------|
| A | `submitted_at` | Submitted At |
| B | `guest_count` | Guest Count |
| C | `guest_1_name` | Guest 1 Name |
| D | `guest_2_name` | Guest 2 Name |
| E | `phone` | Phone |
| F | `attending` | Attending |
| G | `transaction_id` | Transaction ID |

`transaction_id` is the only key that is a real database column. Every other key
lives inside `rsvp_data`.

## Webhook contract

The Apps Script web app returns HTTP 200 for everything; success is the `ok` field.

### `GET ?secret=<secret>&sheet=<key>`

```json
{ "ok": true, "rows": [ { "submitted_at": "...", "transaction_id": "..." } ] }
```

Every column key is present on every row; empty cells come back as `""`.

### `POST` with a JSON body

```json
{ "secret": "...", "sheet": "japan", "submitted_at": "...", "phone": "0811231234" }
```

```json
{ "ok": true }
```

Missing keys are written as empty cells. The phone cell is set to text format before
the write so leading zeros survive.

### Errors

```json
{ "ok": false, "error": "Unauthorized" }
{ "ok": false, "error": "Unknown sheet" }
{ "ok": false, "error": "Sheet not found: Japan" }
{ "ok": false, "error": "Missing body" }
```

`sheet` is required with no default — a missing or unrecognised value is
`Unknown sheet`.

## Directions

### `db2sheet`

1. Selects `transaction_id, rsvp_data` from the site's table where `is_synced = 0`
2. Appends each row to the site's sheet tab
3. Sets `is_synced = 1` and `updated_at` on success

Per-row failures are logged and counted, not fatal. Runs on a schedule.

**Idempotency here is `is_synced`, not `transaction_id`.** If step 2 succeeds but
step 3's `UPDATE` fails, the row is counted `failed` and stays at `is_synced = 0` —
the next scheduled run appends it to the sheet again, and nothing on the sheet side
dedupes `db2sheet`'s writes, so a duplicate row has to be removed by hand. Watch
stderr for `"appended to sheet but failed to mark synced"`. See
[CLAUDE.md's invariants](./CLAUDE.md#invariants--do-not-break-these) for how this
differs from `sheet2db`.

### `sheet2db`

1. Fetches every data row from the site's sheet tab
2. Skips rows with no `transaction_id`
3. Skips rows whose `transaction_id` already exists in the table
4. Inserts the rest with `is_synced = 1`, `created_at` parsed from `submitted_at`

Per-row failures are logged, counted as `failed`, and force a non-zero exit.

Backfill and one-time migration. Safe to re-run — that is what `transaction_id` buys.

## Deployment

Migrating from the single-site (`Sheet1`) deployment to the two-tab one. Order
matters — see [CLAUDE.md's invariant](./CLAUDE.md#invariants--do-not-break-these) for
why the old binary and old script are never safe to run once any one of the three
(binary, script, tabs) has moved on its own.

**Prerequisite:** confirm the `japan_rsvp` table already exists in the production
database. `--site` defaults to `all`, so the new binary's first run queries it
immediately; if it's missing, every scheduled run fails with
`query unsynced japan_rsvp rows: ...` and exits 1.

1. Pause the scheduled sync job (cron / CronJob). Renaming the tab in step 2 makes
   the *still-deployed* old script — which hardcodes `SHEET_NAME = "Sheet1"` — return
   `Sheet not found` for every request, including Bali's, until step 4 finishes. No
   data is lost (`is_synced` stays `0`), but an unpaused job will fail and page
   someone for no reason.
2. Rename the tab `Sheet1` → `Bali` (first time only).
3. Create the `Japan` tab: headers A–G in row 1, row 2 blank.
4. Apps Script → Deploy → Manage deployments → edit the existing deployment → New
   version. This keeps the URL stable.
5. Resume the scheduled sync job.
6. Ship the new binary.
7. Verify: run `db2sheet` once against the real spreadsheet and confirm both sites'
   rows land. While there, glance at the `Japan` tab's column A and confirm
   `submitted_at` values are stored as text, not coerced into Sheets dates — see
   [CLAUDE.md's Testing section](./CLAUDE.md#testing) for why that matters.

Docker build and run are in [README.md](./README.md).
