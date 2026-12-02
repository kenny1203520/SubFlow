package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"subflow/internal/auditflood"
	"subflow/internal/domain"
	"subflow/internal/ports"
)

var systemRolePermissions = map[string]struct{}{
	"system.roles.manage":    {},
	"system.users.assign":    {},
	"system.audit.read":      {},
	"system.settings.manage": {},
}

var groupRolePermissions = map[string]struct{}{
	"group.view":                      {},
	"group.settings.manage":           {},
	"group.members.manage":            {},
	"group.roles.manage":              {},
	"group.audit.read":                {},
	"ledger.expenses.read":            {},
	"ledger.expenses.write":           {},
	"ledger.records.historical_write": {},
	"ledger.expenses.delete":          {},
	"ledger.incomes.read":             {},
	"ledger.incomes.write":            {},
	"ledger.incomes.delete":           {},
	"ledger.subscriptions.read":       {},
	"ledger.subscriptions.write":      {},
	"ledger.subscriptions.delete":     {},
	"ledger.settlements.read":         {},
	"ledger.settlements.create":       {},
	"ledger.settlements.update":       {},
	"ledger.settlements.delete":       {},
	"ledger.settlements.manage":       {},
	"ledger.attachments.read":         {},
	"ledger.attachments.upload":       {},
	"ledger.attachments.delete":       {},
	"ledger.share.manage":             {},
	"categories.manage":               {},
}

func allowedRolePermission(scope, permission string) bool {
	if scope == "system" {
		_, ok := systemRolePermissions[permission]
		return ok
	}
	_, ok := groupRolePermissions[permission]
	return ok
}

// validRolePermissions rejects unknown values and the legacy wildcard. A
// wildcard used to silently grant every current and future permission, making
// a role-management grant an escalation path instead of a delegation tool.
func validRolePermissions(scope string, permissions []string) bool {
	seen := make(map[string]struct{}, len(permissions))
	for _, permission := range permissions {
		if permission == "" || !allowedRolePermission(scope, permission) {
			return false
		}
		if _, duplicate := seen[permission]; duplicate {
			return false
		}
		seen[permission] = struct{}{}
	}
	return true
}

func filterRolePermissions(scope string, permissions []string) []string {
	result := make([]string, 0, len(permissions))
	seen := make(map[string]struct{}, len(permissions))
	for _, permission := range permissions {
		if !allowedRolePermission(scope, permission) {
			continue
		}
		if _, duplicate := seen[permission]; duplicate {
			continue
		}
		seen[permission] = struct{}{}
		result = append(result, permission)
	}
	return result
}

func addedPermissions(before, after []string) []string {
	known := make(map[string]struct{}, len(before))
	for _, permission := range before {
		known[permission] = struct{}{}
	}
	result := make([]string, 0, len(after))
	for _, permission := range after {
		if _, exists := known[permission]; !exists {
			result = append(result, permission)
		}
	}
	return result
}

func permitsAll(actor, requested []string) bool {
	allowed := make(map[string]struct{}, len(actor))
	for _, permission := range actor {
		allowed[permission] = struct{}{}
	}
	for _, permission := range requested {
		if _, ok := allowed[permission]; !ok {
			return false
		}
	}
	return true
}

// AuditActionAnonymousSuppressed marks the row past which one client IP's
// anonymous audit rows are dropped for the rest of the limiter window.
const AuditActionAnonymousSuppressed = "audit.anonymous.suppressed"

func (s *Service) audit(ctx context.Context, actor, groupID, action, resource, resourceID, outcome string, summary ...string) error {
	return s.auditWithEventID(ctx, "", actor, groupID, action, resource, resourceID, outcome, summary...)
}

