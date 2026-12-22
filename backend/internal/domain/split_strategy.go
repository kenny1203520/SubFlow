package domain

import "math/bits"

// MaxSplitShares bounds one participant's weight in a shares split.
const MaxSplitShares = 1_000_000

// splitStrategy validates the inputs of one split mode and fills AmountMinor
// for every participant. remainder indexes the participant who receives the
// minor units left over after rounding down.
type splitStrategy interface {
	allocate(amount int64, splits []*BaseSplit, remainder int) error
}

var splitStrategies = map[SplitMode]splitStrategy{
	SplitEqual:  equalStrategy{},
	SplitAmount: amountStrategy{},
	SplitPercentage: weightedStrategy{
		weight: func(s *BaseSplit) int { return s.PercentageBasisPoints },
		min:    0, max: 10_000, total: 10_000,
	},
	SplitShares: weightedStrategy{
		weight: func(s *BaseSplit) int { return s.Shares },
		min:    1, max: MaxSplitShares,
	},
}

type equalStrategy struct{}

func (equalStrategy) allocate(amount int64, splits []*BaseSplit, remainder int) error {
	share := amount / int64(len(splits))
	for _, split := range splits {
		split.AmountMinor = share
	}
	splits[remainder].AmountMinor += amount - share*int64(len(splits))
	return nil
}

type amountStrategy struct{}

func (amountStrategy) allocate(amount int64, splits []*BaseSplit, _ int) error {
	left := amount
	for _, split := range splits {
		if split.AmountMinor < 0 || split.AmountMinor > left {
			return ErrInvalid
		}
		left -= split.AmountMinor
	}
	if left != 0 {
		return ErrInvalid
	}
	return nil
}

// weightedStrategy allocates proportionally to an integer weight per
// participant. A non-zero total requires the weights to add up to it.
type weightedStrategy struct {
	weight          func(*BaseSplit) int
	min, max, total int
}

func (w weightedStrategy) allocate(amount int64, splits []*BaseSplit, remainder int) error {
	var sum uint64
	for _, split := range splits {
		weight := w.weight(split)
		if weight < w.min || weight > w.max {
			return ErrInvalid
		}
		sum += uint64(weight)
	}
	if sum == 0 || w.total != 0 && sum != uint64(w.total) {
		return ErrInvalid
	}
	var allocated int64
	for _, split := range splits {
		// 128-bit intermediate: amount*weight may not fit in int64. The
		// quotient always does, because weight <= sum.
		high, low := bits.Mul64(uint64(amount), uint64(w.weight(split)))
		quotient, _ := bits.Div64(high, low, sum)
		split.AmountMinor = int64(quotient)
		allocated += split.AmountMinor
	}
	splits[remainder].AmountMinor += amount - allocated
	return nil
}
