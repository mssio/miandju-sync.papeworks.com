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
