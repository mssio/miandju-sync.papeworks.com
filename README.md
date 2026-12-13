# miandju-sync

CLI tool that syncs wedding RSVP data between MySQL and Google Sheets for two sites,
Bali and Japan.

API: [miandju-api.papeworks.com](https://github.com/papeworks/miandju-api.papeworks.com)
writes RSVPs to the `bali_rsvp` and `japan_rsvp` tables with `is_synced = 0`. This tool
pushes those rows to the matching sheet tab (`db2sheet`) or imports existing sheet rows
into the database (`sheet2db`). One run covers both sites unless you narrow it with
`--site`.

- **[CLAUDE.md](./CLAUDE.md)** — architecture and invariants
- **[AGENTS.md](./AGENTS.md)** — sheet layouts, webhook contract, CLI reference

## Requirements

- Go 1.26+
- MySQL with the `bali_rsvp` and `japan_rsvp` tables (see [miandju-api AGENTS.md](https://github.com/papeworks/miandju-api.papeworks.com/blob/main/AGENTS.md))
- One Google Sheet with two tabs, `Bali` and `Japan`, and the Apps Script web app deployed (see [Google Sheets setup](#google-sheets-setup))

## Configuration

Create a `.env` config file:

```env
DATABASE_HOST=127.0.0.1
DATABASE_USERNAME=miandju
DATABASE_PASSWORD=secret
DATABASE_NAME=miandju
GOOGLE_SHEETS_SECRET=your-shared-secret
GOOGLE_SHEETS_WEBHOOK_URL=https://script.google.com/macros/s/.../exec
```

| Key | Required | Description |
|-----|----------|-------------|
| `DATABASE_HOST` | yes | MySQL host |
| `DATABASE_USERNAME` | yes | MySQL user |
| `DATABASE_PASSWORD` | yes | MySQL password |
| `DATABASE_NAME` | yes | MySQL database name |
| `GOOGLE_SHEETS_SECRET` | yes | Shared secret for the Apps Script web app |
| `GOOGLE_SHEETS_WEBHOOK_URL` | yes | Deployed web app URL from Google Apps Script |

## Run

Push unsynced database rows to the sheet:

```bash
go run . --config /path/to/config.env --direction db2sheet
```

Import sheet rows into the database (skips rows that already exist):

```bash
go run . --config /path/to/config.env --direction sheet2db
```

Sync a single site (useful for a Japan-only backfill):

```bash
go run . --config /path/to/config.env --direction sheet2db --site japan
```

| Flag | Required | Values | Default |
|------|----------|--------|---------|
| `--config` | yes | path to a `.env` file | — |
| `--direction` | yes | `db2sheet`, `sheet2db` | — |
| `--site` | no | `bali`, `japan`, `all` | `all` |

Exit codes: `0` success, `1` a site failed to sync, `2` bad usage.

Build:

```bash
go build -o miandju-sync .
./miandju-sync --config /path/to/config.env --direction db2sheet
```

### Output

One line per site:

```
db2sheet bali complete: synced=3 failed=0
db2sheet japan complete: synced=1 failed=0
```

```
sheet2db bali complete: inserted=5 skipped_existing=2 skipped_no_transaction_id=1 failed=0
sheet2db japan complete: inserted=0 skipped_existing=4 skipped_no_transaction_id=0 failed=0
```

## Sync directions

Each direction runs for every selected site — all of them unless you narrow the run with `--site` — but a single invocation only ever runs the one direction you pass with `--direction`.

### `db2sheet`

1. Queries the site's table (`bali_rsvp` or `japan_rsvp`) where `is_synced = 0`
2. Appends each row to that site's sheet tab via the webhook
3. Sets `is_synced = 1` on success

Per-row failures are logged, counted as `failed`, and force a non-zero exit. Use this on a schedule (e.g. cron or Kubernetes CronJob) to keep the sheet up to date with new API submissions.

### `sheet2db`

1. Fetches all data rows from the site's sheet tab via the webhook
2. Skips rows without a `transaction_id`
3. Skips rows whose `transaction_id` already exists in that site's table
4. Inserts remaining rows with `is_synced = 1`

Per-row failures are logged, counted as `failed`, and force a non-zero exit. Use this for one-time migration or backfill from an existing sheet — it is safe to re-run, which is what `transaction_id` buys.

## Google Sheets setup

### Sheet layout

One spreadsheet, two tabs named `Bali` and `Japan`. Both use row 1 for headers, leave
row 2 blank, and hold data from row 3 down.

| Tab | Columns |
|-----|---------|
| `Bali` | A–W, `transaction_id` in W |
| `Japan` | A–G: Submitted At, Guest Count, Guest 1 Name, Guest 2 Name, Phone, Attending, Transaction ID |

Full column-to-key tables for both tabs are in [AGENTS.md](./AGENTS.md#sheet-layout).

### Apps Script deployment

1. Open the Google Sheet → **Extensions → Apps Script**
2. Paste the contents of [`google-scripts/rsvp.gs`](./google-scripts/rsvp.gs)
3. **Project Settings → Script properties** → add `GOOGLE_SHEETS_SECRET` (same value as in your config)
4. **Deploy → New deployment → Web app**
   - Execute as: **Me**
   - Who has access: **Anyone**
5. Copy the web app URL → `GOOGLE_SHEETS_WEBHOOK_URL` in your config

The script exposes:

| Method | Purpose |
|--------|---------|
| `GET ?secret=...&sheet=bali\|japan` | Returns that tab's data rows as JSON (`sheet2db`) |
| `POST` with JSON body incl. `sheet` | Appends one row to that tab (`db2sheet`) |

`sheet` is required — a missing or unrecognised value returns
`{"ok":false,"error":"Unknown sheet"}` rather than defaulting to a tab.

Phone numbers are written as plain text so leading zeros are preserved. The phone
column differs per tab (F on Bali, E on Japan) and is derived from the column list.

## Docker

The image is a one-shot CLI: no server, no listening port. It runs as the non-root
user `10001:10001` with the binary as its entrypoint, so container arguments are the
CLI flags. Nothing is baked in — the `.env` config is mounted at run time and must be
readable by uid 10001 (e.g. `chmod 644`, or `chown 10001` with `600`).

Run:

```bash
docker run --rm \
  -v /path/to/config.env:/config.env:ro \
  registry.mss.io/miandju-papeworks-sync:<version> \
  --config /config.env --direction db2sheet
```

### Build and push

```bash
docker/bin/build.sh
```

Interactive. It confirms the registry and repository (saved to the gitignored
`docker/bin/.build.env`; defaults `registry.mss.io` / `miandju-papeworks-sync`) and
the version, which defaults to the latest `vX.Y.Z` tag after `git fetch --tags`. It
builds `linux/amd64` and pushes `<registry>/<repository>:<X.Y.Z>` (no `v`). It warns
when HEAD isn't at the tag or the tree is dirty. Test it with
`sh docker/bin/build_test.sh`.

### Releases

Label a PR before merging to `main`:

| Label | On merge |
|-------|----------|
| `release:major` / `release:minor` / `release:patch` | `.github/workflows/auto-tag.yml` creates the next `vX.Y.Z` tag and a GitHub Release |
| `release:skip`, or no label | no tag |

Then run `docker/bin/build.sh` to build and push that version.

## Project layout

```
├── README.md
├── CLAUDE.md            # architecture and invariants
├── AGENTS.md            # sheet layouts, webhook contract, CLI reference
├── main.go
├── Dockerfile
├── docker/bin/          # build.sh (build + push), build_test.sh
├── .github/workflows/   # auto-tag.yml (release labels → vX.Y.Z tags)
├── google-scripts/
│   └── rsvp.gs          # Google Apps Script web app, both tabs
└── internal/
    ├── config/          # .env loader
    ├── db/              # MySQL connection
    ├── sheets/          # Webhook HTTP client
    └── sync/            # site definitions, db2sheet and sheet2db logic
```
