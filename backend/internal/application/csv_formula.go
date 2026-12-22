package application

import "strings"

// A spreadsheet evaluates a cell starting with one of these as a formula.
const formulaTriggers = "=+-@\t\r"

// needsFormulaGuard also matches an already quoted trigger, so that removing
// one quote on the way back in always restores the original text.
func needsFormulaGuard(value string) bool {
	rest := strings.TrimLeft(value, "'")
	return rest != "" && strings.IndexByte(formulaTriggers, rest[0]) >= 0
}

// guardFormulaCell neutralises user text written into an exported CSV.
func guardFormulaCell(value string) string {
	if needsFormulaGuard(value) {
		return "'" + value
	}
	return value
}

// unguardFormulaCell reverses guardFormulaCell when a CSV is imported.
func unguardFormulaCell(value string) string {
	if strings.HasPrefix(value, "'") && needsFormulaGuard(value[1:]) {
		return value[1:]
	}
	return value
}
