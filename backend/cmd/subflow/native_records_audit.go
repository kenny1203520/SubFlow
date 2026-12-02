package main

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// Native record writes to collections other than users
// (/api/collections/{collection}/records[/{id}]) are not part of the SubFlow
// product surface; their access rules keep everyone but superusers out. An
// allowed write gets a success row in the same transaction as the change, and
// a rejected one gets a failure row from the router middleware. Rows name the
// collection and the submitted field names, never the submitted values.
// audit_logs itself is included: the request hooks below fire only for API
// requests, not for the internal save that writes the row, so nothing recurses.

const (
	auditActionNativeRecordCreate = "record.created.native"
	auditActionNativeRecordUpdate = "record.updated.native"
	auditActionNativeRecordDelete = "record.deleted.native"
)

type nativeRecordAuditSummary struct {
	ActorType     string   `json:"actorType"`
	ActorID       string   `json:"actorId,omitempty"`
	Collection    string   `json:"collection,omitempty"`
	ChangedFields []string `json:"changedFields,omitempty"`
	FailureClass  string   `json:"failureClass,omitempty"`
}

func registerNativeRecordAudit(app core.App, encryptionKey string) {
	app.OnRecordCreateRequest().BindFunc(func(event *core.RecordRequestEvent) error {
		return auditNativeRecordWrite(event, encryptionKey, auditActionNativeRecordCreate)
	})
	app.OnRecordUpdateRequest().BindFunc(func(event *core.RecordRequestEvent) error {
		return auditNativeRecordWrite(event, encryptionKey, auditActionNativeRecordUpdate)
	})
	app.OnRecordDeleteRequest().BindFunc(func(event *core.RecordRequestEvent) error {
		return auditNativeRecordWrite(event, encryptionKey, auditActionNativeRecordDelete)
	})
}

// auditNativeRecordWrite writes the success row inside the change's
// transaction. Any error rolls both back and reaches the router middleware,
// which writes the failure row. users has its own hooks in users_audit.go.
func auditNativeRecordWrite(event *core.RecordRequestEvent, encryptionKey, action string) error {
	if event.Collection.Name == "users" {
		return event.Next()
	}
	original := event.App
	defer func() { event.App = original }()
	actorType, actorIDForSummary, actorID := pocketBaseAuditActor(event.RequestEvent)
	summary := nativeRecordAuditSummary{ActorType: actorType, ActorID: actorIDForSummary, Collection: event.Collection.Name}
	if action != auditActionNativeRecordDelete {
		summary.ChangedFields = submittedFieldNames(event.RequestEvent, event.Collection)
	}
	var auditErr error
	err := original.RunInTransaction(func(tx core.App) error {
		event.App = tx
		if err := event.Next(); err != nil {
			return err
		}
		auditErr = writeAudit(auditRequestContext(event.RequestEvent), tx, encryptionKey, actorID, action, "record", clipID(event.Record.Id), "success", summary)
		return auditErr
	})
	if auditErr != nil {
		return event.InternalServerError("Record change was rolled back because its audit record could not be written.", auditErr)
	}
	return err
}

// submittedFieldNames keeps only names that are real fields of the
// collection, so arbitrary request keys never reach the log.
func submittedFieldNames(event *core.RequestEvent, collection *core.Collection) []string {
	info, err := event.RequestInfo()
	if err != nil || info == nil {
		return nil
	}
	var names []string
	for name := range info.Body {
		if collection.Fields.GetByName(name) != nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func clipID(id string) string {
	if len(id) > 64 {
		return id[:64]
	}
	return id
}

// nativeRecordWriteRoute matches a record write on any collection other than
// users. The collection is reported by its stored name, or left blank when
// the path names no collection, so request text never reaches the log.
func nativeRecordWriteRoute(event *core.RequestEvent) (action, collection, targetID string, ok bool) {
	parts := strings.Split(strings.Trim(event.Request.URL.Path, "/"), "/")
	if len(parts) < 4 || len(parts) > 5 || parts[0] != "api" || parts[1] != "collections" || parts[3] != "records" {
		return "", "", "", false
	}
	switch {
	case len(parts) == 4 && event.Request.Method == http.MethodPost:
		action = auditActionNativeRecordCreate
	case len(parts) == 5 && event.Request.Method == http.MethodPatch:
		action, targetID = auditActionNativeRecordUpdate, parts[4]
	case len(parts) == 5 && event.Request.Method == http.MethodDelete:
		action, targetID = auditActionNativeRecordDelete, parts[4]
	default:
		return "", "", "", false
	}
	if found, err := event.App.FindCachedCollectionByNameOrId(parts[2]); err == nil {
		if found.Name == "users" {
			return "", "", "", false
		}
		collection = found.Name
	}
	return action, collection, clipID(targetID), true
}

func auditNativeRecordRejection(event *core.RequestEvent, encryptionKey, action, collection, targetID string) error {
	return auditRejectedRequest(event, "Record change audit could not be written.", func(requestErr error, code int) error {
		actorType, actorIDForSummary, actorID := pocketBaseAuditActor(event)
		summary := nativeRecordAuditSummary{ActorType: actorType, ActorID: actorIDForSummary, Collection: collection, FailureClass: recordFailureClass(requestErr, code)}
		return writeAudit(auditRequestContext(event), event.App, encryptionKey, actorID, action, "record", targetID, "failure", summary)
	})
}

// recordFailureClass classifies by status alone. pocketBaseFailureClass reads
// a bare 400 as an SMTP failure, which a record write never is.
func recordFailureClass(err error, status int) string {
	var apiErr *router.ApiError
	if errors.As(err, &apiErr) {
		status = apiErr.Status
	}
	switch status {
	case http.StatusBadRequest:
		return "request_invalid"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	}
	return "request_failed"
}
