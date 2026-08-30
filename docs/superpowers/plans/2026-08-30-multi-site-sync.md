# Multi-site RSVP Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extend `miandju-sync` from syncing one wedding site (Bali) to syncing two (Bali and Japan), with one run covering both in the requested direction.

**Architecture:** A `Site` value carries the three things that vary between sites — the webhook `sheet` key, the MySQL table name, and the sheet column order. `DB2Sheet` and `Sheet2DB` take a `Site` and are otherwise untouched. `sheets.Client` gains a `sheet` argument. `main.go` resolves a new `--site` flag to a slice of sites and loops. Site names live in exactly two places: `internal/sync/site.go` and the `SHEETS` map in `google-scripts/rsvp.gs`.

**Tech Stack:** Go 1.26, `github.com/go-sql-driver/mysql`, MySQL, Google Apps Script (ES5-era JavaScript — `var`, no arrow functions, no `const`/`let`).

**Spec:** `docs/superpowers/specs/2026-08-30-multi-site-sync-design.md`

## Global Constraints

- **Site names appear only in `internal/sync/site.go` and the `SHEETS` map in `google-scripts/rsvp.gs`.** No other file may contain the string `bali` or `japan` outside of test data and documentation. Verify with the grep in Task 3, Step 8. This is why `main.go` builds its `--site` help text from `sync.SiteKeysHelp()` rather than spelling the site names out: the constraint is meant to hold literally, including in user-facing strings.
- **`transaction_id` is always the last element of `ColumnKeys`.** `RsvpDataKeys()` is defined as `ColumnKeys[:len-1]`, so this is load-bearing, not cosmetic.
- **Japan's `rsvp_data` keys are exactly:** `submitted_at`, `guest_count`, `guest_1_name`, `guest_2_name`, `phone`, `attending`. The attendance key is `attending` — **not** `attendance_confirmation`, `attendance`, or `attend`.
- **Bali's 23 column keys are unchanged.** Copy them verbatim from the existing `internal/sync/columns.go`. Do not reorder, rename, or add.
- **The `sheet` parameter is required with no default.** A missing or unrecognised value returns `{"ok":false,"error":"Unknown sheet"}`. Never fall back to Bali.
- **Table names are interpolated into SQL with `fmt.Sprintf`.** Safe because they come from compiled-in site definitions. Never accept a table name from input.
- **Apps Script is ES5.** Use `var`, `function`, and `Array.prototype.map`. No `const`, `let`, arrow functions, template literals, or `Object.entries`.
- **Run `gofmt -w` on every Go file you touch** before committing, and check formatting with `gofmt -l <the files you touched>` rather than `gofmt -l .`. Three files are **already** not gofmt-clean before this work starts — `internal/config/config.go`, `internal/sheets/client.go`, `internal/sync/sheet2db.go` — so a bare `gofmt -l .` is never expected to be silent. Tasks 2 and 3 rewrite two of them and will drop them off the list; `internal/config/config.go` is not touched by this change and stays listed. Do not reformat it as drive-by churn.
- **Do not add dependencies.** Everything here uses the standard library plus what is already in `go.mod`.

---

## File Structure

**Created:**

| File | Responsibility |
|------|----------------|
| `internal/sync/site.go` | The `Site` type, the `Bali` and `Japan` definitions, `Sites`, `Lookup`. The only Go file that names a site. |
| `internal/sync/site_test.go` | Pins both column key lists, the `transaction_id`-last invariant, `Lookup` behaviour. |
| `internal/sheets/client_test.go` | Verifies `secret` and `sheet` reach the wire in both directions. |
| `CLAUDE.md` | Shape, invariants, how to add a site. |
| `AGENTS.md` | Reference: config keys, sheet layouts, webhook contract, CLI. |

**Modified:**

| File | Change |
|------|--------|
| `internal/sheets/client.go:33`, `:75` | `AppendRow` and `FetchRows` take a `sheet string` first argument. |
| `internal/sync/db2sheet.go:19` | `DB2Sheet` takes a `Site`; table name and log prefixes come from it. |
| `internal/sync/sheet2db.go:20` | `Sheet2DB` takes a `Site`; table name, `RsvpDataKeys`, log prefixes come from it. |
| `main.go` | New `--site` flag, `run() int` wrapper, per-site loop, per-site output, exit codes. |
| `google-scripts/rsvp.gs` | `SHEETS` map replaces `SHEET_NAME`/`COLUMN_KEYS`; per-sheet phone column; `sheet` param routing. |
| `README.md` | Two sites, `--site` flag, both sheet layouts, links to the new docs. |

**Deleted:**

| File | Reason |
|------|--------|
| `internal/sync/columns.go` | Replaced by `site.go`. Its `ColumnKeys` becomes `Bali.ColumnKeys` and `RsvpDataKeys` becomes the `Site.RsvpDataKeys()` method. |

---

## Task 1: Site definitions

Adds `site.go` alongside the existing `columns.go`. Nothing consumes it yet, so the package still compiles and the existing code still works. `columns.go` is deleted in Task 3.

**Files:**
- Create: `internal/sync/site.go`
- Test: `internal/sync/site_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type Site struct { Key string; Table string; ColumnKeys []string }`
  - `func (s Site) RsvpDataKeys() []string`
  - `var Bali Site`, `var Japan Site`, `var Sites []Site`
  - `func Lookup(name string) ([]Site, error)`
  - `func SiteKeysHelp() string`

