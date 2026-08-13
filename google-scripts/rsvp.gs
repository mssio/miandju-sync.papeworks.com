/**
 * Google Apps Script — paste into Extensions → Apps Script on your RSVP sheet.
 *
 * Setup (one-time):
 * 1. Row 1: column headers (see shared column order below). Row 2: leave blank.
 * 2. Paste this file into the Apps Script editor.
 * 3. Project Settings → Script properties → add GOOGLE_SHEETS_SECRET (same value as Convex).
 * 4. Deploy → New deployment → Web app (Execute as: Me, Who has access: Anyone).
 * 5. Copy the web app URL → Convex GOOGLE_SHEETS_WEBHOOK_URL.
 *
 * Phone numbers (column F) are formatted as plain text on each append so leading
 * zeros are preserved (e.g. 0811231234). Manual pre-formatting in the sheet is optional.
 */

var DATA_START_ROW = 3;
var SHEET_NAME = "Sheet1";

var COLUMN_KEYS = [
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
];

var PHONE_COLUMN = COLUMN_KEYS.indexOf("phone") + 1;

function jsonResponse(payload, statusCode) {
  var output = ContentService.createTextOutput(JSON.stringify(payload));
  output.setMimeType(ContentService.MimeType.JSON);
  if (statusCode) {
    // Apps Script web apps cannot set HTTP status codes; encode in body for Convex.
    return output;
  }
  return output;
}

function doPost(e) {
  try {
    if (!e || !e.postData || !e.postData.contents) {
      return jsonResponse({ ok: false, error: "Missing body" });
    }

    var body = JSON.parse(e.postData.contents);
    var expectedSecret = PropertiesService.getScriptProperties().getProperty(
      "GOOGLE_SHEETS_SECRET",
    );

    if (!expectedSecret || body.secret !== expectedSecret) {
      return jsonResponse({ ok: false, error: "Unauthorized" });
    }

    var row = COLUMN_KEYS.map(function (key) {
      var value = body[key];
      if (value === undefined || value === null) {
        return "";
      }
      return String(value);
    });

    var sheet = SpreadsheetApp.getActiveSpreadsheet().getSheetByName(SHEET_NAME);
    if (!sheet) {
      return jsonResponse({ ok: false, error: "Sheet not found" });
    }

    var lastRow = sheet.getLastRow();
    var targetRow = Math.max(lastRow + 1, DATA_START_ROW);
    sheet.getRange(targetRow, PHONE_COLUMN).setNumberFormat("@");
    sheet.getRange(targetRow, 1, 1, COLUMN_KEYS.length).setValues([row]);

    return jsonResponse({ ok: true });
  } catch (err) {
    return jsonResponse({
      ok: false,
      error: err && err.message ? err.message : "Server error",
    });
  }
}
