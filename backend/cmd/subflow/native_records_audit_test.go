package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

func TestNativeRecordRuleRejectionsAreAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	cases := []struct {
		name, method, path, token, action, collection, resourceID, class string
	}{
		{"anonymous create", http.MethodPost, "/api/collections/" + pbadapter.CollectionCategories + "/records", "", auditActionNativeRecordCreate, pbadapter.CollectionCategories, "", ""},
		{"user update", http.MethodPatch, "/api/collections/" + pbadapter.CollectionAuditLogs + "/records/abc123", h.token, auditActionNativeRecordUpdate, pbadapter.CollectionAuditLogs, "abc123", ""},
		{"user delete", http.MethodDelete, "/api/collections/" + pbadapter.CollectionGroups + "/records/grp123", h.token, auditActionNativeRecordDelete, pbadapter.CollectionGroups, "grp123", ""},
		{"unknown collection", http.MethodDelete, "/api/collections/secret-name/records/x1", h.token, auditActionNativeRecordDelete, "", "x1", "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := h.do(tc.method, tc.path, map[string]any{"name": "smuggled-value"}, tc.token)
			if response.Code < http.StatusBadRequest {
				t.Fatalf("%s %s = %d %s", tc.method, tc.path, response.Code, response.Body.String())
			}
			var row *string
			for _, log := range h.audits(t, tc.action) {
				if log.Outcome == "failure" && log.Resource == "record" && log.ResourceID == tc.resourceID && strings.Contains(log.Summary, `"collection":"`+tc.collection+`"`) == (tc.collection != "") {
					summary := log.Summary
					row = &summary
				}
			}
			if row == nil {
				t.Fatalf("missing %s failure row for %s", tc.action, tc.path)
			}
			if strings.Contains(*row, "smuggled-value") || strings.Contains(*row, "secret-name") || strings.Contains(*row, "smtp") {
				t.Fatalf("native record audit leaked request text or misclassified: %s", *row)
			}
			if tc.class != "" && !strings.Contains(*row, `"failureClass":"`+tc.class+`"`) {
				t.Fatalf("expected failure class %q: %s", tc.class, *row)
			}
		})
	}
}

func TestNativeRecordSuccessWritesNoFailureRow(t *testing.T) {
	h := newUsersAuditHarness(t)
	scratch := core.NewBaseCollection("scratch")
	scratch.Fields.Add(&core.TextField{Name: "title"})
	if err := h.app.Save(scratch); err != nil {
		t.Fatal(err)
	}
	response := h.do(http.MethodPost, "/api/collections/scratch/records", map[string]any{"title": "kept"}, superuserToken(t, h))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"title":"kept"`) {
		t.Fatalf("superuser create = %d %s", response.Code, response.Body.String())
	}
	if logs := h.audits(t, auditActionNativeRecordCreate); len(logs) != 0 {
		t.Fatalf("successful write produced failure rows: %#v", logs)
	}
}

func TestNativeRecordRejectionFailsWhenAuditCannotBeWritten(t *testing.T) {
	h := newUsersAuditHarness(t)
	h.app.OnRecordCreateExecute(pbadapter.CollectionAuditLogs).BindFunc(func(*core.RecordEvent) error {
		return errors.New("audit store unavailable")
	})
	response := h.do(http.MethodPost, "/api/collections/"+pbadapter.CollectionCategories+"/records", map[string]any{"name": "x"}, h.token)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unaudited rejection = %d %s", response.Code, response.Body.String())
	}
}