- [ ] **Step 1: Write the failing test**

Create `internal/sync/site_test.go`:

```go
package sync

import "testing"

func assertColumnKeys(t *testing.T, site Site, want []string) {
	t.Helper()
	if len(site.ColumnKeys) != len(want) {
		t.Fatalf("%s: got %d column keys, want %d", site.Key, len(site.ColumnKeys), len(want))
	}
	for i := range want {
		if site.ColumnKeys[i] != want[i] {
			t.Errorf("%s: column %d = %q, want %q", site.Key, i, site.ColumnKeys[i], want[i])
		}
	}
}

func TestBaliColumnKeys(t *testing.T) {
	assertColumnKeys(t, Bali, []string{
		"submitted_at",
		"rsvp_token",
		"guest_count",
		"guest_1_name",
		"guest_2_name",
		"phone",
		"hotel",
		"other_hotel",
		"unable_to_attend",
		"welcome_dinner",
		"shuttle_welcome_dinner",
		"panggih_manten",
		"shuttle_panggih_manten",
		"vow_exchange",
		"shuttle_vow_exchange",
		"dinner_reception",
		"shuttle_dinner_reception",
		"bringing_kids",
		"kids_ages",
		"guest_1_main_course",
		"guest_2_main_course",
		"dietary_restrictions",
		"transaction_id",
	})
	if Bali.Table != "bali_rsvp" {
		t.Errorf("Bali.Table = %q, want bali_rsvp", Bali.Table)
	}
}

// TestJapanColumnKeys pins the key set produced by miandju-api's
// internal/site/japan/rsvp.go. The attendance key is "attending".
func TestJapanColumnKeys(t *testing.T) {
	assertColumnKeys(t, Japan, []string{
		"submitted_at",
		"guest_count",
		"guest_1_name",
		"guest_2_name",
		"phone",
		"attending",
		"transaction_id",
	})
	if Japan.Table != "japan_rsvp" {
		t.Errorf("Japan.Table = %q, want japan_rsvp", Japan.Table)
	}
}

// RsvpDataKeys is ColumnKeys minus its last element, so a site whose last
// column is not transaction_id would silently drop a real field.
func TestColumnKeysEndWithTransactionID(t *testing.T) {
	for _, site := range Sites {
		last := site.ColumnKeys[len(site.ColumnKeys)-1]
		if last != "transaction_id" {
			t.Errorf("%s: last column key = %q, want transaction_id", site.Key, last)
		}
	}
}

func TestRsvpDataKeysExcludeTransactionID(t *testing.T) {
	for _, site := range Sites {
		got := site.RsvpDataKeys()
		if want := len(site.ColumnKeys) - 1; len(got) != want {
			t.Errorf("%s: got %d rsvp_data keys, want %d", site.Key, len(got), want)
		}
		for _, key := range got {
			if key == "transaction_id" {
				t.Errorf("%s: RsvpDataKeys must not contain transaction_id", site.Key)
			}
		}
	}
}

func TestSiteKeysAndTablesAreUnique(t *testing.T) {
	seenKey := map[string]bool{}
	seenTable := map[string]bool{}
	for _, site := range Sites {
		if seenKey[site.Key] {
			t.Errorf("duplicate site key %q", site.Key)
		}
		if seenTable[site.Table] {
			t.Errorf("duplicate table %q", site.Table)
		}
		seenKey[site.Key] = true
		seenTable[site.Table] = true
	}
}

func TestLookupSelectsSites(t *testing.T) {
	tests := []struct {
		arg  string
		want []string
	}{
		{"all", []string{"bali", "japan"}},
		{"bali", []string{"bali"}},
		{"japan", []string{"japan"}},
	}
	for _, tt := range tests {
		got, err := Lookup(tt.arg)
		if err != nil {
			t.Fatalf("Lookup(%q): %v", tt.arg, err)
		}
		if len(got) != len(tt.want) {
			t.Fatalf("Lookup(%q): got %d sites, want %d", tt.arg, len(got), len(tt.want))
		}
		for i := range tt.want {
			if got[i].Key != tt.want[i] {
				t.Errorf("Lookup(%q)[%d] = %q, want %q", tt.arg, i, got[i].Key, tt.want[i])
			}
		}
	}
}

func TestLookupRejectsUnknownSite(t *testing.T) {
	if _, err := Lookup("paris"); err == nil {
		t.Fatal("Lookup(\"paris\"): expected an error, got nil")
	}
	if _, err := Lookup(""); err == nil {
		t.Fatal("Lookup(\"\"): expected an error, got nil")
	}
}

// SiteKeysHelp feeds main.go's --site flag help, which is why no file outside
// this one needs to spell the site names out.
func TestSiteKeysHelp(t *testing.T) {
	if got := SiteKeysHelp(); got != "bali, japan or all" {
		t.Errorf("SiteKeysHelp() = %q, want \"bali, japan or all\"", got)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/sync/ -v`

Expected: FAIL — the package does not compile, with errors like `undefined: Site`, `undefined: Bali`, `undefined: Japan`, `undefined: Sites`, `undefined: Lookup`.

- [ ] **Step 3: Write the implementation**

Create `internal/sync/site.go`:

