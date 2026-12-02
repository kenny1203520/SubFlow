package main

import (
	"net/http"
	"strings"
	"testing"

	pbadapter "subflow/internal/adapters/pocketbase"
	"subflow/internal/application"
)

func TestAnonymousAuditFloodCollapsesIntoOneMarkerPerWindow(t *testing.T) {
	h := newUsersAuditHarness(t)
	path := "/api/collections/" + pbadapter.CollectionCategories + "/records"
	const attempts = 40
	for i := 0; i < attempts; i++ {
		response := h.do(http.MethodPost, path, map[string]any{"name": "x"}, "")
		if response.Code < http.StatusBadRequest || response.Code == http.StatusInternalServerError {
			t.Fatalf("anonymous attempt %d = %d %s", i, response.Code, response.Body.String())
		}
	}
	if rows := h.audits(t, auditActionNativeRecordCreate); len(rows) != 30 {
		t.Fatalf("expected 30 anonymous rows before suppression, got %d", len(rows))
	}
	markers := h.audits(t, application.AuditActionAnonymousSuppressed)
	if len(markers) != 1 || markers[0].Outcome != "failure" || markers[0].ActorID != "" {
		t.Fatalf("expected one suppression marker, got %#v", markers)
	}
	if !strings.Contains(markers[0].Summary, `"suppressedAction":"`+auditActionNativeRecordCreate+`"`) {
		t.Fatalf("marker does not name the flooded action: %s", markers[0].Summary)
	}

	// Authenticated callers from the same IP are never limited, including
	// superusers whose rows carry no users actor.
	for i := 0; i < 3; i++ {
		h.do(http.MethodPost, path, map[string]any{"name": "x"}, h.token)
	}
	superuser := superuserToken(t, h)
	if response := h.do(http.MethodDelete, "/api/collections/"+pbadapter.CollectionCategories+"/records/missing1", nil, superuser); response.Code != http.StatusNotFound {
		t.Fatalf("superuser delete = %d %s", response.Code, response.Body.String())
	}
	if rows := h.audits(t, auditActionNativeRecordCreate); len(rows) != 33 {
		t.Fatalf("authenticated rows were suppressed: got %d create rows", len(rows))
	}
	if rows := h.audits(t, auditActionNativeRecordDelete); len(rows) != 1 {
		t.Fatalf("superuser row was suppressed: %#v", rows)
	}
}
