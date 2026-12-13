# CLAUDE.md — miandju-sync

How this project is shaped and why. Read this before changing anything structural.

- **This file** — architecture, invariants, how to add a site
- **[AGENTS.md](./AGENTS.md)** — config keys, sheet layouts, webhook contract, CLI
- **[README.md](./README.md)** — setup, run, deploy

## What this is

A one-shot CLI that moves RSVP rows between MySQL and a Google Sheet, in whichever
direction you ask for, for **two** wedding sites:

| Site | Key | Table | Sheet tab | Columns |
|------|-----|-------|-----------|---------|
| Bali | `bali` | `bali_rsvp` | `Bali` | A–W (23) |
| Japan | `japan` | `japan_rsvp` | `Japan` | A–G (7) |

Both tabs live in **one spreadsheet** behind **one Apps Script deployment** and one
`GOOGLE_SHEETS_WEBHOOK_URL`. Requests name their target tab with a `sheet` parameter.
There will only ever be these two sites.

The upstream is [`miandju-api`](https://github.com/papeworks/miandju-api.papeworks.com),
which serves both sites from one binary and writes RSVPs with `is_synced = 0`.

## The one architectural rule

> Site names appear in exactly two places: `internal/sync/site.go` and the `SHEETS`
> map in `google-scripts/rsvp.gs`. Nothing else may contain the string `bali` or
> `japan`.

Everything that varies between sites — the table name, the webhook key, the column
order — is carried by a `Site` value. `db2sheet.go`, `sheet2db.go`, `internal/sheets/`
and `main.go` take a `Site` and never ask which one it is.

Verify the rule still holds:

```bash
grep -rniE '\b(bali|japan)\b' \
  main.go internal/sheets internal/config internal/db \
  internal/sync/db2sheet.go internal/sync/sheet2db.go \
  --include='*.go' | grep -v '_test.go'
```

That must return nothing.

## How the pieces fit

```
main.go            --site → sync.Lookup → []Site, then loops
internal/sync/     site.go defines the sites; db2sheet.go and sheet2db.go take one
internal/sheets/   HTTP client; every call names a sheet tab
internal/config/   .env loader
internal/db/       MySQL connection
google-scripts/    the Apps Script web app, one SHEETS map
```

`Site` is the whole abstraction:

```go
type Site struct {
	Key        string   // webhook "sheet" parameter
	Table      string   // MySQL table
	ColumnKeys []string // sheet column order, transaction_id last
}

func (s Site) RsvpDataKeys() []string // ColumnKeys minus transaction_id
```

## Invariants — do not break these

- **Idempotency differs by direction.** `sheet2db` dedupes on `transaction_id` and
  skips rows without one — every sheet tab must carry a Transaction ID column or it
  will duplicate rows on every run. `db2sheet`'s idempotency comes from `is_synced`,
  not `transaction_id`: if `AppendRow` succeeds but the following
  `UPDATE ... SET is_synced = 1` fails, the row is counted `failed` and stays at
  `is_synced = 0`, so the next scheduled run appends it to the sheet again — nothing
  on the sheet side dedupes `db2sheet`'s writes, so the duplicate row has to be
  removed from the sheet by hand. The log line
  `"appended to sheet but failed to mark synced"` is the only breadcrumb. See
  [AGENTS.md's `db2sheet` section](./AGENTS.md#db2sheet) for detail.
- **`transaction_id` is always the last element of `ColumnKeys`.** `RsvpDataKeys()`
  is `ColumnKeys[:len-1]`, so a site whose last column is something else silently
  drops a real field. `internal/sync/site_test.go` pins this.
- **`RsvpDataKeys()` must exactly match miandju-api's `rsvp_data` shape** for that
  site, defined in its `internal/site/<key>/rsvp.go` and pinned there by a golden
  test. A mismatch does not error — it syncs blank cells. Japan's attendance key is
  `attending`.
- **Table names are interpolated into SQL** with `fmt.Sprintf`. That is safe *because*
  they come from compiled-in site definitions. Never let a table name come from input.
- **The `sheet` parameter is required with no default.** An unrecognised or missing
  value returns `{"ok":false,"error":"Unknown sheet"}`. A silent fallback would let a
  stale binary write Japan rows into the Bali tab.
- **Phone values keep their leading zeros** (`0811231234`). The cell is set to text
  format before each append. The phone column differs per site — F on Bali, E on
  Japan — so it is derived from `columnKeys`, never hardcoded.
- **Go binary, Apps Script deployment and the physical sheet tabs change together —
  and the order they change in matters, not just that they change together.** The
  old binary/old script pair is mutually safe (no `sheet` parameter sent, one
  hardcoded tab read). Once any one of the three moves alone, that safety is gone in
  a specific way depending on which: the old script post-rename can't find any tab at
  all and returns `Sheet not found` for every request; the old script pre-rename,
  fed a new-binary payload for a second site, doesn't reject it — it silently maps
  that payload onto its one hardcoded 23-column Bali layout and writes it into
  `Sheet1`, dropping any field the layout has no key for, and the new binary then
  marks that row synced so it never gets a second chance. Never ship the new binary
  before the script is redeployed. See
  [AGENTS.md's Deployment section](./AGENTS.md#deployment) for the order that avoids
  both failure modes and the maintenance-window it implies.
- `is_synced` is this job's field. miandju-api always writes `0`; only this tool
  writes `1`.
- One site's failure must not stop or hide the other's. Errors are logged per site,
  results printed per site, and the process exits non-zero if any site had trouble.

## How to add a site

Only relevant if this ever grows past two:

1. Add a `Site` to `internal/sync/site.go` and append it to `Sites`. Its
   `ColumnKeys` must end with `transaction_id` and otherwise match the upstream
   `rsvp_data` keys exactly.
2. Add a matching entry to `SHEETS` in `google-scripts/rsvp.gs` with the same key
   and the same column order.
3. Add golden-list coverage in `internal/sync/site_test.go`.
4. Create the sheet tab: row 1 headers, row 2 blank, data from row 3.
5. Redeploy the Apps Script as a new version of the existing deployment.

Nothing in `main.go`, `internal/sheets/`, `db2sheet.go` or `sheet2db.go` changes.

This carries the same ordering hazard as the original Bali/Japan migration — see
[AGENTS.md's Deployment section](./AGENTS.md#deployment) for the order, the required
`<key>_rsvp` table check, and the cron pause/resume around the redeploy.

## Testing

`internal/sync/site_test.go` and `internal/sheets/client_test.go` cover the pure and
mockable parts: the column definitions, `Lookup`, and whether `secret` and `sheet`
actually reach the wire.

`DB2Sheet` and `Sheet2DB` have no unit tests. They are thin orchestration over a live
MySQL connection and a live HTTP client; a database harness was judged out of scope.
They are verified by running against a real database. `rsvp.gs` has no test framework
and is verified by deploying and exercising both directions against both tabs. That
manual pass should include a glance at the `Japan` tab's column A after a `db2sheet`
run: confirm `submitted_at` values are stored as text, not coerced into Sheets dates.
`setValues` applies Sheets' user-entered-value parsing, and RFC3339Nano strings
normally stay text — Bali's production history is evidence they do — but if a
brand-new tab ever coerced column A to a Date, `getValues` would hand the script a
Date object, `String()` on it would produce something like `"Sun Aug 30 2026 ..."`,
and `sheet2db` would both fall back to `created_at = now()` and write the mangled
string into `rsvp_data`. One glance settles it permanently.

## Commands

```bash
go run . --config /path/to/config.env --direction db2sheet   # run, both sites
go build -o miandju-sync .                                   # build
go test ./...                                                # test
gofmt -l main.go internal/sync internal/sheets internal/db && go vet ./...  # lint
docker/bin/build.sh                                          # build + push image (interactive)
sh docker/bin/build_test.sh                                  # test build.sh
```

Releases: label the PR `release:major|minor|patch` and merging to `main` creates the
next `vX.Y.Z` tag (`.github/workflows/auto-tag.yml`); `release:skip` or no label
creates none. The image is a CLI (no port), runs as uid 10001, and takes its config
as a mounted `.env` — see [README.md's Docker section](./README.md#docker).

`gofmt -l .` also reports `internal/config/config.go`; that file is knowingly left
unformatted and out of scope, so the command above excludes it rather than produce a
permanent false alarm.