```go
package sync

import (
	"fmt"
	"strings"
)

// Site describes one wedding site: the MySQL table holding its RSVPs, the Google
// Sheet tab mirroring that table, and the column order shared by both.
//
// This is the only Go file that names a site. Everything else takes a Site.
type Site struct {
	// Key is sent to the Apps Script web app as the "sheet" parameter. The
	// SHEETS map in google-scripts/rsvp.gs must define the same keys.
	Key string

	// Table is the MySQL table name. It is interpolated directly into SQL, which
	// is safe only because it comes from the compiled-in definitions below.
	Table string

	// ColumnKeys is the sheet's column order, left to right from column A.
	// transaction_id is always last: it is a real database column, while every
	// other key lives inside the rsvp_data JSON blob.
	ColumnKeys []string
}

// RsvpDataKeys returns the keys stored inside the rsvp_data JSON column: every
// column key except the trailing transaction_id.
//
// This set must exactly match the rsvp_data shape that miandju-api produces in
// internal/site/<key>/rsvp.go. A mismatch does not error — it silently syncs
// blank cells in one direction and blank fields in the other.
func (s Site) RsvpDataKeys() []string {
	return s.ColumnKeys[:len(s.ColumnKeys)-1]
}

// Bali is the original site: 23 columns, A–W.
var Bali = Site{
	Key:   "bali",
	Table: "bali_rsvp",
	ColumnKeys: []string{
		"submitted_at",
		"rsvp_token",
		"guest_count",
		"guest_1_name",
		"guest_2_name",
		"phone",
		"hotel",
		"other_hotel",
		"unable_to_attend",
		"welcome_dinner",
		"shuttle_welcome_dinner",
		"panggih_manten",
		"shuttle_panggih_manten",
		"vow_exchange",
		"shuttle_vow_exchange",
		"dinner_reception",
		"shuttle_dinner_reception",
		"bringing_kids",
		"kids_ages",
		"guest_1_main_course",
		"guest_2_main_course",
		"dietary_restrictions",
		"transaction_id",
	},
}

// Japan has a much simpler RSVP form than Bali: guest count, names, phone and a
// yes/no answer. 7 columns, A–G.
var Japan = Site{
	Key:   "japan",
	Table: "japan_rsvp",
	ColumnKeys: []string{
		"submitted_at",
		"guest_count",
		"guest_1_name",
		"guest_2_name",
		"phone",
		"attending",
		"transaction_id",
	},
}

// Sites is every site a sync run can cover, in the order a full run processes them.
var Sites = []Site{Bali, Japan}

// Lookup resolves a --site flag value to the sites it selects: one site by key,
// or every site for "all".
func Lookup(name string) ([]Site, error) {
	if name == "all" {
		return Sites, nil
	}
	for _, site := range Sites {
		if site.Key == name {
			return []Site{site}, nil
		}
	}
	return nil, fmt.Errorf("unknown site %q (want %s)", name, SiteKeysHelp())
}

// SiteKeysHelp renders the values --site accepts, for flag help and error text.
// Deriving it from Sites keeps site names out of every file but this one, and
// stops the CLI's help drifting if a site is ever added.
func SiteKeysHelp() string {
	keys := make([]string, 0, len(Sites))
	for _, site := range Sites {
		keys = append(keys, site.Key)
	}
	return strings.Join(keys, ", ") + " or all"
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/sync/ -v`

Expected: PASS — all eight tests.

- [ ] **Step 5: Verify the rest of the project still builds**

Run: `gofmt -l internal/sync/site.go internal/sync/site_test.go && go build ./... && go vet ./... && echo "all clear"`

Expected: `all clear` with nothing before it. `columns.go` still exists and still serves `db2sheet.go` and `sheet2db.go`; `site.go` is not consumed yet.

Note: a bare `gofmt -l .` would list `internal/config/config.go`, `internal/sheets/client.go` and `internal/sync/sheet2db.go`. Those were already unformatted before this work began — see Global Constraints. Ignore them here.

- [ ] **Step 6: Commit**

```bash
git add internal/sync/site.go internal/sync/site_test.go
git commit -m "feat(sync): add Site type with Bali and Japan definitions"
```

---

## Task 2: Webhook sheet parameter

Teaches the HTTP client to name its target tab. Call sites pass `Bali.Key` for now; Task 3 replaces that with the loop's site.

**Files:**
- Modify: `internal/sheets/client.go:33-73` (`AppendRow`), `:75-106` (`FetchRows`)
- Modify: `internal/sync/db2sheet.go:45` (call site only)
- Modify: `internal/sync/sheet2db.go:21` (call site only)
- Test: `internal/sheets/client_test.go`

**Interfaces:**
- Consumes: `sync.Bali.Key` from Task 1 — the string `"bali"`.
- Produces:
  - `func (c *Client) AppendRow(sheet string, fields map[string]string) error`
  - `func (c *Client) FetchRows(sheet string) ([]map[string]string, error)`

- [ ] **Step 1: Write the failing test**

Create `internal/sheets/client_test.go`:

