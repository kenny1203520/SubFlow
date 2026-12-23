package application

import (
	"math"
	"math/big"
	"regexp"
	"strings"

	"subflow/internal/domain"
)

var chatAmountPattern = regexp.MustCompile(`^([1-9][0-9]{0,2}(,[0-9]{3})+|[0-9]+)(\.[0-9]+)?$`)

// ParseAmount reads an amount typed in a chat into minor units. It accepts
// "1234.5" and "1,234.50"; a comma that is not a thousands separator, or more
// decimals than the currency has, is refused and never rounded.
func ParseAmount(text string, currency domain.Currency) (int64, error) {
	digits, err := domain.CurrencyDigits(currency)
	if err != nil || len(text) > 24 || !chatAmountPattern.MatchString(text) {
		return 0, domain.ErrInvalid
	}
	whole, fraction, _ := strings.Cut(strings.ReplaceAll(text, ",", ""), ".")
	if len(fraction) > digits {
		return 0, domain.ErrInvalid
	}
	number, ok := new(big.Int).SetString(whole+fraction+strings.Repeat("0", digits-len(fraction)), 10)
	if !ok || !number.IsInt64() || number.Int64() <= 0 || number.Int64() > math.MaxInt64/100 {
		return 0, domain.ErrInvalid
	}
	return number.Int64(), nil
}

// FormatAmount writes minor units with the currency's decimals.
func FormatAmount(minor int64, currency domain.Currency) string {
	return formatAmount(minor, currency)
}
