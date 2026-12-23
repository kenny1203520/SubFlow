package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"subflow/internal/domain"
)

func invitationToken(t *testing.T, inv *domain.Invitation) string {
	t.Helper()
	index := strings.LastIndex(inv.DebugURL, "/invite/")
	if index < 0 {
		t.Fatalf("development invitation has no debug link: %#v", inv)
	}
	return inv.DebugURL[index+len("/invite/"):]
}

func TestResendInvitationAuditsSuccessWithoutTokenAndRollsBackWithoutAudit(t *testing.T) {
	collab, stores, ownerID, groupID := newTempMemberFixture(t)
	ctx := context.Background()
	inv, err := collab.CreateInvitation(ctx, ownerID, groupID, "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	before, err := stores.Invitations.Get(ctx, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	collab.Base.Stores.Audits = successAuditsDown{stores.Audits}
	_, err = collab.ResendInvitation(ctx, ownerID, inv.ID)
	requireAuditUnavailable(t, err)
	after, err := stores.Invitations.Get(ctx, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.TokenHash != before.TokenHash {
		t.Fatal("invitation token rotated although its audit failed")
	}
	requireAuditRow(t, stores, "invitation.resent", "failure", `"reason":"audit_unavailable"`)
	collab.Base.Stores.Audits = stores.Audits
	resent, err := collab.ResendInvitation(ctx, ownerID, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	row := requireAuditRow(t, stores, "invitation.resent", "success", `"email":"guest@example.com"`)
	token := invitationToken(t, resent)
	if strings.Contains(row.Summary, token) || strings.Contains(row.Summary, "/invite/") {
		t.Fatalf("resend audit leaked the invitation token: %#v", row)
	}
}

func TestResendInvitationFailureIsAudited(t *testing.T) {
	collab, stores, ownerID, groupID := newTempMemberFixture(t)
	ctx := context.Background()
	inv, err := collab.CreateInvitation(ctx, ownerID, groupID, "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	outsider := newRealUser(t, stores, "outsider@example.com")
	if _, err = collab.ResendInvitation(ctx, outsider, inv.ID); err == nil {
		t.Fatal("outsider resent an invitation")
	}
	if row := requireAuditRow(t, stores, "invitation.resent", "failure", `"reason":"`); row.ResourceID != inv.ID {
		t.Fatalf("unexpected failure row %#v", row)
	}
	collab.Base.Stores.Audits = unavailableIncomeAudit{stores.Audits}
	_, err = collab.ResendInvitation(ctx, outsider, inv.ID)
	requireAuditUnavailable(t, err)
}

func TestAcceptInvitationPreTransactionFailuresAreAudited(t *testing.T) {
	collab, stores, ownerID, groupID := newTempMemberFixture(t)
	ctx := context.Background()
	inv, err := collab.CreateInvitation(ctx, ownerID, groupID, "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	stranger := newRealUser(t, stores, "stranger@example.com")
	if _, err = collab.AcceptInvitation(ctx, stranger, "not-a-token"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.accepted", "failure", `"reason":"not_found"`)
	if _, err = collab.AcceptInvitation(ctx, stranger, invitationToken(t, inv)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.accepted", "failure", `"reason":"email_mismatch"`)
	guest := newRealUser(t, stores, "guest@example.com")
	collab.Base.Now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	if _, err = collab.AcceptInvitationByID(ctx, guest, inv.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict for an expired invitation, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.accepted", "failure", `"reason":"expired"`)
	stored, err := stores.Invitations.Get(ctx, inv.ID)
	if err != nil || stored.Status != domain.InvitationExpired {
		t.Fatalf("expired invitation was not marked expired: %#v %v", stored, err)
	}
	if _, err = collab.AcceptInvitationByID(ctx, guest, inv.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict for a closed invitation, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.accepted", "failure", `"reason":"not_pending"`)
}
