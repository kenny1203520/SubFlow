package ports

import (
	"context"

	"subflow/internal/domain"
)

// ImportRecordRepository stores one fingerprint per imported ledger record.
// Create fails when the group already holds the fingerprint.
type ImportRecordRepository interface {
	Create(context.Context, *domain.ImportRecord) error
	List(context.Context, string) ([]domain.ImportRecord, error)
	Delete(context.Context, string) error
}
