package application

import (
	"testing"

	"subflow/internal/domain"
)

func TestFormatAmountUsesCurrencyDigits(t *testing.T) {
	cases := []struct {
		minor    int64
		currency domain.Currency
		want     string
	}{
		{12000, domain.CurrencyTWD, "120.00"},
		{5, domain.CurrencyUSD, "0.05"},
		{1000, "JPY", "1000"},
		{1234, "KWD", "1.234"},
		{-250, domain.CurrencyUSD, "-2.50"},
	}
	for _, c := range cases {
		if got := formatAmount(c.minor, c.currency); got != c.want {
			t.Errorf("formatAmount(%d, %s) = %q, want %q", c.minor, c.currency, got, c.want)
		}
	}
}

func TestFormulaGuardRoundTrips(t *testing.T) {
	for _, value := range []string{"", "Lunch", "=1+1", "+886", "-5 refund", "@cmd", "\ttab", "'=quoted", "''-x", "'plain", "a=b"} {
		guarded := guardFormulaCell(value)
		if guarded != "" {
			switch guarded[0] {
			case '=', '+', '-', '@', '\t', '\r':
				t.Errorf("guardFormulaCell(%q) = %q still starts a formula", value, guarded)
			}
		}
		if got := unguardFormulaCell(guarded); got != value {
			t.Errorf("round trip of %q gave %q (guarded %q)", value, got, guarded)
		}
	}
}
