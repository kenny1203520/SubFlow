package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

func TestCategoryFailuresAreAuditedWithGenericReason(t *testing.T) {
	f := newHistoricalFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateCategory(ctx, f.owner, domain.Category{Scope: "group", GroupID: f.group.ID, CustomName: "Snacks"})
	if err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "category.created", "success", `"name":"Snacks"`)
	if _, err = f.service.UpdateCategory(ctx, f.owner, domain.Category{ID: created.ID, CustomName: "Treats"}); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "category.updated", "success", "Treats")
	outsider := newRealUser(t, f.stores, "category-outsider@example.com")

	cases := []struct {
		name, action, reason string
		run                  func() error
	}{
		{"blank name", "category.created", "invalid_input", func() error {
			_, err := f.service.CreateCategory(ctx, f.owner, domain.Category{Scope: "personal", CustomName: "  secret-blank  ", Kind: "bogus"})
			return err
		}},
		{"duplicate", "category.created", "conflict", func() error {
			_, err := f.service.CreateCategory(ctx, f.owner, domain.Category{Scope: "group", GroupID: f.group.ID, CustomName: "TREATS"})
			return err
		}},
		{"outsider", "category.created", "forbidden", func() error {
			_, err := f.service.CreateCategory(ctx, outsider, domain.Category{Scope: "group", GroupID: f.group.ID, CustomName: "Sneaky"})
			return err
		}},
		{"missing", "category.updated", "not_found", func() error {
			_, err := f.service.UpdateCategory(ctx, f.owner, domain.Category{ID: "missingcat12345", CustomName: "Ghost"})
			return err
		}},
		{"request body", "category.updated", "invalid_request", func() error {
			return f.service.CategoryRequestFailure(ctx, f.owner, "category.updated", created.ID, domain.ErrInvalid)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.service.Stores.Audits = f.stores.Audits
			if err := tc.run(); err == nil {
				t.Fatal("expected the category operation to fail")
			}
			row := requireAuditRow(t, f.stores, tc.action, "failure", `"reason":"`+tc.reason+`"`)
			if strings.Contains(row.Summary, "secret-blank") || strings.Contains(row.Summary, "Sneaky") {
				t.Fatalf("failure row leaked submitted values: %#v", row)
			}
			f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
			requireAuditUnavailable(t, tc.run())
		})
	}

	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err = f.service.CreateCategory(ctx, f.owner, domain.Category{Scope: "personal", CustomName: "Rolled back"})
	requireAuditUnavailable(t, err)
	requireAuditRow(t, f.stores, "category.created", "failure", `"reason":"audit_unavailable"`)
}

type failingPreferences struct{ ports.NotificationRepository }

func (failingPreferences) SavePreferences(context.Context, domain.NotificationPreferences) error {
	return errors.New("preference store offline")
}

func TestNotificationPreferenceFailuresAreAuditedWithGenericReason(t *testing.T) {
	collab, stores, ownerID, _ := newTempMemberFixture(t)
	ctx := context.Background()
	if err := collab.UpdateNotificationPreferences(ctx, ownerID, domain.NotificationPreferences{TasksEmail: true}); err != nil {
		t.Fatal(err)
	}
	if rows := auditRows(t, stores, "notification.preferences.updated", "success"); len(rows) != 1 || rows[0].Resource != "notification_preferences" {
		t.Fatalf("expected one preferences success row, got %#v", rows)
	}

	collab.Base.Stores.Notifications = failingPreferences{stores.Notifications}
	if err := collab.UpdateNotificationPreferences(ctx, ownerID, domain.NotificationPreferences{}); err == nil {
		t.Fatal("expected the preference save to fail")
	}
	row := requireAuditRow(t, stores, "notification.preferences.updated", "failure", `"reason":"operation_failed"`)
	if row.Resource != "notification_preferences" || strings.Contains(row.Summary, "offline") {
		t.Fatalf("unexpected preference failure row %#v", row)
	}

	collab.Base.Stores.Notifications = stores.Notifications
	collab.Base.Stores.Audits = successAuditsDown{stores.Audits}
	requireAuditUnavailable(t, collab.UpdateNotificationPreferences(ctx, ownerID, domain.NotificationPreferences{}))
	requireAuditRow(t, stores, "notification.preferences.updated", "failure", `"reason":"audit_unavailable"`)

	collab.Base.Stores.Audits = unavailableIncomeAudit{stores.Audits}
	collab.Base.Stores.Notifications = failingPreferences{stores.Notifications}
	requireAuditUnavailable(t, collab.UpdateNotificationPreferences(ctx, ownerID, domain.NotificationPreferences{}))

	collab.Base.Stores.Audits = stores.Audits
	collab.Base.Stores.Notifications = stores.Notifications
	if err := collab.MarkNotificationsViewed(ctx, ownerID, nil); err != nil {
		t.Fatal(err)
	}
	if err := collab.MarkNotificationRead(ctx, ownerID, "missingnote1234"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	requireAuditRow(t, stores, "notification.read", "failure", `"reason":"not_found"`)
}
