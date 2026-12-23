package application

import (
	"context"
	"errors"
	"log/slog"

	"subflow/internal/domain"
)

var failureReasons = []struct {
	err    error
	reason string
}{
	{domain.ErrAuditUnavailable, "audit_unavailable"},
	{domain.ErrInvalid, "invalid_input"},
	{domain.ErrForbidden, "forbidden"},
	{domain.ErrNotFound, "not_found"},
	{domain.ErrConflict, "conflict"},
	{domain.ErrConfiguration, "configuration_error"},
	{domain.ErrSetupDisabled, "setup_disabled"},
	{domain.ErrSetupToken, "invalid_token"},
	{domain.ErrRateUnavailable, "rate_unavailable"},
}

// reasonedError carries a failure reason more specific than its sentinel
// cause, so an inner function can name it while one wrapper writes the row.
type reasonedError struct {
	reason string
	err    error
}

func (e reasonedError) Error() string { return e.err.Error() }
func (e reasonedError) Unwrap() error { return e.err }

func withReason(reason string, err error) error {
	return reasonedError{reason: reason, err: err}
}

func failureReason(err error) string {
	var reasoned reasonedError
	if errors.As(err, &reasoned) {
		return reasoned.reason
	}
	for _, entry := range failureReasons {
		if errors.Is(err, entry.err) {
			return entry.reason
		}
	}
	return "operation_failed"
}

func (s *Service) auditedFailure(ctx context.Context, actor, groupID, action, resource, resourceID, reason string, cause error) error {
	return s.auditedFailureDetails(ctx, actor, groupID, action, resource, resourceID, map[string]any{"reason": reason}, cause)
}

func (s *Service) auditedFailureDetails(ctx context.Context, actor, groupID, action, resource, resourceID string, details map[string]any, cause error) error {
	if _, ok := details["reason"]; !ok {
		details["reason"] = failureReason(cause)
	}
	reason := details["reason"]
	if groupID != "" {
		if _, err := s.Stores.Groups.Get(ctx, groupID); err != nil {
			details["group_id"] = clipAuditID(groupID)
			groupID = ""
		}
	}
	resourceID = clipAuditID(resourceID)
	if err := s.audit(ctx, actor, groupID, action, resource, resourceID, "failure", encodeAuditSummary(details, nil)); err != nil {
		slog.ErrorContext(ctx, "failure audit could not be persisted", "action", action, "reason", reason, "audit_error", err)
		return errors.Join(domain.ErrAuditUnavailable, err, cause)
	}
	return cause
}

func clipAuditID(id string) string {
	if len(id) > 64 {
		return id[:64]
	}
	return id
}

func (s *Service) RecordRequestFailure(ctx context.Context, actor, groupID, action, resource, resourceID string) error {
	return s.auditedFailure(ctx, actor, groupID, action, resource, resourceID, "invalid_request", domain.ErrInvalid)
}
