package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
	"subflow/internal/domain"
)

func enableBatch(t *testing.T, h *usersAuditHarness) {
	t.Helper()
	h.app.Settings().Batch.Enabled = true
	h.app.Settings().Batch.MaxRequests = 10
	h.app.Settings().Batch.Timeout = 5
}

func batchBody(requests ...map[string]any) map[string]any {
	return map[string]any{"requests": requests}
}

func userPatch(id string, body map[string]any) map[string]any {
	return map[string]any{"method": http.MethodPatch, "url": "/api/collections/users/records/" + id, "body": body}
}

func requireFailureClass(t *testing.T, logs []domain.AuditLog, resourceID, class string) {
	t.Helper()
	for _, log := range logs {
		if log.Outcome == "failure" && log.ResourceID == resourceID && strings.Contains(log.Summary, `"failureClass":"`+class+`"`) {
			return
		}
	}
	t.Fatalf("missing failure row for %q with class %q in %#v", resourceID, class, logs)
}

func TestBatchRejectedWhileDisabledIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	h.app.Settings().Batch.Enabled = false
	response := h.do(http.MethodPost, "/api/batch", batchBody(userPatch(h.user.Id, map[string]any{"name": "Batched"})), h.token)
	if response.Code != http.StatusForbidden {
		t.Fatalf("disabled batch = %d %s", response.Code, response.Body.String())
	}
	logs := h.audits(t, auditActionBatchRejected)
	if len(logs) != 1 || logs[0].Outcome != "failure" || logs[0].ActorID != h.user.Id || logs[0].Resource != "batch" || !strings.Contains(logs[0].Summary, `"failureClass":"forbidden"`) {
		t.Fatalf("disabled batch audit = %#v", logs)
	}
}

func TestBatchUsersRuleRejectionIsAuditedPerSubRequest(t *testing.T) {
	h := newUsersAuditHarness(t)
	enableBatch(t, h)
	other := createAccountSecurityUser(t, h.app, "batch-other@example.test")
	response := h.do(http.MethodPost, "/api/batch", batchBody(
		userPatch(h.user.Id, map[string]any{"name": "Batched"}),
		userPatch(other.Id, map[string]any{"name": "Hijacked"}),
	), h.token)
	if response.Code < http.StatusBadRequest {
		t.Fatalf("cross-account batch = %d %s", response.Code, response.Body.String())
	}
	stored, err := h.app.FindRecordById("users", h.user.Id)
	if err != nil || stored.GetString("name") == "Batched" {
		t.Fatalf("rolled-back batch kept the first update: %v %v", stored, err)
	}
	if logs := h.audits(t, auditActionBatchRejected); len(logs) != 1 || logs[0].ActorID != h.user.Id {
		t.Fatalf("batch rejection audit = %#v", logs)
	}
	updates := h.audits(t, auditActionProfileUpdated)
	if len(updates) != 2 {
		t.Fatalf("expected one failure row per users sub-request, got %#v", updates)
	}
	requireFailureClass(t, updates, h.user.Id, "batch_rolled_back")
	requireFailureClass(t, updates, other.Id, "request_failed")
	for _, log := range updates {
		if log.Outcome != "failure" || strings.Contains(log.Summary, "Hijacked") {
			t.Fatalf("unexpected batch users row %#v", log)
		}
	}
}

func TestBatchPrivilegedFieldRejectionIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	enableBatch(t, h)
	response := h.do(http.MethodPost, "/api/batch", batchBody(
		userPatch(h.user.Id, map[string]any{"system_role": "administrator"}),
		map[string]any{"method": http.MethodDelete, "url": "/api/collections/users/records/" + h.user.Id},
	), h.token)
	if response.Code < http.StatusBadRequest {
		t.Fatalf("privileged batch = %d %s", response.Code, response.Body.String())
	}
	if stored, err := h.app.FindRecordById("users", h.user.Id); err != nil || stored.GetString("system_role") != "" {
		t.Fatalf("privileged batch changed the account: %v %v", stored, err)
	}
	if logs := h.audits(t, auditActionProfileUpdated); len(logs) != 1 || logs[0].Outcome != "failure" || strings.Contains(logs[0].Summary, "batch_rolled_back") {
		t.Fatalf("failed sub-request audit = %#v", logs)
	}
	if logs := h.audits(t, auditActionAccountDeleted); len(logs) != 1 || !strings.Contains(logs[0].Summary, `"failureClass":"batch_rolled_back"`) {
		t.Fatalf("rolled-back sub-request audit = %#v", logs)
	}
}

func TestBatchSuccessIsAuditedOnlyByRecordHooks(t *testing.T) {
	h := newUsersAuditHarness(t)
	enableBatch(t, h)
	response := h.do(http.MethodPost, "/api/batch", batchBody(userPatch(h.user.Id, map[string]any{"name": "Batched"})), h.token)
	if response.Code != http.StatusOK {
		t.Fatalf("batch update = %d %s", response.Code, response.Body.String())
	}
	if logs := h.audits(t, auditActionBatchRejected); len(logs) != 0 {
		t.Fatalf("successful batch wrote a rejection row: %#v", logs)
	}
	logs := h.audits(t, auditActionProfileUpdated)
	if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].ResourceID != h.user.Id {
		t.Fatalf("batch update audit = %#v", logs)
	}
}

func TestBatchRejectionFailsWhenAuditCannotBeWritten(t *testing.T) {
	h := newUsersAuditHarness(t)
	h.app.Settings().Batch.Enabled = false
	h.app.OnRecordCreateExecute(pbadapter.CollectionAuditLogs).BindFunc(func(*core.RecordEvent) error {
		return errors.New("audit store unavailable")
	})
	response := h.do(http.MethodPost, "/api/batch", batchBody(userPatch(h.user.Id, map[string]any{"name": "Batched"})), h.token)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unaudited batch rejection = %d %s", response.Code, response.Body.String())
	}
}
