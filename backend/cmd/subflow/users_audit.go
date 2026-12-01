package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/adapters"
	"subflow/internal/application"
)

// Native users-record writes (PATCH/DELETE /api/collections/users/records/{id})
// bypass /api/subflow/v1, so their audit rows are written here. The record
// hooks write the success row in the same transaction as the change; the
// router middleware records failures that PocketBase rejected before the
// hooks ran (access rules, missing record, malformed body).

const (
	usersAuditHandledKey = "subflowUsersAuditHandled"

	auditActionProfileUpdated = "account.profile.updated"
	auditActionAccountDeleted = "account.deleted"
	auditActionNativeCreate   = "account.created.native"
)

type usersRecordAuditSummary struct {
	ActorType         string   `json:"actorType"`
	ActorID           string   `json:"actorId,omitempty"`
	ChangedFields     []string `json:"changedFields,omitempty"`
	PasswordSubmitted bool     `json:"passwordSubmitted,omitempty"`
	FailureClass      string   `json:"failureClass,omitempty"`
}

func registerUsersRecordAudit(app core.App, encryptionKey string) {
	app.OnRecordUpdateRequest("users").BindFunc(func(event *core.RecordRequestEvent) error {
		return auditUsersRecordWrite(event, encryptionKey, auditActionProfileUpdated)
	})
	app.OnRecordDeleteRequest("users").BindFunc(func(event *core.RecordRequestEvent) error {
		return auditUsersRecordWrite(event, encryptionKey, auditActionAccountDeleted)
	})
	app.OnServe().BindFunc(func(serve *core.ServeEvent) error {
		serve.Router.BindFunc(func(event *core.RequestEvent) error {
			action, targetID, ok := usersRecordRoute(event)
			if !ok {
				return event.Next()
			}
			return auditUsersRecordRejection(event, encryptionKey, action, targetID)
		})
		return serve.Next()
	})
}

func auditUsersRecordWrite(event *core.RecordRequestEvent, encryptionKey, action string) error {
	event.Set(usersAuditHandledKey, true)
	original := event.App
	defer func() { event.App = original }()
	ctx := usersAuditContext(event.RequestEvent)
	summary := usersAuditSummary(event.RequestEvent, event.Collection, "")
	_, _, actorID := pocketBaseAuditActor(event.RequestEvent)
	targetID := event.Record.Id

	var successAuditErr error
	transactionErr := original.RunInTransaction(func(tx core.App) error {
		event.App = tx
		if err := event.Next(); err != nil {
			return err
		}
		if err := writeUsersAudit(ctx, tx, encryptionKey, actorID, action, targetID, "success", summary); err != nil {
			successAuditErr = err
			return err
		}
		return nil
	})
	if transactionErr == nil {
		return nil
	}
	summary.FailureClass = pocketBaseFailureClass(transactionErr, http.StatusInternalServerError)
	if successAuditErr != nil {
		summary.FailureClass = "audit_write_failed"
	}
	if err := writeUsersAudit(ctx, original, encryptionKey, actorID, action, targetID, "failure", summary); err != nil {
		return event.InternalServerError("Account change audit could not be written.", errors.Join(transactionErr, err))
	}
	if successAuditErr != nil {
		return event.InternalServerError("Account change was rolled back because its audit record could not be written.", successAuditErr)
	}
	return transactionErr
}

func auditUsersRecordRejection(event *core.RequestEvent, encryptionKey, action, targetID string) error {
	originalResponse := event.Response
	buffered := httptest.NewRecorder()
	event.Response = buffered
	requestErr := event.Next()
	event.Response = originalResponse
	handled, _ := event.Get(usersAuditHandledKey).(bool)
	if !handled && (requestErr != nil || buffered.Code >= http.StatusBadRequest) {
		collection, _ := event.App.FindCachedCollectionByNameOrId("users")
		summary := usersAuditSummary(event, collection, pocketBaseFailureClass(requestErr, buffered.Code))
		_, _, actorID := pocketBaseAuditActor(event)
		if err := writeUsersAudit(usersAuditContext(event), event.App, encryptionKey, actorID, action, targetID, "failure", summary); err != nil {
			event.App.Logger().Error("users record audit write failed", "action", action, "reason", "audit_write_failed")
			return event.InternalServerError("Account change audit could not be written.", errors.Join(requestErr, err))
		}
	}
	if requestErr != nil {
		return requestErr
	}
	replayResponse(originalResponse, buffered)
	return nil
}

// usersRecordRoute matches the native users record write endpoints, whether
// the collection is addressed by name or by id.
func usersRecordRoute(event *core.RequestEvent) (action, targetID string, ok bool) {
	parts := strings.Split(strings.Trim(event.Request.URL.Path, "/"), "/")
	if len(parts) < 4 || len(parts) > 5 || parts[0] != "api" || parts[1] != "collections" || parts[3] != "records" {
		return "", "", false
	}
	if parts[2] != "users" {
		collection, err := event.App.FindCachedCollectionByNameOrId(parts[2])
		if err != nil || collection.Name != "users" {
			return "", "", false
		}
	}
	switch {
	case len(parts) == 4 && event.Request.Method == http.MethodPost:
		return auditActionNativeCreate, "", true
	case len(parts) == 5 && event.Request.Method == http.MethodPatch:
		return auditActionProfileUpdated, parts[4], true
	case len(parts) == 5 && event.Request.Method == http.MethodDelete:
		return auditActionAccountDeleted, parts[4], true
	}
	return "", "", false
}

// usersAuditSummary names the submitted fields without their values. Only
// names that are real users fields are kept so arbitrary request keys cannot
// be written into the audit log; password inputs collapse to one flag.
func usersAuditSummary(event *core.RequestEvent, collection *core.Collection, failureClass string) usersRecordAuditSummary {
	actorType, actorIDForSummary, _ := pocketBaseAuditActor(event)
	summary := usersRecordAuditSummary{ActorType: actorType, ActorID: actorIDForSummary, FailureClass: failureClass}
	info, err := event.RequestInfo()
	if err != nil || info == nil {
		return summary
	}
	for name := range info.Body {
		switch name {
		case "password", "passwordConfirm", "oldPassword":
			summary.PasswordSubmitted = true
			continue
		}
		if collection != nil && collection.Fields.GetByName(name) != nil {
			summary.ChangedFields = append(summary.ChangedFields, name)
		}
	}
	sort.Strings(summary.ChangedFields)
	return summary
}

func usersAuditContext(event *core.RequestEvent) context.Context {
	return application.WithAuditRequestMeta(event.Request.Context(), application.AuditRequestMeta{IP: event.RealIP(), UserAgent: event.Request.UserAgent()})
}

func writeUsersAudit(ctx context.Context, app core.App, encryptionKey, actorID, action, targetID, outcome string, summary usersRecordAuditSummary) error {
	encoded, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		return err
	}
	return application.New(stores, encryptionKey).RecordAudit(ctx, actorID, "", action, "user", targetID, outcome, string(encoded))
}
