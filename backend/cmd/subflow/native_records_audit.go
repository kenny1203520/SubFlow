package main

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// Native record writes to collections other than users
// (/api/collections/{collection}/records[/{id}]) are not part of the SubFlow
// product surface; their access rules keep everyone but superusers out. A
// rejected write is still a security-relevant attempt, so it gets a failure
// row naming the collection, never the submitted values.

const (
	auditActionNativeRecordCreate = "record.created.native"
	auditActionNativeRecordUpdate = "record.updated.native"
	auditActionNativeRecordDelete = "record.deleted.native"
)

type nativeRecordAuditSummary struct {
	ActorType    string `json:"actorType"`
	ActorID      string `json:"actorId,omitempty"`
	Collection   string `json:"collection,omitempty"`
	FailureClass string `json:"failureClass"`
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
	if len(targetID) > 64 {
		targetID = targetID[:64]
	}
	return action, collection, targetID, true
}

func auditNativeRecordRejection(event *core.RequestEvent, encryptionKey, action, collection, targetID string) error {
	return auditRejectedRequest(event, "Record change audit could not be written.", func(requestErr error, code int) error {
		actorType, actorIDForSummary, actorID := pocketBaseAuditActor(event)
		summary := nativeRecordAuditSummary{ActorType: actorType, ActorID: actorIDForSummary, Collection: collection, FailureClass: recordFailureClass(requestErr, code)}
		return writeAudit(usersAuditContext(event), event.App, encryptionKey, actorID, action, "record", targetID, "failure", summary)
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
