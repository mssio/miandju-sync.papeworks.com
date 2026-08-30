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

- **`transaction_id` is the idempotency key in both directions.** `db2sheet` marks
  `is_synced = 1` by it; `sheet2db` dedupes on it and skips rows without one. Every
  sheet tab must carry a Transaction ID column or `sheet2db` will duplicate rows on
  every run.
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
- **Go binary, Apps Script deployment and the physical sheet tabs change together.**
  The old binary sends no `sheet` parameter and the new script rejects that.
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

## Testing

`internal/sync/site_test.go` and `internal/sheets/client_test.go` cover the pure and
mockable parts: the column definitions, `Lookup`, and whether `secret` and `sheet`
actually reach the wire.

`DB2Sheet` and `Sheet2DB` have no unit tests. They are thin orchestration over a live
MySQL connection and a live HTTP client; a database harness was judged out of scope.
They are verified by running against a real database. `rsvp.gs` has no test framework
and is verified by deploying and exercising both directions against both tabs.

## Commands

```bash
go run . --config /path/to/config.env --direction db2sheet   # run, both sites
go build -o miandju-sync .                                   # build
go test ./...                                                # test
gofmt -l . && go vet ./...                                   # lint
```