func (s *Service) auditWithEventID(ctx context.Context, eventID, actor, groupID, action, resource, resourceID, outcome string, summary ...string) error {
	if len(s.AuditKey) == 0 {
		return fmt.Errorf("%w: audit signing key is unavailable", domain.ErrAuditUnavailable)
	}
	summaryText := ""
	if len(summary) > 0 {
		summaryText = strings.TrimSpace(summary[0])
	}
	meta := auditRequestMetaFrom(ctx)
	ip, userAgent := meta.IP, meta.UserAgent
	if actor == "" && meta.Anonymous && s.Stores.AnonymousAudits != nil {
		// Past the per-IP limit, one marker row stands in for the window and
		// the rest are dropped: the flood stays on record, its exact size does not.
		switch s.Stores.AnonymousAudits.Admit(ip, time.Now()) {
		case auditflood.Drop:
			return nil
		case auditflood.Mark:
			groupID, resource, resourceID, outcome = "", "audit", "", "failure"
			summaryText = encodeAuditSummary(map[string]any{"suppressedAction": action, "limit": "per_ip_window"}, nil)
			action = AuditActionAnonymousSuppressed
		}
	}
	// A context that never passed through the HTTP layer's middleware (a
	// background job like PostDueSubscriptions, running from
	// context.Background()) has no caller to record; say so explicitly
	// rather than leaving the column blank and indistinguishable from a
	// bug that failed to capture it.
	if ip == "" {
		ip = "system"
	}
	if userAgent == "" {
		userAgent = "system"
	}
	// The "v2" prefix distinguishes this payload shape from any pre-IP/UA
	// row, should a verifier ever need to tell them apart; nothing in this
	// codebase re-derives or checks the hash today (grep confirms), so this
	// change can't invalidate anything that currently depends on it.
	payload := strings.Join([]string{"v3", actor, groupID, action, resource, resourceID, outcome, summaryText, ip, userAgent}, "|")
	mac := hmac.New(sha256.New, s.AuditKey)
	_, _ = mac.Write([]byte(payload))
	if err := s.Stores.Audits.Create(ctx, &domain.AuditLog{SourceEventID: eventID, ActorID: actor, GroupID: groupID, Scope: map[bool]string{true: "group", false: "system"}[groupID != ""], Action: action, Resource: resource, ResourceID: resourceID, Outcome: outcome, Summary: summaryText, IP: ip, UserAgent: userAgent, Hash: hex.EncodeToString(mac.Sum(nil))}); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrAuditUnavailable, err)
	}
	return nil
}

// RecordAudit lets focused application services share the central audit policy
// without depending on adapter assembly details.
func (s *Service) RecordAudit(ctx context.Context, actor, groupID, action, resource, resourceID, outcome string, summary ...string) error {
	return s.audit(ctx, actor, groupID, action, resource, resourceID, outcome, summary...)
}

func (s *Service) RecordAuditEvent(ctx context.Context, eventID, action, outcome, summary string) error {
	return s.auditWithEventID(ctx, eventID, "", "", action, "upgrade", eventID, outcome, summary)
}

func generatedRoleKey(name string) string {
	sum := sha256.Sum256([]byte(name + time.Now().UTC().String()))
	return fmt.Sprintf("custom-%x", sum[:6])
}

func (s *Service) ListGroupRoles(ctx context.Context, userID, groupID string) ([]domain.Role, error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.roles.manage"); err != nil {
		return nil, err
	}
	roles, err := s.Stores.Roles.List(ctx, "group", groupID)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Permissions = filterRolePermissions("group", roles[i].Permissions)
	}
	return roles, nil
}
func (s *Service) systemPermission(ctx context.Context, userID, permission string) error {
	user, err := s.Stores.Users.Get(ctx, userID)
	if err != nil || user.SystemRoleID == "" {
		return domain.ErrForbidden
	}
	role, err := s.Stores.Roles.Get(ctx, "system", user.SystemRoleID)
	if err != nil {
		return domain.ErrForbidden
	}
	for _, value := range filterRolePermissions("system", role.Permissions) {
		if value == permission {
			return nil
		}
	}
	return domain.ErrForbidden
}

func (s *Service) RequireSystemPermission(ctx context.Context, userID, permission string) error {
	return s.systemPermission(ctx, userID, permission)
}
func (s *Service) SystemPermissions(ctx context.Context, userID string) ([]string, error) {
	user, err := s.Stores.Users.Get(ctx, userID)
	if err != nil || user.SystemRoleID == "" {
		return []string{}, nil
	}
	role, err := s.Stores.Roles.Get(ctx, "system", user.SystemRoleID)
	if err != nil {
		return []string{}, nil
	}
	return filterRolePermissions("system", role.Permissions), nil
}

