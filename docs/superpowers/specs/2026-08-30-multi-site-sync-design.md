# Multi-site RSVP sync — design

**Date:** 2026-08-30
**Status:** approved (bounded change)

## Goal

Teach `miandju-sync` to sync two wedding sites instead of one. Today it moves rows
between the `bali_rsvp` table and a single Google Sheet tab named `Sheet1`. After this
change it covers **Bali** and **Japan**, one run handling both in whichever direction
the caller asks for.

## Context

`miandju-api.papeworks.com` is the upstream. It serves both sites from one binary and
writes RSVPs into `<slug>_rsvp` tables with `is_synced = 0`. Its `AGENTS.md` documents
the table envelope; its `CLAUDE.md` already records that this repo is a second consumer
of the `rsvp_data` JSON.

Both tables share the same envelope:

| Column | Type | Notes |
|--------|------|-------|
| `id` | bigint | auto-increment PK |
| `transaction_id` | varchar(22) | 21-char nanoid |
| `rsvp_data` | json | site-specific key set |
| `is_synced` | tinyint(1) | `0` on insert; this job sets it to `1` |
| `created_at` / `updated_at` | datetime | UTC |

Only the `rsvp_data` shape differs between sites.

## Decisions

Four questions were settled before design:

1. **Japan's sheet gets a Transaction ID column (G).** Without it `sheet2db` has no
   idempotency key and every re-run would duplicate rows. Bali already exposes it as
   column W.
2. **One spreadsheet, two tabs.** A single Apps Script deployment and a single
   `GOOGLE_SHEETS_WEBHOOK_URL`. Requests name their target with a `sheet` parameter.
   Apps Script's `getActiveSpreadsheet()` cannot reach another file, so two separate
   spreadsheets would have forced two deployments and two URLs.
3. **`japan_rsvp` mirrors `bali_rsvp`.** Confirmed against `miandju-api/AGENTS.md`. Both
   sync directions parameterize cleanly by table name plus column list.
4. **Japan's attendance key is `attending`**, not `attendance_confirmation`. Confirmed
   from a live `rsvp_data` sample and pinned by a golden test in
   `miandju-api/internal/site/japan/rsvp_test.go`.

## Sheet layouts

Both tabs: row 1 headers, row 2 blank, data from row 3.

**Bali** — columns A–W, unchanged from today:

```
submitted_at, rsvp_token, guest_count, guest_1_name, guest_2_name,
phone, hotel, other_hotel, unable_to_attend, welcome_dinner,
shuttle_welcome_dinner, panggih_manten, shuttle_panggih_manten,
vow_exchange, shuttle_vow_exchange, dinner_reception,
shuttle_dinner_reception, bringing_kids, kids_ages,
guest_1_main_course, guest_2_main_course, dietary_restrictions,
transaction_id
```

**Japan** — columns A–G, new:

| Column | Key | Header |
|--------|-----|--------|
| A | `submitted_at` | Submitted At |
| B | `guest_count` | Guest Count |
| C | `guest_1_name` | Guest 1 Name |
| D | `guest_2_name` | Guest 2 Name |
| E | `phone` | Phone |
| F | `attending` | Attending |
| G | `transaction_id` | Transaction ID |

`transaction_id` is always the last column and is the only key that is a real database
column. Every other key lives inside `rsvp_data`.

## Architecture

A `Site` value carries everything that varies between the two:

```go
type Site struct {
    Key        string   // "bali" | "japan" — the webhook's sheet parameter
    Table      string   // bali_rsvp | japan_rsvp
    ColumnKeys []string // sheet column order, transaction_id last
}

func (s Site) RsvpDataKeys() []string // ColumnKeys minus the trailing transaction_id
```

`DB2Sheet` and `Sheet2DB` take a `Site` and are otherwise unchanged. `sheets.Client`
gains a `sheet` argument on both methods. `main.go` resolves `--site` to a slice of
sites and runs the requested direction over each.

The rule that keeps this honest: **site names appear only in `internal/sync/site.go`
and the `SHEETS` map in `google-scripts/rsvp.gs`.** Nothing in `db2sheet.go`,
`sheet2db.go`, `internal/sheets/`, or `main.go` mentions Bali or Japan.

This mirrors the upstream repo's architectural rule, where generic packages never name
a site and only `main.go` knows which sites exist.

## CLI

```
--config     path to .env config file (required)
--direction  db2sheet | sheet2db (required)
--site       bali | japan | all (default: all)
```

