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
