# miandju-sync

CLI tool that syncs Bali RSVP data between MySQL and a Google Sheet.

API: [miandju-api.papeworks.com](https://github.com/papeworks/miandju-api.papeworks.com) writes RSVPs to the `bali_rsvp` table with `is_synced = 0`. This tool pushes those rows to the sheet (`db2sheet`) or imports existing sheet rows into the database (`sheet2db`).

## Requirements

- Go 1.26+
- MySQL with the `bali_rsvp` table (see [miandju-api AGENTS.md](https://github.com/papeworks/miandju-api.papeworks.com/blob/main/AGENTS.md))
- A Google Sheet with the Apps Script web app deployed (see [Google Sheets setup](#google-sheets-setup))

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

Build:

```bash
go build -o miandju-sync .
./miandju-sync --config /path/to/config.env --direction db2sheet
```

### Output

`db2sheet` prints how many rows were synced or failed:

```
db2sheet complete: synced=3 failed=0
```

`sheet2db` prints insert and skip counts:

```
sheet2db complete: inserted=5 skipped_existing=2 skipped_no_transaction_id=1
```

## Sync directions

### `db2sheet`

1. Queries `bali_rsvp` where `is_synced = 0`
2. Appends each row to the Google Sheet via the webhook
3. Sets `is_synced = 1` on success

Use this on a schedule (e.g. cron or Kubernetes CronJob) to keep the sheet up to date with new API submissions.

### `sheet2db`

1. Fetches all data rows from the sheet via the webhook
2. Skips rows without a `transaction_id`
3. Skips rows whose `transaction_id` already exists in the database
4. Inserts remaining rows with `is_synced = 1`

Use this for one-time migration or backfill from an existing sheet.

## Google Sheets setup

### Sheet layout

| Row | Content |
|-----|---------|
| 1 | Column headers A–W (see [column order](#column-order)) |
| 2 | Blank |
| 3+ | RSVP data |

The sheet tab must be named `Sheet1` (or update `SHEET_NAME` in the script).

### Column order

Columns A–W, in order:

```
submitted_at, rsvp_token, guest_count, guest_1_name, guest_2_name,
phone, hotel, other_hotel, unable_to_attend, welcome_dinner,
shuttle_welcome_dinner, panggih_manten, shuttle_panggih_manten,
vow_exchange, shuttle_vow_exchange, dinner_reception,
shuttle_dinner_reception, bringing_kids, kids_ages,
guest_1_main_course, guest_2_main_course, dietary_restrictions,
transaction_id
```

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
| `GET ?secret=...` | Returns all data rows as JSON (`sheet2db`) |
| `POST` with JSON body | Appends one row (`db2sheet`) |

Phone numbers (column F) are written as plain text so leading zeros are preserved.

## Docker

Build and push (requires registry access):

```bash
./bin/build.sh <version>
```

Run:

```bash
docker run --rm \
  -v /path/to/config.env:/config.env \
  registry.mss.io/miandju-papeworks-sync:<version> \
  --config /config.env --direction db2sheet
```

## Project layout

```
├── README.md
├── main.go
├── Dockerfile
├── bin/build.sh
├── google-scripts/
│   └── rsvp.gs          # Google Apps Script web app
└── internal/
    ├── config/          # .env loader
    ├── db/              # MySQL connection
    ├── sheets/          # Webhook HTTP client
    └── sync/            # db2sheet and sheet2db logic
```
