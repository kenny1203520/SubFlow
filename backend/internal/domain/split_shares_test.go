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

func TestCanonicalSplitsRejectsZeroAllocationInEveryMode(t *testing.T) {
	members := []string{"a", "b", "c"}
	split := func(id string, base BaseSplit) *ExpenseSplit {
		base.UserID = id
		return &ExpenseSplit{BaseSplit: base}
	}
	for name, test := range map[string]struct {
		mode   SplitMode
		amount int64
		input  []*ExpenseSplit
	}{
		"shares rounding to nothing": {SplitShares, 50, []*ExpenseSplit{split("a", BaseSplit{Shares: 100}), split("b", BaseSplit{Shares: 1})}},
		"fewer units than members":   {SplitEqual, 2, []*ExpenseSplit{split("a", BaseSplit{}), split("b", BaseSplit{}), split("c", BaseSplit{})}},
	} {
		if _, err := CanonicalSplits(test.amount, "a", test.mode, test.input, members); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	// The payer's remainder can lift an otherwise empty share above zero.
	got, err := CanonicalSplits(50, "b", SplitShares, []*ExpenseSplit{split("a", BaseSplit{Shares: 100}), split("b", BaseSplit{Shares: 1})}, members)
	if err != nil || got[0].AmountMinor != 49 || got[1].AmountMinor != 1 {
		t.Fatalf("remainder allocation = %v err=%v", splitAmounts(got), err)
	}
}

func TestMergeSplitUserAddsEveryFigure(t *testing.T) {
	input := []*ExpenseSplit{
		{BaseSplit: BaseSplit{UserID: "keep", AmountMinor: 10, BaseAmountMinor: 100, PercentageBasisPoints: 2500, Shares: 1}},
		{BaseSplit: BaseSplit{UserID: "other", AmountMinor: 5}},
		{BaseSplit: BaseSplit{UserID: "gone", AmountMinor: 30, BaseAmountMinor: 300, PercentageBasisPoints: 7500, Shares: 3}},
	}
	got, changed := MergeSplitUser(input, "gone", "keep")
	want := BaseSplit{UserID: "keep", AmountMinor: 40, BaseAmountMinor: 400, PercentageBasisPoints: 10_000, Shares: 4}
	if !changed || len(got) != 2 || got[0].BaseSplit != want {
		t.Fatalf("merged = %+v changed=%v", got, changed)
	}
	renamed, changed := MergeSplitUser([]*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "gone", Shares: 2}}}, "gone", "keep")
	if !changed || len(renamed) != 1 || renamed[0].UserID != "keep" || renamed[0].Shares != 2 {
		t.Fatalf("renamed = %+v changed=%v", renamed, changed)
	}
	if _, changed = MergeSplitUser(got, "absent", "keep"); changed {
		t.Fatal("unrelated user reported as changed")
	}
}

func TestMergeSplitUserKeepsSharesWithinLimit(t *testing.T) {
	merge := func(keep, gone, third int) []int {
		got, _ := MergeSplitUser([]*ExpenseSplit{
			{BaseSplit: BaseSplit{UserID: "keep", Shares: keep}},
			{BaseSplit: BaseSplit{UserID: "gone", Shares: gone}},
			{BaseSplit: BaseSplit{UserID: "third", Shares: third}},
		}, "gone", "keep")
		return []int{got[0].Shares, got[1].Shares}
	}
	// A common divisor keeps the ratio exactly.
	if got := merge(MaxSplitShares, MaxSplitShares, MaxSplitShares/2); got[0] != 4 || got[1] != 1 {
		t.Fatalf("divisible weights = %v", got)
	}
	// Otherwise the ratio is scaled, and nobody drops to zero.
	if got := merge(MaxSplitShares, MaxSplitShares-1, 1); got[0] != MaxSplitShares || got[1] != 1 {
		t.Fatalf("scaled weights = %v", got)
	}
	// Weights within the limit are left exactly as entered.
	if got := merge(2, 4, 6); got[0] != 6 || got[1] != 6 {
		t.Fatalf("small weights = %v", got)
	}
}

func TestCanonicalSplitsDropsExplicitZeroAsNotSharing(t *testing.T) {
	members := []string{"a", "b", "c"}
	input := func() []*ExpenseSplit {
		return []*ExpenseSplit{
			{BaseSplit: BaseSplit{UserID: "a"}},
			{BaseSplit: BaseSplit{UserID: "b", AmountMinor: 101, PercentageBasisPoints: 10_000}},
		}
	}
	for _, mode := range []SplitMode{SplitAmount, SplitPercentage} {
		// The zero-row payer must not collect the remainder either.
		got, err := CanonicalSplits(101, "a", mode, input(), members)
		if err != nil || len(got) != 1 || got[0].UserID != "b" || got[0].AmountMinor != 101 {
			t.Fatalf("%s: splits = %v err=%v", mode, splitAmounts(got), err)
		}
		nobody := []*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "a"}}, {BaseSplit: BaseSplit{UserID: "b"}}}
		if _, err = CanonicalSplits(101, "a", mode, nobody, members); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s with nobody sharing: err = %v", mode, err)
		}
		stranger := append(input(), &ExpenseSplit{BaseSplit: BaseSplit{UserID: "stranger"}})
		if _, err = CanonicalSplits(101, "a", mode, stranger, members); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s with a non-member zero row: err = %v", mode, err)
		}
	}
	short := []*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "a"}}, {BaseSplit: BaseSplit{UserID: "b", AmountMinor: 100}}}
	if _, err := CanonicalSplits(101, "a", SplitAmount, short, members); !errors.Is(err, ErrInvalid) {
		t.Fatalf("totals that do not reconcile: err = %v", err)
	}
	// A positive percentage that rounds to nothing is still an error.
	tiny := []*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "a", PercentageBasisPoints: 1}}, {BaseSplit: BaseSplit{UserID: "b", PercentageBasisPoints: 9999}}}
	if _, err := CanonicalSplits(100, "b", SplitPercentage, tiny, members); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rounded-away percentage: err = %v", err)
	}
	// A zero total keeps everyone: nobody is opting out of nothing.
	zero, err := CanonicalSplits(0, "a", SplitAmount, []*ExpenseSplit{{BaseSplit: BaseSplit{UserID: "a"}}, {BaseSplit: BaseSplit{UserID: "b"}}}, members)
	if err != nil || len(zero) != 2 {
		t.Fatalf("zero total = %v err=%v", zero, err)
	}
}
