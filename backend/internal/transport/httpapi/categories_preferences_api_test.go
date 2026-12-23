package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"subflow/internal/domain"
)

// newAuditRow fails unless exactly one more action/outcome row exists than
// before, and returns it so its fields can be checked.
func newAuditRow(t *testing.T, f *apiFixture, action, outcome string, before int) domain.AuditLog {
	t.Helper()
	rows := apiAuditRows(t, f, action, outcome)
	if len(rows) != before+1 {
		t.Fatalf("expected %d %s/%s rows, got %#v", before+1, action, outcome, rows)
	}
	return rows[0]
}

func TestCategoryEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "categories-owner@example.com")
	member := f.createUser(t, "categories-member@example.com")
	outsider := f.createUser(t, "categories-outsider@example.com")
	group := f.seedGroup(t, owner.Id, member.Id)
	const categories = "/api/subflow/v1/categories"
	created := func() int { return len(apiAuditRows(t, f, "category.created", "failure")) }
	updated := func() int { return len(apiAuditRows(t, f, "category.updated", "failure")) }

	f.call(t, owner, http.MethodPost, categories, `{"scope":"personal","customName":"Groceries"}`, http.StatusCreated, `"customName":"Groceries"`)
	apiAuditRow(t, f, "category.created", "success", `"name":"Groceries"`)
	groceries := personalCategoryID(t, f, owner.Id, "Groceries")

	n := created()
	f.call(t, owner, http.MethodPost, categories, `{`, http.StatusBadRequest, `"code":"invalid_request"`)
	if row := newAuditRow(t, f, "category.created", "failure", n); !strings.Contains(row.Summary, `"reason":"invalid_request"`) {
		t.Fatalf("malformed create row %#v", row)
	}
	n = created()
	f.call(t, owner, http.MethodPost, categories, `{"scope":"personal","customName":"  "}`, http.StatusBadRequest, `"code":"invalid_request"`)
	newAuditRow(t, f, "category.created", "failure", n)
	n = created()
	f.call(t, owner, http.MethodPost, categories, `{"scope":"personal","customName":"groceries"}`, http.StatusConflict, `"code":"conflict"`)
	newAuditRow(t, f, "category.created", "failure", n)
	n = created()
	f.call(t, outsider, http.MethodPost, categories, `{"scope":"group","groupId":"`+group.ID+`","customName":"Rent"}`, http.StatusForbidden, `"code":"forbidden"`)
	if row := newAuditRow(t, f, "category.created", "failure", n); row.GroupID != group.ID || row.ActorID != outsider.Id {
		t.Fatalf("outsider group create row %#v", row)
	}

	n = updated()
	f.call(t, outsider, http.MethodPatch, categories+"/"+groceries, `{"customName":"Mine now"}`, http.StatusForbidden, `"code":"forbidden"`)
	if row := newAuditRow(t, f, "category.updated", "failure", n); row.ResourceID != groceries || strings.Contains(row.Summary, "Mine now") {
		t.Fatalf("cross-account update row %#v", row)
	}
	n = updated()
	f.call(t, outsider, http.MethodDelete, categories+"/"+groceries, "", http.StatusForbidden, `"code":"forbidden"`)
	newAuditRow(t, f, "category.updated", "failure", n)
	n = updated()
	f.call(t, owner, http.MethodPatch, categories+"/missing-category", `{"customName":"Ghost"}`, http.StatusNotFound, `"code":"not_found"`)
	newAuditRow(t, f, "category.updated", "failure", n)
	n = updated()
	f.call(t, owner, http.MethodPatch, categories+"/"+groceries, `{`, http.StatusBadRequest, `"code":"invalid_request"`)
	if row := newAuditRow(t, f, "category.updated", "failure", n); row.ResourceID != groceries || !strings.Contains(row.Summary, `"reason":"invalid_request"`) {
		t.Fatalf("malformed update row %#v", row)
	}

	f.call(t, owner, http.MethodPatch, categories+"/"+groceries, `{"customName":"Food"}`, http.StatusOK, `"customName":"Food"`)
	apiAuditRow(t, f, "category.updated", "success", `Food`)
	f.call(t, owner, http.MethodDelete, categories+"/"+groceries, "", http.StatusOK, `"archived":true`)
	apiAuditRow(t, f, "category.updated", "success", `archived`)

	original := f.service.Stores.Audits
	f.service.Stores.Audits = attachmentAuditFailure{original}
	n = created()
	f.call(t, owner, http.MethodPost, categories, `{"scope":"personal","customName":"Unaudited"}`, http.StatusServiceUnavailable, `"code":"audit_unavailable"`)
	newAuditRow(t, f, "category.created", "failure", n)
	if id := findPersonalCategory(t, f, owner.Id, "Unaudited"); id != "" {
		t.Fatalf("category %s was kept although its success audit failed", id)
	}
	f.service.Stores.Audits = attachmentEveryAuditFailure{original}
	f.call(t, owner, http.MethodPost, categories, `{`, http.StatusServiceUnavailable, `"code":"audit_unavailable"`)
	f.service.Stores.Audits = original
}

func TestNotificationPreferenceEndpointAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	user := f.createUser(t, "preferences-user@example.com")
	const preferences = "/api/subflow/v1/notifications/preferences"
	ctx := context.Background()

	f.call(t, user, http.MethodPatch, preferences, `{"tasksEmail":false,"securityEmail":false}`, http.StatusOK, `"securityEmail":true`)
	if rows := apiAuditRows(t, f, "notification.preferences.updated", "success"); len(rows) != 1 || rows[0].ResourceID != user.Id || rows[0].ActorID != user.Id {
		t.Fatalf("preference success rows %#v", rows)
	}
	stored, err := f.stores.Notifications.GetPreferences(ctx, user.Id)
	if err != nil || stored.TasksEmail || !stored.SecurityEmail {
		t.Fatalf("stored preferences %#v %v", stored, err)
	}

	f.call(t, user, http.MethodPatch, preferences, `{`, http.StatusBadRequest, `"code":"invalid_request"`)
	if row := newAuditRow(t, f, "notification.preferences.updated", "failure", 0); row.ResourceID != user.Id || !strings.Contains(row.Summary, `"reason":"invalid_request"`) {
		t.Fatalf("malformed preference row %#v", row)
	}

	original := f.service.Stores.Audits
	f.service.Stores.Audits = attachmentAuditFailure{original}
	f.call(t, user, http.MethodPatch, preferences, `{"tasksEmail":true}`, http.StatusServiceUnavailable, `"code":"audit_unavailable"`)
	f.service.Stores.Audits = original
	newAuditRow(t, f, "notification.preferences.updated", "failure", 1)
	if stored, err = f.stores.Notifications.GetPreferences(ctx, user.Id); err != nil || stored.TasksEmail {
		t.Fatalf("preferences changed although the success audit failed: %#v %v", stored, err)
	}

	f.call(t, nil, http.MethodPatch, preferences, `{"tasksEmail":true}`, http.StatusUnauthorized, `"status":401`)
}

func findPersonalCategory(t *testing.T, f *apiFixture, userID, name string) string {
	t.Helper()
	values, err := f.stores.Categories.List(context.Background(), userID, "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range values {
		if value.Scope == "personal" && value.CustomName == name {
			return value.ID
		}
	}
	return ""
}

func personalCategoryID(t *testing.T, f *apiFixture, userID, name string) string {
	t.Helper()
	id := findPersonalCategory(t, f, userID, name)
	if id == "" {
		t.Fatalf("personal category %q not found", name)
	}
	return id
}