```go
package sheets

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAppendRowSendsSecretSheetAndFields(t *testing.T) {
	var got map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("unmarshal body: %v", err)
		}
		io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "s3cret")
	err := client.AppendRow("japan", map[string]string{
		"phone":          "0811231234",
		"attending":      "yes",
		"transaction_id": "abc123",
	})
	if err != nil {
		t.Fatalf("AppendRow: %v", err)
	}

	if got["secret"] != "s3cret" {
		t.Errorf("secret = %q, want s3cret", got["secret"])
	}
	if got["sheet"] != "japan" {
		t.Errorf("sheet = %q, want japan", got["sheet"])
	}
	if got["phone"] != "0811231234" {
		t.Errorf("phone = %q, want 0811231234", got["phone"])
	}
	if got["attending"] != "yes" {
		t.Errorf("attending = %q, want yes", got["attending"])
	}
}

func TestAppendRowReturnsWebhookError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"ok":false,"error":"Unknown sheet"}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "s3cret")
	err := client.AppendRow("paris", map[string]string{})
	if err == nil {
		t.Fatal("AppendRow: expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "Unknown sheet") {
		t.Errorf("error = %q, want it to mention Unknown sheet", err.Error())
	}
}

func TestFetchRowsSendsSecretAndSheet(t *testing.T) {
	var got url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", r.Method)
		}
		got = r.URL.Query()
		io.WriteString(w, `{"ok":true,"rows":[{"transaction_id":"abc123","attending":"yes"}]}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "s3cret")
	rows, err := client.FetchRows("japan")
	if err != nil {
		t.Fatalf("FetchRows: %v", err)
	}

	if got.Get("secret") != "s3cret" {
		t.Errorf("secret = %q, want s3cret", got.Get("secret"))
	}
	if got.Get("sheet") != "japan" {
		t.Errorf("sheet = %q, want japan", got.Get("sheet"))
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0]["attending"] != "yes" {
		t.Errorf("rows[0][attending] = %q, want yes", rows[0]["attending"])
	}
}

func TestFetchRowsReturnsWebhookError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"ok":false,"error":"Unauthorized"}`)
	}))
	defer server.Close()

	client := NewClient(server.URL, "wrong")
	if _, err := client.FetchRows("bali"); err == nil {
		t.Fatal("FetchRows: expected an error, got nil")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/sheets/ -v`

Expected: FAIL — compile error, `too many arguments in call to client.AppendRow` and `too many arguments in call to client.FetchRows`.

- [ ] **Step 3: Add the sheet parameter to the client**

In `internal/sheets/client.go`, replace the `AppendRow` signature and its payload construction:

```go
// AppendRow appends one row to the named sheet tab. sheet must be a key the Apps
// Script SHEETS map defines; the script rejects anything else.
func (c *Client) AppendRow(sheet string, fields map[string]string) error {
	payload := make(map[string]string, len(fields)+2)
	for k, v := range fields {
		payload[k] = v
	}
	// Set these after the field loop so a column key can never shadow them.
	payload["secret"] = c.secret
	payload["sheet"] = sheet
```

Leave the rest of `AppendRow` — marshalling, the request, the response check — exactly as it is.

Then replace the `FetchRows` signature and query construction:

```go
// FetchRows returns every data row from the named sheet tab.
func (c *Client) FetchRows(sheet string) ([]map[string]string, error) {
	u, err := url.Parse(c.webhookURL)
	if err != nil {
		return nil, fmt.Errorf("parse webhook url: %w", err)
	}
	q := u.Query()
	q.Set("secret", c.secret)
	q.Set("sheet", sheet)
	u.RawQuery = q.Encode()
```

Leave the rest of `FetchRows` unchanged.

- [ ] **Step 4: Update the two call sites so the project compiles**

In `internal/sync/db2sheet.go`, change the append call:

```go
		if err := client.AppendRow(Bali.Key, fields); err != nil {
```

In `internal/sync/sheet2db.go`, change the fetch call:

```go
	rows, err := client.FetchRows(Bali.Key)
```

