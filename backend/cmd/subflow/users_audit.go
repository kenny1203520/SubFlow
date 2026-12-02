package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"subflow/internal/adapters"
	"subflow/internal/application"
)

// Native users-record writes (POST /api/collections/users/records and
// PATCH/DELETE /api/collections/users/records/{id}) bypass /api/subflow/v1,
// so their audit rows are written here. The record
// hooks write the success row in the same transaction as the change; the
// router middleware records failures that PocketBase rejected before the
// hooks ran (access rules, missing record, malformed body).
//
// POST /api/batch runs the same record handlers inside one transaction, so a
// rejected sub-request rolls back every hook-written row. The batch route
// middleware therefore records one batch.rejected row for any failed batch
// plus a failure row for each users sub-request it contained.

const (
	usersAuditHandledKey = "subflowUsersAuditHandled"

	auditActionProfileUpdated = "account.profile.updated"
	auditActionAccountDeleted = "account.deleted"
	auditActionNativeCreate   = "account.created.native"
	auditActionBatchRejected  = "batch.rejected"

	usersBatchTargetsKey = "subflowUsersBatchTargets"
)

type usersBatchTarget struct {
	index            int
	action, targetID string
}

type usersRecordAuditSummary struct {
	ActorType         string   `json:"actorType"`
	ActorID           string   `json:"actorId,omitempty"`
	ChangedFields     []string `json:"changedFields,omitempty"`
	PasswordSubmitted bool     `json:"passwordSubmitted,omitempty"`
	FailureClass      string   `json:"failureClass,omitempty"`
}

func registerUsersRecordAudit(app core.App, encryptionKey string) {
	registerNativeRecordAudit(app, encryptionKey)
	app.OnRecordCreateRequest("users").BindFunc(func(event *core.RecordRequestEvent) error {
		return auditUsersRecordWrite(event, encryptionKey, auditActionNativeCreate)
	})
	app.OnRecordUpdateRequest("users").BindFunc(func(event *core.RecordRequestEvent) error {
		return auditUsersRecordWrite(event, encryptionKey, auditActionProfileUpdated)
	})
	app.OnRecordDeleteRequest("users").BindFunc(func(event *core.RecordRequestEvent) error {
		return auditUsersRecordWrite(event, encryptionKey, auditActionAccountDeleted)
	})
	app.OnBatchRequest().BindFunc(func(event *core.BatchRequestEvent) error {
		event.Set(usersBatchTargetsKey, usersBatchTargets(event.App, event.Batch))
		return event.Next()
	})
	app.OnServe().BindFunc(func(serve *core.ServeEvent) error {
		serve.Router.BindFunc(func(event *core.RequestEvent) error {
			if event.Request.Method == http.MethodPost && strings.Trim(event.Request.URL.Path, "/") == "api/batch" {
				return auditBatchRejection(event, encryptionKey)
			}
			if action, targetID, ok := usersRecordRoute(event); ok {
				return auditUsersRecordRejection(event, encryptionKey, action, targetID)
			}
			if action, collection, targetID, ok := nativeRecordWriteRoute(event); ok {
				return auditNativeRecordRejection(event, encryptionKey, action, collection, targetID)
			}
			return event.Next()
		})
		return serve.Next()
	})
}