// GroupPermissions returns the permissions of the caller's assigned group
// role.  Membership.Role is kept for backwards compatibility, while RoleID
// is the authoritative RBAC relation for new and migrated memberships.
func (s *Service) GroupPermissions(ctx context.Context, userID, groupID string) ([]string, error) {
	members, err := s.groupMemberships(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		if member.UserID != userID {
			continue
		}
		if member.RoleID != "" {
			role, roleErr := s.Stores.Roles.Get(ctx, "group", member.RoleID)
			if roleErr != nil {
				return nil, roleErr
			}
			return filterRolePermissions("group", role.Permissions), nil
		}
		// Old records can briefly exist without role_ref during an upgrade.
		// Resolve their protected owner/member role by key instead of denying
		// a valid existing member while the schema backfill completes.
		roles, roleErr := s.Stores.Roles.List(ctx, "group", groupID)
		if roleErr != nil {
			return nil, roleErr
		}
		for _, role := range roles {
			if role.Key == string(member.Role) {
				return filterRolePermissions("group", role.Permissions), nil
			}
		}
		return nil, domain.ErrForbidden
	}
	return nil, domain.ErrForbidden
}

func (s *Service) groupPermission(ctx context.Context, userID, groupID, permission string) error {
	permissions, err := s.GroupPermissions(ctx, userID, groupID)
	if err != nil {
		return err
	}
	for _, value := range permissions {
		if value == permission {
			return nil
		}
	}
	return domain.ErrForbidden
}
func (s *Service) ListSystemUsers(ctx context.Context, userID string, page ports.PageRequest, query string) (ports.Page[domain.User], error) {
	if err := s.systemPermission(ctx, userID, "system.users.assign"); err != nil {
		return ports.Page[domain.User]{}, err
	}
	return s.Stores.Users.List(ctx, page, query)
}
func (s *Service) ListSystemRoles(ctx context.Context, userID string) ([]domain.Role, error) {
	if err := s.systemPermission(ctx, userID, "system.roles.manage"); err != nil {
		return nil, err
	}
	roles, err := s.Stores.Roles.List(ctx, "system", "")
	if err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Permissions = filterRolePermissions("system", roles[i].Permissions)
	}
	return roles, nil
}
func (s *Service) CreateSystemRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	role, err := s.createSystemRole(ctx, userID, value)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "system_role.created", "role", "", failureReason(err), err)
	}
	return role, nil
}

func (s *Service) createSystemRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	if err := s.systemPermission(ctx, userID, "system.roles.manage"); err != nil {
		return nil, withReason("missing_manage_permission", err)
	}
	value.Scope, value.GroupID, value.CreatedBy = "system", "", userID
	value.Name = strings.TrimSpace(value.Name)
	value.Category = strings.TrimSpace(value.Category)
	if value.Key == "" {
		value.Key = generatedRoleKey(value.Name)
	}
	value.Key = strings.ToLower(strings.TrimSpace(value.Key))
	if value.Name == "" || value.Key == "" || value.Protected {
		return nil, domain.ErrInvalid
	}
	if !validRolePermissions("system", value.Permissions) {
		return nil, domain.ErrInvalid
	}
	actorPermissions, permissionErr := s.SystemPermissions(ctx, userID)
	if permissionErr != nil || !permitsAll(actorPermissions, value.Permissions) {
		return nil, withReason("permission_not_delegable", domain.ErrForbidden)
	}
	roles, err := s.Stores.Roles.List(ctx, "system", "")
	if err != nil {
		return nil, err
	}
	for _, role := range roles {
		if role.Key == value.Key {
			return nil, domain.ErrConflict
		}
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if createErr := s.Stores.Roles.Create(tx, &value); createErr != nil {
			return createErr
		}
		return s.audit(tx, userID, "", "system_role.created", "system_role", value.ID, "success", encodeAuditSummary(map[string]any{"name": value.Name, "key": value.Key, "permissions": value.Permissions}, nil))
	}); err != nil {
		return nil, err
	}
	return &value, nil
}
func (s *Service) UpdateSystemRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	role, err := s.updateSystemRole(ctx, userID, value)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "system_role.updated", "role", value.ID, failureReason(err), err)
	}
	return role, nil
}

