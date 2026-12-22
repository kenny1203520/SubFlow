package upgrade

import (
	"context"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

func TestChatbotMigrationUpgradesAndIsIdempotent(t *testing.T) {
	app := newMigrationTestApp(t)
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	all := Migrations("pocketbase", "https://localhost:8090", &setupLink)
	audit := MigrationAudit("pocketbase", "test-only-root-key")
	if all[len(all)-1].ID != ChatbotID {
		t.Fatalf("last migration = %s", all[len(all)-1].ID)
	}
	if err := RunMigrations(context.Background(), app, manager, all[:len(all)-1], audit); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindCollectionByNameOrId(pbadapter.CollectionChatBindings); err == nil {
		t.Fatal("chat bindings existed before the migration")
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	user := core.NewRecord(users)
	user.Set("email", "chat@example.test")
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
	if err := chatbot().Up(app); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindRecordById(pbadapter.CollectionGroups, group.Id); err != nil {
		t.Fatalf("existing group lost: %v", err)
	}
	for _, spec := range chatbotCollections("", "") {
		collection, err := app.FindCollectionByNameOrId(spec.name)
		if err != nil {
			t.Fatal(err)
		}
		if collection.ListRule != nil || collection.ViewRule != nil || collection.CreateRule != nil || collection.UpdateRule != nil || collection.DeleteRule != nil {
			t.Fatalf("%s must not be reachable through the collection API", spec.name)
		}
	}
	events, err := app.FindCollectionByNameOrId(pbadapter.CollectionChatEvents)
	if err != nil {
		t.Fatal(err)
	}
	save := func() error {
		record := core.NewRecord(events)
		record.Set("platform", "fake")
		record.Set("event_id", "same")
		return app.Save(record)
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	if err := save(); err == nil {
		t.Fatal("an event was recorded twice")
	}
}
