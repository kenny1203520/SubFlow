package application

import (
	"slices"
	"strings"

	"subflow/internal/domain"
)

const (
	ImportPresetSubFlow = "subflow"
	ImportPresetGeneric = "generic"

	importKindExpense    = "expense"
	importKindSettlement = "settlement"
)

// ImportFields are the columns a generic file can be mapped to. Date, title
// and amount are required.
var ImportFields = []string{"date", "title", "amount", "currency", "payer", "participants", "splitMode", "exchangeRate", "category", "notes"}

var requiredImportFields = []string{"date", "title", "amount"}

// importRow is one file row in the preset-independent form, still as text.
type importRow struct {
	line    int
	kind    string
	skipped string // why the row is not imported at all

	date, title, amount, currency string
	rate, rateBase                string
	category                      string
	payer, receiver               string
	splitMode                     domain.SplitMode
	splitModeCell                 string // as written in the file
	participants                  string
	notes                         string
	// noRateColumns marks a SubFlow file without the exchange rate columns.
	// Exports that old wrote minor units divided by 100 whatever the currency,
	// but so may a current file whose empty columns were deleted.
	noRateColumns bool
}

type importSheet struct {
	preset  string
	headers []string
	rows    []importRow
	// needsMapping is set when required columns are still unassigned.
	needsMapping bool
}

// importPreset is the strategy that reads one source's column layout.
type importPreset interface {
	// recognises reports whether the file looks like this source's export.
	recognises(records []csvRecord) bool
	read(records []csvRecord, options ImportOptions) (importSheet, error)
}

var importPresets = map[string]importPreset{
	ImportPresetSubFlow: subflowPreset{},
	ImportPresetGeneric: genericPreset{},
}

func readImportSheet(records []csvRecord, options ImportOptions) (importSheet, error) {
	name := options.Preset
	if name == "" {
		name = ImportPresetGeneric
		if importPresets[ImportPresetSubFlow].recognises(records) {
			name = ImportPresetSubFlow
		}
	}
	preset, ok := importPresets[name]
	if !ok {
		return importSheet{}, importError("unknown_preset")
	}
	sheet, err := preset.read(records, options)
	if err != nil {
		return importSheet{}, err
	}
	sheet.preset = name
	if len(sheet.rows) == 0 && !sheet.needsMapping {
		return importSheet{}, importError("no_rows")
	}
	if len(sheet.rows) > MaxImportRows {
		return importSheet{}, importError("too_many_rows")
	}
	return sheet, nil
}

func columnIndexes(headers []string) map[string]int {
	indexes := make(map[string]int, len(headers))
	for i, header := range headers {
		if _, ok := indexes[header]; !ok && header != "" {
			indexes[header] = i
		}
	}
	return indexes
}

// cellReader returns the text of a named column, or "" when the file or the
// record has no such column.
func cellReader(record csvRecord, columns map[string]int) func(string) string {
	return func(column string) string {
		if i, ok := columns[column]; ok && i < len(record.cells) {
			return record.cells[i]
		}
		return ""
	}
}

// genericPreset reads any CSV whose first record names its columns, using the
// column assignment the user chose.
type genericPreset struct{}

func (genericPreset) recognises([]csvRecord) bool { return true }

func (genericPreset) read(records []csvRecord, options ImportOptions) (importSheet, error) {
	sheet := importSheet{headers: records[0].cells}
	columns := columnIndexes(sheet.headers)
	mapped := make(map[string]int, len(ImportFields))
	for field, header := range options.Mapping {
		if header == "" {
			continue
		}
		index, ok := columns[header]
		if !ok || !slices.Contains(ImportFields, field) {
			return importSheet{}, importError("invalid_mapping")
		}
		mapped[field] = index
	}
	for _, field := range requiredImportFields {
		if _, ok := mapped[field]; !ok {
			sheet.needsMapping = true
			return sheet, nil
		}
	}
	for _, record := range records[1:] {
		cell := cellReader(record, mapped)
		row := importRow{
			line: record.line, kind: importKindExpense,
			date: cell("date"), title: cell("title"), amount: cell("amount"), currency: cell("currency"),
			rate: cell("exchangeRate"), category: cell("category"), payer: cell("payer"),
			participants: cell("participants"), notes: cell("notes"), splitModeCell: cell("splitMode"),
		}
		var ok bool
		if row.splitMode, ok = parseSplitMode(row.splitModeCell, options.DefaultSplitMode); !ok {
			row.splitMode = "invalid"
		}
		sheet.rows = append(sheet.rows, row)
	}
	return sheet, nil
}

// subflowPreset reads the CSV written by ExportLedger in either language.
type subflowPreset struct{}

// The export's header is its second record, after the timezone note.
func (subflowPreset) header(records []csvRecord) (int, exportMessages, bool) {
	for i := 0; i < len(records) && i < 2; i++ {
		for _, locale := range []string{domain.LocaleZhTW, domain.LocaleEN} {
			msgs := exportMessagesFor(locale)
			// Older exports lack the exchange rate columns.
			required := msgs.headers[:exportColumnNotes+1]
			if len(records[i].cells) >= len(required) && slices.Equal(records[i].cells[:len(required)], required) {
				return i, msgs, true
			}
		}
	}
	return 0, exportMessages{}, false
}

func (p subflowPreset) recognises(records []csvRecord) bool {
	_, _, ok := p.header(records)
	return ok
}

func (p subflowPreset) read(records []csvRecord, _ ImportOptions) (importSheet, error) {
	index, msgs, ok := p.header(records)
	if !ok {
		return importSheet{}, importError("missing_header")
	}
	sheet := importSheet{headers: records[index].cells}
	columns := columnIndexes(sheet.headers)
	_, hasRate := columns[msgs.headers[exportColumnRate]]
	for _, record := range records[index+1:] {
		cell := cellReader(record, columns)
		row := importRow{
			line: record.line, noRateColumns: !hasRate,
			date: cell(msgs.headers[exportColumnDate]), title: cell(msgs.headers[exportColumnName]),
			amount: cell(msgs.headers[exportColumnAmount]), currency: cell(msgs.headers[exportColumnCurrency]),
			category: cell(msgs.headers[exportColumnCategory]), notes: cell(msgs.headers[exportColumnNotes]),
			rate: cell(msgs.headers[exportColumnRate]), rateBase: cell(msgs.headers[exportColumnRateBase]),
		}
		if row.category == msgs.uncategorized {
			row.category = ""
		}
		party := cell(msgs.headers[exportColumnParty])
		switch cell(msgs.headers[exportColumnType]) {
		case msgs.typeExpense:
			row.kind, row.payer = importKindExpense, party
			row.participants = cell(msgs.headers[exportColumnSplit])
			// The export records each participant's amount, not the mode.
			row.splitMode = domain.SplitAmount
		case msgs.typeSettlement:
			row.kind = importKindSettlement
			row.payer, row.receiver, _ = strings.Cut(party, settlementArrow)
		case msgs.typeIncome, msgs.typeForecastIncome:
			row.skipped = "income_not_supported"
		case msgs.typeSubscription:
			row.skipped = "subscription_not_supported"
		default:
			row.skipped = "unknown_type"
		}
		sheet.rows = append(sheet.rows, row)
	}
	return sheet, nil
}
