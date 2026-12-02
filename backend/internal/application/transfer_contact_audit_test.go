package application_test

import (
	"context"
	"errors"
	"testing"

	"subflow/internal/application"
	"subflow/internal/domain"
)

func TestTransferFailuresAreAuditedAndReportAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	memberTransfer, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.fromID, f.toID)
	if err != nil {
		t.Fatal(err)
	}
	ownershipTransfer, err := f.service.CreateOwnershipTransfer(ctx, f.ownerID, f.groupID, f.toID)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		action, reason string
		run            func() error
	}{
		{"member_transfer.created", "forbidden", func() error {
			_, err := f.service.CreateMemberTransfer(ctx, f.outsiderID, f.groupID, f.fromID, f.toID)
			return err
		}},
		{"member_transfer.responded", "not_target", func() error {
			_, err := f.service.RespondMemberTransfer(ctx, f.fromID, memberTransfer.ID, true)
			return err
		}},
		{"member_transfer.cancelled", "forbidden", func() error {
			return f.service.CancelMemberTransfer(ctx, f.outsiderID, memberTransfer.ID)
		}},
		{"ownership_transfer.created", "forbidden", func() error {
			_, err := f.service.CreateOwnershipTransfer(ctx, f.fromID, f.groupID, f.toID)
			return err
		}},
		{"ownership_transfer.responded", "not_target", func() error {
			_, err := f.service.RespondOwnershipTransfer(ctx, f.fromID, ownershipTransfer.ID, true)
			return err
		}},
		{"ownership_transfer.cancelled", "not_initiator", func() error {
			return f.service.CancelOwnershipTransfer(ctx, f.toID, ownershipTransfer.ID)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			f.service.Stores.Audits = f.stores.Audits
			if err := tc.run(); !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("expected forbidden, got %v", err)
			}
			requireAuditRow(t, f.stores, tc.action, "failure", `"reason":"`+tc.reason+`"`)
			f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
			requireAuditUnavailable(t, tc.run())
		})
	}
}

func TestContactFailuresAreAuditedAndReportAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateContact(ctx, f.ownerID, application.ContactInput{Name: "Friend", Email: "friend@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.CreateContact(ctx, f.ownerID, application.ContactInput{Name: "", Email: "bad"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "contact.created", "failure", `"reason":"invalid_input"`)
	if _, err = f.service.UpdateContact(ctx, f.ownerID, created.ID, application.ContactInput{Name: "", Email: "bad"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "contact.updated", "failure", `"reason":"invalid_input"`)
	f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
	_, err = f.service.CreateContact(ctx, f.ownerID, application.ContactInput{Name: "", Email: "bad"})
	requireAuditUnavailable(t, err)
	_, err = f.service.UpdateContact(ctx, f.ownerID, created.ID, application.ContactInput{Name: "", Email: "bad"})
	requireAuditUnavailable(t, err)
	requireAuditUnavailable(t, f.service.DeleteContact(ctx, f.ownerID, created.ID))
	if _, err = f.stores.Contacts.Get(ctx, created.ID); err != nil {
		t.Fatalf("contact deletion was kept although its audit failed: %v", err)
	}
}

func TestContactOwnershipAndLookupFailuresAreAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateContact(ctx, f.ownerID, application.ContactInput{Name: "Friend", Email: "friend@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.UpdateContact(ctx, f.outsiderID, created.ID, application.ContactInput{Name: "Stolen", Email: "friend@example.com"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	if row := requireAuditRow(t, f.stores, "contact.updated", "failure", `"reason":"forbidden"`); row.ResourceID != created.ID || row.ActorID != f.outsiderID {
		t.Fatalf("unexpected contact update failure row %#v", row)
	}
	if err = f.service.DeleteContact(ctx, f.outsiderID, created.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, f.stores, "contact.deleted", "failure", `"reason":"forbidden"`)
	if err = f.service.DeleteContact(ctx, f.ownerID, "missing-contact"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	requireAuditRow(t, f.stores, "contact.deleted", "failure", `"reason":"not_found"`)
	f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
	_, err = f.service.UpdateContact(ctx, f.outsiderID, created.ID, application.ContactInput{Name: "Stolen", Email: "friend@example.com"})
	requireAuditUnavailable(t, err)
	requireAuditUnavailable(t, f.service.DeleteContact(ctx, f.outsiderID, created.ID))
}
