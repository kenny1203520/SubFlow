package upgrade

import (
	"context"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/adapters"
)

func TestUsersLocaleMigrationAddsOptionalPreference(t *testing.T) {
	app := newMigrationTestApp(t)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	existing := core.NewRecord(users)
	existing.Set("email", "existing-locale@example.test")
	existing.SetPassword("existing-password-1234")
	if err := app.Save(existing); err != nil {
		t.Fatal(err)
	}
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	if err := RunMigrations(context.Background(), app, manager, Migrations("pocketbase", "https://localhost:8090", &setupLink), MigrationAudit("pocketbase", "test-only-root-key")); err != nil {
		t.Fatal(err)
	}
	if err := usersLocale().Up(app); err != nil {
		t.Fatalf("migration is not idempotent: %v", err)
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	user, err := stores.Users.Get(context.Background(), existing.Id)
	if err != nil || user.Locale != "" {
		t.Fatalf("existing user locale = %q err=%v, want empty", user.Locale, err)
	}
	record, err := app.FindRecordById("users", existing.Id)
	if err != nil {
		t.Fatal(err)
	}
	record.Set("locale", "en")
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	record.Set("locale", "fr")
	if err := app.Save(record); err == nil {
		t.Fatal("unsupported locale was accepted")
	}
	user, err = stores.Users.Get(context.Background(), existing.Id)
	if err != nil || user.Locale != "en" {
		t.Fatalf("stored locale = %q err=%v", user.Locale, err)
	}
}