These hardcoded `Bali.Key` values are transitional and are replaced in Task 3. Behaviour is identical to today: one site, the Bali table, the Bali columns.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./... && gofmt -l internal/sheets/ internal/sync/ && go build ./... && go vet ./... && echo "all clear"`

Expected: `ok` for `internal/sheets` and `internal/sync`, then `all clear`. This task rewrote `internal/sheets/client.go` and `internal/sync/sheet2db.go`, so both drop off the unformatted list; if either still appears, run `gofmt -w` on it.

- [ ] **Step 6: Commit**

```bash
git add internal/sheets/client.go internal/sheets/client_test.go internal/sync/db2sheet.go internal/sync/sheet2db.go
git commit -m "feat(sheets): route webhook requests to a named sheet tab"
```

---
## Task 3: Site-parameterized sync and the `--site` flag

Both sync functions take a `Site`, `columns.go` disappears, and `main.go` loops over the selected sites. This is where the feature actually lands.

**Files:**
- Modify: `internal/sync/db2sheet.go` (whole file)
- Modify: `internal/sync/sheet2db.go` (whole file)
- Modify: `main.go` (whole file)
- Delete: `internal/sync/columns.go`

**Interfaces:**
- Consumes: `sync.Site`, `sync.Lookup`, `sync.SiteKeysHelp`, `Site.Key`, `Site.Table`, `Site.RsvpDataKeys()` from Task 1. `client.AppendRow(sheet string, fields map[string]string) error` and `client.FetchRows(sheet string) ([]map[string]string, error)` from Task 2.
- Produces:
  - `func DB2Sheet(ctx context.Context, db *sql.DB, client *sheets.Client, site Site) (DB2SheetResult, error)`
  - `func Sheet2DB(ctx context.Context, db *sql.DB, client *sheets.Client, site Site) (Sheet2DBResult, error)`
  - CLI flag `--site` with values `bali`, `japan`, `all` (default `all`)

- [ ] **Step 1: Rewrite `db2sheet.go`**

Replace the entire contents of `internal/sync/db2sheet.go`:

```go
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
```

- [ ] **Step 2: Rewrite `sheet2db.go`**

Replace the entire contents of `internal/sync/sheet2db.go`:

```go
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
```

- [ ] **Step 3: Delete the superseded column definitions**

```bash
git rm internal/sync/columns.go
```

`ColumnKeys` is now `Bali.ColumnKeys` and `RsvpDataKeys` is now the `Site.RsvpDataKeys()` method.

- [ ] **Step 4: Rewrite `main.go`**

Replace the entire contents of `main.go`:

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"papeworks/miandju-sync/internal/config"
	"papeworks/miandju-sync/internal/db"
	"papeworks/miandju-sync/internal/sheets"
	"papeworks/miandju-sync/internal/sync"
)

// RSVP Google Sheets sync CLI. See CLAUDE.md for architecture and invariants,
// AGENTS.md for sheet layouts and the webhook contract, README.md for setup.
//
// Usage:
//
//	go run . --config /path/to/config.env --direction db2sheet
//	go run . --config /path/to/config.env --direction sheet2db --site japan
//
// Exit codes: 0 success, 1 a site failed to sync, 2 bad usage.
func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "path to .env config file (required)")
	direction := flag.String("direction", "", "sync direction: db2sheet or sheet2db (required)")
	siteName := flag.String("site", "all", "site to sync: "+sync.SiteKeysHelp())
	flag.Parse()

	if *configPath == "" {
		log.Print("missing required --config flag")
		return 2
	}
	if *direction != "db2sheet" && *direction != "sheet2db" {
		log.Print("missing or invalid --direction flag (must be db2sheet or sheet2db)")
		return 2
	}
	targets, err := sync.Lookup(*siteName)
	if err != nil {
		log.Printf("invalid --site flag: %v", err)
		return 2
	}

	cfg, err := config.LoadFromFile(*configPath)
	if err != nil {
		log.Printf("load config: %v", err)
		return 1
	}

	database, err := db.Open(cfg)
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer database.Close()

	client := sheets.NewClient(cfg.GoogleSheetsWebhookURL, cfg.GoogleSheetsSecret)
	ctx := context.Background()

	// One site's failure must neither stop the others nor hide their results.
	// This runs on a schedule, so partial success stays visible on stdout while
	// the exit code still reports that something went wrong.
	failed := false
	for _, site := range targets {
		switch *direction {
		case "db2sheet":
			result, err := sync.DB2Sheet(ctx, database, client, site)
			if err != nil {
				log.Printf("db2sheet %s: %v", site.Key, err)
				failed = true
				continue
			}
			fmt.Fprintf(os.Stdout, "db2sheet %s complete: synced=%d failed=%d\n",
				site.Key, result.Synced, result.Failed)
			if result.Failed > 0 {
				failed = true
			}
		case "sheet2db":
			result, err := sync.Sheet2DB(ctx, database, client, site)
			if err != nil {
				log.Printf("sheet2db %s: %v", site.Key, err)
				failed = true
				continue
			}
			fmt.Fprintf(os.Stdout, "sheet2db %s complete: inserted=%d skipped_existing=%d skipped_no_transaction_id=%d failed=%d\n",
				site.Key, result.Inserted, result.SkippedExisting, result.SkippedNoTxID, result.Failed)
			if result.Failed > 0 {
				failed = true
			}
		}
	}

	if failed {
		return 1
	}
	return 0
}
```

- [ ] **Step 5: Run the full test suite**

Run: `go test ./... && gofmt -l main.go internal/sheets/ internal/sync/ && go build ./... && go vet ./... && echo "all clear"`

Expected: `ok` for `internal/sheets` and `internal/sync`, `no test files` for the rest, then `all clear`. Only `internal/config/config.go` should remain unformatted repo-wide, and this change does not touch it.

- [ ] **Step 6: Verify the flags behave**

Run: `go run . --config /nonexistent --direction db2sheet --site paris; echo "exit=$?"`

Expected: `invalid --site flag: unknown site "paris" (want bali, japan or all)` and `exit=2`. The site check runs before the config is read, so the nonexistent path is never reached.

Run: `go run . --config /nonexistent --direction sideways; echo "exit=$?"`

Expected: `missing or invalid --direction flag (must be db2sheet or sheet2db)` and `exit=2`.

- [ ] **Step 7: Verify the help text**

Run: `go run . --help 2>&1 | grep -A1 '\-site'`

Expected: shows `-site string` and `site to sync: bali, japan or all (default "all")`.

- [ ] **Step 8: Verify the site-name containment rule**

Run:

```bash
grep -rniE '\b(bali|japan)\b' \
  main.go internal/sheets internal/config internal/db \
  internal/sync/db2sheet.go internal/sync/sheet2db.go \
  --include='*.go' | grep -v '_test.go'
```

Expected: no output. Site names belong only in `internal/sync/site.go`.

- [ ] **Step 9: Commit**

```bash
git add -A main.go internal/sync/
git commit -m "feat: sync both Bali and Japan in one run

DB2Sheet and Sheet2DB now take a Site, which carries the table name, the
webhook sheet key and the column order. A new --site flag selects one site
or all; each site's result is reported separately and one site's failure
neither stops nor hides the other."
```

---

## Task 4: Apps Script multi-sheet routing

No test framework exists for Apps Script, so this task is verified by a syntax check plus a manual deployment exercise. Do not skip the manual steps — this is the half of the system that touches live wedding data.

