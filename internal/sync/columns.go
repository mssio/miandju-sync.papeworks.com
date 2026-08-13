package sync

// ColumnKeys defines the Google Sheet column order (A–W, data starts at row 3).
var ColumnKeys = []string{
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
}

// RsvpDataKeys are the fields stored in the rsvp_data JSON column (excludes transaction_id).
var RsvpDataKeys = ColumnKeys[:len(ColumnKeys)-1]
