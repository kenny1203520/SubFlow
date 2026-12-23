package pocketbase

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"

	"subflow/internal/domain"
)

// CollectionImportRecords is created by migration 0009, not by EnsureSchema.
const CollectionImportRecords = "import_records"

type ImportRecordRepo struct{ *Repository }

func (r *ImportRecordRepo) Create(ctx context.Context, value *domain.ImportRecord) error {
	record, err := newRecord(r.app(ctx), CollectionImportRecords)
	if err != nil {
		return err
	}
	record.Set("group", value.GroupID)
	record.Set("fingerprint", value.Fingerprint)
	record.Set("kind", value.Kind)
	record.Set("record_id", value.RecordID)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	value.ID = record.Id
	return nil
}

func (r *ImportRecordRepo) List(ctx context.Context, groupID string) ([]domain.ImportRecord, error) {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionImportRecords, "group={:group}", "", 0, 0, dbx.Params{"group": groupID})
	if err != nil {
		return nil, err
	}
	values := make([]domain.ImportRecord, 0, len(records))
	for _, record := range records {
		values = append(values, domain.ImportRecord{ID: record.Id, GroupID: groupID, Fingerprint: record.GetString("fingerprint"), Kind: record.GetString("kind"), RecordID: record.GetString("record_id")})
	}
	return values, nil
}

func (r *ImportRecordRepo) Delete(ctx context.Context, id string) error {
	record, err := r.app(ctx).FindRecordById(CollectionImportRecords, id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(record)
}
