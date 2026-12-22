package chatbot

import (
	"context"

	"subflow/internal/domain"
)

// ParsedExpense is what free text or a receipt says about one expense.
type ParsedExpense struct {
	Title       string
	AmountMinor int64
	Currency    domain.Currency
}

// ExpenseParser is the seam for natural-language or receipt input. Nothing
// implements it yet.
type ExpenseParser interface {
	Parse(ctx context.Context, text string, fallback domain.Currency) (ParsedExpense, error)
}
