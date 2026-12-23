package upgrade

import (
	"context"
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

func TestImportRecordsMigrationUpgradesAndIsIdempotent(t *testing.T) {
	app := newMigrationTestApp(t)
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	all := Migrations("pocketbase", "https://localhost:8090", &setupLink)
	audit := MigrationAudit("pocketbase", "test-only-root-key")
	at := slices.IndexFunc(all, func(m Migration) bool { return m.ID == ImportRecordsID })
	if at < 0 {
		t.Fatal("import records migration is not registered")
	}
	all = all[:at+1]
	if err := RunMigrations(context.Background(), app, manager, all[:len(all)-1], audit); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindCollectionByNameOrId(pbadapter.CollectionImportRecords); err == nil {
		t.Fatal("import records existed before the migration")
	}

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	user := core.NewRecord(users)
	user.Set("email", "import@example.test")
	user.SetPassword("existing-password-1234")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	groups, err := app.FindCollectionByNameOrId(pbadapter.CollectionGroups)
	if err != nil {
		t.Fatal(err)
	}
	group := core.NewRecord(groups)
	for key, value := range map[string]any{"name": "Before upgrade", "currency": "TWD", "owner": user.Id} {
		group.Set(key, value)
	}
	if err := app.Save(group); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := RunMigrations(context.Background(), app, manager, all, audit); err != nil {
			t.Fatal(err)
		}
	}
	// Running the body again must be harmless as well.
	if err := importRecords().Up(app); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindRecordById(pbadapter.CollectionGroups, group.Id); err != nil {
		t.Fatalf("existing group lost: %v", err)
	}
	collection, err := app.FindCollectionByNameOrId(pbadapter.CollectionImportRecords)
	if err != nil {
		t.Fatal(err)
	}
	if collection.ListRule != nil || collection.ViewRule != nil || collection.CreateRule != nil || collection.UpdateRule != nil || collection.DeleteRule != nil {
		t.Fatal("import records must not be reachable through the collection API")
	}
	save := func() error {
		record := core.NewRecord(collection)
		for key, value := range map[string]any{"group": group.Id, "fingerprint": "same", "kind": "expense", "record_id": "record"} {
			record.Set(key, value)
		}
		return app.Save(record)
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	if err := save(); err == nil {
		t.Fatal("a fingerprint was stored twice in one group")
	}
}
