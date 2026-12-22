package application

import (
	"math"
	"math/big"
	"regexp"
	"strings"
	"time"

	"subflow/internal/domain"
)

// decimalPattern allows commas only as well-formed thousands separators, so a
// decimal comma such as "12,50" is refused instead of read as 1,250.
var decimalPattern = regexp.MustCompile(`^([1-9][0-9]{0,2}(,[0-9]{3})+|[0-9]+)(\.[0-9]*)?$`)

var importDateLayouts = []string{"2006-01-02", "2006/1/2", "2006-1-2"}

// parseImportDate returns noon in the group's timezone, so the calendar day
// survives conversion between timezones.
func parseImportDate(value string, location *time.Location) (time.Time, bool) {
	for _, layout := range importDateLayouts {
		if day, err := time.ParseInLocation(layout, value, location); err == nil {
			return time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, location).UTC(), true
		}
	}
	return time.Time{}, false
}

// parseDecimal converts a plain decimal such as "1,234.50" into an integer
// scaled by 10^digits. More precision than that is an error, never rounded.
func parseDecimal(value string, digits int) (int64, bool) {
	if !decimalPattern.MatchString(value) {
		return 0, false
	}
	value = strings.ReplaceAll(value, ",", "")
	whole, fraction, _ := strings.Cut(value, ".")
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > digits {
		return 0, false
	}
	text := whole + fraction + strings.Repeat("0", digits-len(fraction))
	number, ok := new(big.Int).SetString(text, 10)
	if !ok || !number.IsInt64() || number.Int64() > math.MaxInt64/100 {
		return 0, false
	}
	return number.Int64(), true
}

// amountDigits says how many decimals a row's amounts are written with. A file
// without rate columns is read with the old divide-by-100 scaling only when the
// value has exactly that form and ends in .00; other two-decimal values could
// mean either amount, so they are refused.
func amountDigits(row importRow, digits int) (textDigits int, warning, problem string) {
	if !row.noRateColumns || digits == 2 {
		return digits, "", ""
	}
	_, fraction, _ := strings.Cut(row.amount, ".")
	switch {
	case len(fraction) != 2:
		return digits, "", ""
	case fraction == "00":
		return 2, "old_export_amount", ""
	}
	return digits, "", "ambiguous_old_amount"
}

func parseSplitMode(value string, fallback domain.SplitMode) (domain.SplitMode, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		if fallback == "" {
			return domain.SplitEqual, true
		}
		return parseSplitMode(string(fallback), domain.SplitEqual)
	case "equal", "均分", "平均":
		return domain.SplitEqual, true
	case "amount", "金額":
		return domain.SplitAmount, true
	case "percentage", "百分比":
		return domain.SplitPercentage, true
	case "shares", "份數":
		return domain.SplitShares, true
	}
	return "", false
}

// importPart is one participant and, outside equal mode, their figure.
type importPart struct{ name, value string }

// parseParticipants reads "Alice; Bob" or "Alice:60; Bob:40".
func parseParticipants(value string, mode domain.SplitMode) ([]importPart, bool) {
	var parts []importPart
	for _, item := range strings.FieldsFunc(value, func(r rune) bool { return r == ';' || r == '；' }) {
		part := importPart{name: strings.TrimSpace(item)}
		if part.name == "" {
			continue
		}
		if mode != domain.SplitEqual {
			// A name may itself contain a colon, so split at the last one.
			at := strings.LastIndex(part.name, ":")
			if at < 0 {
				return nil, false
			}
			part.name, part.value = strings.TrimSpace(part.name[:at]), strings.TrimSpace(part.name[at+1:])
			if part.name == "" {
				return nil, false
			}
		}
		parts = append(parts, part)
	}
	return parts, true
}

// splitFigure fills the split field that the mode allocates from.
func splitFigure(split *domain.ExpenseSplit, mode domain.SplitMode, value string, digits int) bool {
	var number int64
	var ok bool
	switch mode {
	case domain.SplitEqual:
		return true
	case domain.SplitAmount:
		split.AmountMinor, ok = parseDecimal(value, digits)
		return ok
	case domain.SplitPercentage:
		number, ok = parseDecimal(strings.TrimSuffix(value, "%"), 2)
		ok = ok && number <= 10_000
		split.PercentageBasisPoints = int(number)
	case domain.SplitShares:
		number, ok = parseDecimal(value, 0)
		ok = ok && number <= domain.MaxSplitShares
		split.Shares = int(number)
	}
	return ok
}
