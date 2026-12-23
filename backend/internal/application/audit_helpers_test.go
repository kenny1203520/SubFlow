package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"subflow/internal/adapters"
	"subflow/internal/domain"
	"subflow/internal/ports"
)

type successAuditsDown struct{ ports.AuditRepository }

func (r successAuditsDown) Create(ctx context.Context, v *domain.AuditLog) error {
	if v.Outcome == "success" {
		return errIncomeAuditUnavailable
	}
	return r.AuditRepository.Create(ctx, v)
}

func auditRows(t *testing.T, stores adapters.Stores, action, outcome string) []domain.AuditLog {
	t.Helper()
	page, err := stores.Audits.List(context.Background(), "", ports.AuditQuery{PageRequest: ports.PageRequest{Page: 1, PerPage: 100}, Action: action, Outcome: outcome})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func requireAuditRow(t *testing.T, stores adapters.Stores, action, outcome, summary string) domain.AuditLog {
	t.Helper()
	rows := auditRows(t, stores, action, outcome)
	for _, row := range rows {
		if strings.Contains(row.Summary, summary) {
			return row
		}
	}
	t.Fatalf("missing %s/%s audit containing %q in %#v", action, outcome, summary, rows)
	return domain.AuditLog{}
}

func requireAuditUnavailable(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, domain.ErrAuditUnavailable) {
		t.Fatalf("expected ErrAuditUnavailable, got %v", err)
	}
}
