package domain

import (
	"errors"
	"math"
	"testing"
)

func shareSplits(weights map[string]int) []*ExpenseSplit {
	result := make([]*ExpenseSplit, 0, len(weights))
	for id, weight := range weights {
		result = append(result, &ExpenseSplit{BaseSplit: BaseSplit{UserID: id, Shares: weight, PercentageBasisPoints: 123, AmountMinor: 999}})
	}
	return result
}

func splitAmounts[T Split](values []T) map[string]int64 {
	result := map[string]int64{}
	for _, value := range values {
		result[value.GetBaseSplit().UserID] = value.GetBaseSplit().AmountMinor
	}
	return result
}

func TestCanonicalSplitsShares(t *testing.T) {
	members := []string{"a", "b", "c"}
	tests := []struct {
		name    string
		amount  int64
		payer   string
		weights map[string]int
		want    map[string]int64
	}{
		{"proportional", 600, "a", map[string]int{"a": 1, "b": 2, "c": 3}, map[string]int64{"a": 100, "b": 200, "c": 300}},
		{"remainder goes to payer", 100, "b", map[string]int{"a": 1, "b": 1, "c": 1}, map[string]int64{"a": 33, "b": 34, "c": 33}},
		{"absent payer leaves remainder to first participant", 101, "c", map[string]int{"a": 1, "b": 1}, map[string]int64{"a": 51, "b": 50}},
		{"fewer units than participants", 2, "c", map[string]int{"a": 1, "b": 1, "c": 1}, map[string]int64{"a": 0, "b": 0, "c": 2}},
		{"no int64 overflow", math.MaxInt64, "a", map[string]int{"a": MaxSplitShares, "b": MaxSplitShares}, map[string]int64{"a": math.MaxInt64/2 + 1, "b": math.MaxInt64 / 2}},
		{"zero total", 0, "a", map[string]int{"a": 2, "b": 1}, map[string]int64{"a": 0, "b": 0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := CanonicalSplits(test.amount, test.payer, SplitShares, shareSplits(test.weights), members)
			if err != nil {
				t.Fatal(err)
			}
			amounts := splitAmounts(got)
			for id, want := range test.want {
				if amounts[id] != want {
					t.Fatalf("amounts = %v, want %v", amounts, test.want)
				}
			}
			for _, split := range got {
				if split.Shares != test.weights[split.UserID] || split.PercentageBasisPoints != 0 {
					t.Fatalf("unexpected weight fields: %+v", split.BaseSplit)
				}
			}
		})
	}
}

func TestCanonicalSplitsRejectsInvalidShares(t *testing.T) {
	members := []string{"a", "b"}
	for name, weight := range map[string]int{"zero": 0, "negative": -1, "too large": MaxSplitShares + 1} {
		if _, err := CanonicalSplits(100, "a", SplitShares, shareSplits(map[string]int{"a": 1, "b": weight}), members); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s shares: err = %v", name, err)
		}
	}
}

func TestCanonicalSplitsOtherModesDropShares(t *testing.T) {
	for _, mode := range []SplitMode{SplitEqual, SplitAmount, SplitPercentage} {
		input := []*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "a", Shares: 7, AmountMinor: 100, PercentageBasisPoints: 10000}}}
		got, err := CanonicalSplits(100, "a", mode, input, []string{"a"})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Shares != 0 || input[0].Shares != 7 {
			t.Fatalf("%s: shares = %d, input = %d", mode, got[0].Shares, input[0].Shares)
		}
	}
}

func TestCanonicalSplitsSharesForeignCurrencyBaseAmounts(t *testing.T) {
	got, err := CanonicalSplits(1000, "a", SplitShares, shareSplits(map[string]int{"a": 1, "b": 2}), []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	rate := 315 * ExchangeRateScale / 10
	total, err := ConvertMinor(1000, CurrencyUSD, CurrencyTWD, rate)
	if err != nil {
		t.Fatal(err)
	}
	for _, split := range got {
		split.BaseAmountMinor, err = ConvertMinor(split.AmountMinor, CurrencyUSD, CurrencyTWD, rate)
		if err != nil {
			t.Fatal(err)
		}
	}
	got = CanonicalBaseSplits(total, "a", got)
	if got[0].BaseAmountMinor+got[1].BaseAmountMinor != total {
		t.Fatalf("base amounts %d + %d != %d", got[0].BaseAmountMinor, got[1].BaseAmountMinor, total)
	}
}
