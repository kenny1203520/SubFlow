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
	return append(splits[:sourceIndex:sourceIndex], splits[sourceIndex+1:]...), true
}