func (s *Service) updateSystemRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	if err := s.systemPermission(ctx, userID, "system.roles.manage"); err != nil {
		return nil, withReason("missing_manage_permission", err)
	}
	current, err := s.Stores.Roles.Get(ctx, "system", value.ID)
	if err != nil {
		return nil, err
	}
	if current.Protected {
		return nil, withReason("protected_role", domain.ErrForbidden)
	}
	if !validRolePermissions("system", value.Permissions) {
		return nil, domain.ErrInvalid
	}
	actorPermissions, permissionErr := s.SystemPermissions(ctx, userID)
	if permissionErr != nil || !permitsAll(actorPermissions, addedPermissions(current.Permissions, value.Permissions)) {
		return nil, withReason("permission_not_delegable", domain.ErrForbidden)
	}
	before := *current
	current.Name = strings.TrimSpace(value.Name)
	current.Category = strings.TrimSpace(value.Category)
	current.Permissions = value.Permissions
	if current.Name == "" {
		return nil, domain.ErrInvalid
	}
	var roleChanges changeSet
	roleChanges.addString("name", before.Name, current.Name)
	roleChanges.addString("category", before.Category, current.Category)
	roleChanges.addStrings("permissions", before.Permissions, current.Permissions)
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Roles.Update(tx, current); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, "", "system_role.updated", "system_role", current.ID, "success", encodeAuditSummary(nil, roleChanges))
	}); err != nil {
		return nil, err
	}
	return current, nil
}
func (s *Service) DeleteSystemRole(ctx context.Context, userID, id string) error {
	if err := s.deleteSystemRole(ctx, userID, id); err != nil {
		return s.auditedFailure(ctx, userID, "", "system_role.deleted", "role", id, failureReason(err), err)
	}
	return nil
}

func (s *Service) deleteSystemRole(ctx context.Context, userID, id string) error {
	if err := s.systemPermission(ctx, userID, "system.roles.manage"); err != nil {
		return withReason("missing_manage_permission", err)
	}
	role, err := s.Stores.Roles.Get(ctx, "system", id)
	if err != nil {
		return err
	}
	if role.Protected {
		return withReason("protected_role", domain.ErrForbidden)
	}
	return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Roles.Delete(tx, "system", id); deleteErr != nil {
			return deleteErr
		}
		return s.audit(tx, userID, "", "system_role.deleted", "system_role", id, "success", encodeAuditSummary(map[string]any{"name": role.Name, "key": role.Key}, nil))
	})
}

func (s *Service) AssignSystemRole(ctx context.Context, userID, targetID, roleID string) error {
	if err := s.assignSystemRole(ctx, userID, targetID, roleID); err != nil {
		return s.auditedFailure(ctx, userID, "", "system_role.assigned", "user", targetID, failureReason(err), err)
	}
	return nil
}

func (s *Service) assignSystemRole(ctx context.Context, userID, targetID, roleID string) error {
	if err := s.systemPermission(ctx, userID, "system.users.assign"); err != nil {
		return withReason("missing_assign_permission", err)
	}
	role, err := s.Stores.Roles.Get(ctx, "system", roleID)
	if err != nil {
		return err
	}
	if role.Scope != "system" {
		return domain.ErrInvalid
	}
	target, err := s.Stores.Users.Get(ctx, targetID)
	if err != nil {
		return err
	}
	actorPermissions, permissionErr := s.SystemPermissions(ctx, userID)
	if permissionErr != nil || !permitsAll(actorPermissions, filterRolePermissions("system", role.Permissions)) {
		return withReason("permission_not_delegable", domain.ErrForbidden)
	}
	var notice *domain.Notification
	if err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if assignErr := s.Stores.Users.SetSystemRole(tx, targetID, roleID); assignErr != nil {
			return assignErr
		}
		if target.SystemRoleID != roleID {
			eventKey := fmt.Sprintf("system-role:%s:%s:%d", targetID, roleID, s.now().UnixNano())
			var notificationErr error
			notice, notificationErr = s.createNotification(tx, targetID, domain.NotificationCategorySecurity, eventKey, "system_role_changed", "", targetID)
			if notificationErr != nil {
				return notificationErr
			}
		}
		return s.audit(tx, userID, "", "system_role.assigned", "user", targetID, "success", encodeAuditSummary(map[string]any{"role": role.Name}, nil))
	}); err != nil {
		return err
	}
	s.publishNotification(ctx, notice, "created")
	return nil
}
func (s *Service) RecoverSystemAdmin(ctx context.Context, superuserID, targetID string) error {
	if err := s.recoverSystemAdmin(ctx, superuserID, targetID); err != nil {
		return s.auditedFailureDetails(ctx, "", "", "system_role.recovered", "user", targetID, map[string]any{"superuser_id": superuserID}, err)
	}
	return nil
}

func (s *Service) RecordAdminRecoveryRequestFailure(ctx context.Context, superuserID string) error {
	return s.auditedFailureDetails(ctx, "", "", "system_role.recovered", "user", "", map[string]any{"reason": "invalid_request", "superuser_id": superuserID}, domain.ErrInvalid)
}

