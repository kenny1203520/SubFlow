package main

import (
	"encoding/json"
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

func newScratchCollection(t *testing.T, h *usersAuditHarness) {
	t.Helper()
	scratch := core.NewBaseCollection("scratch")
	scratch.Fields.Add(&core.TextField{Name: "title"})
	if err := h.app.Save(scratch); err != nil {
		t.Fatal(err)
	}
}

func TestNativeRecordWritesAreAuditedOnSuccess(t *testing.T) {
	h := newUsersAuditHarness(t)
	newScratchCollection(t, h)
	token := superuserToken(t, h)
	created := h.do(http.MethodPost, "/api/collections/scratch/records", map[string]any{"title": "secret-title", "bogus": "smuggled-value"}, token)
	if created.Code != http.StatusOK {
		t.Fatalf("superuser create = %d %s", created.Code, created.Body.String())
	}
	var record struct{ ID string }
	if err := json.Unmarshal(created.Body.Bytes(), &record); err != nil || record.ID == "" {
		t.Fatalf("create response %s: %v", created.Body.String(), err)
	}
	if response := h.do(http.MethodPatch, "/api/collections/scratch/records/"+record.ID, map[string]any{"title": "secret-update"}, token); response.Code != http.StatusOK {
		t.Fatalf("superuser update = %d %s", response.Code, response.Body.String())
	}
	if response := h.do(http.MethodDelete, "/api/collections/scratch/records/"+record.ID, nil, token); response.Code != http.StatusNoContent {
		t.Fatalf("superuser delete = %d %s", response.Code, response.Body.String())
	}
	for _, action := range []string{auditActionNativeRecordCreate, auditActionNativeRecordUpdate, auditActionNativeRecordDelete} {
		logs := h.audits(t, action)
		if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].Resource != "record" || logs[0].ResourceID != record.ID {
			t.Fatalf("%s rows = %#v", action, logs)
		}
		summary := logs[0].Summary
		if !strings.Contains(summary, `"collection":"scratch"`) || !strings.Contains(summary, `"actorType":"pocketbase_superuser"`) {
			t.Fatalf("%s summary = %s", action, summary)
		}
		if strings.Contains(summary, "secret-") || strings.Contains(summary, "smuggled") || strings.Contains(summary, "bogus") {
			t.Fatalf("%s summary leaked request text: %s", action, summary)
		}
		if action != auditActionNativeRecordDelete && !strings.Contains(summary, `"changedFields":["title"]`) {
			t.Fatalf("%s summary lost field names: %s", action, summary)
		}
	}
}

func TestNativeAuditLogDeletionIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	newScratchCollection(t, h)
	token := superuserToken(t, h)
	if response := h.do(http.MethodPost, "/api/collections/scratch/records", map[string]any{"title": "x"}, token); response.Code != http.StatusOK {
		t.Fatalf("superuser create = %d %s", response.Code, response.Body.String())
	}
	target := h.audits(t, auditActionNativeRecordCreate)[0]
	path := "/api/collections/" + pbadapter.CollectionAuditLogs + "/records/" + target.ID
	if response := h.do(http.MethodDelete, path, nil, token); response.Code != http.StatusNoContent {
		t.Fatalf("superuser audit delete = %d %s", response.Code, response.Body.String())
	}
	logs := h.audits(t, auditActionNativeRecordDelete)
	if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].ResourceID != target.ID || !strings.Contains(logs[0].Summary, `"collection":"`+pbadapter.CollectionAuditLogs+`"`) {
		t.Fatalf("audit log deletion rows = %#v", logs)
	}
}

func TestNativeRecordWriteRollsBackWhenSuccessAuditFails(t *testing.T) {
	h := newUsersAuditHarness(t)
	newScratchCollection(t, h)
	h.app.OnRecordCreateExecute(pbadapter.CollectionAuditLogs).BindFunc(func(event *core.RecordEvent) error {
		if strings.Contains(event.Record.GetString("outcome"), "success") {
			return errors.New("audit store unavailable")
		}
		return event.Next()
	})
	response := h.do(http.MethodPost, "/api/collections/scratch/records", map[string]any{"title": "kept?"}, superuserToken(t, h))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unaudited create = %d %s", response.Code, response.Body.String())
	}
	if count, err := h.app.CountRecords("scratch"); err != nil || count != 0 {
		t.Fatalf("record survived a failed success audit: count=%d err=%v", count, err)
	}
	logs := h.audits(t, auditActionNativeRecordCreate)
	if len(logs) != 1 || logs[0].Outcome != "failure" {
		t.Fatalf("expected one failure row, got %#v", logs)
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
