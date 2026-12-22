package upgrade

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

const (
	ImportRecordsID       = "0009_import_records"
	ImportRecordsChecksum = "sha256:e82b0b71d9f696b5c0ed029dbd385a061a860d147c20e6954dc07c418880cb9e"
)

const importRecordsIndex = "idx_import_records_group_fingerprint"

// importRecords adds the collection that remembers imported file rows. It has
// no API rules, so only the backend can read or write it. It starts empty:
// records that existed before were not imported.
func importRecords() Migration {
	return Migration{
		ID:       ImportRecordsID,
		Checksum: ImportRecordsChecksum,
		Requires: []string{SplitSharesID},
		Up: func(app core.App) error {
			if _, err := app.FindCollectionByNameOrId(pbadapter.CollectionImportRecords); err == nil {
				return nil
			}
			groups, err := app.FindCollectionByNameOrId(pbadapter.CollectionGroups)
			if err != nil {
				return fmt.Errorf("groups collection is missing: %w", err)
			}
			collection := core.NewBaseCollection(pbadapter.CollectionImportRecords)
			collection.Fields.Add(
				&core.RelationField{Name: "group", Required: true, CollectionId: groups.Id, MaxSelect: 1, CascadeDelete: true},
				&core.TextField{Name: "fingerprint", Required: true, Max: 64},
				&core.TextField{Name: "kind", Required: true, Max: 20},
				&core.TextField{Name: "record_id", Required: true, Max: 64},
				&core.AutodateField{Name: "created", OnCreate: true},
			)
			collection.AddIndex(importRecordsIndex, true, "`group`, fingerprint", "")
			return app.Save(collection)
		},
		Verify: func(app core.App) error {
			collection, err := app.FindCollectionByNameOrId(pbadapter.CollectionImportRecords)
			if err != nil {
				return fmt.Errorf("import records collection is missing: %w", err)
			}
			if collection.GetIndex(importRecordsIndex) == "" {
				return fmt.Errorf("import records unique index is missing")
			}
			return nil
		},
	}
}