**Files:**
- Modify: `google-scripts/rsvp.gs` (whole file)

**Interfaces:**
- Consumes: the `sheet` values `"bali"` and `"japan"` sent by `sheets.Client` from Task 2, and the column orders defined in Task 1.
- Produces: `GET ?secret=&sheet=` → `{"ok":true,"rows":[...]}`; `POST {"secret","sheet",...}` → `{"ok":true}`; `{"ok":false,"error":"Unknown sheet"}` for a missing or unrecognised `sheet`.

- [ ] **Step 1: Rewrite `google-scripts/rsvp.gs`**

Replace the entire contents:

```javascript
/**
 * Google Apps Script — paste into Extensions → Apps Script on the RSVP spreadsheet.
 *
 * One deployment serves both wedding sites. The spreadsheet holds two tabs, "Bali"
 * and "Japan", and every request names which one it wants with a "sheet" parameter
 * whose value is a key of SHEETS below. There is deliberately no default: an
 * out-of-date client fails loudly instead of writing one site's rows into the
 * other site's tab.
 *
 * Setup (one-time):
 * 1. Tab "Bali":  row 1 = headers A–W (W = Transaction ID), row 2 blank, data from row 3.
 * 2. Tab "Japan": row 1 = headers A–G (G = Transaction ID), row 2 blank, data from row 3.
 * 3. Paste this file into the Apps Script editor.
 * 4. Project Settings → Script properties → add GOOGLE_SHEETS_SECRET.
 * 5. Deploy → New deployment → Web app (Execute as: Me, Who has access: Anyone).
 * 6. Copy the web app URL → GOOGLE_SHEETS_WEBHOOK_URL in miandju-sync config.
 *
 * Redeploying after an edit: Deploy → Manage deployments → edit the existing
 * deployment → New version. That keeps the URL stable.
 *
 * Phone numbers are written as plain text on each append so leading zeros survive
 * (e.g. 0811231234). The phone column differs per sheet — F on Bali, E on Japan —
 * so it is derived from columnKeys rather than hardcoded.
 *
 * columnKeys must stay in step with internal/sync/site.go in miandju-sync.
 */

var DATA_START_ROW = 3;

var SHEETS = {
  bali: {
    name: "Bali",
    columnKeys: [
      "submitted_at",
      "rsvp_token",
      "guest_count",
      "guest_1_name",
      "guest_2_name",
      "phone",
      "hotel",
      "other_hotel",
      "unable_to_attend",
      "welcome_dinner",
      "shuttle_welcome_dinner",
      "panggih_manten",
      "shuttle_panggih_manten",
      "vow_exchange",
      "shuttle_vow_exchange",
      "dinner_reception",
      "shuttle_dinner_reception",
      "bringing_kids",
      "kids_ages",
      "guest_1_main_course",
      "guest_2_main_course",
      "dietary_restrictions",
      "transaction_id",
    ],
  },
  japan: {
    name: "Japan",
    columnKeys: [
      "submitted_at",
      "guest_count",
      "guest_1_name",
      "guest_2_name",
      "phone",
      "attending",
      "transaction_id",
    ],
  },
};

function jsonResponse(payload) {
  var output = ContentService.createTextOutput(JSON.stringify(payload));
  output.setMimeType(ContentService.MimeType.JSON);
  return output;
}

function validateSecret(secret) {
  var expectedSecret = PropertiesService.getScriptProperties().getProperty(
    "GOOGLE_SHEETS_SECRET",
  );
  if (!expectedSecret || secret !== expectedSecret) {
    return false;
  }
  return true;
}

/**
 * Resolves the "sheet" request parameter to its config, or null when the key is
 * missing or unrecognised. No default on purpose — see the file header.
 */
function getSheetConfig(key) {
  if (!key) {
    return null;
  }
  if (!Object.prototype.hasOwnProperty.call(SHEETS, key)) {
    return null;
  }
  return SHEETS[key];
}

function getDataSheet(config) {
  return SpreadsheetApp.getActiveSpreadsheet().getSheetByName(config.name);
}

/** 1-based index of the phone column for this sheet, or 0 if it has none. */
function phoneColumn(config) {
  return config.columnKeys.indexOf("phone") + 1;
}

function rowToObject(config, rowValues) {
  var obj = {};
  for (var i = 0; i < config.columnKeys.length; i++) {
    var value = rowValues[i];
    obj[config.columnKeys[i]] = value === undefined || value === null ? "" : String(value);
  }
  return obj;
}

function doGet(e) {
  try {
    var params = e && e.parameter ? e.parameter : {};
    if (!validateSecret(params.secret)) {
      return jsonResponse({ ok: false, error: "Unauthorized" });
    }

    var config = getSheetConfig(params.sheet);
    if (!config) {
      return jsonResponse({ ok: false, error: "Unknown sheet" });
    }

    var sheet = getDataSheet(config);
    if (!sheet) {
      return jsonResponse({ ok: false, error: "Sheet not found: " + config.name });
    }

    var lastRow = sheet.getLastRow();
    if (lastRow < DATA_START_ROW) {
      return jsonResponse({ ok: true, rows: [] });
    }

    var numRows = lastRow - DATA_START_ROW + 1;
    var values = sheet
      .getRange(DATA_START_ROW, 1, numRows, config.columnKeys.length)
      .getValues();
    var rows = values.map(function (rowValues) {
      return rowToObject(config, rowValues);
    });

    return jsonResponse({ ok: true, rows: rows });
  } catch (err) {
    return jsonResponse({
      ok: false,
      error: err && err.message ? err.message : "Server error",
    });
  }
}

function doPost(e) {
  try {
    if (!e || !e.postData || !e.postData.contents) {
      return jsonResponse({ ok: false, error: "Missing body" });
    }

    var body = JSON.parse(e.postData.contents);
    if (!validateSecret(body.secret)) {
      return jsonResponse({ ok: false, error: "Unauthorized" });
    }

    var config = getSheetConfig(body.sheet);
    if (!config) {
      return jsonResponse({ ok: false, error: "Unknown sheet" });
    }

    var row = config.columnKeys.map(function (key) {
      var value = body[key];
      if (value === undefined || value === null) {
        return "";
      }
      return String(value);
    });

    var sheet = getDataSheet(config);
    if (!sheet) {
      return jsonResponse({ ok: false, error: "Sheet not found: " + config.name });
    }

    var lastRow = sheet.getLastRow();
    var targetRow = Math.max(lastRow + 1, DATA_START_ROW);

    var phoneCol = phoneColumn(config);
    if (phoneCol > 0) {
      sheet.getRange(targetRow, phoneCol).setNumberFormat("@");
    }
    sheet.getRange(targetRow, 1, 1, config.columnKeys.length).setValues([row]);

    return jsonResponse({ ok: true });
  } catch (err) {
    return jsonResponse({
      ok: false,
      error: err && err.message ? err.message : "Server error",
    });
  }
}
```

