package domain

// MergeSplitUser hands from's split to to. When to already has one the two are
// added together, so a participant never appears twice. It reports whether
// anything changed; the returned slice reuses the elements of splits.
func MergeSplitUser[T Split](splits []T, from, to string) ([]T, bool) {
	var source, target *BaseSplit
	sourceIndex := -1
	for i := range splits {
		switch base := splits[i].GetBaseSplit(); base.UserID {
		case from:
			source, sourceIndex = base, i
		case to:
			target = base
		}
	}
	if source == nil || from == to {
		return splits, false
	}
	if target == nil {
		source.UserID = to
		return splits, true
	}
	target.AmountMinor += source.AmountMinor
	target.BaseAmountMinor += source.BaseAmountMinor
	target.PercentageBasisPoints += source.PercentageBasisPoints
	target.Shares += source.Shares
	merged := append(splits[:sourceIndex:sourceIndex], splits[sourceIndex+1:]...)
	bases := make([]*BaseSplit, len(merged))
	for i := range merged {
		bases[i] = merged[i].GetBaseSplit()
	}
	FitShares(bases)
	return merged, true
}

// FitShares brings one record's weights back under MaxSplitShares after a
// merge, so it can still be saved. A common divisor keeps the ratio exact;
// failing that the weights are scaled down, none below one.
func FitShares(splits []*BaseSplit) {
	largest, divisor := 0, 0
	for _, split := range splits {
		largest = max(largest, split.Shares)
		for a := split.Shares; a != 0; {
			divisor, a = a, divisor%a
		}
	}
	if largest <= MaxSplitShares {
		return
	}
	largest /= divisor
	for _, split := range splits {
		split.Shares /= divisor
		if largest > MaxSplitShares && split.Shares > 0 {
			split.Shares = max(1, int(int64(split.Shares)*MaxSplitShares/int64(largest)))
		}
	}
}