func (s *Service) recoverSystemAdmin(ctx context.Context, superuserID, targetID string) error {
	settings, err := s.Stores.Settings.Get(ctx)
	if err != nil {
		return err
	}
	if !settings.Initialized {
		return domain.ErrSetupDisabled
	}
	roles, err := s.Stores.Roles.List(ctx, "system", "")
	if err != nil {
		return err
	}
	for _, role := range roles {
		if role.Key != "admin" {
			continue
		}
		count, countErr := s.Stores.Users.CountBySystemRole(ctx, role.ID)
		if countErr != nil {
			return countErr
		}
		if count > 0 {
			return domain.ErrConflict
		}
		return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
			if setErr := s.Stores.Users.SetSystemRole(tx, targetID, role.ID); setErr != nil {
				return setErr
			}
			return s.audit(tx, "", "", "system_role.recovered", "user", targetID, "success", encodeAuditSummary(map[string]any{"role": role.Name, "superuser_id": superuserID}, nil))
		})
	}
	return domain.ErrNotFound
}
func (s *Service) ListSystemAudit(ctx context.Context, userID string, query ports.AuditQuery) (ports.Page[domain.AuditLog], error) {
	if err := s.systemPermission(ctx, userID, "system.audit.read"); err != nil {
		return ports.Page[domain.AuditLog]{}, err
	}
	return s.Stores.Audits.List(ctx, "", query)
}
func (s *Service) CreateGroupRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	role, err := s.createGroupRole(ctx, userID, value)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, value.GroupID, "role.created", "role", "", failureReason(err), err)
	}
	return role, nil
}

func (s *Service) createGroupRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	if err := s.groupPermission(ctx, userID, value.GroupID, "group.roles.manage"); err != nil {
		return nil, withReason("missing_manage_permission", err)
	}
	value.Scope = "group"
	value.Name = strings.TrimSpace(value.Name)
	value.Category = strings.TrimSpace(value.Category)
	if value.Key == "" {
		value.Key = generatedRoleKey(value.Name)
	}
	value.Key = strings.ToLower(strings.TrimSpace(value.Key))
	value.CreatedBy = userID
	if value.Name == "" || value.Key == "" || value.Protected {
		return nil, domain.ErrInvalid
	}
	if !validRolePermissions("group", value.Permissions) {
		return nil, domain.ErrInvalid
	}
	actorPermissions, permissionErr := s.GroupPermissions(ctx, userID, value.GroupID)
	if permissionErr != nil || !permitsAll(actorPermissions, value.Permissions) {
		return nil, withReason("permission_not_delegable", domain.ErrForbidden)
	}
	roles, err := s.Stores.Roles.List(ctx, "group", value.GroupID)
	if err != nil {
		return nil, err
	}
	for _, role := range roles {
		if role.Key == value.Key {
			return nil, domain.ErrConflict
		}
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if createErr := s.Stores.Roles.Create(tx, &value); createErr != nil {
			return createErr
		}
		return s.audit(tx, userID, value.GroupID, "role.created", "group_role", value.ID, "success", encodeAuditSummary(map[string]any{"name": value.Name, "key": value.Key, "permissions": value.Permissions}, nil))
	}); err != nil {
		return nil, err
	}
	return &value, nil
}
func (s *Service) UpdateGroupRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, error) {
	role, groupID, err := s.updateGroupRole(ctx, userID, value)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, groupID, "role.updated", "role", value.ID, failureReason(err), err)
	}
	return role, nil
}

// updateGroupRole also returns the role's group once it is known, so a
// failure row lands in that group's audit trail.
func (s *Service) updateGroupRole(ctx context.Context, userID string, value domain.Role) (*domain.Role, string, error) {
	current, err := s.Stores.Roles.Get(ctx, "group", value.ID)
	if err != nil {
		return nil, "", err
	}
	if err = s.groupPermission(ctx, userID, current.GroupID, "group.roles.manage"); err != nil {
		return nil, current.GroupID, withReason("missing_manage_permission", err)
	}
	if current.Protected {
		return nil, current.GroupID, withReason("protected_role", domain.ErrForbidden)
	}
	if !validRolePermissions("group", value.Permissions) {
		return nil, current.GroupID, domain.ErrInvalid
	}
	actorPermissions, permissionErr := s.GroupPermissions(ctx, userID, current.GroupID)
	if permissionErr != nil || !permitsAll(actorPermissions, addedPermissions(current.Permissions, value.Permissions)) {
		return nil, current.GroupID, withReason("permission_not_delegable", domain.ErrForbidden)
	}
	before := *current
	current.Name = strings.TrimSpace(value.Name)
	current.Category = strings.TrimSpace(value.Category)
	current.Permissions = value.Permissions
	if current.Name == "" {
		return nil, current.GroupID, domain.ErrInvalid
	}
	var groupRoleChanges changeSet
	groupRoleChanges.addString("name", before.Name, current.Name)
	groupRoleChanges.addString("category", before.Category, current.Category)
	groupRoleChanges.addStrings("permissions", before.Permissions, current.Permissions)
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Roles.Update(tx, current); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, current.GroupID, "role.updated", "group_role", current.ID, "success", encodeAuditSummary(nil, groupRoleChanges))
	}); err != nil {
		return nil, current.GroupID, err
	}
	return current, current.GroupID, nil
}

