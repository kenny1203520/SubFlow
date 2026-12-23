package upgrade

import (
	"context"
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

func TestSplitSharesMigrationUpgradesWithoutTouchingDataAndIsIdempotent(t *testing.T) {
	app := newMigrationTestApp(t)
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	all := Migrations("pocketbase", "https://localhost:8090", &setupLink)
	audit := MigrationAudit("pocketbase", "test-only-root-key")
	last := slices.IndexFunc(all, func(m Migration) bool { return m.ID == SplitSharesID })
	previous := all[:last]
	if last < 0 {
		t.Fatalf("last migration = %s", all[len(all)-1].ID)
	}
	if err := RunMigrations(context.Background(), app, manager, previous, audit); err != nil {
		t.Fatal(err)
	}

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	user := core.NewRecord(users)
	user.Set("email", "shares@example.test")
	user.SetPassword("existing-password-1234")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	expenses, err := app.FindCollectionByNameOrId(pbadapter.CollectionExpenses)
	if err != nil {
		t.Fatal(err)
	}
	expense := core.NewRecord(expenses)
	for key, value := range map[string]any{"owner": user.Id, "title": "Before upgrade", "amount_minor": 100, "paid_by": user.Id, "incurred_on": "2026-01-02 00:00:00.000Z", "split_mode": "percentage"} {
		expense.Set(key, value)
	}
	if err := app.Save(expense); err != nil {
		t.Fatal(err)
	}
	splits, err := app.FindCollectionByNameOrId(pbadapter.CollectionExpenseSplits)
	if err != nil {
		t.Fatal(err)
	}
	split := core.NewRecord(splits)
	for key, value := range map[string]any{"expense": expense.Id, "user": user.Id, "amount_minor": 100, "percentage_bp": 10000} {
		split.Set(key, value)
	}
	if err := app.Save(split); err != nil {
		t.Fatal(err)
	}
	expense.Set("split_mode", "shares")
	if err := app.Save(expense); err == nil {
		t.Fatal("shares mode was accepted before the migration")
	}

	// Two runs stand in for a restart; a direct Up call proves the body itself
	// is safe to repeat.
	for range 2 {
		if err := RunMigrations(context.Background(), app, manager, all, audit); err != nil {
			t.Fatal(err)
		}
	}
	if err := splitShares().Up(app); err != nil {
		t.Fatalf("migration is not idempotent: %v", err)
	}
	if err := splitShares().Verify(app); err != nil {
		t.Fatal(err)
	}

	kept, err := app.FindRecordById(pbadapter.CollectionExpenses, expense.Id)
	if err != nil || kept.GetString("split_mode") != "percentage" || kept.GetInt("amount_minor") != 100 {
		t.Fatalf("existing expense changed: %v err=%v", kept, err)
	}
	keptSplit, err := app.FindRecordById(pbadapter.CollectionExpenseSplits, split.Id)
	if err != nil || keptSplit.GetInt("percentage_bp") != 10000 || keptSplit.GetInt("shares") != 0 {
		t.Fatalf("existing split changed: %v err=%v", keptSplit, err)
	}
	for _, name := range splitSharesModeCollections {
		_, mode, err := splitModeField(app, name)
		if err != nil {
			t.Fatal(err)
		}
		if len(mode.Values) != 4 {
			t.Fatalf("%s split modes = %v", name, mode.Values)
		}
	}
	kept.Set("split_mode", "shares")
	if err := app.Save(kept); err != nil {
		t.Fatalf("shares mode rejected after migration: %v", err)
	}
}
