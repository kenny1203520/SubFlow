package pocketbase

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

type Repository struct{ App core.App }

type txKey struct{}

func (r *Repository) app(ctx context.Context) core.App {
	if app, ok := ctx.Value(txKey{}).(core.App); ok {
		return app
	}
	return r.App
}

func (r *Repository) Within(ctx context.Context, fn func(context.Context) error) error {
	return r.app(ctx).RunInTransaction(func(tx core.App) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

func (r *Repository) Create(ctx context.Context, group *domain.Group) error {
	return r.CreateGroup(ctx, group)
}

func (r *Repository) CreateGroup(ctx context.Context, group *domain.Group) error {
	record, err := newRecord(r.app(ctx), CollectionGroups)
	if err != nil {
		return err
	}
	writeGroup(record, group)
	if err := r.app(ctx).Save(record); err != nil {
		return err
	}
	// Seed the protected owner/member roles now rather than waiting for the
	// next EnsureSchema run, otherwise the group has no roles at all and every
	// permission lookup for its members fails until the app restarts.
	if err := ensureGroupRoleSeeds(r.app(ctx), record); err != nil {
		return err
	}
	group.ID = record.Id
	hydrateTimes(record, &group.CreatedAt, &group.UpdatedAt)
	return nil
}

func (r *Repository) Get(ctx context.Context, id string) (*domain.Group, error) {
	return r.GetGroup(ctx, id)
}
func (r *Repository) GetGroup(ctx context.Context, id string) (*domain.Group, error) {
	record, err := r.app(ctx).FindRecordById(CollectionGroups, id)
	if err != nil {
		return nil, mapError(err)
	}
	return groupFrom(record), nil
}
func (r *Repository) ListForUser(ctx context.Context, userID string, req ports.PageRequest) (ports.Page[domain.Group], error) {
	members, err := r.app(ctx).FindRecordsByFilter(CollectionMembers, "user={:user}", "-created", 0, 0, dbx.Params{"user": userID})
	if err != nil {
		return ports.Page[domain.Group]{}, err
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.GetString("group"))
	}
	items := make([]domain.Group, 0, len(ids))
	for _, id := range ids {
		if g, e := r.GetGroup(ctx, id); e == nil {
			items = append(items, *g)
		}
	}
	return slicePage(items, req), nil
}
func (r *Repository) Update(ctx context.Context, group *domain.Group) error {
	return r.UpdateGroup(ctx, group)
}
func (r *Repository) UpdateGroup(ctx context.Context, group *domain.Group) error {
	record, err := r.app(ctx).FindRecordById(CollectionGroups, group.ID)
	if err != nil {
		return mapError(err)
	}
	writeGroup(record, group)
	if err := r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &group.CreatedAt, &group.UpdatedAt)
	return nil
}
func (r *Repository) Delete(ctx context.Context, id string) error { return r.DeleteGroup(ctx, id) }
func (r *Repository) DeleteGroup(ctx context.Context, id string) error {
	record, err := r.app(ctx).FindRecordById(CollectionGroups, id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(record)
}

func (r *Repository) CreateMembership(ctx context.Context, m *domain.Membership) error {
	record, err := newRecord(r.app(ctx), CollectionMembers)
	if err != nil {
		return err
	}
	record.Set("group", m.GroupID)
	record.Set("user", m.UserID)
	record.Set("role", m.Role)
	record.Set("role_ref", m.RoleID)
	if err := r.app(ctx).Save(record); err != nil {
		return err
	}
	m.ID = record.Id
	m.CreatedAt = record.GetDateTime("created").Time()
	return nil
}

// UpdateMembershipRole writes both the RBAC role_ref relation and the legacy
// role enum column. Keeping the enum in sync matters because some gates
// (domain.CanManageGroup, via Service.role with ownerOnly=true) still check
// the enum rather than resolved permissions; without this, a membership
// reassigned to the protected "owner" group_roles record would pass
// permission-based checks but still be refused by enum-based ones.
func (r *Repository) UpdateMembershipRole(ctx context.Context, groupID, userID, roleID string) error {
	record, err := r.app(ctx).FindFirstRecordByFilter(CollectionMembers, "group={:group} && user={:user}", dbx.Params{"group": groupID, "user": userID})
	if err != nil {
		return mapError(err)
	}
	role, err := r.app(ctx).FindRecordById(CollectionGroupRoles, roleID)
	if err != nil {
		return mapError(err)
	}
	enumRole := domain.RoleMember
	if role.GetString("key") == "owner" {
		enumRole = domain.RoleOwner
	}
	record.Set("role_ref", roleID)
	record.Set("role", enumRole)
	return r.app(ctx).Save(record)
}
func (r *Repository) GetRole(ctx context.Context, groupID, userID string) (domain.MemberRole, error) {
	record, err := r.app(ctx).FindFirstRecordByFilter(CollectionMembers, "group={:group} && user={:user}", dbx.Params{"group": groupID, "user": userID})
	if err != nil {
		return "", mapError(err)
	}
	return domain.MemberRole(record.GetString("role")), nil
}
func (r *Repository) ListMemberships(ctx context.Context, groupID string, req ports.PageRequest) (ports.Page[domain.Membership], error) {
	records, err := listRecords(r.app(ctx), CollectionMembers, "group={:group}", req, dbx.Params{"group": groupID})
	if err != nil {
		return ports.Page[domain.Membership]{}, err
	}
	items := make([]domain.Membership, 0, len(records))
	for _, v := range records {
		m := membershipFrom(v)
		if u, e := r.GetUser(ctx, m.UserID); e == nil {
			m.User = u
		}
		if m.RoleID != "" {
			if role, e := r.GetRoleRecord(ctx, "group", m.RoleID); e == nil {
				m.RoleName = role.Name
			}
		}
		items = append(items, m)
	}
	count, _ := countFiltered(r.app(ctx), CollectionMembers, "group={:group}", dbx.Params{"group": groupID})
	return page(items, req, count), nil
}
func (r *Repository) DeleteMembership(ctx context.Context, groupID, userID string) error {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionMembers, "group={:group} && user={:user}", dbx.Params{"group": groupID, "user": userID})
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(rec)
}