func auditUsersRecordWrite(event *core.RecordRequestEvent, encryptionKey, action string) error {
	event.Set(usersAuditHandledKey, true)
	original := event.App
	defer func() { event.App = original }()
	ctx := auditRequestContext(event.RequestEvent)
	summary := usersAuditSummary(event.RequestEvent, event.Collection, "")
	_, _, actorID := pocketBaseAuditActor(event.RequestEvent)
	targetID := event.Record.Id

	var successAuditErr error
	transactionErr := original.RunInTransaction(func(tx core.App) error {
		event.App = tx
		if err := event.Next(); err != nil {
			return err
		}
		// A create has no id until it is saved.
		if err := writeUsersAudit(ctx, tx, encryptionKey, actorID, action, event.Record.Id, "success", summary); err != nil {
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
	return auditRejectedRequest(event, "Account change audit could not be written.", func(requestErr error, code int) error {
		if handled, _ := event.Get(usersAuditHandledKey).(bool); handled {
			return nil
		}
		collection, _ := event.App.FindCachedCollectionByNameOrId("users")
		summary := usersAuditSummary(event, collection, pocketBaseFailureClass(requestErr, code))
		_, _, actorID := pocketBaseAuditActor(event)
		return writeUsersAudit(auditRequestContext(event), event.App, encryptionKey, actorID, action, targetID, "failure", summary)
	})
}

// auditBatchRejection writes the failure rows for a batch that PocketBase
// refused or whose transaction rolled back.
func auditBatchRejection(event *core.RequestEvent, encryptionKey string) error {
	return auditRejectedRequest(event, "Batch audit could not be written.", func(requestErr error, code int) error {
		summary := usersAuditSummary(event, nil, pocketBaseFailureClass(requestErr, code))
		_, _, actorID := pocketBaseAuditActor(event)
		ctx := auditRequestContext(event)
		if err := writeAudit(ctx, event.App, encryptionKey, actorID, auditActionBatchRejected, "batch", "", "failure", summary); err != nil {
			return err
		}
		failedIndex, failedClass := batchFailedRequest(requestErr)
		targets, _ := event.Get(usersBatchTargetsKey).([]usersBatchTarget)
		for _, target := range targets {
			targetSummary := usersRecordAuditSummary{ActorType: summary.ActorType, ActorID: summary.ActorID, FailureClass: "batch_rolled_back"}
			if target.index == failedIndex {
				targetSummary.FailureClass = failedClass
			}
			if err := writeUsersAudit(ctx, event.App, encryptionKey, actorID, target.action, target.targetID, "failure", targetSummary); err != nil {
				return err
			}
		}
		return nil
	})
}

// auditRejectedRequest runs the rest of the chain against a buffered
// response and calls writeFailure when PocketBase rejected the request. A
// failure row that cannot be written turns the response into a 500 rather
// than letting the rejection go unrecorded.
func auditRejectedRequest(event *core.RequestEvent, auditFailedMessage string, writeFailure func(requestErr error, code int) error) error {
	originalResponse := event.Response
	buffered := httptest.NewRecorder()
	event.Response = buffered
	requestErr := event.Next()
	event.Response = originalResponse
	if requestErr != nil || buffered.Code >= http.StatusBadRequest {
		if err := writeFailure(requestErr, buffered.Code); err != nil {
			event.App.Logger().Error("rejected request audit write failed", "path", event.Request.URL.Path, "reason", "audit_write_failed")
			return event.InternalServerError(auditFailedMessage, errors.Join(requestErr, err))
		}
	}
	if requestErr != nil {
		return requestErr
	}
	replayResponse(originalResponse, buffered)
	return nil
}

// batchFailedRequest reads which sub-request PocketBase reported as failed
// and that sub-request's own failure class.
func batchFailedRequest(err error) (int, string) {
	var apiErr *router.ApiError
	if !errors.As(err, &apiErr) {
		return -1, ""
	}
	data, _ := apiErr.RawData().(validation.Errors)
	requests, _ := data["requests"].(validation.Errors)
	for key, itemErr := range requests {
		index, convErr := strconv.Atoi(key)
		var batchErr *apis.BatchResponseError
		if convErr != nil || !errors.As(itemErr, &batchErr) {
			continue
		}
		resolved, _ := batchErr.Resolve(map[string]any{}).(map[string]any)
		if inner, ok := resolved["response"].(*router.ApiError); ok && inner != nil {
			return index, pocketBaseFailureClass(inner, inner.Status)
		}
		return index, "request_failed"
	}
	return -1, ""
}

// usersBatchTargets lists the batch sub-requests that write users records.
// An upsert (PUT) with an id is matched as an update, without one as a create.
func usersBatchTargets(app core.App, batch []*core.InternalRequest) []usersBatchTarget {
	var targets []usersBatchTarget
	for index, request := range batch {
		if request == nil {
			continue
		}
		path, _, _ := strings.Cut(request.URL, "?")
		method := strings.ToUpper(request.Method)
		if method == http.MethodPut {
			method = http.MethodPost
			if id, _ := request.Body["id"].(string); id != "" {
				method, path = http.MethodPatch, strings.TrimRight(path, "/")+"/"+id
			}
		}
		if action, targetID, ok := usersRecordTarget(app, method, path); ok {
			targets = append(targets, usersBatchTarget{index: index, action: action, targetID: targetID})
		}
	}
	return targets
}

func usersRecordRoute(event *core.RequestEvent) (action, targetID string, ok bool) {
	return usersRecordTarget(event.App, event.Request.Method, event.Request.URL.Path)
}

// usersRecordTarget matches the native users record write endpoints, whether
// the collection is addressed by name or by id.
func usersRecordTarget(app core.App, method, path string) (action, targetID string, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 4 || len(parts) > 5 || parts[0] != "api" || parts[1] != "collections" || parts[3] != "records" {
		return "", "", false
	}
	if parts[2] != "users" {
		collection, err := app.FindCachedCollectionByNameOrId(parts[2])
		if err != nil || collection.Name != "users" {
			return "", "", false
		}
	}
	switch {
	case len(parts) == 4 && method == http.MethodPost:
		return auditActionNativeCreate, "", true
	case len(parts) == 5 && method == http.MethodPatch:
		return auditActionProfileUpdated, parts[4], true
	case len(parts) == 5 && method == http.MethodDelete:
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

func writeUsersAudit(ctx context.Context, app core.App, encryptionKey, actorID, action, targetID, outcome string, summary usersRecordAuditSummary) error {
	return writeAudit(ctx, app, encryptionKey, actorID, action, "user", targetID, outcome, summary)
}

func writeAudit(ctx context.Context, app core.App, encryptionKey, actorID, action, resource, targetID, outcome string, summary any) error {
	encoded, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		return err
	}
	return application.New(stores, encryptionKey).RecordAudit(ctx, actorID, "", action, resource, targetID, outcome, string(encoded))
}

// auditRequestContext attaches the caller's IP and user agent, and whether
// the request was unauthenticated, for every audit row this request writes.
func auditRequestContext(event *core.RequestEvent) context.Context {
	return application.WithAuditRequestMeta(event.Request.Context(), application.AuditRequestMeta{IP: event.RealIP(), UserAgent: event.Request.UserAgent(), Anonymous: event.Auth == nil})
}
