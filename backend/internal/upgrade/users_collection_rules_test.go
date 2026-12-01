package upgrade

import (
	"context"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestUsersCollectionRulesMigrationRestrictsRulesAndKeepsUsers(t *testing.T) {
	app := newMigrationTestApp(t)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	owner, public := "id = @request.auth.id", ""
	users.ListRule, users.ViewRule, users.UpdateRule, users.DeleteRule, users.CreateRule = &owner, &owner, &owner, &owner, &public
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	existing := core.NewRecord(users)
	existing.Set("email", "existing-admin@example.test")
	existing.Set("system_role", "role-admin")
	existing.Set("timezone", "Asia/Taipei")
	existing.SetPassword("existing-password-1234")
	if err := app.Save(existing); err != nil {
		t.Fatal(err)
	}

	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	migrations := Migrations("pocketbase", "https://localhost:8090", &setupLink)
	for run := 0; run < 2; run++ {
		if err := RunMigrations(context.Background(), app, manager, migrations, MigrationAudit("pocketbase", "test-only-root-key")); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
	}
	if err := usersCollectionRules().Up(app); err != nil {
		t.Fatalf("migration is not idempotent: %v", err)
	}
	if err := usersCollectionRules().Verify(app); err != nil {
		t.Fatal(err)
	}
	users, err = app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	if *users.CreateRule != UsersCreateRule || *users.UpdateRule != UsersUpdateRule || users.DeleteRule != nil || *users.ViewRule != UsersOwnerRule {
		t.Fatalf("users rules = create %v update %v delete %v", *users.CreateRule, *users.UpdateRule, users.DeleteRule)
	}
	kept, err := app.FindRecordById("users", existing.Id)
	if err != nil || kept.GetString("system_role") != "role-admin" || kept.GetString("timezone") != "Asia/Taipei" || !kept.ValidatePassword("existing-password-1234") {
		t.Fatalf("existing user changed by migration: %v err=%v", kept, err)
	}
}
