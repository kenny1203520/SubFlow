package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"subflow/internal/domain"
)

const registrationPassword = "correct-horse-battery-staple"

func openRegistration(t *testing.T, f memberTransferFixture) {
	t.Helper()
	if err := f.stores.Settings.Save(context.Background(), domain.SystemSettings{Initialized: true, SiteName: "Test", DefaultTimezone: "UTC", DefaultCurrency: domain.CurrencyTWD, AllowRegistration: true, AllowPasswordRegistration: true}); err != nil {
		t.Fatal(err)
	}
}

func registrationInput(email string) domain.SetupInput {
	return domain.SetupInput{AdminName: "New Person", Email: email, Password: registrationPassword}
}

func requireNoPasswordInAudits(t *testing.T, f memberTransferFixture) {
	t.Helper()
	for _, outcome := range []string{"success", "failure"} {
		for _, row := range auditRows(t, f.stores, "user.registered", outcome) {
			if strings.Contains(row.Summary, registrationPassword) {
				t.Fatalf("registration audit leaked the password: %#v", row)
			}
		}
	}
}

func TestRegisterSuccessAuditCommitsWithUser(t *testing.T) {
	f := newMemberTransferFixture(t)
	openRegistration(t, f)
	created, err := f.service.Register(context.Background(), registrationInput("new@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	row := requireAuditRow(t, f.stores, "user.registered", "success", `"email":"new@example.com"`)
	if row.ActorID != created.ID || row.ResourceID != created.ID {
		t.Fatalf("unexpected success row %#v", row)
	}
	stored, err := f.stores.Users.Get(context.Background(), created.ID)
	if err != nil || stored.SystemRoleID == "" {
		t.Fatalf("registered user did not receive the default system role: %#v %v", stored, err)
	}
	requireNoPasswordInAudits(t, f)
}

func TestRegisterFailureIsAuditedWithoutSecrets(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if _, err := f.service.Register(ctx, registrationInput("closed@example.com")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden before registration opens, got %v", err)
	}
	requireAuditRow(t, f.stores, "user.registered", "failure", `"reason":"forbidden"`)
	openRegistration(t, f)
	input := registrationInput("short@example.com")
	input.Password = "short"
	if _, err := f.service.Register(ctx, input); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "user.registered", "failure", `"reason":"invalid_input"`)
	requireNoPasswordInAudits(t, f)
}

func TestRegisterRollsBackUserWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	openRegistration(t, f)
	ctx := context.Background()
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.Register(ctx, registrationInput("rollback@example.com"))
	requireAuditUnavailable(t, err)
	if _, findErr := f.stores.Users.FindByEmail(ctx, "rollback@example.com"); !errors.Is(findErr, domain.ErrNotFound) {
		t.Fatalf("user was kept although its audit failed: %v", findErr)
	}
	requireAuditRow(t, f.stores, "user.registered", "failure", `"reason":"audit_unavailable"`)
}

func TestRegistrationRejectionIsAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	if err := f.service.RecordRegistrationFailure(context.Background(), "captcha_failed", domain.ErrForbidden); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, f.stores, "user.registered", "failure", `"reason":"captcha_failed"`)
	f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
	requireAuditUnavailable(t, f.service.RecordRegistrationFailure(context.Background(), "captcha_failed", domain.ErrForbidden))
}

func TestRecoverSystemAdminRecordsSuperuserAndFailures(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if err := f.service.RecoverSystemAdmin(ctx, "superuser-1", f.ownerID); !errors.Is(err, domain.ErrSetupDisabled) {
		t.Fatalf("expected setup disabled before initialization, got %v", err)
	}
	requireAuditRow(t, f.stores, "system_role.recovered", "failure", `"superuser_id":"superuser-1"`)
	openRegistration(t, f)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	requireAuditUnavailable(t, f.service.RecoverSystemAdmin(ctx, "superuser-1", f.ownerID))
	if permissions, _ := f.service.SystemPermissions(ctx, f.ownerID); contains(permissions, "system.roles.manage") {
		t.Fatal("admin recovery was kept although its audit failed")
	}
	f.service.Stores.Audits = f.stores.Audits
	if err := f.service.RecoverSystemAdmin(ctx, "superuser-1", f.ownerID); err != nil {
		t.Fatal(err)
	}
	row := requireAuditRow(t, f.stores, "system_role.recovered", "success", `"superuser_id":"superuser-1"`)
	if row.ActorID != "" || row.ResourceID != f.ownerID {
		t.Fatalf("unexpected success row %#v", row)
	}
	if err := f.service.RecoverSystemAdmin(ctx, "superuser-1", f.fromID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	requireAuditRow(t, f.stores, "system_role.recovered", "failure", `"reason":"conflict"`)
}
