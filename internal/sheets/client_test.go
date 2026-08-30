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