- [ ] **Step 2: Syntax-check the script**

Run:

```bash
cp google-scripts/rsvp.gs /tmp/rsvp-check.js && node --check /tmp/rsvp-check.js && echo "syntax OK"
```

Expected: `syntax OK`. If `node` is unavailable, skip this step and rely on the Apps Script editor reporting errors on save.

- [ ] **Step 3: Verify the column lists match the Go definitions**

Run:

```bash
grep -o '"[a-z0-9_]*"' google-scripts/rsvp.gs | grep -c 'transaction_id'
```

Expected: `2` — once in each sheet's `columnKeys`. Then read `internal/sync/site.go` and `google-scripts/rsvp.gs` side by side and confirm the two Bali lists and the two Japan lists are identical in content and order. A mismatch silently shifts every column.

- [ ] **Step 4: Commit**

```bash
git add google-scripts/rsvp.gs
git commit -m "feat(script): route webhook requests to the Bali or Japan tab"
```

- [ ] **Step 5: Prepare the spreadsheet (manual, in the browser)**

1. Rename the existing tab `Sheet1` → `Bali`.
2. Add a new tab named `Japan`.
3. In `Japan` row 1, enter headers A–G: `Submitted At`, `Guest Count`, `Guest 1 Name`, `Guest 2 Name`, `Phone`, `Attending`, `Transaction ID`.
4. Leave `Japan` row 2 blank.

- [ ] **Step 6: Deploy the script (manual, in the browser)**

1. Extensions → Apps Script, paste the new `rsvp.gs`, save.
2. Deploy → Manage deployments → pencil icon on the existing deployment → Version: **New version** → Deploy.
3. Confirm the web app URL is unchanged.

- [ ] **Step 7: Verify both directions end to end**

With a real `config.env`:

```bash
go run . --config /path/to/config.env --direction db2sheet --site japan
go run . --config /path/to/config.env --direction db2sheet --site bali
go run . --config /path/to/config.env --direction db2sheet
```

Expected: rows land in the correct tabs, phone values keep their leading zeros, and the third invocation reports both sites on separate lines.

Then verify the missing-parameter guard by requesting the web app URL without a `sheet` parameter:

```bash
curl -sL "https://script.google.com/macros/s/.../exec?secret=YOUR_SECRET"
```

Expected: `{"ok":false,"error":"Unknown sheet"}`.

---

## Task 5: Documentation

Mirrors the convention in the sibling `miandju-api` repo: `CLAUDE.md` for shape and invariants, `AGENTS.md` for reference tables, `README.md` for humans setting the thing up.

**Files:**
- Create: `CLAUDE.md`
- Create: `AGENTS.md`
- Modify: `README.md`

**Interfaces:**
- Consumes: everything built in Tasks 1–4. No code depends on this task.
- Produces: nothing consumed by code.

- [ ] **Step 1: Write `CLAUDE.md`**

Create `CLAUDE.md`:

````markdown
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
````

- [ ] **Step 2: Write `AGENTS.md`**

Create `AGENTS.md`:

````markdown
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

### `sheet2db`

1. Fetches every data row from the site's sheet tab
2. Skips rows with no `transaction_id`
3. Skips rows whose `transaction_id` already exists in the table
4. Inserts the rest with `is_synced = 1`, `created_at` parsed from `submitted_at`

Backfill and one-time migration. Safe to re-run — that is what `transaction_id` buys.

## Deployment

Order matters, and steps 3–4 are a breaking pair:

1. Rename the tab `Sheet1` → `Bali` (first time only).
2. Create the `Japan` tab: headers A–G in row 1, row 2 blank.
3. Apps Script → Deploy → Manage deployments → edit the existing deployment → New
   version. This keeps the URL stable.
4. Ship the new binary.

Docker build and run are in [README.md](./README.md).
````

- [ ] **Step 3: Update `README.md`**

Make these edits to the existing `README.md`:

1. Replace the opening two paragraphs (through the `API:` line) with:

```markdown
CLI tool that syncs wedding RSVP data between MySQL and Google Sheets for two sites,
Bali and Japan.

API: [miandju-api.papeworks.com](https://github.com/papeworks/miandju-api.papeworks.com)
writes RSVPs to the `bali_rsvp` and `japan_rsvp` tables with `is_synced = 0`. This tool
pushes those rows to the matching sheet tab (`db2sheet`) or imports existing sheet rows
into the database (`sheet2db`). One run covers both sites unless you narrow it with
`--site`.

- **[CLAUDE.md](./CLAUDE.md)** — architecture and invariants
- **[AGENTS.md](./AGENTS.md)** — sheet layouts, webhook contract, CLI reference
```

2. In **Requirements**, replace the `bali_rsvp` bullet with:

```markdown
- MySQL with the `bali_rsvp` and `japan_rsvp` tables (see [miandju-api AGENTS.md](https://github.com/papeworks/miandju-api.papeworks.com/blob/main/AGENTS.md))
- One Google Sheet with two tabs, `Bali` and `Japan`, and the Apps Script web app deployed (see [Google Sheets setup](#google-sheets-setup))
```

3. In **Run**, add after the two existing examples:

````markdown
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
````

4. Replace the **Output** section's two code blocks with:

````markdown
One line per site:

```
db2sheet bali complete: synced=3 failed=0
db2sheet japan complete: synced=1 failed=0
```

```
sheet2db bali complete: inserted=5 skipped_existing=2 skipped_no_transaction_id=1 failed=0
sheet2db japan complete: inserted=0 skipped_existing=4 skipped_no_transaction_id=0 failed=0
```
````

5. Replace the **Sheet layout** and **Column order** subsections with a pointer plus the Japan layout:

```markdown
### Sheet layout

One spreadsheet, two tabs named `Bali` and `Japan`. Both use row 1 for headers, leave
row 2 blank, and hold data from row 3 down.

| Tab | Columns |
|-----|---------|
| `Bali` | A–W, `transaction_id` in W |
| `Japan` | A–G: Submitted At, Guest Count, Guest 1 Name, Guest 2 Name, Phone, Attending, Transaction ID |

Full column-to-key tables for both tabs are in [AGENTS.md](./AGENTS.md#sheet-layout).
```

6. In **Apps Script deployment**, replace the method table with:

| Method | Purpose |
|--------|---------|
| `GET ?secret=...&sheet=bali\|japan` | Returns that tab's data rows as JSON (`sheet2db`) |
| `POST` with JSON body incl. `sheet` | Appends one row to that tab (`db2sheet`) |

and replace the trailing phone sentence with:

```markdown
`sheet` is required — a missing or unrecognised value returns
`{"ok":false,"error":"Unknown sheet"}` rather than defaulting to a tab.

Phone numbers are written as plain text so leading zeros are preserved. The phone
column differs per tab (F on Bali, E on Japan) and is derived from the column list.
```

7. In **Project layout**, replace the tree with:

```
├── README.md
├── CLAUDE.md            # architecture and invariants
├── AGENTS.md            # sheet layouts, webhook contract, CLI reference
├── main.go
├── Dockerfile
├── bin/build.sh
├── google-scripts/
│   └── rsvp.gs          # Google Apps Script web app, both tabs
└── internal/
    ├── config/          # .env loader
    ├── db/              # MySQL connection
    ├── sheets/          # Webhook HTTP client
    └── sync/            # site definitions, db2sheet and sheet2db logic
```

- [ ] **Step 4: Verify the docs are consistent with the code**

Run:

```bash
grep -c 'attending' CLAUDE.md AGENTS.md internal/sync/site.go google-scripts/rsvp.gs
```

Expected: a non-zero count for each of the four files. Then confirm no document still
claims a single site:

```bash
grep -rn 'Sheet1' README.md CLAUDE.md AGENTS.md google-scripts/rsvp.gs
```

Expected: the deployment step in `AGENTS.md` that says to rename `Sheet1` → `Bali`,
and nothing else. `README.md` should have zero mentions — edit item 5 replaced the
subsection that held its only one. No mention at all in `CLAUDE.md` or `rsvp.gs`.

- [ ] **Step 5: Final full check**

Run: `go test ./... && gofmt -l main.go internal/ && go build ./... && go vet ./... && echo "all clear"`

Expected: tests pass, then `internal/config/config.go` (pre-existing, untouched by this change — see Global Constraints), then `all clear`.

- [ ] **Step 6: Commit**

```bash
git add CLAUDE.md AGENTS.md README.md
git commit -m "docs: document the two-site sync, invariants and webhook contract"
```

---

## Notes for the executor

- **Tasks 1–3 are strictly ordered.** Each leaves the tree compiling and green; do not
  reorder them or the intermediate states break.
- **Task 4's manual steps touch live wedding data.** Steps 5–7 happen in a browser and
  against a real database. If you are an agent without that access, stop after Step 4
  and hand the remaining steps back with the exact instructions above.
- **Task 5 depends on nothing** and could be done at any point, but reads better last
  when the code it describes exists.
- The transitional `Bali.Key` hardcoding introduced in Task 2, Step 4 is removed in
  Task 3, Steps 1–2. If you finish Task 2 and stop, that is a working single-site tool,
  not a broken one — but the site-containment grep in Task 3, Step 8 will fail until
  Task 3 lands.