func (r *Repository) CreateInvitation(ctx context.Context, v *domain.Invitation) error {
	rec, err := newRecord(r.app(ctx), CollectionInvitations)
	if err != nil {
		return err
	}
	writeInvitation(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetInvitation(ctx context.Context, id string) (*domain.Invitation, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionInvitations, id)
	if err != nil {
		return nil, mapError(err)
	}
	return invitationFrom(rec), nil
}
func (r *Repository) GetByTokenHash(ctx context.Context, hash string) (*domain.Invitation, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionInvitations, "token_hash={:hash}", dbx.Params{"hash": hash})
	if err != nil {
		return nil, mapError(err)
	}
	return invitationFrom(rec), nil
}
func (r *Repository) FindPending(ctx context.Context, groupID, email string) (*domain.Invitation, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionInvitations, "group={:group} && email={:email} && status='pending'", dbx.Params{"group": groupID, "email": email})
	if err != nil {
		return nil, mapError(err)
	}
	return invitationFrom(rec), nil
}
func (r *Repository) FindPendingByTarget(ctx context.Context, groupID, placeholderID string) (*domain.Invitation, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionInvitations, "group={:group} && target_placeholder={:placeholder} && status='pending'", dbx.Params{"group": groupID, "placeholder": placeholderID})
	if err != nil {
		return nil, mapError(err)
	}
	return invitationFrom(rec), nil
}
func (r *Repository) ListInvitations(ctx context.Context, groupID string, req ports.PageRequest) (ports.Page[domain.Invitation], error) {
	recs, err := listRecords(r.app(ctx), CollectionInvitations, "group={:group}", req, dbx.Params{"group": groupID})
	if err != nil {
		return ports.Page[domain.Invitation]{}, err
	}
	items := make([]domain.Invitation, len(recs))
	for i, v := range recs {
		items[i] = *invitationFrom(v)
	}
	count, _ := countFiltered(r.app(ctx), CollectionInvitations, "group={:group}", dbx.Params{"group": groupID})
	return page(items, req, count), nil
}
func (r *Repository) ListInvitationsForEmail(ctx context.Context, email string, req ports.PageRequest) (ports.Page[domain.Invitation], error) {
	recs, err := listRecords(r.app(ctx), CollectionInvitations, "email={:email} && status='pending'", req, dbx.Params{"email": email})
	if err != nil {
		return ports.Page[domain.Invitation]{}, err
	}
	items := make([]domain.Invitation, len(recs))
	for i, v := range recs {
		items[i] = *invitationFrom(v)
		if group, e := r.GetGroup(ctx, items[i].GroupID); e == nil {
			items[i].Group = group
		}
	}
	count, _ := countFiltered(r.app(ctx), CollectionInvitations, "email={:email} && status='pending'", dbx.Params{"email": email})
	return page(items, req, count), nil
}
func (r *Repository) UpdateInvitation(ctx context.Context, v *domain.Invitation) error {
	rec, err := r.app(ctx).FindRecordById(CollectionInvitations, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeInvitation(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) CreateOwnershipTransfer(ctx context.Context, v *domain.OwnershipTransfer) error {
	rec, err := newRecord(r.app(ctx), CollectionOwnershipTransfers)
	if err != nil {
		return err
	}
	writeOwnershipTransfer(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetOwnershipTransfer(ctx context.Context, id string) (*domain.OwnershipTransfer, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionOwnershipTransfers, id)
	if err != nil {
		return nil, mapError(err)
	}
	return ownershipTransferFrom(rec), nil
}
func (r *Repository) FindPendingOwnershipTransfer(ctx context.Context, groupID string) (*domain.OwnershipTransfer, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionOwnershipTransfers, "group={:group} && status='pending'", dbx.Params{"group": groupID})
	if err != nil {
		return nil, mapError(err)
	}
	return ownershipTransferFrom(rec), nil
}
func (r *Repository) UpdateOwnershipTransfer(ctx context.Context, v *domain.OwnershipTransfer) error {
	rec, err := r.app(ctx).FindRecordById(CollectionOwnershipTransfers, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeOwnershipTransfer(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) CreateMemberTransfer(ctx context.Context, v *domain.MemberTransfer) error {
	rec, err := newRecord(r.app(ctx), CollectionMemberTransfers)
	if err != nil {
		return err
	}
	writeMemberTransfer(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetMemberTransfer(ctx context.Context, id string) (*domain.MemberTransfer, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionMemberTransfers, id)
	if err != nil {
		return nil, mapError(err)
	}
	return memberTransferFrom(rec), nil
}
func (r *Repository) FindPendingMemberTransferByFromUser(ctx context.Context, groupID, fromUserID string) (*domain.MemberTransfer, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionMemberTransfers, "group={:group} && from_user={:from} && status='pending'", dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return nil, mapError(err)
	}
	return memberTransferFrom(rec), nil
}
func (r *Repository) ListPendingMemberTransfers(ctx context.Context, groupID string) ([]domain.MemberTransfer, error) {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionMemberTransfers, "group={:group} && status='pending'", "-created", 0, 0, dbx.Params{"group": groupID})
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.MemberTransfer, len(recs))
	for i, rec := range recs {
		values[i] = *memberTransferFrom(rec)
	}
	return values, nil
}
func (r *Repository) UpdateMemberTransfer(ctx context.Context, v *domain.MemberTransfer) error {
	rec, err := r.app(ctx).FindRecordById(CollectionMemberTransfers, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeMemberTransfer(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) CreateNotification(ctx context.Context, value *domain.Notification) error {
	rec, err := newRecord(r.app(ctx), CollectionNotifications)
	if err != nil {
		return err
	}
	writeNotification(rec, value)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	value.ID = rec.Id
	hydrateTimes(rec, &value.CreatedAt, &value.UpdatedAt)
	return nil
}
func (r *Repository) GetNotification(ctx context.Context, id string) (*domain.Notification, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionNotifications, id)
	if err != nil {
		return nil, mapError(err)
	}
	return notificationFrom(rec), nil
}
func (r *Repository) FindNotificationByEventKey(ctx context.Context, userID, eventKey string) (*domain.Notification, error) {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionNotifications, "user={:user} && event_key={:event}", dbx.Params{"user": userID, "event": eventKey})
	if err != nil {
		return nil, mapError(err)
	}
	return notificationFrom(rec), nil
}
func (r *Repository) ListNotifications(ctx context.Context, userID string, req ports.PageRequest) (ports.Page[domain.Notification], error) {
	return r.ListFilteredNotifications(ctx, userID, ports.NotificationQuery{PageRequest: req})
}
func (r *Repository) ListFilteredNotifications(ctx context.Context, userID string, query ports.NotificationQuery) (ports.Page[domain.Notification], error) {
	filter := "user={:user}"
	params := dbx.Params{"user": userID}
	if query.Category != "" {
		filter += " && category={:category}"
		params["category"] = query.Category
	}
	if query.Status == "closed" {
		filter += " && (status='resolved' || status='invalid')"
	} else if query.Status != "" {
		filter += " && status={:status}"
		params["status"] = query.Status
	}
	if query.Read == "unread" {
		filter += " && read_at = ''"
	}
	if query.Read == "read" {
		filter += " && read_at != ''"
	}
	recs, err := listRecords(r.app(ctx), CollectionNotifications, filter, query.PageRequest, params)
	if err != nil {
		return ports.Page[domain.Notification]{}, err
	}
	items := make([]domain.Notification, len(recs))
	for i, rec := range recs {
		items[i] = *notificationFrom(rec)
	}
	count, err := countFiltered(r.app(ctx), CollectionNotifications, filter, params)
	if err != nil {
		return ports.Page[domain.Notification]{}, err
	}
	return page(items, query.PageRequest, count), nil
}
func (r *Repository) MarkNotificationRead(ctx context.Context, id string, when time.Time) error {
	rec, err := r.app(ctx).FindRecordById(CollectionNotifications, id)
	if err != nil {
		return mapError(err)
	}
	rec.Set("read_at", when)
	return r.app(ctx).Save(rec)
}
func (r *Repository) MarkNotificationUnread(ctx context.Context, userID, id string) error {
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionNotifications, "id={:id} && user={:user}", dbx.Params{"id": id, "user": userID})
	if err != nil {
		return mapError(err)
	}
	rec.Set("read_at", nil)
	return r.app(ctx).Save(rec)
}
func (r *Repository) MarkAllNotificationsRead(ctx context.Context, userID string, when, before time.Time) error {
	normalizedBefore, err := types.ParseDateTime(before)
	if err != nil {
		return err
	}
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionNotifications, "user={:user} && read_at = '' && created <= {:before}", "", 0, 0, dbx.Params{"user": userID, "before": normalizedBefore})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		rec.Set("read_at", when)
		if err := r.app(ctx).Save(rec); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repository) SetNotificationResourceStatus(ctx context.Context, userID, resourceID, status, outcome string, when time.Time) error {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionNotifications, "user={:user} && resource_id={:resource}", "", 0, 0, dbx.Params{"user": userID, "resource": resourceID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		rec.Set("status", status)
		rec.Set("outcome", outcome)
		if status == domain.NotificationStatusPending {
			rec.Set("resolved_at", nil)
		} else {
			rec.Set("resolved_at", when)
		}
		if err := r.app(ctx).Save(rec); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repository) SetNotificationEventStatus(ctx context.Context, userID, eventKey, status, outcome string, when time.Time) error {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionNotifications, "user={:user} && event_key={:event}", "", 0, 0, dbx.Params{"user": userID, "event": eventKey})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		rec.Set("status", status)
		rec.Set("outcome", outcome)
		if status == domain.NotificationStatusPending {
			rec.Set("resolved_at", nil)
		} else {
			rec.Set("resolved_at", when)
		}
		if err := r.app(ctx).Save(rec); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repository) MarkNotificationsViewed(ctx context.Context, userID string, ids []string, when time.Time) error {
	for _, id := range ids {
		rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionNotifications, "id={:id} && user={:user}", dbx.Params{"id": id, "user": userID})
		if err != nil {
			continue
		}
		if rec.GetDateTime("viewed_at").IsZero() {
			rec.Set("viewed_at", when)
			if err = r.app(ctx).Save(rec); err != nil {
				return err
			}
		}
	}
	return nil
}
func (r *Repository) NotificationSummary(ctx context.Context, userID string, now time.Time) (ports.NotificationSummary, error) {
	params := dbx.Params{"user": userID}
	var result ports.NotificationSummary
	var err error
	if result.Unread, err = countFiltered(r.app(ctx), CollectionNotifications, "user={:user} && read_at = ''", params); err != nil {
		return result, err
	}
	if result.Pending, err = countFiltered(r.app(ctx), CollectionNotifications, "user={:user} && status='pending' && category != 'security'", params); err != nil {
		return result, err
	}
	if result.Unseen, err = countFiltered(r.app(ctx), CollectionNotifications, "user={:user} && viewed_at = ''", params); err != nil {
		return result, err
	}
	return result, nil
}
func (r *Repository) GetNotificationPreferences(ctx context.Context, userID string) (domain.NotificationPreferences, error) {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionNotificationPreferences, "user={:user}", "", 1, 0, dbx.Params{"user": userID})
	if err != nil {
		return domain.NotificationPreferences{}, mapError(err)
	}
	if len(records) == 0 {
		return domain.DefaultNotificationPreferences(userID), nil
	}
	record := records[0]
	defaults := domain.DefaultNotificationPreferences(userID)
	return domain.NotificationPreferences{UserID: userID, TasksToast: record.GetBool("tasks_toast"), TasksEmail: record.GetBool("tasks_email"), ExceptionsToast: record.GetBool("exceptions_toast"), ExceptionsEmail: record.GetBool("exceptions_email"), SecurityToast: defaults.SecurityToast, SecurityEmail: defaults.SecurityEmail}, nil
}
func (r *Repository) SaveNotificationPreferences(ctx context.Context, value domain.NotificationPreferences) error {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionNotificationPreferences, "user={:user}", "", 1, 0, dbx.Params{"user": value.UserID})
	if err != nil {
		return mapError(err)
	}
	var record *core.Record
	if len(records) > 0 {
		record = records[0]
	} else {
		record, err = newRecord(r.app(ctx), CollectionNotificationPreferences)
		if err != nil {
			return err
		}
	}
	record.Set("user", value.UserID)
	record.Set("tasks_toast", value.TasksToast)
	record.Set("tasks_email", value.TasksEmail)
	record.Set("exceptions_toast", value.ExceptionsToast)
	record.Set("exceptions_email", value.ExceptionsEmail)
	return r.app(ctx).Save(record)
}

func (r *Repository) EnqueueNotificationEmail(ctx context.Context, value *domain.NotificationEmailJob) error {
	if _, err := r.app(ctx).FindFirstRecordByFilter(CollectionNotificationEmailOutbox, "notification={:notification}", dbx.Params{"notification": value.NotificationID}); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return mapError(err)
	}
	record, err := newRecord(r.app(ctx), CollectionNotificationEmailOutbox)
	if err != nil {
		return err
	}
	writeNotificationEmailJob(record, value)
	if err := r.app(ctx).Save(record); err != nil {
		return mapError(err)
	}
	value.ID = record.Id
	hydrateTimes(record, &value.CreatedAt, &value.UpdatedAt)
	return nil
}