func (s *Service) DeleteGroupRole(ctx context.Context, userID, id string) error {
	if groupID, err := s.deleteGroupRole(ctx, userID, id); err != nil {
		return s.auditedFailure(ctx, userID, groupID, "role.deleted", "role", id, failureReason(err), err)
	}
	return nil
}

func (s *Service) deleteGroupRole(ctx context.Context, userID, id string) (string, error) {
	current, err := s.Stores.Roles.Get(ctx, "group", id)
	if err != nil {
		return "", err
	}
	if err = s.groupPermission(ctx, userID, current.GroupID, "group.roles.manage"); err != nil {
		return current.GroupID, withReason("missing_manage_permission", err)
	}
	if current.Protected {
		return current.GroupID, withReason("protected_role", domain.ErrForbidden)
	}
	members, err := s.groupMemberships(ctx, current.GroupID)
	if err != nil {
		return current.GroupID, err
	}
	for _, m := range members {
		if m.RoleID == id {
			return current.GroupID, withReason("role_in_use", domain.ErrConflict)
		}
	}
	return current.GroupID, s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Roles.Delete(tx, "group", id); deleteErr != nil {
			return deleteErr
		}
		return s.audit(tx, userID, current.GroupID, "role.deleted", "group_role", id, "success", encodeAuditSummary(map[string]any{"name": current.Name, "key": current.Key}, nil))
	})
}

func (s *Service) AssignGroupRole(ctx context.Context, userID, groupID, memberID, roleID string) error {
	if err := s.assignGroupRole(ctx, userID, groupID, memberID, roleID); err != nil {
		return s.auditedFailure(ctx, userID, groupID, "role.assigned", "membership", memberID, failureReason(err), err)
	}
	return nil
}

func (s *Service) assignGroupRole(ctx context.Context, userID, groupID, memberID, roleID string) error {
	if err := s.groupPermission(ctx, userID, groupID, "group.roles.manage"); err != nil {
		return withReason("missing_manage_permission", err)
	}
	role, err := s.Stores.Roles.Get(ctx, "group", roleID)
	if err != nil {
		return err
	}
	if role.GroupID != groupID {
		return withReason("role_group_mismatch", domain.ErrInvalid)
	}
	actorPermissions, permissionErr := s.GroupPermissions(ctx, userID, groupID)
	if permissionErr != nil || !permitsAll(actorPermissions, filterRolePermissions("group", role.Permissions)) {
		return withReason("permission_not_delegable", domain.ErrForbidden)
	}
	// The protected "owner" group_roles record can only ever be held by
	// exactly one member, and only via the ownership-transfer flow
	// (Service.RespondOwnershipTransfer), which updates the membership
	// directly. Granting or moving it through this general-purpose
	// role-assignment endpoint would let a second member end up with full
	// owner permissions while Group.OwnerID (and CanManageGroup's enum
	// check) still points at someone else.
	if role.Key == "owner" {
		return withReason("owner_role_reserved", domain.ErrForbidden)
	}
	target, err := s.Stores.Memberships.GetRole(ctx, groupID, memberID)
	if err != nil {
		return err
	}
	if target == domain.RoleOwner {
		return withReason("target_is_owner", domain.ErrForbidden)
	}
	return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Memberships.UpdateRole(tx, groupID, memberID, roleID); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, groupID, "role.assigned", "membership", memberID, "success", encodeAuditSummary(map[string]any{"role": role.Name}, nil))
	})
}

func (s *Service) ListGroupAudit(ctx context.Context, userID, groupID string, query ports.AuditQuery) (ports.Page[domain.AuditLog], error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.audit.read"); err != nil {
		return ports.Page[domain.AuditLog]{}, err
	}
	return s.Stores.Audits.List(ctx, groupID, query)
}
