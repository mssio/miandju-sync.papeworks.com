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