`--site` exists because `sheet2db` is a backfill operation: Japan must be importable
without re-touching Bali.

Output is one line per site:

```
db2sheet bali complete: synced=3 failed=0
db2sheet japan complete: synced=1 failed=0
```

Exit codes: `0` success, `1` a sync failed, `2` bad usage. A failure on one site must
not prevent the other from running or hide its result — this runs on a schedule, so
partial success has to be visible and a non-zero exit has to fire.

## Webhook contract

`GET  ?secret=<secret>&sheet=<key>` → `{"ok":true,"rows":[{...}]}`
`POST {"secret":..., "sheet":<key>, "<column key>":"..."}` → `{"ok":true}`

Errors return `{"ok":false,"error":"..."}` with HTTP 200, as today. `sheet` is
**required with no default**: an unrecognised or missing value returns
`{"ok":false,"error":"Unknown sheet"}`. A silent fallback to Bali would let a stale
binary write Japan rows into the Bali tab.

## Invariants

- Idempotency differs by direction. `sheet2db` dedupes on `transaction_id` and skips
  rows without one. `db2sheet`'s idempotency comes from `is_synced`, not
  `transaction_id`: if the sheet append succeeds but the following
  `UPDATE ... SET is_synced = 1` fails, the row stays at `is_synced = 0` and the next
  scheduled run appends it again — nothing on the sheet side dedupes `db2sheet`'s
  writes. (Caught during implementation review; corrected here and in `CLAUDE.md` /
  `AGENTS.md`, which carry the full detail.)
- `RsvpDataKeys()` must exactly match the `rsvp_data` key set that `miandju-api`
  produces in `internal/site/<key>/rsvp.go`. A mismatch does not error — it silently
  syncs blank cells.
- Table names are interpolated into SQL with `fmt.Sprintf`. That is safe *because* they
  come from compiled-in site definitions. Never let a table name come from input.
- Phone values keep leading zeros (`0811231234`). The sheet cell is set to text format
  before each append. The phone column differs per site — F on Bali, E on Japan — so it
  is derived from `ColumnKeys`, never hardcoded.
- Go binary, Apps Script deployment, and the physical sheet tabs change together.

## Testing

Unit tests cover the two pieces that are pure or mockable:

- `internal/sync/site_test.go` — column definitions pinned by golden lists, the
  `transaction_id`-last invariant, `RsvpDataKeys()`, `Lookup()`.
- `internal/sheets/client_test.go` — `secret` and `sheet` actually reach the wire in
  both directions, response parsing, webhook error propagation.

`DB2Sheet` and `Sheet2DB` are not unit tested. They are thin orchestration over a live
MySQL connection and a live HTTP client, and a MySQL harness is out of scope for this
change. They are verified by running against a real database.

`rsvp.gs` has no test framework. It is verified by deploying and exercising both
directions against both tabs, including a glance at the `Japan` tab's column A to
confirm `submitted_at` is stored as text rather than coerced into a Sheets date (see
`CLAUDE.md`'s Testing section for why that check matters).

## Deployment

Order matters. The full checklist, including a prerequisite `japan_rsvp` table check
and pausing the scheduled sync job around the rename, lives in
[`AGENTS.md`'s Deployment section](../../../AGENTS.md#deployment); the sequence:

1. Rename the existing tab `Sheet1` → `Bali`.
2. Create the `Japan` tab: headers A–G in row 1, row 2 blank.
3. Apps Script → Deploy → Manage deployments → edit the existing deployment → New
   version. This keeps the URL stable.
4. Ship the new binary.

**Do not ship the binary before the script is redeployed.** The old script
(`SHEET_NAME = "Sheet1"`, no `sheet` parameter handling at all) is not a safe fallback
either side of step 1. Post-rename, it can't find `Sheet1` and returns
`Sheet not found` for every request. Pre-rename, fed a payload from the *new* binary
for Japan, it doesn't reject the request — it has no concept of `sheet` to reject on —
it maps that payload onto its one hardcoded 23-column Bali layout and writes it into
`Sheet1`, silently dropping `attending` (which isn't in that layout at all), and the
new binary then marks the `japan_rsvp` row synced so it never gets a second chance.

## Documentation

Mirroring the upstream repo's convention:

- `CLAUDE.md` — shape, the site-parameterization rule, invariants, how to add a site
- `AGENTS.md` — reference: config keys, sheet layouts, webhook contract, CLI
- `README.md` — human setup, run, deploy; updated for two sites