func (r *Repository) ClaimDueNotificationEmails(ctx context.Context, now time.Time, limit int) ([]domain.NotificationEmailJob, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	cutoff, err := types.ParseDateTime(now.Add(-10 * time.Minute))
	if err != nil {
		return nil, err
	}
	normalizedNow, err := types.ParseDateTime(now)
	if err != nil {
		return nil, err
	}
	records, err := r.app(ctx).FindRecordsByFilter(CollectionNotificationEmailOutbox, "(status='queued' && next_attempt_at<={:now}) || (status='sending' && updated<={:cutoff})", "next_attempt_at", limit, 0, dbx.Params{"now": normalizedNow, "cutoff": cutoff})
	if err != nil {
		return nil, mapError(err)
	}
	jobs := make([]domain.NotificationEmailJob, 0, len(records))
	for _, record := range records {
		job := *notificationEmailJobFrom(record)
		job.Status = domain.NotificationEmailSending
		job.Attempts++
		if err := r.app(ctx).Save(writeNotificationEmailJob(record, &job)); err != nil {
			return nil, err
		}
		hydrateTimes(record, &job.CreatedAt, &job.UpdatedAt)
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (r *Repository) UpdateNotificationEmail(ctx context.Context, value *domain.NotificationEmailJob) error {
	record, err := r.app(ctx).FindRecordById(CollectionNotificationEmailOutbox, value.ID)
	if err != nil {
		return mapError(err)
	}
	writeNotificationEmailJob(record, value)
	if err := r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &value.CreatedAt, &value.UpdatedAt)
	return nil
}

func (r *Repository) ListFailedNotificationEmails(ctx context.Context, req ports.PageRequest) (ports.Page[domain.NotificationEmailJob], error) {
	records, err := listRecords(r.app(ctx), CollectionNotificationEmailOutbox, "status='failed'", req, nil)
	if err != nil {
		return ports.Page[domain.NotificationEmailJob]{}, err
	}
	values := make([]domain.NotificationEmailJob, len(records))
	for i, record := range records {
		values[i] = *notificationEmailJobFrom(record)
	}
	count, err := countFiltered(r.app(ctx), CollectionNotificationEmailOutbox, "status='failed'", nil)
	if err != nil {
		return ports.Page[domain.NotificationEmailJob]{}, err
	}
	return page(values, req, count), nil
}

func (r *Repository) RetryNotificationEmail(ctx context.Context, id string, now time.Time) error {
	record, err := r.app(ctx).FindFirstRecordByFilter(CollectionNotificationEmailOutbox, "id={:id} && status='failed'", dbx.Params{"id": id})
	if err != nil {
		return mapError(err)
	}
	record.Set("status", domain.NotificationEmailQueued)
	record.Set("attempts", 0)
	record.Set("next_attempt_at", now)
	record.Set("last_error", "")
	return r.app(ctx).Save(record)
}

func writeNotificationEmailJob(record *core.Record, value *domain.NotificationEmailJob) *core.Record {
	record.Set("notification", value.NotificationID)
	record.Set("user", value.UserID)
	record.Set("recipient_email", value.RecipientEmail)
	record.Set("status", value.Status)
	record.Set("attempts", value.Attempts)
	if value.NextAttemptAt != nil {
		record.Set("next_attempt_at", *value.NextAttemptAt)
	} else {
		record.Set("next_attempt_at", nil)
	}
	record.Set("last_error", value.LastError)
	return record
}

func notificationEmailJobFrom(record *core.Record) *domain.NotificationEmailJob {
	value := &domain.NotificationEmailJob{ID: record.Id, NotificationID: record.GetString("notification"), UserID: record.GetString("user"), RecipientEmail: record.GetString("recipient_email"), Status: record.GetString("status"), Attempts: record.GetInt("attempts"), LastError: record.GetString("last_error")}
	if next := record.GetDateTime("next_attempt_at").Time(); !next.IsZero() {
		value.NextAttemptAt = &next
	}
	hydrateTimes(record, &value.CreatedAt, &value.UpdatedAt)
	return value
}

func (r *Repository) MarkNotificationsReadForResource(ctx context.Context, userID, resourceID string, when time.Time) error {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionNotifications, "user={:user} && resource_id={:resource}", "", 0, 0, map[string]any{"user": userID, "resource": resourceID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		if rec.GetDateTime("read_at").IsZero() {
			rec.Set("read_at", when)
			if err := r.app(ctx).Save(rec); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReassignNotificationUser rewrites notifications.user from fromUserID to
// toUserID within groupID (see Service.repointUserReferences).
func (r *Repository) ReassignNotificationUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	app := r.app(ctx)
	recs, err := app.FindRecordsByFilter(CollectionNotifications, "group={:group} && user={:from}", "", 0, 0, dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		rec.Set("user", toUserID)
		if err = app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) CreateSubscription(ctx context.Context, v *domain.Subscription) error {
	rec, err := newRecord(r.app(ctx), CollectionSubscriptions)
	if err != nil {
		return err
	}
	writeSubscription(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetSubscription(ctx context.Context, id string) (*domain.Subscription, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionSubscriptions, id)
	if err != nil {
		return nil, mapError(err)
	}
	return subscriptionFrom(rec), nil
}
func (r *Repository) ListSubscriptions(ctx context.Context, groupID string, req ports.PageRequest) (ports.Page[domain.Subscription], error) {
	recs, err := listRecords(r.app(ctx), CollectionSubscriptions, "group={:group}", req, dbx.Params{"group": groupID})
	if err != nil {
		return ports.Page[domain.Subscription]{}, err
	}
	items := make([]domain.Subscription, len(recs))
	for i, v := range recs {
		items[i] = *subscriptionFrom(v)
	}
	count, _ := countFiltered(r.app(ctx), CollectionSubscriptions, "group={:group}", dbx.Params{"group": groupID})
	return page(items, req, count), nil
}
func (r *Repository) ListPersonalSubscriptions(ctx context.Context, userID string, req ports.PageRequest) (ports.Page[domain.Subscription], error) {
	recs, err := listRecords(r.app(ctx), CollectionSubscriptions, "owner={:user} || paid_by={:user}", req, dbx.Params{"user": userID})
	if err != nil {
		return ports.Page[domain.Subscription]{}, err
	}
	items := make([]domain.Subscription, len(recs))
	for i, v := range recs {
		items[i] = *subscriptionFrom(v)
	}
	count, _ := countFiltered(r.app(ctx), CollectionSubscriptions, "owner={:user} || paid_by={:user}", dbx.Params{"user": userID})
	return page(items, req, count), nil
}

func (r *Repository) ListAutomaticSubscriptions(ctx context.Context) ([]domain.Subscription, error) {
	// Personal subscriptions can be multi-currency too (BaseCurrency !=
	// Currency), so they need the same periodic rate refresh group ones get.
	records, err := r.app(ctx).FindRecordsByFilter(CollectionSubscriptions, "rate_mode='automatic'", "next_billing", 0, 0, nil)
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.Subscription, len(records))
	for i, record := range records {
		values[i] = *subscriptionFrom(record)
	}
	return values, nil
}
func (r *Repository) UpdateSubscription(ctx context.Context, v *domain.Subscription) error {
	rec, err := r.app(ctx).FindRecordById(CollectionSubscriptions, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeSubscription(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) DeleteSubscription(ctx context.Context, id string) error {
	rec, err := r.app(ctx).FindRecordById(CollectionSubscriptions, id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(rec)
}

func (r *Repository) CreateSubscriptionRevision(ctx context.Context, v *domain.SubscriptionRevision) error {
	rec, err := newRecord(r.app(ctx), CollectionSubscriptionRevisions)
	if err != nil {
		return err
	}
	writeSubscriptionRevision(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, new(time.Time))
	return nil
}

func (r *Repository) ListSubscriptionRevisions(ctx context.Context, subscriptionID string) ([]domain.SubscriptionRevision, error) {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionSubscriptionRevisions, "subscription={:subscription}", "effective_at,created", 0, 0, dbx.Params{"subscription": subscriptionID})
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.SubscriptionRevision, len(recs))
	for i, rec := range recs {
		values[i] = *subscriptionRevisionFrom(rec)
	}
	return values, nil
}

func (r *Repository) UpdateSubscriptionRevision(ctx context.Context, v *domain.SubscriptionRevision) error {
	rec, err := r.app(ctx).FindRecordById(CollectionSubscriptionRevisions, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeSubscriptionRevision(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, new(time.Time))
	return nil
}

func (r *Repository) CreateSubscriptionOccurrence(ctx context.Context, v *domain.SubscriptionOccurrence) error {
	rec, err := newRecord(r.app(ctx), CollectionSubscriptionOccurrences)
	if err != nil {
		return err
	}
	writeSubscriptionOccurrence(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return mapError(err)
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) GetSubscriptionOccurrence(ctx context.Context, subscriptionID string, billingAt time.Time) (*domain.SubscriptionOccurrence, error) {
	// A raw time.Time bound through dbx serializes via the SQL driver's own
	// default (RFC3339-ish), while every stored billing_at value was written
	// through PocketBase's own DateField normalization (space-separated,
	// millisecond-padded, see types.DefaultDateLayout) — the two textual
	// forms never match, so an exact-equality filter would silently return
	// no rows for a period that was in fact already posted. Wrapping in
	// types.DateTime binds the same textual form used at write time.
	value, err := types.ParseDateTime(billingAt)
	if err != nil {
		return nil, err
	}
	rec, err := r.app(ctx).FindFirstRecordByFilter(CollectionSubscriptionOccurrences, "subscription={:subscription} && billing_at={:billingAt}", dbx.Params{"subscription": subscriptionID, "billingAt": value})
	if err != nil {
		return nil, mapError(err)
	}
	return subscriptionOccurrenceFrom(rec), nil
}

func (r *Repository) ListSubscriptionOccurrences(ctx context.Context, subscriptionID string) ([]domain.SubscriptionOccurrence, error) {
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionSubscriptionOccurrences, "subscription={:subscription}", "-billing_at", 0, 0, dbx.Params{"subscription": subscriptionID})
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.SubscriptionOccurrence, len(recs))
	for i, rec := range recs {
		values[i] = *subscriptionOccurrenceFrom(rec)
	}
	return values, nil
}

func (r *Repository) UpdateSubscriptionOccurrence(ctx context.Context, v *domain.SubscriptionOccurrence) error {
	rec, err := r.app(ctx).FindRecordById(CollectionSubscriptionOccurrences, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeSubscriptionOccurrence(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) ListDueSubscriptions(ctx context.Context, before time.Time) ([]domain.Subscription, error) {
	// Same class of bug already fixed in GetSubscriptionOccurrence: a raw
	// time.Time bound as a query param doesn't reliably compare against
	// PocketBase's own stored/normalized DateField format, including for a
	// range comparison like this one — a subscription whose next_billing
	// exactly equals "before" (the common case: the scheduler runs and asks
	// "what's due right now") could silently fail to match. Wrapping it
	// through types.ParseDateTime normalizes it to the same representation
	// PocketBase itself uses.
	normalizedBefore, parseErr := types.ParseDateTime(before)
	if parseErr != nil {
		return nil, parseErr
	}
	// Personal subscriptions post real occurrences too now (see
	// Service.postSubscriptionOccurrence), so this must not exclude them.
	recs, err := r.app(ctx).FindRecordsByFilter(CollectionSubscriptions, "status='active' && next_billing<={:before}", "next_billing", 0, 0, dbx.Params{"before": normalizedBefore})
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.Subscription, len(recs))
	for i, rec := range recs {
		values[i] = *subscriptionFrom(rec)
	}
	return values, nil
}

// ReassignSubscriptionUser walks every subscription in the group -- not just
// ones matched by paid_by, since fromUserID may appear only inside splits --
// rewriting paid_by/splits, and does the same for every one of that
// subscription's revisions independently, since each revision carries its
// own paid_by/splits snapshot (see Service.repointUserReferences).
func (r *Repository) ReassignSubscriptionUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	app := r.app(ctx)
	subRecs, err := app.FindRecordsByFilter(CollectionSubscriptions, "group={:group}", "", 0, 0, dbx.Params{"group": groupID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range subRecs {
		changed := false
		if rec.GetString("paid_by") == fromUserID {
			rec.Set("paid_by", toUserID)
			changed = true
		}
		var splits []*domain.ExpenseSplit
		if err = json.Unmarshal([]byte(rec.GetString("splits")), &splits); err == nil {
			if merged, splitsChanged := domain.MergeSplitUser(splits, fromUserID, toUserID); splitsChanged {
				rec.Set("splits", merged)
				changed = true
			}
		}
		if changed {
			if err = app.Save(rec); err != nil {
				return err
			}
		}
		revisions, revErr := r.ListSubscriptionRevisions(ctx, rec.Id)
		if revErr != nil {
			return revErr
		}
		for i := range revisions {
			revChanged := false
			if revisions[i].PaidBy == fromUserID {
				revisions[i].PaidBy = toUserID
				revChanged = true
			}
			if merged, splitsChanged := domain.MergeSplitUser(revisions[i].Splits, fromUserID, toUserID); splitsChanged {
				revisions[i].Splits = merged
				revChanged = true
			}
			if revChanged {
				if err = r.UpdateSubscriptionRevision(ctx, &revisions[i]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// fitSplitShares rewrites the weights of one record's split rows after a merge
// pushed one past the limit.
func fitSplitShares(app core.App, collection, parent, parentID string) error {
	records, err := app.FindRecordsByFilter(collection, parent+"={:id}", "", 0, 0, dbx.Params{"id": parentID})
	if err != nil {
		return mapError(err)
	}
	splits := make([]*domain.BaseSplit, len(records))
	for i, record := range records {
		splits[i] = &domain.BaseSplit{Shares: record.GetInt("shares")}
	}
	domain.FitShares(splits)
	for i, record := range records {
		record.Set("shares", splits[i].Shares)
		if err = app.Save(record); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) CreateExpense(ctx context.Context, v *domain.Expense) error {
	rec, err := newRecord(r.app(ctx), CollectionExpenses)
	if err != nil {
		return err
	}
	writeExpense(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	v.ID = rec.Id
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetExpense(ctx context.Context, id string) (*domain.Expense, error) {
	rec, err := r.app(ctx).FindRecordById(CollectionExpenses, id)
	if err != nil {
		return nil, mapError(err)
	}
	return expenseFrom(rec), nil
}
func (r *Repository) ListExpenses(ctx context.Context, groupID string, req ports.PageRequest) (ports.Page[domain.Expense], error) {
	recs, err := listRecords(r.app(ctx), CollectionExpenses, "group={:group}", req, dbx.Params{"group": groupID})
	if err != nil {
		return ports.Page[domain.Expense]{}, err
	}
	items := make([]domain.Expense, len(recs))
	for i, v := range recs {
		items[i] = *expenseFrom(v)
	}
	count, _ := countFiltered(r.app(ctx), CollectionExpenses, "group={:group}", dbx.Params{"group": groupID})
	return page(items, req, count), nil
}
func (r *Repository) ListPersonalExpenses(ctx context.Context, userID string, req ports.PageRequest) (ports.Page[domain.Expense], error) {
	recs, err := listRecords(r.app(ctx), CollectionExpenses, "owner={:user} || paid_by={:user}", req, dbx.Params{"user": userID})
	if err != nil {
		return ports.Page[domain.Expense]{}, err
	}
	items := make([]domain.Expense, len(recs))
	for i, v := range recs {
		items[i] = *expenseFrom(v)
	}
	count, _ := countFiltered(r.app(ctx), CollectionExpenses, "owner={:user} || paid_by={:user}", dbx.Params{"user": userID})
	return page(items, req, count), nil
}
func (r *Repository) UpdateExpense(ctx context.Context, v *domain.Expense) error {
	rec, err := r.app(ctx).FindRecordById(CollectionExpenses, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeExpense(rec, v)
	if err = r.app(ctx).Save(rec); err != nil {
		return err
	}
	hydrateTimes(rec, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) DeleteExpense(ctx context.Context, id string) error {
	rec, err := r.app(ctx).FindRecordById(CollectionExpenses, id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(rec)
}

func (r *Repository) ReplaceExpenseSplits(ctx context.Context, expenseID string, values []*domain.ExpenseSplit) error {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionExpenseSplits, "expense={:expense}", "", 0, 0, dbx.Params{"expense": expenseID})
	if err != nil {
		return err
	}
	for _, record := range records {
		if err = r.app(ctx).Delete(record); err != nil {
			return err
		}
	}
	for i := range values {
		record, createErr := newRecord(r.app(ctx), CollectionExpenseSplits)
		if createErr != nil {
			return createErr
		}
		record.Set("expense", expenseID)
		record.Set("user", values[i].UserID)
		record.Set("amount_minor", values[i].AmountMinor)
		record.Set("base_amount_minor", values[i].BaseAmountMinor)
		record.Set("percentage_bp", values[i].PercentageBasisPoints)
		record.Set("shares", values[i].Shares)
		if err = r.app(ctx).Save(record); err != nil {
			return err
		}
		values[i].ID = record.Id
		values[i].ExpenseID = expenseID
	}
	return nil
}

func (r *Repository) ListExpenseSplits(ctx context.Context, expenseID string) ([]*domain.ExpenseSplit, error) {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionExpenseSplits, "expense={:expense}", "user", 0, 0, dbx.Params{"expense": expenseID})
	if err != nil {
		return nil, err
	}
	result := make([]*domain.ExpenseSplit, len(records))
	for i, record := range records {
		result[i] = &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{ID: record.Id, UserID: record.GetString("user"), AmountMinor: int64(record.GetFloat("amount_minor")), BaseAmountMinor: int64(record.GetFloat("base_amount_minor")), PercentageBasisPoints: int(record.GetFloat("percentage_bp")), Shares: int(record.GetFloat("shares"))}, ExpenseID: expenseID}
	}
	return result, nil
}

// ReassignExpenseUser rewrites expense.paid_by and expense_splits.user from
// fromUserID to toUserID within groupID. A split row is merged into an
// existing (expense, toUserID) row -- summing amounts, dropping the
// fromUserID row -- when one already exists, since expense_splits has a
// unique (expense, user) index that a blind UPDATE could violate (see
// Service.repointUserReferences).
func (r *Repository) ReassignExpenseUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	app := r.app(ctx)
	expenseRecs, err := app.FindRecordsByFilter(CollectionExpenses, "group={:group} && paid_by={:from}", "", 0, 0, dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range expenseRecs {
		rec.Set("paid_by", toUserID)
		if err = app.Save(rec); err != nil {
			return err
		}
	}
	splitRecs, err := app.FindRecordsByFilter(CollectionExpenseSplits, "expense.group={:group} && user={:from}", "", 0, 0, dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range splitRecs {
		expenseID := rec.GetString("expense")
		existing, findErr := app.FindFirstRecordByFilter(CollectionExpenseSplits, "expense={:expense} && user={:to}", dbx.Params{"expense": expenseID, "to": toUserID})
		if findErr == nil {
			existing.Set("amount_minor", existing.GetFloat("amount_minor")+rec.GetFloat("amount_minor"))
			existing.Set("base_amount_minor", existing.GetFloat("base_amount_minor")+rec.GetFloat("base_amount_minor"))
			existing.Set("percentage_bp", existing.GetFloat("percentage_bp")+rec.GetFloat("percentage_bp"))
			existing.Set("shares", existing.GetFloat("shares")+rec.GetFloat("shares"))
			if err = app.Save(existing); err != nil {
				return err
			}
			if err = app.Delete(rec); err != nil {
				return err
			}
			if existing.GetInt("shares") > domain.MaxSplitShares {
				if err = fitSplitShares(app, CollectionExpenseSplits, "expense", expenseID); err != nil {
					return err
				}
			}
			continue
		}
		if !errors.Is(findErr, sql.ErrNoRows) {
			return mapError(findErr)
		}
		rec.Set("user", toUserID)
		if err = app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) CreateSettlement(ctx context.Context, v *domain.Settlement) error {
	record, err := newRecord(r.app(ctx), CollectionSettlements)
	if err != nil {
		return err
	}
	writeSettlement(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetSettlement(ctx context.Context, id string) (*domain.Settlement, error) {
	record, err := r.app(ctx).FindRecordById(CollectionSettlements, id)
	if err != nil {
		return nil, mapError(err)
	}
	return settlementFrom(record), nil
}
func (r *Repository) ListSettlements(ctx context.Context, groupID string, query ports.SettlementQuery) (ports.Page[domain.Settlement], error) {
	clauses := []string{"group={:group}"}
	params := dbx.Params{"group": groupID}
	if query.MemberID != "" {
		clauses = append(clauses, "(from_user={:member} || to_user={:member})")
		params["member"] = query.MemberID
	}
	if !query.From.IsZero() {
		clauses = append(clauses, "settled_on>={:from}")
		params["from"] = query.From
	}
	if !query.To.IsZero() {
		clauses = append(clauses, "settled_on<={:to}")
		params["to"] = query.To
	}
	filter := strings.Join(clauses, " && ")
	records, err := listRecords(r.app(ctx), CollectionSettlements, filter, query.PageRequest, params)
	if err != nil {
		return ports.Page[domain.Settlement]{}, err
	}
	items := make([]domain.Settlement, len(records))
	for i, record := range records {
		items[i] = *settlementFrom(record)
	}
	count, err := countFiltered(r.app(ctx), CollectionSettlements, filter, params)
	if err != nil {
		return ports.Page[domain.Settlement]{}, err
	}
	return page(items, query.PageRequest, count), nil
}
func (r *Repository) DeleteSettlement(ctx context.Context, id string) error {
	record, err := r.app(ctx).FindRecordById(CollectionSettlements, id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(record)
}

func (r *Repository) UpdateSettlement(ctx context.Context, v *domain.Settlement) error {
	record, err := r.app(ctx).FindRecordById(CollectionSettlements, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeSettlement(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

// ReassignSettlementUser rewrites from_user/to_user/created_by from
// fromUserID to toUserID within groupID, deleting any row that would end up
// self-referential (from_user==to_user) -- i.e. a settlement that existed
// directly between the two -- instead of leaving it in that invalid state
// (see Service.repointUserReferences).
func (r *Repository) ReassignSettlementUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	app := r.app(ctx)
	recs, err := app.FindRecordsByFilter(CollectionSettlements, "group={:group} && (from_user={:from} || to_user={:from} || created_by={:from})", "", 0, 0, dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		from, to := rec.GetString("from_user"), rec.GetString("to_user")
		if from == fromUserID {
			from = toUserID
		}
		if to == fromUserID {
			to = toUserID
		}
		if from == to {
			if err = app.Delete(rec); err != nil {
				return err
			}
			continue
		}
		rec.Set("from_user", from)
		rec.Set("to_user", to)
		if rec.GetString("created_by") == fromUserID {
			rec.Set("created_by", toUserID)
		}
		if err = app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) CreateCategory(ctx context.Context, v *domain.Category) error {
	record, err := newRecord(r.app(ctx), CollectionCategories)
	if err != nil {
		return err
	}
	writeCategory(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetCategory(ctx context.Context, id string) (*domain.Category, error) {
	record, err := r.app(ctx).FindRecordById(CollectionCategories, id)
	if err != nil {
		return nil, mapError(err)
	}
	return categoryFrom(record), nil
}
func (r *Repository) ListCategories(ctx context.Context, ownerID, groupID string, archived bool) ([]domain.Category, error) {
	filter := "scope='system'"
	params := dbx.Params{}
	if groupID != "" {
		// PocketBase filter identifiers are not SQL identifiers. Quoting the
		// relation field with backticks makes the filter parser reject valid
		// group category requests and previously surfaced as a 500 response.
		filter += " || (scope='group' && group={:group})"
		params["group"] = groupID
	} else {
		filter += " || (scope='personal' && owner={:owner})"
		params["owner"] = ownerID
	}
	if !archived {
		filter = "(" + filter + ") && archived=false"
	}
	records, err := r.app(ctx).FindRecordsByFilter(CollectionCategories, filter, "scope,custom_name,system_key", 0, 0, params)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]domain.Category, len(records))
	for i, record := range records {
		result[i] = *categoryFrom(record)
	}
	return result, nil
}
func (r *Repository) UpdateCategory(ctx context.Context, v *domain.Category) error {
	record, err := r.app(ctx).FindRecordById(CollectionCategories, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeCategory(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

// ReassignCategoryUser rewrites group-scope categories.created_by from
// fromUserID to toUserID within groupID. Personal-scope categories.owner is
// intentionally left untouched -- outside the group-scoped boundary this
// repointing operates within (see Service.repointUserReferences).
func (r *Repository) ReassignCategoryUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	app := r.app(ctx)
	recs, err := app.FindRecordsByFilter(CollectionCategories, "scope='group' && group={:group} && created_by={:from}", "", 0, 0, dbx.Params{"group": groupID, "from": fromUserID})
	if err != nil {
		return mapError(err)
	}
	for _, rec := range recs {
		rec.Set("created_by", toUserID)
		if err = app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func roleCollection(scope string) string {
	if scope == "system" {
		return CollectionSystemRoles
	}
	return CollectionGroupRoles
}
func writeRole(record *core.Record, v *domain.Role) {
	record.Set("group", v.GroupID)
	record.Set("name", v.Name)
	record.Set("category", v.Category)
	record.Set("key", v.Key)
	record.Set("permissions", v.Permissions)
	record.Set("protected", v.Protected)
	record.Set("created_by", v.CreatedBy)
}
func roleFrom(record *core.Record, scope string) *domain.Role {
	v := &domain.Role{ID: record.Id, Scope: scope, GroupID: record.GetString("group"), Name: record.GetString("name"), Category: record.GetString("category"), Key: record.GetString("key"), Protected: record.GetBool("protected"), CreatedBy: record.GetString("created_by")}
	_ = json.Unmarshal([]byte(record.GetString("permissions")), &v.Permissions)
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func (r *Repository) CreateRole(ctx context.Context, v *domain.Role) error {
	record, err := newRecord(r.app(ctx), roleCollection(v.Scope))
	if err != nil {
		return err
	}
	writeRole(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) GetRoleRecord(ctx context.Context, scope, id string) (*domain.Role, error) {
	record, err := r.app(ctx).FindRecordById(roleCollection(scope), id)
	if err != nil {
		return nil, mapError(err)
	}
	return roleFrom(record, scope), nil
}
func (r *Repository) ListRoles(ctx context.Context, scope, groupID string) ([]domain.Role, error) {
	filter := ""
	params := dbx.Params{}
	if scope == "group" {
		filter = "group={:group}"
		params["group"] = groupID
	}
	records, err := r.app(ctx).FindRecordsByFilter(roleCollection(scope), filter, "key", 0, 0, params)
	if err != nil {
		return nil, mapError(err)
	}
	values := make([]domain.Role, len(records))
	for i, record := range records {
		values[i] = *roleFrom(record, scope)
	}
	return values, nil
}
func (r *Repository) UpdateRoleRecord(ctx context.Context, v *domain.Role) error {
	record, err := r.app(ctx).FindRecordById(roleCollection(v.Scope), v.ID)
	if err != nil {
		return mapError(err)
	}
	writeRole(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}
func (r *Repository) DeleteRoleRecord(ctx context.Context, scope, id string) error {
	record, err := r.app(ctx).FindRecordById(roleCollection(scope), id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(record)
}

func (r *Repository) CreateAudit(ctx context.Context, v *domain.AuditLog) error {
	record, err := newRecord(r.app(ctx), CollectionAuditLogs)
	if err != nil {
		return err
	}
	record.Set("actor", v.ActorID)
	record.Set("group", v.GroupID)
	record.Set("scope", v.Scope)
	record.Set("action", v.Action)
	record.Set("resource", v.Resource)
	record.Set("resource_id", v.ResourceID)
	record.Set("outcome", v.Outcome)
	record.Set("summary", v.Summary)
	record.Set("ip", v.IP)
	record.Set("user_agent", v.UserAgent)
	record.Set("hash", v.Hash)
	record.Set("source_event_id", v.SourceEventID)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	v.CreatedAt = record.GetDateTime("created").Time()
	return nil
}
func (r *Repository) ListAudits(ctx context.Context, groupID string, query ports.AuditQuery) (ports.Page[domain.AuditLog], error) {
	clauses := []string{}
	params := dbx.Params{}
	if groupID != "" {
		clauses = append(clauses, "group={:group}")
		params["group"] = groupID
	}
	if query.Action != "" {
		clauses = append(clauses, "action={:action}")
		params["action"] = query.Action
	}
	if query.Resource != "" {
		clauses = append(clauses, "resource={:resource}")
		params["resource"] = query.Resource
	}
	if query.Outcome != "" {
		clauses = append(clauses, "outcome={:outcome}")
		params["outcome"] = query.Outcome
	}
	if !query.From.IsZero() {
		clauses = append(clauses, "created>={:from}")
		params["from"] = query.From
	}
	if !query.To.IsZero() {
		clauses = append(clauses, "created<={:to}")
		params["to"] = query.To
	}
	if value := strings.TrimSpace(query.Query); value != "" {
		clauses = append(clauses, "(action~{:query} || resource~{:query} || actor.name~{:query} || actor.email~{:query})")
		params["query"] = value
	}
	filter := strings.Join(clauses, " && ")
	records, err := listRecords(r.app(ctx), CollectionAuditLogs, filter, query.PageRequest, params)
	if err != nil {
		return ports.Page[domain.AuditLog]{}, err
	}
	values := make([]domain.AuditLog, len(records))
	for i, record := range records {
		values[i] = domain.AuditLog{ID: record.Id, ActorID: record.GetString("actor"), GroupID: record.GetString("group"), Scope: record.GetString("scope"), Action: record.GetString("action"), Resource: record.GetString("resource"), ResourceID: record.GetString("resource_id"), Outcome: record.GetString("outcome"), Summary: record.GetString("summary"), IP: record.GetString("ip"), UserAgent: record.GetString("user_agent"), Hash: record.GetString("hash"), CreatedAt: record.GetDateTime("created").Time()}
		if values[i].ActorID != "" {
			if actor, err := r.app(ctx).FindRecordById("users", values[i].ActorID); err == nil {
				values[i].ActorName = actor.GetString("name")
				if values[i].ActorName == "" {
					values[i].ActorName = actor.Email()
				}
			}
		}
	}
	count, err := countFiltered(r.app(ctx), CollectionAuditLogs, filter, params)
	if err != nil {
		return ports.Page[domain.AuditLog]{}, err
	}
	return page(values, query.PageRequest, count), nil
}
func (r *Repository) UpsertExchangeRate(ctx context.Context, v *domain.ExchangeRate) error {
	// Same day-granular reasoning as LatestExchangeRate below: an exact
	// equality match on effective_date is fragile, since a row for the same
	// calendar day can carry a slightly different sub-day timestamp than
	// v.EffectiveDate (provider jitter, or PocketBase's own datetime
	// formatting). An exact match would then miss the existing row and
	// insert a duplicate instead of updating it. Match any row within the
	// same UTC calendar day instead.
	day := v.EffectiveDate.UTC()
	lowerBound := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	upperBound := lowerBound.AddDate(0, 0, 1)
	record, err := r.app(ctx).FindFirstRecordByFilter(CollectionExchangeRates, "base_currency={:base} && quote_currency={:quote} && effective_date>={:lower} && effective_date<{:upper}", dbx.Params{"base": v.BaseCurrency, "quote": v.QuoteCurrency, "lower": lowerBound, "upper": upperBound})
	if err != nil {
		record, err = newRecord(r.app(ctx), CollectionExchangeRates)
		if err != nil {
			return err
		}
	}
	writeExchangeRate(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	return nil
}
func (r *Repository) LatestExchangeRate(ctx context.Context, from, to domain.Currency, date time.Time) (*domain.ExchangeRate, error) {
	if from == to {
		return &domain.ExchangeRate{BaseCurrency: from, QuoteCurrency: to, RateScaled: domain.ExchangeRateScale, Rate: "1", EffectiveDate: date, Provider: "identity", FetchedAt: time.Now()}, nil
	}
	// Exchange rates are conceptually day-granular ("the rate as of this
	// calendar day"), but a stored row's effective_date carries whatever
	// exact timestamp the provider reported (e.g. 00:00:01, or PocketBase's
	// own millisecond-precision datetime formatting). Comparing with an
	// inclusive "<=" against the exact instant of `date` is fragile: a row
	// for the very same calendar day can sit a few milliseconds later in
	// wall-clock time and spuriously fail that comparison, making an
	// otherwise-fresh same-day cache entry invisible. Use an exclusive
	// next-day boundary instead so any row dated anywhere within the
	// requested calendar day (in UTC) is found.
	day := date.UTC()
	upperBound := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	records, err := r.app(ctx).FindRecordsByFilter(CollectionExchangeRates, "base_currency={:base} && quote_currency={:quote} && effective_date<{:date}", "-effective_date", 1, 0, dbx.Params{"base": from, "quote": to, "date": upperBound})
	if err != nil || len(records) == 0 {
		return nil, domain.ErrRateUnavailable
	}
	return exchangeRateFrom(records[0]), nil
}

func (r *Repository) GetUser(ctx context.Context, id string) (*domain.User, error) {
	rec, err := r.app(ctx).FindRecordById("users", id)
	if err != nil {
		return nil, mapError(err)
	}
	return userFrom(rec), nil
}
func (r *Repository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	rec, err := r.app(ctx).FindAuthRecordByEmail("users", email)
	if err != nil {
		return nil, mapError(err)
	}
	return userFrom(rec), nil
}
func (r *Repository) ListUsers(ctx context.Context, req ports.PageRequest, query string) (ports.Page[domain.User], error) {
	if req.Page < 1 {
		req.Page = 1
	}
	if req.PerPage < 1 || req.PerPage > 100 {
		req.PerPage = 25
	}
	records, err := r.app(ctx).FindRecordsByFilter("users", "", "name,email", 1000, 0, nil)
	if err != nil {
		return ports.Page[domain.User]{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	items := make([]domain.User, 0, len(records))
	for _, record := range records {
		value := userFrom(record)
		if needle != "" && !strings.Contains(strings.ToLower(value.Name), needle) && !strings.Contains(strings.ToLower(value.Email), needle) {
			continue
		}
		items = append(items, *value)
	}
	total := len(items)
	start := (req.Page - 1) * req.PerPage
	if start > total {
		start = total
	}
	end := start + req.PerPage
	if end > total {
		end = total
	}
	pages := (total + req.PerPage - 1) / req.PerPage
	if pages == 0 {
		pages = 1
	}
	return ports.Page[domain.User]{Items: items[start:end], Page: req.Page, PerPage: req.PerPage, TotalItems: total, TotalPages: pages}, nil
}
func (r *Repository) SetUserSystemRole(ctx context.Context, id, roleID string) error {
	record, err := r.app(ctx).FindRecordById("users", id)
	if err != nil {
		return mapError(err)
	}
	record.Set("system_role", roleID)
	return r.app(ctx).Save(record)
}

func (r *Repository) ListUserExternalAuths(ctx context.Context, userID string) ([]domain.LinkedProvider, error) {
	record, err := r.app(ctx).FindRecordById("users", userID)
	if err != nil {
		return nil, mapError(err)
	}
	auths, err := r.app(ctx).FindAllExternalAuthsByRecord(record)
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.LinkedProvider, 0, len(auths))
	for _, auth := range auths {
		items = append(items, domain.LinkedProvider{Provider: auth.Provider(), Created: auth.Created().Time()})
	}
	return items, nil
}

// UnlinkUserExternalAuth deletes the external-auth relation for userID +
// provider. Delete bypasses collection API rules entirely, so the
// RecordRef()==userID check below is the only thing preventing a caller
// from unlinking a provider that belongs to someone else's account.
func (r *Repository) UnlinkUserExternalAuth(ctx context.Context, userID, provider string) error {
	record, err := r.app(ctx).FindRecordById("users", userID)
	if err != nil {
		return mapError(err)
	}
	auths, err := r.app(ctx).FindAllExternalAuthsByRecord(record)
	if err != nil {
		return mapError(err)
	}
	for _, auth := range auths {
		if auth.Provider() != provider || auth.RecordRef() != userID {
			continue
		}
		return r.app(ctx).Delete(auth)
	}
	return domain.ErrNotFound
}

func (r *Repository) CreateSetupUser(ctx context.Context, input domain.SetupInput) (*domain.User, error) {
	record, err := newRecord(r.app(ctx), "users")
	if err != nil {
		return nil, err
	}
	record.Set("email", input.Email)
	record.Set("password", input.Password)
	record.Set("passwordConfirm", input.Password)
	record.Set("name", input.AdminName)
	record.Set("timezone", input.DefaultTimezone)
	record.Set("default_currency", input.DefaultCurrency)
	record.Set("verified", true)
	if err = r.app(ctx).Save(record); err != nil {
		return nil, err
	}
	return userFrom(record), nil
}

// CreatePlaceholder creates a login-incapable "temp member" identity: a real
// users record (required, since group_members/expense_splits/settlements all
// have hard-required relations to users) with a synthetic, unresolvable
// email and a random, never-shared password, so it can be a full participant
// in splits and settlements without anyone being able to sign into it.
func (r *Repository) CreatePlaceholder(ctx context.Context, name string) (*domain.User, error) {
	record, err := newRecord(r.app(ctx), "users")
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 16)
	if _, err = rand.Read(raw); err != nil {
		return nil, err
	}
	suffix := hex.EncodeToString(raw)
	password := suffix + "Aa1!"
	record.Set("email", fmt.Sprintf("placeholder-%s@placeholder.invalid", suffix))
	record.Set("emailVisibility", false)
	record.Set("password", password)
	record.Set("passwordConfirm", password)
	record.Set("name", name)
	record.Set("verified", false)
	record.Set("placeholder", true)
	if err = r.app(ctx).Save(record); err != nil {
		return nil, err
	}
	return userFrom(record), nil
}

// LinkPlaceholder marks a placeholder as bound to a real account. It never
// touches expense_splits/settlements/subscriptions rows that already
// reference the placeholder's ID — those keep resolving through this link
// rather than being rewritten (see WorkspaceDashboard's alias resolution).
//
// The existing-link check guards against two invitations targeting the same
// placeholder both being accepted: this always runs inside the caller's
// accept() transaction (Stores.Transactions.Within), so whichever accept's
// transaction commits first wins this check cleanly and the loser's whole
// transaction (including its new membership and Accepted status) rolls back
// instead of silently overwriting the link.
func (r *Repository) LinkPlaceholder(ctx context.Context, placeholderID, realUserID string) error {
	record, err := r.app(ctx).FindRecordById("users", placeholderID)
	if err != nil {
		return mapError(err)
	}
	if existing := record.GetString("linked_user_id"); existing != "" && existing != realUserID {
		return domain.ErrConflict
	}
	record.Set("linked_user_id", realUserID)
	return r.app(ctx).Save(record)
}

func (r *Repository) DeleteUser(ctx context.Context, id string) error {
	record, err := r.app(ctx).FindRecordById("users", id)
	if err != nil {
		return mapError(err)
	}
	return r.app(ctx).Delete(record)
}

func (r *Repository) CountUsersBySystemRole(ctx context.Context, roleID string) (int, error) {
	items, err := r.app(ctx).FindRecordsByFilter("users", "system_role={:role}", "", 1, 0, dbx.Params{"role": roleID})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

func settingsFrom(record *core.Record) domain.SystemSettings {
	legacy := record.GetBool("allow_registration")
	password := record.GetBool("allow_password_registration")
	oidc := record.GetBool("allow_oidc_registration")
	// A record created before the split has both new booleans false. Preserve
	// the former policy until the administrator explicitly saves the settings.
	if !password && !oidc && legacy {
		password, oidc = true, true
	}
	provider := record.GetString("captcha_provider")
	profiles := map[string]domain.CaptchaProviderSettings{}
	if raw := record.GetString("captcha_providers"); raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &profiles)
	}
	if len(profiles) == 0 && provider != "" {
		profiles[provider] = domain.CaptchaProviderSettings{SiteKey: record.GetString("captcha_site_key"), ChallengeURL: record.GetString("captcha_challenge_url"), VerifyURL: record.GetString("captcha_verify_url"), Secret: record.GetString("captcha_secret"), Configured: record.GetString("captcha_secret") != ""}
	}
	selected := profiles[provider]
	enabled := record.GetBool("captcha_enabled")
	if provider != "" && (record.GetString("captcha_providers") == "" || record.GetString("captcha_providers") == "null") {
		enabled = true
	}
	return domain.SystemSettings{Initialized: record.GetBool("initialized"), DefaultTimezone: record.GetString("default_timezone"), DefaultCurrency: domain.Currency(record.GetString("default_currency")), AllowRegistration: password, AllowPasswordRegistration: password, AllowPasswordReset: record.GetBool("allow_password_reset"), AllowOIDCRegistration: oidc, CaptchaProvider: provider, CaptchaEnabled: enabled, CaptchaProviders: profiles, CaptchaSiteKey: selected.SiteKey, CaptchaChallengeURL: selected.ChallengeURL, CaptchaVerifyURL: selected.VerifyURL, CaptchaConfigured: selected.Configured, CaptchaFlows: captchaFlowsFrom(record, provider), CaptchaSecretCiphertext: selected.Secret, AttachmentDefaultMaxSize: int64(record.GetFloat("attachment_default_max_size")), AttachmentDefaultMaxCount: record.GetInt("attachment_default_max_count"), AttachmentLimitMaxSize: int64(record.GetFloat("attachment_limit_max_size")), AttachmentLimitMaxCount: record.GetInt("attachment_limit_max_count"), SetupTokenHash: record.GetString("setup_secret_hash"), SetupTokenIssued: record.GetBool("setup_token_issued")}
}

// captchaFlowsFrom reads the per-flow captcha configuration, falling back to
// legacy-equivalent defaults (mirroring the allow_registration split above)
// when the record predates this field: register/passwordReset/otpRequest
// gated exactly when a provider is configured (matching what
// Service.VerifyCaptcha always did before per-flow gating existed), login
// never gated (no hook existed for it before), both at today's only trigger
// ("load") and the widget's previous unconfigurable look ("interactive").
// Once an administrator saves settings once, the real stored value takes
// over and this fallback no longer applies.
func captchaFlowsFrom(record *core.Record, provider string) domain.CaptchaFlowSettings {
	raw := record.GetString("captcha_flows")
	// An unset JSONField reads back as the literal string "null", not "" --
	// both mean "never saved," so both fall through to the legacy defaults
	// below rather than unmarshalling into an all-zero-value (i.e.
	// all-disabled) CaptchaFlowSettings.
	if raw != "" && raw != "null" {
		var flows domain.CaptchaFlowSettings
		if err := json.Unmarshal([]byte(raw), &flows); err == nil {
			return flows
		}
	}
	legacyGated := domain.CaptchaFlowConfig{Enabled: provider != "", Trigger: "load", Mode: "interactive"}
	return domain.CaptchaFlowSettings{
		Register:      legacyGated,
		PasswordReset: legacyGated,
		OTPRequest:    legacyGated,
		Login:         domain.CaptchaFlowConfig{Enabled: false, Trigger: "load", Mode: "interactive"},
	}
}

func defaultSystemSettings() domain.SystemSettings {
	unconfigured := domain.CaptchaFlowConfig{Enabled: false, Trigger: "load", Mode: "interactive"}
	return domain.SystemSettings{SiteName: "SubFlow", DefaultTimezone: "UTC", DefaultCurrency: domain.CurrencyTWD, AllowPasswordRegistration: true, AllowOIDCRegistration: true, AllowRegistration: true, AttachmentDefaultMaxSize: 20 * 1024 * 1024, AttachmentDefaultMaxCount: 10, AttachmentLimitMaxSize: 20 * 1024 * 1024, AttachmentLimitMaxCount: 10, CaptchaFlows: domain.CaptchaFlowSettings{Register: unconfigured, PasswordReset: unconfigured, OTPRequest: unconfigured, Login: unconfigured}}
}

// applicationName is deliberately sourced from PocketBase's own settings.
// system_settings used to duplicate this value in site_name, which allowed the
// two administration screens to disagree about the application's identity.
func applicationName(app core.App) string {
	if name := strings.TrimSpace(app.Settings().Meta.AppName); name != "" {
		return name
	}
	return "SubFlow"
}

func (r *Repository) GetSystemSettings(ctx context.Context) (domain.SystemSettings, error) {
	app := r.app(ctx)
	record, err := app.FindFirstRecordByFilter(CollectionSystemSettings, "key='primary'", nil)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			value := defaultSystemSettings()
			value.SiteName = applicationName(app)
			return value, nil
		}
		return domain.SystemSettings{}, err
	}
	value := settingsFrom(record)
	value.SiteName = applicationName(app)
	if value.DefaultTimezone == "" {
		value.DefaultTimezone = "UTC"
	}
	if value.DefaultCurrency == "" {
		value.DefaultCurrency = domain.CurrencyTWD
	}
	defaults := defaultSystemSettings()
	if value.AttachmentDefaultMaxSize <= 0 {
		value.AttachmentDefaultMaxSize = defaults.AttachmentDefaultMaxSize
	}
	if value.AttachmentDefaultMaxCount <= 0 {
		value.AttachmentDefaultMaxCount = defaults.AttachmentDefaultMaxCount
	}
	if value.AttachmentLimitMaxSize <= 0 {
		value.AttachmentLimitMaxSize = defaults.AttachmentLimitMaxSize
	}
	if value.AttachmentLimitMaxCount <= 0 {
		value.AttachmentLimitMaxCount = defaults.AttachmentLimitMaxCount
	}
	return value, nil
}

func (r *Repository) SaveSystemSettings(ctx context.Context, value domain.SystemSettings) error {
	app := r.app(ctx)
	appSettings := app.Settings()
	appSettings.Meta.AppName = strings.TrimSpace(value.SiteName)
	if err := app.Save(appSettings); err != nil {
		return err
	}
	record, err := app.FindFirstRecordByFilter(CollectionSystemSettings, "key='primary'", nil)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		record, err = newRecord(app, CollectionSystemSettings)
		if err != nil {
			return err
		}
		record.Set("key", "primary")
	}
	record.Set("initialized", value.Initialized)
	record.Set("default_timezone", value.DefaultTimezone)
	record.Set("default_currency", value.DefaultCurrency)
	record.Set("allow_registration", value.AllowPasswordRegistration)
	record.Set("allow_password_registration", value.AllowPasswordRegistration)
	record.Set("allow_password_reset", value.AllowPasswordReset)
	record.Set("allow_oidc_registration", value.AllowOIDCRegistration)
	record.Set("attachment_default_max_size", value.AttachmentDefaultMaxSize)
	record.Set("attachment_default_max_count", value.AttachmentDefaultMaxCount)
	record.Set("attachment_limit_max_size", value.AttachmentLimitMaxSize)
	record.Set("attachment_limit_max_count", value.AttachmentLimitMaxCount)
	record.Set("captcha_provider", value.CaptchaProvider)
	record.Set("captcha_site_key", value.CaptchaSiteKey)
	record.Set("captcha_challenge_url", value.CaptchaChallengeURL)
	record.Set("captcha_verify_url", value.CaptchaVerifyURL)
	record.Set("captcha_flows", value.CaptchaFlows)
	// Set this unconditionally so changing provider or disabling CAPTCHA can
	// clear an obsolete credential instead of silently retaining it.
	record.Set("captcha_secret", value.CaptchaSecretCiphertext)
	record.Set("captcha_enabled", value.CaptchaEnabled)
	if value.CaptchaProviders == nil {
		value.CaptchaProviders = map[string]domain.CaptchaProviderSettings{}
	}
	profiles, _ := json.Marshal(value.CaptchaProviders)
	record.Set("captcha_providers", string(profiles))
	if value.SetupTokenHash != "" {
		record.Set("setup_secret_hash", value.SetupTokenHash)
	}
	return app.Save(record)
}

func newRecord(app core.App, name string) (*core.Record, error) {
	c, err := app.FindCollectionByNameOrId(name)
	if err != nil {
		return nil, err
	}
	return core.NewRecord(c), nil
}
func mapError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
func normalizePage(req ports.PageRequest) ports.PageRequest {
	if req.Page < 1 {
		req.Page = 1
	}
	if req.PerPage < 1 {
		req.PerPage = 20
	}
	if req.PerPage > 100 {
		req.PerPage = 100
	}
	return req
}
func listRecords(app core.App, c, filter string, req ports.PageRequest, params dbx.Params) ([]*core.Record, error) {
	req = normalizePage(req)
	sort := req.Sort
	if sort == "" {
		sort = "-created"
	}
	return app.FindRecordsByFilter(c, filter, sort, req.PerPage, (req.Page-1)*req.PerPage, params)
}
func countFiltered(app core.App, c, filter string, params dbx.Params) (int, error) {
	records, err := app.FindRecordsByFilter(c, filter, "", 0, 0, params)
	return len(records), err
}
func page[T any](items []T, req ports.PageRequest, total int) ports.Page[T] {
	req = normalizePage(req)
	return ports.Page[T]{Items: items, Page: req.Page, PerPage: req.PerPage, TotalItems: total, TotalPages: int(math.Ceil(float64(total) / float64(req.PerPage)))}
}
func slicePage[T any](all []T, req ports.PageRequest) ports.Page[T] {
	req = normalizePage(req)
	start := (req.Page - 1) * req.PerPage
	if start > len(all) {
		start = len(all)
	}
	end := start + req.PerPage
	if end > len(all) {
		end = len(all)
	}
	return page(all[start:end], req, len(all))
}
func hydrateTimes(r *core.Record, created, updated *time.Time) {
	*created = r.GetDateTime("created").Time()
	*updated = r.GetDateTime("updated").Time()
}
func writeGroup(r *core.Record, v *domain.Group) {
	r.Set("name", v.Name)
	r.Set("description", v.Description)
	r.Set("currency", v.Currency)
	r.Set("timezone", v.Timezone)
	r.Set("color", v.Color)
	r.Set("attachment_max_size", v.AttachmentMaxSize)
	r.Set("attachment_max_count", v.AttachmentMaxCount)
	r.Set("settlement_approval_enabled", v.SettlementApprovalEnabled)
	r.Set("owner", v.OwnerID)
}
func groupFrom(r *core.Record) *domain.Group {
	v := &domain.Group{ID: r.Id, Name: r.GetString("name"), Description: r.GetString("description"), Currency: domain.Currency(r.GetString("currency")), Timezone: r.GetString("timezone"), Color: r.GetString("color"), OwnerID: r.GetString("owner"), AttachmentMaxSize: int64(r.GetFloat("attachment_max_size")), AttachmentMaxCount: r.GetInt("attachment_max_count"), SettlementApprovalEnabled: r.GetBool("settlement_approval_enabled")}
	if v.Timezone == "" {
		v.Timezone = "UTC"
	}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func membershipFrom(r *core.Record) domain.Membership {
	return domain.Membership{ID: r.Id, GroupID: r.GetString("group"), UserID: r.GetString("user"), Role: domain.MemberRole(r.GetString("role")), RoleID: r.GetString("role_ref"), CreatedAt: r.GetDateTime("created").Time()}
}
func writeInvitation(r *core.Record, v *domain.Invitation) {
	r.Set("group", v.GroupID)
	r.Set("email", v.Email)
	r.Set("token_hash", v.TokenHash)
	r.Set("status", v.Status)
	r.Set("invited_by", v.InvitedBy)
	r.Set("accepted_by", v.AcceptedBy)
	r.Set("expires_at", v.ExpiresAt)
	r.Set("target_placeholder", v.TargetPlaceholderID)
}
func invitationFrom(r *core.Record) *domain.Invitation {
	v := &domain.Invitation{ID: r.Id, GroupID: r.GetString("group"), Email: r.GetString("email"), TokenHash: r.GetString("token_hash"), Status: domain.InvitationStatus(r.GetString("status")), InvitedBy: r.GetString("invited_by"), AcceptedBy: r.GetString("accepted_by"), ExpiresAt: r.GetDateTime("expires_at").Time(), TargetPlaceholderID: r.GetString("target_placeholder")}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeOwnershipTransfer(r *core.Record, v *domain.OwnershipTransfer) {
	r.Set("group", v.GroupID)
	r.Set("from_user", v.FromUserID)
	r.Set("to_user", v.ToUserID)
	r.Set("status", v.Status)
}
func ownershipTransferFrom(r *core.Record) *domain.OwnershipTransfer {
	v := &domain.OwnershipTransfer{ID: r.Id, GroupID: r.GetString("group"), FromUserID: r.GetString("from_user"), ToUserID: r.GetString("to_user"), Status: domain.OwnershipTransferStatus(r.GetString("status"))}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeMemberTransfer(r *core.Record, v *domain.MemberTransfer) {
	r.Set("group", v.GroupID)
	r.Set("from_user", v.FromUserID)
	r.Set("to_user", v.ToUserID)
	r.Set("status", v.Status)
}
func memberTransferFrom(r *core.Record) *domain.MemberTransfer {
	v := &domain.MemberTransfer{ID: r.Id, GroupID: r.GetString("group"), FromUserID: r.GetString("from_user"), ToUserID: r.GetString("to_user"), Status: domain.MemberTransferStatus(r.GetString("status"))}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeNotification(r *core.Record, value *domain.Notification) {
	r.Set("user", value.UserID)
	r.Set("type", value.Type)
	r.Set("category", value.Category)
	r.Set("event_key", value.EventKey)
	r.Set("title", value.Title)
	r.Set("message", value.Message)
	r.Set("group", value.GroupID)
	r.Set("resource_id", value.ResourceID)
	r.Set("status", value.Status)
	r.Set("outcome", value.Outcome)
	if value.ReadAt != nil {
		r.Set("read_at", *value.ReadAt)
	}
	if value.ViewedAt != nil {
		r.Set("viewed_at", *value.ViewedAt)
	}
	if value.ResolvedAt != nil {
		r.Set("resolved_at", *value.ResolvedAt)
	}
}
func notificationFrom(r *core.Record) *domain.Notification {
	value := &domain.Notification{ID: r.Id, UserID: r.GetString("user"), Type: r.GetString("type"), Category: r.GetString("category"), EventKey: r.GetString("event_key"), Title: r.GetString("title"), Message: r.GetString("message"), GroupID: r.GetString("group"), ResourceID: r.GetString("resource_id"), Status: r.GetString("status"), Outcome: r.GetString("outcome")}
	if read := r.GetDateTime("read_at").Time(); !read.IsZero() {
		value.ReadAt = &read
	}
	if viewed := r.GetDateTime("viewed_at").Time(); !viewed.IsZero() {
		value.ViewedAt = &viewed
	}
	if resolved := r.GetDateTime("resolved_at").Time(); !resolved.IsZero() {
		value.ResolvedAt = &resolved
	}
	if value.Category == "" {
		value.Category = domain.NotificationCategoryTask
	}
	if value.Status == "" {
		if value.ReadAt != nil {
			value.Status = domain.NotificationStatusResolved
		} else {
			value.Status = domain.NotificationStatusPending
		}
	}
	hydrateTimes(r, &value.CreatedAt, &value.UpdatedAt)
	return value
}
func writeSubscription(r *core.Record, v *domain.Subscription) {
	r.Set("group", v.GroupID)
	r.Set("owner", v.OwnerID)
	r.Set("paid_by", v.PaidBy)
	r.Set("split_mode", v.SplitMode)
	r.Set("splits", v.Splits)
	r.Set("name", v.Name)
	r.Set("category", v.Category)
	r.Set("category_ref", v.CategoryID)
	r.Set("amount_minor", v.AmountMinor)
	r.Set("currency", v.Currency)
	r.Set("base_currency", v.BaseCurrency)
	r.Set("base_amount_minor", v.BaseAmountMinor)
	r.Set("exchange_rate_scaled", v.RateScaled)
	r.Set("exchange_rate_date", v.ExchangeRateDate)
	r.Set("rate_mode", v.RateMode)
	r.Set("billing_cycle", v.BillingCycle)
	r.Set("billing_interval", v.BillingInterval)
	if v.StartsOn.IsZero() {
		v.StartsOn = v.NextBilling
	}
	r.Set("starts_on", v.StartsOn)
	if v.EndsOn != nil {
		r.Set("ends_on", *v.EndsOn)
	} else {
		r.Set("ends_on", nil)
	}
	r.Set("next_billing", v.NextBilling)
	r.Set("status", v.Status)
	r.Set("notes", v.Notes)
}
func subscriptionFrom(r *core.Record) *domain.Subscription {
	v := &domain.Subscription{ID: r.Id, GroupID: r.GetString("group"), OwnerID: r.GetString("owner"), PaidBy: r.GetString("paid_by"), SplitMode: domain.SplitMode(r.GetString("split_mode")), Name: r.GetString("name"), Category: r.GetString("category"), CategoryID: r.GetString("category_ref"), AmountMinor: int64(r.GetFloat("amount_minor")), Currency: domain.Currency(r.GetString("currency")), BaseCurrency: domain.Currency(r.GetString("base_currency")), BaseAmountMinor: int64(r.GetFloat("base_amount_minor")), RateScaled: int64(r.GetFloat("exchange_rate_scaled")), ExchangeRateDate: r.GetDateTime("exchange_rate_date").Time(), RateMode: domain.RateMode(r.GetString("rate_mode")), BillingCycle: domain.BillingCycle(r.GetString("billing_cycle")), BillingInterval: int(r.GetFloat("billing_interval")), StartsOn: r.GetDateTime("starts_on").Time(), NextBilling: r.GetDateTime("next_billing").Time(), Status: domain.SubscriptionStatus(r.GetString("status")), Notes: r.GetString("notes")}
	_ = json.Unmarshal([]byte(r.GetString("splits")), &v.Splits)
	v.BillingInterval = domain.NormalizeBillingInterval(v.BillingCycle, v.BillingInterval)
	v.ExchangeRate = domain.FormatRate(v.RateScaled)
	if ends := r.GetDateTime("ends_on").Time(); !ends.IsZero() {
		v.EndsOn = &ends
	}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeSubscriptionRevision(r *core.Record, v *domain.SubscriptionRevision) {
	r.Set("subscription", v.SubscriptionID)
	r.Set("scope", v.Scope)
	r.Set("effective_at", v.EffectiveBillingAt)
	if v.EndBillingAt != nil {
		r.Set("end_billing_at", *v.EndBillingAt)
	} else {
		r.Set("end_billing_at", nil)
	}
	r.Set("name", v.Name)
	r.Set("category", v.Category)
	r.Set("category_ref", v.CategoryID)
	r.Set("amount_minor", v.AmountMinor)
	r.Set("currency", v.Currency)
	r.Set("base_currency", v.BaseCurrency)
	r.Set("base_amount_minor", v.BaseAmountMinor)
	r.Set("exchange_rate_scaled", v.RateScaled)
	r.Set("exchange_rate_date", v.ExchangeRateDate)
	r.Set("rate_mode", v.RateMode)
	r.Set("paid_by", v.PaidBy)
	r.Set("split_mode", v.SplitMode)
	r.Set("splits", v.Splits)
	r.Set("notes", v.Notes)
}
func subscriptionRevisionFrom(r *core.Record) *domain.SubscriptionRevision {
	v := &domain.SubscriptionRevision{ID: r.Id, SubscriptionID: r.GetString("subscription"), Scope: r.GetString("scope"), EffectiveBillingAt: r.GetDateTime("effective_at").Time(), Name: r.GetString("name"), Category: r.GetString("category"), CategoryID: r.GetString("category_ref"), AmountMinor: int64(r.GetFloat("amount_minor")), Currency: domain.Currency(r.GetString("currency")), BaseCurrency: domain.Currency(r.GetString("base_currency")), BaseAmountMinor: int64(r.GetFloat("base_amount_minor")), RateScaled: int64(r.GetFloat("exchange_rate_scaled")), ExchangeRateDate: r.GetDateTime("exchange_rate_date").Time(), RateMode: domain.RateMode(r.GetString("rate_mode")), PaidBy: r.GetString("paid_by"), SplitMode: domain.SplitMode(r.GetString("split_mode")), Notes: r.GetString("notes")}
	if end := r.GetDateTime("end_billing_at").Time(); !end.IsZero() {
		v.EndBillingAt = &end
	}
	_ = json.Unmarshal([]byte(r.GetString("splits")), &v.Splits)
	v.ExchangeRate = domain.FormatRate(v.RateScaled)
	hydrateTimes(r, &v.CreatedAt, new(time.Time))
	return v
}
func writeSubscriptionOccurrence(r *core.Record, v *domain.SubscriptionOccurrence) {
	r.Set("subscription", v.SubscriptionID)
	r.Set("revision", v.RevisionID)
	r.Set("expense", v.ExpenseID)
	r.Set("billing_at", v.BillingAt)
	r.Set("status", v.Status)
	r.Set("error", v.Error)
}
func subscriptionOccurrenceFrom(r *core.Record) *domain.SubscriptionOccurrence {
	v := &domain.SubscriptionOccurrence{ID: r.Id, SubscriptionID: r.GetString("subscription"), RevisionID: r.GetString("revision"), ExpenseID: r.GetString("expense"), BillingAt: r.GetDateTime("billing_at").Time(), Status: r.GetString("status"), Error: r.GetString("error")}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeExpense(r *core.Record, v *domain.Expense) {
	r.Set("group", v.GroupID)
	r.Set("owner", v.OwnerID)
	r.Set("subscription", v.SubscriptionID)
	r.Set("title", v.Title)
	r.Set("category", v.Category)
	r.Set("category_ref", v.CategoryID)
	r.Set("amount_minor", v.AmountMinor)
	r.Set("currency", v.Currency)
	r.Set("base_currency", v.BaseCurrency)
	r.Set("base_amount_minor", v.BaseAmountMinor)
	r.Set("exchange_rate_scaled", v.RateScaled)
	r.Set("exchange_rate_date", v.ExchangeRateDate)
	r.Set("rate_mode", v.RateMode)
	r.Set("paid_by", v.PaidBy)
	r.Set("incurred_on", v.IncurredOn)
	r.Set("split_mode", v.SplitMode)
	r.Set("notes", v.Notes)
}
func expenseFrom(r *core.Record) *domain.Expense {
	v := &domain.Expense{ID: r.Id, GroupID: r.GetString("group"), OwnerID: r.GetString("owner"), SubscriptionID: r.GetString("subscription"), Title: r.GetString("title"), Category: r.GetString("category"), CategoryID: r.GetString("category_ref"), AmountMinor: int64(r.GetFloat("amount_minor")), Currency: domain.Currency(r.GetString("currency")), BaseCurrency: domain.Currency(r.GetString("base_currency")), BaseAmountMinor: int64(r.GetFloat("base_amount_minor")), RateScaled: int64(r.GetFloat("exchange_rate_scaled")), ExchangeRateDate: r.GetDateTime("exchange_rate_date").Time(), RateMode: domain.RateMode(r.GetString("rate_mode")), PaidBy: r.GetString("paid_by"), IncurredOn: r.GetDateTime("incurred_on").Time(), SplitMode: domain.SplitMode(r.GetString("split_mode")), Notes: r.GetString("notes")}
	v.ExchangeRate = domain.FormatRate(v.RateScaled)
	if v.Currency == "" {
		v.Currency = domain.CurrencyTWD
	}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeSettlement(r *core.Record, v *domain.Settlement) {
	r.Set("group", v.GroupID)
	r.Set("from_user", v.FromUserID)
	r.Set("to_user", v.ToUserID)
	r.Set("created_by", v.CreatedBy)
	r.Set("amount_minor", v.AmountMinor)
	r.Set("currency", v.Currency)
	r.Set("base_currency", v.BaseCurrency)
	r.Set("base_amount_minor", v.BaseAmountMinor)
	r.Set("exchange_rate_scaled", v.RateScaled)
	r.Set("exchange_rate_date", v.ExchangeRateDate)
	r.Set("settled_on", v.SettledOn)
	r.Set("notes", v.Notes)
	status := v.Status
	if status == "" {
		status = "confirmed"
	}
	r.Set("status", status)
	r.Set("approval_required", v.ApprovalRequired)
	version := v.Version
	if version < 1 {
		version = 1
	}
	r.Set("version", version)
}
func settlementFrom(r *core.Record) *domain.Settlement {
	v := &domain.Settlement{ID: r.Id, GroupID: r.GetString("group"), FromUserID: r.GetString("from_user"), ToUserID: r.GetString("to_user"), CreatedBy: r.GetString("created_by"), AmountMinor: int64(r.GetFloat("amount_minor")), Currency: domain.Currency(r.GetString("currency")), BaseCurrency: domain.Currency(r.GetString("base_currency")), BaseAmountMinor: int64(r.GetFloat("base_amount_minor")), RateScaled: int64(r.GetFloat("exchange_rate_scaled")), ExchangeRateDate: r.GetDateTime("exchange_rate_date").Time(), SettledOn: r.GetDateTime("settled_on").Time(), Notes: r.GetString("notes"), Status: r.GetString("status"), ApprovalRequired: r.GetBool("approval_required"), Version: r.GetInt("version")}
	if v.Status == "" {
		v.Status = "confirmed"
	}
	if v.Version < 1 {
		v.Version = 1
	}
	v.ExchangeRate = domain.FormatRate(v.RateScaled)
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}

func (r *Repository) CreateSettlementReview(ctx context.Context, v *domain.SettlementReview) error {
	if _, err := r.FindPendingSettlementReview(ctx, v.SettlementID); err == nil {
		return domain.ErrConflict
	} else if err != domain.ErrNotFound {
		return err
	}
	record, err := newRecord(r.app(ctx), CollectionSettlementReviews)
	if err != nil {
		return err
	}
	writeSettlementReview(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	v.ID = record.Id
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) GetSettlementReview(ctx context.Context, id string) (*domain.SettlementReview, error) {
	record, err := r.app(ctx).FindRecordById(CollectionSettlementReviews, id)
	if err != nil {
		return nil, mapError(err)
	}
	return settlementReviewFrom(record)
}

func (r *Repository) FindPendingSettlementReview(ctx context.Context, settlementID string) (*domain.SettlementReview, error) {
	record, err := r.app(ctx).FindFirstRecordByFilter(CollectionSettlementReviews, "settlement={:settlement} && status='pending'", dbx.Params{"settlement": settlementID})
	if err != nil {
		return nil, mapError(err)
	}
	return settlementReviewFrom(record)
}

func (r *Repository) ListPendingSettlementReviews(ctx context.Context, groupID string) ([]domain.SettlementReview, error) {
	records, err := r.app(ctx).FindRecordsByFilter(CollectionSettlementReviews, "group={:group} && status='pending'", "created", 0, 0, dbx.Params{"group": groupID})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.SettlementReview, 0, len(records))
	for _, record := range records {
		item, decodeErr := settlementReviewFrom(record)
		if decodeErr != nil {
			return nil, decodeErr
		}
		items = append(items, *item)
	}
	return items, nil
}

func (r *Repository) UpdateSettlementReview(ctx context.Context, v *domain.SettlementReview) error {
	record, err := r.app(ctx).FindRecordById(CollectionSettlementReviews, v.ID)
	if err != nil {
		return mapError(err)
	}
	writeSettlementReview(record, v)
	if err = r.app(ctx).Save(record); err != nil {
		return err
	}
	hydrateTimes(record, &v.CreatedAt, &v.UpdatedAt)
	return nil
}

func (r *Repository) ReassignSettlementReviewUser(ctx context.Context, groupID, fromUserID, toUserID string) error {
	items, err := r.ListPendingSettlementReviews(ctx, groupID)
	if err != nil {
		return err
	}
	for i := range items {
		item := &items[i]
		changed := false
		if item.SubmittedBy == fromUserID {
			item.SubmittedBy, changed = toUserID, true
		}
		if item.DecidedBy == fromUserID {
			item.DecidedBy, changed = toUserID, true
		}
		if item.Proposal.FromUserID == fromUserID {
			item.Proposal.FromUserID, changed = toUserID, true
		}
		if item.Proposal.ToUserID == fromUserID {
			item.Proposal.ToUserID, changed = toUserID, true
		}
		if item.Proposal.CreatedBy == fromUserID {
			item.Proposal.CreatedBy, changed = toUserID, true
		}
		if item.Proposal.FromUserID == item.Proposal.ToUserID {
			item.Status, item.Reason, changed = "rejected", "member transfer made the proposal self-referential", true
		}
		if changed {
			if err = r.UpdateSettlementReview(ctx, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeSettlementReview(r *core.Record, v *domain.SettlementReview) {
	r.Set("group", v.GroupID)
	r.Set("settlement", v.SettlementID)
	r.Set("action", v.Action)
	r.Set("proposal", v.Proposal)
	r.Set("submitted_by", v.SubmittedBy)
	r.Set("status", v.Status)
	r.Set("decided_by", v.DecidedBy)
	r.Set("reason", v.Reason)
	r.Set("expected_version", v.ExpectedVersion)
}

func settlementReviewFrom(r *core.Record) (*domain.SettlementReview, error) {
	data, err := json.Marshal(r.Get("proposal"))
	if err != nil {
		return nil, err
	}
	var proposal domain.Settlement
	if err = json.Unmarshal(data, &proposal); err != nil {
		return nil, err
	}
	v := &domain.SettlementReview{ID: r.Id, GroupID: r.GetString("group"), SettlementID: r.GetString("settlement"), Action: r.GetString("action"), Proposal: proposal, SubmittedBy: r.GetString("submitted_by"), Status: r.GetString("status"), DecidedBy: r.GetString("decided_by"), Reason: r.GetString("reason"), ExpectedVersion: r.GetInt("expected_version")}
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v, nil
}
func userFrom(r *core.Record) *domain.User {
	return &domain.User{ID: r.Id, Email: r.Email(), Name: r.GetString("name"), Avatar: r.GetString("avatar"), Timezone: r.GetString("timezone"), DefaultCurrency: domain.Currency(r.GetString("default_currency")), SystemRoleID: r.GetString("system_role"), Locale: r.GetString("locale"), Placeholder: r.GetBool("placeholder"), LinkedUserID: r.GetString("linked_user_id")}
}

func writeCategory(r *core.Record, v *domain.Category) {
	if v.Kind == "" {
		v.Kind = "expense"
	}
	r.Set("kind", v.Kind)
	r.Set("scope", v.Scope)
	r.Set("owner", v.OwnerID)
	r.Set("group", v.GroupID)
	r.Set("system_key", v.SystemKey)
	r.Set("custom_name", v.CustomName)
	r.Set("icon_key", v.IconKey)
	r.Set("created_by", v.CreatedBy)
	r.Set("archived", v.Archived)
}
func categoryFrom(r *core.Record) *domain.Category {
	v := &domain.Category{ID: r.Id, Scope: r.GetString("scope"), OwnerID: r.GetString("owner"), GroupID: r.GetString("group"), SystemKey: r.GetString("system_key"), CustomName: r.GetString("custom_name"), IconKey: r.GetString("icon_key"), CreatedBy: r.GetString("created_by"), Archived: r.GetBool("archived")}
	v.Kind = r.GetString("kind")
	if v.Kind == "" {
		v.Kind = "expense"
	}
	v.IncomeCategoryID = r.GetString("income_category_id")
	hydrateTimes(r, &v.CreatedAt, &v.UpdatedAt)
	return v
}
func writeExchangeRate(r *core.Record, v *domain.ExchangeRate) {
	r.Set("base_currency", v.BaseCurrency)
	r.Set("quote_currency", v.QuoteCurrency)
	r.Set("rate_scaled", v.RateScaled)
	r.Set("effective_date", v.EffectiveDate)
	r.Set("provider", v.Provider)
	r.Set("fetched_at", v.FetchedAt)
}
func exchangeRateFrom(r *core.Record) *domain.ExchangeRate {
	v := &domain.ExchangeRate{ID: r.Id, BaseCurrency: domain.Currency(r.GetString("base_currency")), QuoteCurrency: domain.Currency(r.GetString("quote_currency")), RateScaled: int64(r.GetFloat("rate_scaled")), EffectiveDate: r.GetDateTime("effective_date").Time(), Provider: r.GetString("provider"), FetchedAt: r.GetDateTime("fetched_at").Time()}
	v.Rate = domain.FormatRate(v.RateScaled)
	return v
}
