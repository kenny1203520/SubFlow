package application

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"subflow/internal/adapters"
	"subflow/internal/captcha"
	"subflow/internal/domain"
	"subflow/internal/ports"
	"subflow/internal/security"
)

type Service struct {
	Stores   adapters.Stores
	Events   ports.EventPublisher
	Now      func() time.Time
	Rates    RateProvider
	Captcha  captcha.Verifier
	Cipher   security.SettingsCipher
	AuditKey []byte
	ShareKey []byte
	// ChatKey signs chat link tokens and chat web sessions.
	ChatKey []byte
	// CAPTCHA application identity is read from PocketBase's Application
	// settings, never from a separate CAPTCHA environment setting.
	CaptchaAppName        string
	CaptchaAppURL         string
	PocketBaseApplication func() (name, url string)
}

func New(stores adapters.Stores, encryptionKey string) *Service {
	keys, _ := security.DeriveKeyring(encryptionKey)
	return &Service{Stores: stores, Now: time.Now, Captcha: captcha.NewVerifier(), Cipher: security.NewSettingsCipher(encryptionKey), AuditKey: keys.Audit, ShareKey: keys.Share, ChatKey: keys.Chat}
}

func (s *Service) role(ctx context.Context, groupID, userID string, ownerOnly bool) error {
	role, err := s.Stores.Memberships.GetRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if ownerOnly && !domain.CanManageGroup(role) {
		return domain.ErrForbidden
	}
	if !ownerOnly && !domain.CanManageRecords(role) {
		return domain.ErrForbidden
	}
	return nil
}

// groupMemberships deliberately walks every page. Membership checks are an
// authorization boundary and member-derived accounting validation must not
// silently stop at PocketBase's 100-record page limit.
func (s *Service) groupMemberships(ctx context.Context, groupID string) ([]domain.Membership, error) {
	result := make([]domain.Membership, 0)
	for page := 1; ; page++ {
		values, err := s.Stores.Memberships.List(ctx, groupID, ports.PageRequest{Page: page, PerPage: 100})
		if err != nil {
			return nil, err
		}
		result = append(result, values.Items...)
		if values.TotalPages == 0 || page >= values.TotalPages {
			return result, nil
		}
	}
}

func (s *Service) expenseIsHistorical(ctx context.Context, userID string, value *domain.Expense) (bool, error) {
	if value.GroupID == "" {
		return false, nil
	}
	start, _, err := s.monthRange(ctx, userID, value.GroupID, "")
	if err != nil {
		return false, err
	}
	return value.IncurredOn.Before(start), nil
}

func historicalExpenseDetails(value *domain.Expense) map[string]any {
	return map[string]any{"title": value.Title, "incurred_on": value.IncurredOn.Format("2006-01-02"), "amount_minor": value.AmountMinor, "currency": string(value.Currency)}
}

func historicalExpenseChangeSummary(before, after *domain.Expense) string {
	var changes changeSet
	changes.addString("title", before.Title, after.Title)
	changes.addString("incurred_on", before.IncurredOn.Format("2006-01-02"), after.IncurredOn.Format("2006-01-02"))
	changes.addInt64("amount_minor", before.AmountMinor, after.AmountMinor)
	changes.addString("currency", string(before.Currency), string(after.Currency))
	changes.addString("paid_by", before.PaidBy, after.PaidBy)
	changes.addString("category_id", before.CategoryID, after.CategoryID)
	return encodeAuditSummary(historicalExpenseDetails(after), changes)
}

func historicalSubscriptionDetails(value *domain.Subscription, effective time.Time) map[string]any {
	return map[string]any{"name": value.Name, "billing_at": effective.Format("2006-01-02"), "amount_minor": value.AmountMinor, "currency": string(value.Currency)}
}

func historicalSubscriptionChangeSummary(before, after *domain.Subscription, effective time.Time) string {
	var changes changeSet
	changes.addString("name", before.Name, after.Name)
	changes.addInt64("amount_minor", before.AmountMinor, after.AmountMinor)
	changes.addString("currency", string(before.Currency), string(after.Currency))
	changes.addString("paid_by", before.PaidBy, after.PaidBy)
	changes.addString("split_mode", string(before.SplitMode), string(after.SplitMode))
	changes.addAny("splits", before.Splits, after.Splits)
	changes.addString("category_id", before.CategoryID, after.CategoryID)
	return encodeAuditSummary(historicalSubscriptionDetails(after, effective), changes)
}

func (s *Service) CreateGroup(ctx context.Context, userID string, group domain.Group) (*domain.Group, error) {
	created, err := s.createGroup(ctx, userID, group)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "group.created", "group", "", failureReason(err), err)
	}
	return created, nil
}

func (s *Service) createGroup(ctx context.Context, userID string, group domain.Group) (*domain.Group, error) {
	group.Name = strings.TrimSpace(group.Name)
	if group.Timezone == "" {
		if user, err := s.Stores.Users.Get(ctx, userID); err == nil {
			group.Timezone = user.Timezone
		}
		if group.Timezone == "" {
			group.Timezone = "UTC"
		}
	}
	if _, err := time.LoadLocation(group.Timezone); err != nil {
		return nil, domain.ErrInvalid
	}
	if group.Name == "" || !domain.IsCurrency(group.Currency) {
		return nil, domain.ErrInvalid
	}
	group.OwnerID = userID
	if group.Color == "" {
		group.Color = "#6d5dfc"
	}
	err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Stores.Groups.Create(tx, &group); err != nil {
			return err
		}
		if err := s.Stores.Memberships.Create(tx, &domain.Membership{GroupID: group.ID, UserID: userID, Role: domain.RoleOwner}); err != nil {
			return err
		}
		return s.audit(tx, userID, group.ID, "group.created", "group", group.ID, "success", encodeAuditSummary(map[string]any{"name": group.Name, "currency": group.Currency, "timezone": group.Timezone}, nil))
	})
	if err != nil {
		return nil, err
	}
	return &group, nil
}

func (s *Service) ListLinkedProviders(ctx context.Context, userID string) ([]domain.LinkedProvider, error) {
	return s.Stores.Users.ListExternalAuths(ctx, userID)
}
func (s *Service) UnlinkProvider(ctx context.Context, userID, provider string) error {
	var unlinkErr, successAuditErr error
	err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		unlinkErr = s.Stores.Users.UnlinkExternalAuth(tx, userID, provider)
		if unlinkErr != nil {
			return unlinkErr
		}
		successAuditErr = s.audit(tx, userID, "", "user.provider_unlinked", "user", userID, "success", encodeAuditSummary(map[string]any{"provider": safeProviderAuditID(provider)}, nil))
		return successAuditErr
	})
	if err == nil {
		return nil
	}

	reason := "unlink_failed"
	if successAuditErr != nil {
		reason = "audit_write_failed"
	}
	if auditErr := s.audit(ctx, userID, "", "user.provider_unlinked", "user", userID, "failure", encodeAuditSummary(map[string]any{"provider": safeProviderAuditID(provider), "reason": reason}, nil)); auditErr != nil {
		return errors.Join(err, fmt.Errorf("%w: %w", domain.ErrAuditUnavailable, auditErr))
	}
	return err
}

func safeProviderAuditID(provider string) string {
	if provider == "" || len(provider) > 100 {
		return "unknown"
	}
	for _, char := range provider {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' {
			continue
		}
		return "unknown"
	}
	return provider
}

func (s *Service) ListGroups(ctx context.Context, userID string, page ports.PageRequest) (ports.Page[domain.Group], error) {
	return s.Stores.Groups.ListForUser(ctx, userID, page)
}

func (s *Service) GetGroup(ctx context.Context, userID, id string) (*domain.Group, error) {
	if err := s.groupPermission(ctx, userID, id, "group.view"); err != nil {
		return nil, err
	}
	return s.Stores.Groups.Get(ctx, id)
}

func (s *Service) UpdateGroup(ctx context.Context, userID string, group domain.Group) (*domain.Group, error) {
	updated, err := s.updateGroup(ctx, userID, group)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, group.ID, "group.updated", "group", group.ID, failureReason(err), err)
	}
	return updated, nil
}

func (s *Service) updateGroup(ctx context.Context, userID string, group domain.Group) (*domain.Group, error) {
	if err := s.groupPermission(ctx, userID, group.ID, "group.settings.manage"); err != nil {
		return nil, err
	}
	current, err := s.Stores.Groups.Get(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(group.Name) == "" || !domain.IsCurrency(group.Currency) {
		return nil, domain.ErrInvalid
	}
	if group.Currency != current.Currency {
		return nil, domain.ErrConflict
	}
	if group.Timezone == "" {
		group.Timezone = current.Timezone
		if group.Timezone == "" {
			group.Timezone = "UTC"
		}
	}
	if _, err = time.LoadLocation(group.Timezone); err != nil {
		return nil, domain.ErrInvalid
	}
	if group.AttachmentLimitsInherited {
		group.AttachmentMaxSize, group.AttachmentMaxCount = 0, 0
	} else if group.AttachmentMaxSize == 0 && group.AttachmentMaxCount == 0 {
		group.AttachmentMaxSize, group.AttachmentMaxCount = current.AttachmentMaxSize, current.AttachmentMaxCount
	}
	settings, err := s.Stores.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	maxSize, maxCount := settings.AttachmentLimitMaxSize, settings.AttachmentLimitMaxCount
	if maxSize <= 0 {
		maxSize = 20 * 1024 * 1024
	}
	if maxCount <= 0 {
		maxCount = 10
	}
	if group.AttachmentMaxSize < 0 || group.AttachmentMaxCount < 0 || group.AttachmentMaxSize > maxSize || group.AttachmentMaxCount > maxCount {
		return nil, domain.ErrInvalid
	}
	group.OwnerID = current.OwnerID
	var groupChanges changeSet
	groupChanges.addString("name", current.Name, group.Name)
	groupChanges.addString("description", current.Description, group.Description)
	groupChanges.addString("timezone", current.Timezone, group.Timezone)
	groupChanges.addString("color", current.Color, group.Color)
	groupChanges.addInt64("attachment_max_size", current.AttachmentMaxSize, group.AttachmentMaxSize)
	groupChanges.addInt("attachment_max_count", current.AttachmentMaxCount, group.AttachmentMaxCount)
	groupChanges.addBool("settlement_approval_enabled", current.SettlementApprovalEnabled, group.SettlementApprovalEnabled)
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Groups.Update(tx, &group); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, group.ID, "group.updated", "group", group.ID, "success", encodeAuditSummary(nil, groupChanges))
	}); err != nil {
		return nil, err
	}
	return &group, nil
}

func (s *Service) DeleteGroup(ctx context.Context, userID, id string) error {
	if err := s.role(ctx, id, userID, true); err != nil {
		return s.auditedFailure(ctx, userID, id, "group.deleted", "group", id, failureReason(err), err)
	}
	attachments, err := s.Stores.Attachments.ListGroup(ctx, id)
	if err != nil {
		return s.auditedFailure(ctx, userID, id, "group.deleted", "group", id, failureReason(err), err)
	}
	if len(attachments) > 0 {
		for _, permission := range []string{"ledger.attachments.read", "ledger.attachments.delete"} {
			if err = s.groupPermission(ctx, userID, id, permission); err != nil {
				return s.auditedFailure(ctx, userID, id, "group.deleted", "group", id, "attachment_permission_denied", err)
			}
		}
	}
	deleted, err := s.Stores.Groups.Get(ctx, id)
	if err != nil {
		return s.auditedFailure(ctx, userID, id, "group.deleted", "group", id, failureReason(err), err)
	}
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Groups.Delete(tx, id); deleteErr != nil {
			return deleteErr
		}
		return s.audit(tx, userID, "", "group.deleted", "group", id, "success", encodeAuditSummary(map[string]any{"name": deleted.Name}, nil))
	})
	if err != nil {
		return s.auditedFailure(ctx, userID, id, "group.deleted", "group", id, failureReason(err), err)
	}
	return nil
}

// ListMembers hides bound placeholders from the members-list display: once a
// temp member is bound to a real account, its membership row is kept forever
// (historical expense/settlement records still reference the placeholder's
// own ID — see RemoveMember), but showing both the placeholder row and the
// real account's row makes the group look like it has more people than it
// does. This filtering is local to the display path — memberIDs() and the
// dashboard call Stores.Memberships.List directly and must keep seeing the
// placeholder as a valid participant for split/history correctness.
func (s *Service) ListMembers(ctx context.Context, userID, groupID string, page ports.PageRequest) (ports.Page[domain.Membership], error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.view"); err != nil {
		return ports.Page[domain.Membership]{}, err
	}
	if page.Page < 1 {
		page.Page = 1
	}
	if page.PerPage < 1 || page.PerPage > 100 {
		page.PerPage = 25
	}
	all, err := s.Stores.Memberships.List(ctx, groupID, ports.PageRequest{Page: 1, PerPage: 1000, Sort: page.Sort})
	if err != nil {
		return ports.Page[domain.Membership]{}, err
	}
	items := make([]domain.Membership, 0, len(all.Items))
	for _, item := range all.Items {
		if item.User != nil && item.User.Placeholder && item.User.LinkedUserID != "" {
			continue
		}
		items = append(items, item)
	}
	total := len(items)
	start := (page.Page - 1) * page.PerPage
	if start > total {
		start = total
	}
	end := start + page.PerPage
	if end > total {
		end = total
	}
	pages := (total + page.PerPage - 1) / page.PerPage
	if pages == 0 {
		pages = 1
	}
	return ports.Page[domain.Membership]{Items: items[start:end], Page: page.Page, PerPage: page.PerPage, TotalItems: total, TotalPages: pages}, nil
}
func (s *Service) RemoveMember(ctx context.Context, userID, groupID, memberID string) error {
	if err := s.removeMember(ctx, userID, groupID, memberID); err != nil {
		return s.auditedFailure(ctx, userID, groupID, "member.removed", "membership", memberID, failureReason(err), err)
	}
	return nil
}

func (s *Service) removeMember(ctx context.Context, userID, groupID, memberID string) error {
	if err := s.groupPermission(ctx, userID, groupID, "group.members.manage"); err != nil {
		return err
	}
	role, err := s.Stores.Memberships.GetRole(ctx, groupID, memberID)
	if err != nil {
		return err
	}
	if role == domain.RoleOwner {
		return domain.ErrForbidden
	}
	// A placeholder bound under the pre-repointUserReferences design (see
	// User.LinkedUserID) is a legacy alias target for historical
	// expense_splits/settlements/subscriptions that were never rewritten —
	// removing it would make those old records display an unresolvable
	// name, so refuse rather than silently corrupting history. A binding
	// done today never leaves the placeholder around to reach this branch
	// at all (see CollaborationService.accept).
	member, memberErr := s.Stores.Users.Get(ctx, memberID)
	if memberErr == nil && member.Placeholder && member.LinkedUserID != "" {
		return domain.ErrConflict
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Memberships.Delete(tx, groupID, memberID); deleteErr != nil {
			return deleteErr
		}
		if err := s.markRemoved(tx, groupID, memberID); err != nil {
			return err
		}
		return s.audit(tx, userID, groupID, "member.removed", "membership", memberID, "success", encodeAuditSummary(map[string]any{"role": string(role)}, nil))
	}); err != nil {
		return err
	}
	// An unbound placeholder has no other purpose once its membership is
	// gone; clean up the orphaned users row rather than leaving it dangling.
	if memberErr == nil && member.Placeholder && member.LinkedUserID == "" {
		_ = s.Stores.Users.Delete(ctx, memberID)
	}
	return nil
}

// CreateTempMember adds a placeholder "temp member" to a group so expense
// and subscription splitting can proceed before everyone has actually
// joined. The placeholder is a real users record (see
// UserDirectory.CreatePlaceholder) with a normal group_members row, so every
// existing split/paid-by/settlement validation path treats it exactly like
// any other member; it just can't log in. See CollaborationService.accept
// for how it later gets bound to a real account.
func (s *Service) CreateTempMember(ctx context.Context, userID, groupID, displayName string) (*domain.Membership, error) {
	membership, err := s.createTempMember(ctx, userID, groupID, displayName)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, groupID, "temp_member.created", "membership", "", failureReason(err), err)
	}
	return membership, nil
}

func (s *Service) createTempMember(ctx context.Context, userID, groupID, displayName string) (*domain.Membership, error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.members.manage"); err != nil {
		return nil, err
	}
	return s.addPlaceholder(ctx, userID, groupID, displayName)
}

// addPlaceholder creates a placeholder member for a caller that has already
// authorised it. An empty actorID records the placeholder as its own creator,
// for a chat participant joining by their first write.
func (s *Service) addPlaceholder(ctx context.Context, actorID, groupID, displayName string) (*domain.Membership, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return nil, domain.ErrInvalid
	}
	membership := &domain.Membership{GroupID: groupID, Role: domain.RoleMember}
	err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		placeholder, createErr := s.Stores.Users.CreatePlaceholder(tx, displayName)
		if createErr != nil {
			return createErr
		}
		membership.UserID, membership.User = placeholder.ID, placeholder
		if createErr = s.Stores.Memberships.Create(tx, membership); createErr != nil {
			return createErr
		}
		actor := actorID
		if actor == "" {
			actor = placeholder.ID
		}
		return s.audit(tx, actor, groupID, "temp_member.created", "membership", membership.ID, "success", encodeAuditSummary(map[string]any{"name": displayName}, nil))
	})
	if err != nil {
		return nil, err
	}
	return membership, nil
}

func validSubscription(v *domain.Subscription) bool {
	return strings.TrimSpace(v.Name) != "" && v.AmountMinor >= 0 && domain.IsCurrency(v.Currency) && domain.ValidBillingCycle(v.BillingCycle, v.BillingInterval) && (v.Status == domain.SubscriptionActive || v.Status == domain.SubscriptionPaused || v.Status == domain.SubscriptionCancelled) && (!v.StartsOn.IsZero() || !v.NextBilling.IsZero())
}
func (s *Service) CreateSubscription(ctx context.Context, userID string, v domain.Subscription) (*domain.Subscription, error) {
	created, err := s.createSubscription(ctx, userID, v)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, v.GroupID, "subscription.created", "subscription", "", failureReason(err), err)
	}
	return created, nil
}

func (s *Service) createSubscription(ctx context.Context, userID string, v domain.Subscription) (*domain.Subscription, error) {
	if v.RateMode == "" {
		v.RateMode = domain.RateAutomatic
	}
	if v.GroupID != "" {
		v.OwnerID = ""
		if err := s.groupPermission(ctx, userID, v.GroupID, "ledger.subscriptions.write"); err != nil {
			return nil, err
		}
		if v.PaidBy == "" {
			v.PaidBy = userID
		}
		if _, err := s.Stores.Memberships.GetRole(ctx, v.GroupID, v.PaidBy); err != nil {
			return nil, domain.ErrInvalid
		}
		group, err := s.Stores.Groups.Get(ctx, v.GroupID)
		if err != nil {
			return nil, err
		}
		v.BaseCurrency = group.Currency
	} else {
		v.GroupID = ""
		v.OwnerID = userID
		if v.PaidBy == "" {
			v.PaidBy = userID
		}
		if v.PaidBy != userID {
			return nil, domain.ErrForbidden
		}
		v.BaseCurrency = v.Currency
	}
	if v.StartsOn.IsZero() {
		v.StartsOn = v.NextBilling
	}
	location := s.accountingLocation(ctx, userID, v.GroupID)
	v.StartsOn = v.StartsOn.In(location)
	if v.Currency == "" {
		v.Currency = v.BaseCurrency
	}
	if _, err := s.validateCategory(ctx, userID, v.GroupID, v.CategoryID); err != nil {
		return nil, err
	}
	baseAmount, rate, rateText, rateDate, err := s.conversion(ctx, v.Currency, v.BaseCurrency, v.AmountMinor, v.RateMode, v.ExchangeRate, v.StartsOn)
	if err != nil {
		return nil, err
	}
	v.BaseAmountMinor, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = baseAmount, rate, rateText, rateDate
	v.BillingInterval = domain.NormalizeBillingInterval(v.BillingCycle, v.BillingInterval)
	if next, err := domain.NextBillingWithInterval(v.StartsOn, v.BillingCycle, v.BillingInterval, s.Now().In(location)); err == nil {
		v.NextBilling = next
	}
	if !validSubscription(&v) {
		return nil, domain.ErrInvalid
	}
	if v.GroupID != "" {
		members, memberErr := s.memberIDs(ctx, v.GroupID)
		if memberErr != nil {
			return nil, memberErr
		}
		if len(v.Splits) == 0 {
			v.SplitMode, v.Splits = domain.SplitAmount, []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: v.PaidBy, AmountMinor: v.AmountMinor}}}
		}
		v.Splits, err = domain.CanonicalSplits(v.AmountMinor, v.PaidBy, v.SplitMode, v.Splits, members)
		if err != nil {
			return nil, err
		}
		for i := range v.Splits {
			v.Splits[i].BaseAmountMinor, err = domain.ConvertMinor(v.Splits[i].AmountMinor, v.Currency, v.BaseCurrency, v.RateScaled)
			if err != nil {
				return nil, err
			}
		}
		v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.PaidBy, v.Splits)
	} else {
		// A personal subscription has exactly one "member" -- its owner, who
		// pays the whole thing -- so it skips the group's multi-person
		// canonicalization machinery entirely.
		v.SplitMode = domain.SplitAmount
		v.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: v.PaidBy, AmountMinor: v.AmountMinor, BaseAmountMinor: v.BaseAmountMinor}}}
	}
	if err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if createErr := s.Stores.Subscriptions.Create(tx, &v); createErr != nil {
			return createErr
		}
		// Every subscription (personal or group) needs an initial revision:
		// postOccurrenceAt requires one to price and split any occurrence it
		// posts, whether that's the regular cron or a backfill.
		revision := subscriptionRevision(v, "future", v.NextBilling, nil)
		if revisionErr := s.Stores.Subscriptions.CreateRevision(tx, &revision); revisionErr != nil {
			return revisionErr
		}
		if auditErr := s.audit(tx, userID, v.GroupID, "subscription.created", "subscription", v.ID, "success", encodeAuditSummary(map[string]any{"name": v.Name, "amount_minor": v.AmountMinor, "currency": string(v.Currency), "billing_cycle": v.BillingCycle, "split_mode": v.SplitMode}, nil)); auditErr != nil {
			return auditErr
		}
		return s.audit(tx, userID, v.GroupID, "subscription.version_created", "subscription", v.ID, "success", encodeAuditSummary(map[string]any{"scope": "future", "effective_billing_at": v.NextBilling.Format("2006-01-02"), "name": v.Name, "amount_minor": v.AmountMinor, "currency": string(v.Currency), "paid_by": v.PaidBy}, nil))
	}); err != nil {
		return nil, err
	}
	return &v, nil
}
func (s *Service) ListPersonalSubscriptions(ctx context.Context, userID string, page ports.PageRequest) (ports.Page[domain.Subscription], error) {
	result, err := s.Stores.Subscriptions.ListPersonal(ctx, userID, page)
	if err == nil {
		for i := range result.Items {
			result.Items[i].LifecycleStatus = domain.SubscriptionLifecycle(result.Items[i], s.Now())
			result.Items[i].CategoryInfo = s.hydrateCategory(ctx, result.Items[i].CategoryID)
			s.hydrateSubscription(ctx, &result.Items[i])
		}
	}
	return result, err
}

func (s *Service) PersonalDashboard(ctx context.Context, userID string, all bool) (domain.DashboardSummary, error) {
	subs, err := s.ListPersonalSubscriptions(ctx, userID, ports.PageRequest{Page: 1, PerPage: 100, Sort: "next_billing"})
	if err != nil {
		return domain.DashboardSummary{}, err
	}
	expenses, err := s.ListPersonalExpenses(ctx, userID, ports.PageRequest{Page: 1, PerPage: 100, Sort: "-incurred_on"})
	if err != nil {
		return domain.DashboardSummary{}, err
	}
	now := s.Now()
	result := domain.DashboardSummary{}
	totals := map[domain.Currency]*domain.CurrencyDashboard{}
	for _, item := range subs.Items {
		item.LifecycleStatus = domain.SubscriptionLifecycle(item, now)
		if item.LifecycleStatus == "active" || item.LifecycleStatus == "ending" {
			amount, _ := domain.MonthlyEquivalentWithInterval(item.AmountMinor, item.BillingCycle, item.BillingInterval)
			bucket := totals[item.Currency]
			if bucket == nil {
				bucket = &domain.CurrencyDashboard{Currency: item.Currency}
				totals[item.Currency] = bucket
			}
			bucket.MonthlySubscriptionMinor += amount
			bucket.ActiveSubscriptions++
			result.ActiveSubscriptions++
			result.MonthlySubscriptionMinor += amount
			if !item.NextBilling.Before(now) && item.NextBilling.Before(now.AddDate(0, 1, 0)) {
				result.Upcoming = append(result.Upcoming, item)
			}
		}
	}
	for _, item := range expenses.Items {
		if item.IncurredOn.Year() == now.Year() && item.IncurredOn.Month() == now.Month() {
			bucket := totals[domain.CurrencyTWD]
			if bucket == nil {
				bucket = &domain.CurrencyDashboard{Currency: domain.CurrencyTWD}
				totals[domain.CurrencyTWD] = bucket
			}
			bucket.CashOutflowMinor += item.AmountMinor
			bucket.PersonalShareMinor += item.AmountMinor
			result.MonthExpenseMinor += item.AmountMinor
		}
	}
	for _, bucket := range totals {
		result.Currencies = append(result.Currencies, *bucket)
	}
	return result, nil
}

func (s *Service) StopSubscription(ctx context.Context, userID, id, endsOn string) (*domain.Subscription, error) {
	v, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if v.GroupID == "" {
		if v.OwnerID != userID {
			return nil, domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, v.GroupID, "ledger.subscriptions.write"); err != nil {
		return nil, err
	}
	location := s.accountingLocation(ctx, userID, v.GroupID)
	value, err := time.ParseInLocation("2006-01-02", endsOn, location)
	if err != nil {
		value, err = time.Parse(time.RFC3339, endsOn)
		if err != nil {
			return nil, domain.ErrInvalid
		}
	}
	// A stop date before the live NextBilling is a historical correction
	// (e.g. migrating in a subscription that actually already ended), the
	// same class of edit UpdateSubscription gates behind
	// ledger.records.historical_write for a group subscription. A personal
	// subscription has no group permission system to gate against — the
	// owner check above already covers it.
	historical := value.Before(v.NextBilling)
	if historical && v.GroupID != "" {
		if permErr := s.groupPermission(ctx, userID, v.GroupID, "ledger.records.historical_write"); permErr != nil {
			return nil, s.auditedFailureDetails(ctx, userID, v.GroupID, "subscription.stop_scheduled", "subscription", v.ID, map[string]any{"ends_on": value.Format("2006-01-02")}, permErr)
		}
	}
	from := v.NextBilling.In(location)
	if historical {
		from = v.StartsOn.In(location)
	}
	dates, dateErr := domain.BillingDatesWithInterval(v.StartsOn.In(location), v.BillingCycle, v.BillingInterval, from, 1200)
	if dateErr != nil {
		return nil, dateErr
	}
	matched := false
	for _, current := range dates {
		if current.Format("2006-01-02") == value.Format("2006-01-02") {
			matched = true
			break
		}
		if current.After(value) {
			break
		}
	}
	if !matched {
		return nil, domain.ErrInvalid
	}
	v.EndsOn = &value
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Subscriptions.Update(tx, v); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, v.GroupID, "subscription.stop_scheduled", "subscription", v.ID, "success", encodeAuditSummary(map[string]any{"ends_on": value.Format("2006-01-02"), "historical": historical}, nil))
	}); err != nil {
		return nil, s.auditedFailureDetails(ctx, userID, v.GroupID, "subscription.stop_scheduled", "subscription", v.ID, map[string]any{"ends_on": value.Format("2006-01-02")}, err)
	}
	v.LifecycleStatus = domain.SubscriptionLifecycle(*v, s.Now())
	return v, nil
}
func (s *Service) ResumeSubscription(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	v, group, err := s.resumeSubscription(ctx, userID, id)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, group, "subscription.stop_cancelled", "subscription", id, failureReason(err), err)
	}
	return v, nil
}

func (s *Service) resumeSubscription(ctx context.Context, userID, id string) (*domain.Subscription, string, error) {
	v, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if v.GroupID == "" {
		if v.OwnerID != userID {
			return nil, "", domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, v.GroupID, "ledger.subscriptions.write"); err != nil {
		return nil, v.GroupID, err
	}
	v.EndsOn = nil
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Subscriptions.Update(tx, v); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, v.GroupID, "subscription.stop_cancelled", "subscription", v.ID, "success", encodeAuditSummary(map[string]any{"name": v.Name}, nil))
	}); err != nil {
		return nil, v.GroupID, err
	}
	v.LifecycleStatus = domain.SubscriptionLifecycle(*v, s.Now())
	return v, v.GroupID, nil
}
func (s *Service) ListSubscriptions(ctx context.Context, userID, groupID string, page ports.PageRequest) (ports.Page[domain.Subscription], error) {
	if err := s.groupPermission(ctx, userID, groupID, "ledger.subscriptions.read"); err != nil {
		return ports.Page[domain.Subscription]{}, err
	}
	result, err := s.Stores.Subscriptions.List(ctx, groupID, page)
	if err == nil {
		for i := range result.Items {
			result.Items[i].LifecycleStatus = domain.SubscriptionLifecycle(result.Items[i], s.Now())
			result.Items[i].CategoryInfo = s.hydrateCategory(ctx, result.Items[i].CategoryID)
			s.hydrateSubscription(ctx, &result.Items[i])
		}
	}
	return result, err
}

// UpdateSubscription writes exactly one failure audit for whatever stops the update;
// the details map carries anything the refusing step wants recorded.
func (s *Service) UpdateSubscription(ctx context.Context, userID string, v domain.Subscription) (*domain.Subscription, error) {
	current, err := s.Stores.Subscriptions.Get(ctx, v.ID)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "subscription.updated", "subscription", v.ID, failureReason(err), err)
	}
	details := map[string]any{}
	updated, err := s.updateSubscription(ctx, userID, current, v, details)
	if err != nil {
		return nil, s.auditedFailureDetails(ctx, userID, current.GroupID, "subscription.updated", "subscription", current.ID, details, err)
	}
	return updated, nil
}

func (s *Service) updateSubscription(ctx context.Context, userID string, current *domain.Subscription, v domain.Subscription, details map[string]any) (*domain.Subscription, error) {
	var err error
	v.GroupID = current.GroupID
	v.OwnerID = current.OwnerID
	if v.PaidBy == "" {
		v.PaidBy = current.PaidBy
	}
	if current.GroupID == "" {
		if current.OwnerID != userID {
			return nil, domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, current.GroupID, "ledger.subscriptions.write"); err != nil {
		return nil, err
	}
	if v.StartsOn.IsZero() {
		v.StartsOn = current.StartsOn
	}
	location := s.accountingLocation(ctx, userID, current.GroupID)
	v.StartsOn = v.StartsOn.In(location)
	v.BillingInterval = domain.NormalizeBillingInterval(v.BillingCycle, v.BillingInterval)
	if next, nextErr := domain.NextBillingWithInterval(v.StartsOn, v.BillingCycle, v.BillingInterval, s.Now().In(location)); nextErr == nil {
		v.NextBilling = next
	} else {
		return nil, nextErr
	}
	v.EndsOn = current.EndsOn
	if v.BaseCurrency == "" {
		v.BaseCurrency = current.BaseCurrency
	}
	if v.Currency == "" {
		v.Currency = current.Currency
	}
	if v.RateMode == "" {
		v.RateMode = current.RateMode
		if v.RateMode == "" {
			v.RateMode = domain.RateAutomatic
		}
	}
	if v.CategoryID == "" {
		v.CategoryID = current.CategoryID
	}
	if _, err = s.validateCategory(ctx, userID, v.GroupID, v.CategoryID); err != nil {
		return nil, err
	}
	baseAmount, rate, rateText, rateDate, conversionErr := s.conversion(ctx, v.Currency, v.BaseCurrency, v.AmountMinor, v.RateMode, v.ExchangeRate, v.StartsOn)
	if conversionErr != nil {
		return nil, conversionErr
	}
	v.BaseAmountMinor, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = baseAmount, rate, rateText, rateDate
	if !validSubscription(&v) {
		return nil, domain.ErrInvalid
	}
	if v.GroupID != "" {
		members, memberErr := s.memberIDs(ctx, v.GroupID)
		if memberErr != nil {
			return nil, memberErr
		}
		if len(v.Splits) == 0 {
			v.SplitMode, v.Splits = current.SplitMode, current.Splits
		}
		if len(v.Splits) == 0 {
			v.SplitMode, v.Splits = domain.SplitAmount, []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: v.PaidBy, AmountMinor: v.AmountMinor}}}
		}
		v.Splits, err = domain.CanonicalSplits(v.AmountMinor, v.PaidBy, v.SplitMode, v.Splits, members)
		if err != nil {
			return nil, err
		}
		for i := range v.Splits {
			v.Splits[i].BaseAmountMinor, err = domain.ConvertMinor(v.Splits[i].AmountMinor, v.Currency, v.BaseCurrency, v.RateScaled)
			if err != nil {
				return nil, err
			}
		}
		v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.PaidBy, v.Splits)
	} else {
		v.SplitMode = domain.SplitAmount
		v.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: v.PaidBy, AmountMinor: v.AmountMinor, BaseAmountMinor: v.BaseAmountMinor}}}
	}
	scope := v.RevisionScope
	if scope != "one_off" {
		scope = "future"
	}
	effective := v.EffectiveBillingAt
	var endBilling *time.Time
	historical := false
	if v.GroupID != "" {
		if effective.IsZero() {
			effective = current.NextBilling
		}
		historical = effective.Before(current.NextBilling)
		if historical {
			if err = s.groupPermission(ctx, userID, current.GroupID, "ledger.records.historical_write"); err != nil {
				maps.Copy(details, historicalSubscriptionDetails(current, effective))
				return nil, err
			}
			// A historical edit may target just that one period (one_off),
			// or "this period onward" / "this period through some later
			// period" (future, optionally bounded by EndBillingAt below) —
			// both are honored as the caller requested, no longer forced
			// down to one_off. Either way it can retroactively rewrite
			// already-posted periods; see regeneratePostedOccurrences below.
		}
		if !subscriptionBillingDateAllowed(*current, effective, location, historical) {
			return nil, domain.ErrInvalid
		}
		if scope == "future" && v.EndBillingAt != nil {
			end := v.EndBillingAt.In(location)
			if end.Before(effective) || !subscriptionBillingDateAllowed(*current, end, location, true) {
				maps.Copy(details, map[string]any{"effective_billing_at": effective.Format("2006-01-02"), "end_billing_at": end.Format("2006-01-02")})
				return nil, domain.ErrInvalid
			}
			endBilling = &end
		}
		if scope == "one_off" && (v.BillingCycle != current.BillingCycle || v.BillingInterval != current.BillingInterval || !v.StartsOn.Equal(current.StartsOn) || v.Status != current.Status) {
			return nil, domain.ErrInvalid
		}
	}
	// The subscription's own top-level fields represent "current" settings
	// (what NextBilling will bill), so only overwrite them when this edit's
	// range actually governs NextBilling — the same containment test the
	// revision resolver applies. A range entirely in the past (fixing what
	// period 3 billed) and a range entirely in the future (a temporary price
	// for periods 8-10) must both leave the live row alone; only the latter
	// is visible through hydration, so an un-hydrated read would otherwise
	// show, and bill, a price that isn't in effect yet.
	updatesLiveDefaults := v.GroupID == "" || (scope == "future" &&
		!effective.After(current.NextBilling) &&
		(endBilling == nil || !endBilling.Before(current.NextBilling)))
	versionEffective := effective
	if v.GroupID == "" {
		versionEffective = v.NextBilling // matches the "future" revision actually created below for a personal edit
	}
	versionDetails := map[string]any{"scope": scope, "effective_billing_at": versionEffective.Format("2006-01-02"), "name": v.Name, "amount_minor": v.AmountMinor, "currency": string(v.Currency), "paid_by": v.PaidBy}
	if endBilling != nil {
		versionDetails["end_billing_at"] = endBilling.Format("2006-01-02")
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updatesLiveDefaults {
			if updateErr := s.Stores.Subscriptions.Update(tx, &v); updateErr != nil {
				return updateErr
			}
		}
		if v.GroupID == "" {
			// A personal subscription only ever edits "current settings
			// going forward" -- there's no historical/scoped revision UI for
			// it -- so record a plain "future" revision effective from
			// NextBilling, the same way creation does. Without this, future
			// postings and backfills would keep pricing off the stale
			// revision from whenever the subscription was first created.
			revision := subscriptionRevision(v, "future", v.NextBilling, nil)
			if createErr := s.Stores.Subscriptions.CreateRevision(tx, &revision); createErr != nil {
				return createErr
			}
		} else {
			revision := subscriptionRevision(v, scope, effective, endBilling)
			if createErr := s.Stores.Subscriptions.CreateRevision(tx, &revision); createErr != nil {
				return createErr
			}
			if historical {
				if regenerateErr := s.regeneratePostedOccurrences(tx, &v, userID); regenerateErr != nil {
					return regenerateErr
				}
			}
		}
		if auditErr := s.audit(tx, userID, v.GroupID, "subscription.updated", "subscription", v.ID, "success", historicalSubscriptionChangeSummary(current, &v, versionEffective)); auditErr != nil {
			return auditErr
		}
		return s.audit(tx, userID, v.GroupID, "subscription.version_created", "subscription", v.ID, "success", encodeAuditSummary(versionDetails, nil))
	}); err != nil {
		return nil, err
	}
	return &v, nil
}
func subscriptionRevision(v domain.Subscription, scope string, effective time.Time, endBilling *time.Time) domain.SubscriptionRevision {
	return domain.SubscriptionRevision{SubscriptionID: v.ID, Scope: scope, EffectiveBillingAt: effective, EndBillingAt: endBilling, Name: v.Name, Category: v.Category, CategoryID: v.CategoryID, AmountMinor: v.AmountMinor, Currency: v.Currency, BaseCurrency: v.BaseCurrency, BaseAmountMinor: v.BaseAmountMinor, ExchangeRate: v.ExchangeRate, RateScaled: v.RateScaled, ExchangeRateDate: v.ExchangeRateDate, RateMode: v.RateMode, PaidBy: v.PaidBy, SplitMode: v.SplitMode, Splits: append([]*domain.ExpenseSplit(nil), v.Splits...), Notes: v.Notes}
}
func (s *Service) hydrateSubscription(ctx context.Context, v *domain.Subscription) {
	values, err := s.Stores.Subscriptions.ListRevisions(ctx, v.ID)
	if err != nil {
		return
	}
	v.Revisions = values
	if occurrences, occurrenceErr := s.Stores.Subscriptions.ListOccurrences(ctx, v.ID); occurrenceErr == nil {
		v.Occurrences = occurrences
	}
	if revision, ok := subscriptionRevisionAt(values, v.NextBilling); ok {
		applySubscriptionRevision(v, revision)
	}
}
func applySubscriptionRevision(v *domain.Subscription, revision domain.SubscriptionRevision) {
	v.Name = revision.Name
	v.Category = revision.Category
	v.CategoryID = revision.CategoryID
	v.AmountMinor = revision.AmountMinor
	v.Currency = revision.Currency
	v.BaseCurrency = revision.BaseCurrency
	v.BaseAmountMinor = revision.BaseAmountMinor
	v.ExchangeRate = revision.ExchangeRate
	v.RateScaled = revision.RateScaled
	v.ExchangeRateDate = revision.ExchangeRateDate
	v.RateMode = revision.RateMode
	v.PaidBy = revision.PaidBy
	v.SplitMode = revision.SplitMode
	// Keep the subscription's own splits when a revision carries none, so a
	// revision without split data cannot silently drop the participants.
	if len(revision.Splits) > 0 {
		v.Splits = append([]*domain.ExpenseSplit(nil), revision.Splits...)
	}
	v.Notes = revision.Notes
}

// allowPast is granted only to callers holding ledger.records.historical_write,
// letting them revise a billing date that has already gone by. The date must
// still land exactly on the subscription's schedule either way.
func subscriptionBillingDateAllowed(subscription domain.Subscription, effective time.Time, location *time.Location, allowPast bool) bool {
	if !allowPast && effective.Before(subscription.NextBilling) {
		return false
	}
	start, target := subscription.StartsOn.In(location), effective.In(location)
	for index := 0; index < 12000; index++ {
		value, err := domain.BillingDateWithInterval(start, subscription.BillingCycle, subscription.BillingInterval, index)
		if err != nil {
			return false
		}
		if value.Equal(target) {
			return true
		}
		if value.After(target) {
			return false
		}
	}
	return false
}
func (s *Service) DeleteSubscription(ctx context.Context, userID, id string) error {
	v, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return err
	}
	if v.GroupID == "" {
		if v.OwnerID != userID {
			return domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, v.GroupID, "ledger.subscriptions.delete"); err != nil {
		return err
	}
	occurrences, err := s.Stores.Subscriptions.ListOccurrences(ctx, id)
	if err != nil {
		return err
	}
	shared, err := s.Stores.Attachments.List(ctx, "subscription", id, time.Time{})
	if err != nil {
		return err
	}
	hasFiles := len(shared) > 0
	for _, occurrence := range occurrences {
		items, listErr := s.Stores.Attachments.List(ctx, "subscription_period", id, occurrence.BillingAt)
		if listErr != nil {
			return listErr
		}
		if len(items) > 0 {
			hasFiles = true
		}
	}
	if hasFiles && v.GroupID != "" {
		for _, permission := range []string{"ledger.attachments.read", "ledger.attachments.delete"} {
			if err = s.groupPermission(ctx, userID, v.GroupID, permission); err != nil {
				if auditErr := s.audit(ctx, userID, v.GroupID, "subscription.deleted", "subscription", id, "failure", encodeAuditSummary(map[string]any{"reason": "attachment_permission_denied"}, nil)); auditErr != nil {
					return auditErr
				}
				return err
			}
		}
	}
	return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		for _, occurrence := range occurrences {
			if occurrence.Status == "posted" && occurrence.ExpenseID != "" {
				if err = s.Stores.Attachments.ReassignPeriod(tx, "subscription_period", id, occurrence.BillingAt, "expense", occurrence.ExpenseID); err != nil {
					return err
				}
			} else if err = s.Stores.Attachments.DeletePeriod(tx, "subscription_period", id, occurrence.BillingAt); err != nil {
				return err
			}
		}
		if err = s.Stores.Attachments.DeleteTarget(tx, "subscription", id); err != nil {
			return err
		}
		if err = s.Stores.Subscriptions.Delete(tx, id); err != nil {
			return err
		}
		return s.audit(tx, userID, v.GroupID, "subscription.deleted", "subscription", id, "success", encodeAuditSummary(map[string]any{"name": v.Name, "amount_minor": v.AmountMinor, "currency": string(v.Currency), "posted_period_attachments_preserved": true}, nil))
	})
}

func validExpense(v *domain.Expense) bool {
	return strings.TrimSpace(v.Title) != "" && v.AmountMinor >= 0 && domain.IsCurrency(v.Currency) && !v.IncurredOn.IsZero() && v.PaidBy != ""
}
func (s *Service) memberIDs(ctx context.Context, groupID string) ([]string, error) {
	members, err := s.groupMemberships(ctx, groupID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(members))
	for i, item := range members {
		ids[i] = item.UserID
	}
	return ids, nil
}
func (s *Service) hydrateExpense(ctx context.Context, v *domain.Expense) error {
	splits, err := s.Stores.Expenses.ListSplits(ctx, v.ID)
	if err != nil {
		return err
	}
	v.Splits = splits
	v.CategoryInfo = s.hydrateCategory(ctx, v.CategoryID)
	return nil
}
func (s *Service) CreateExpense(ctx context.Context, userID string, v domain.Expense) (*domain.Expense, error) {
	created, err := s.createExpense(ctx, userID, v)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, v.GroupID, "expense.created", "expense", "", failureReason(err), err)
	}
	return created, nil
}

func (s *Service) createExpense(ctx context.Context, userID string, v domain.Expense) (*domain.Expense, error) {
	if v.RateMode == "" {
		v.RateMode = domain.RateAutomatic
	}
	if v.PaidBy == "" {
		v.PaidBy = userID
	}
	if v.GroupID != "" {
		v.OwnerID = ""
		if err := s.groupPermission(ctx, userID, v.GroupID, "ledger.expenses.write"); err != nil {
			return nil, err
		}
		members, err := s.memberIDs(ctx, v.GroupID)
		if err != nil {
			return nil, err
		}
		group, err := s.Stores.Groups.Get(ctx, v.GroupID)
		if err != nil {
			return nil, err
		}
		v.BaseCurrency = group.Currency
		if !slices.Contains(members, v.PaidBy) {
			return nil, domain.ErrInvalid
		}
		if len(v.Splits) == 0 {
			v.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: v.PaidBy, AmountMinor: v.AmountMinor}}}
			v.SplitMode = domain.SplitAmount
		}
		v.Splits, err = domain.CanonicalSplits(v.AmountMinor, v.PaidBy, v.SplitMode, v.Splits, members)
		if err != nil {
			return nil, err
		}
	} else {
		v.GroupID = ""
		v.OwnerID = userID
		if v.PaidBy != userID {
			return nil, domain.ErrForbidden
		}
		if v.Currency == "" {
			v.Currency = domain.CurrencyTWD
		}
		v.BaseCurrency = v.Currency
		v.SplitMode = domain.SplitAmount
		v.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: userID, AmountMinor: v.AmountMinor}}}
	}
	if err := s.priceExpense(ctx, userID, &v); err != nil {
		return nil, err
	}
	if err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		return s.persistExpense(tx, userID, &v)
	}); err != nil {
		return nil, err
	}
	for i := range v.Splits {
		v.Splits[i].ExpenseID = v.ID
	}
	return &v, nil
}

// priceExpense checks a new expense whose splits are already allocated and
// converts it into the ledger currency. It writes no ledger data, so a
// preview can run it.
func (s *Service) priceExpense(ctx context.Context, userID string, v *domain.Expense) error {
	if _, err := s.validateCategory(ctx, userID, v.GroupID, v.CategoryID); err != nil {
		return err
	}
	baseAmount, rate, rateText, rateDate, err := s.conversion(ctx, v.Currency, v.BaseCurrency, v.AmountMinor, v.RateMode, v.ExchangeRate, v.IncurredOn)
	if err != nil {
		return err
	}
	v.BaseAmountMinor, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = baseAmount, rate, rateText, rateDate
	for i := range v.Splits {
		v.Splits[i].BaseAmountMinor, err = domain.ConvertMinor(v.Splits[i].AmountMinor, v.Currency, v.BaseCurrency, rate)
		if err != nil {
			return err
		}
	}
	v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.PaidBy, v.Splits)
	if !validExpense(v) {
		return domain.ErrInvalid
	}
	return nil
}

// persistExpense stores a priced expense and its success audit row. The
// caller provides the transaction.
func (s *Service) persistExpense(tx context.Context, userID string, v *domain.Expense) error {
	if err := s.Stores.Expenses.Create(tx, v); err != nil {
		return err
	}
	if err := s.Stores.Expenses.ReplaceSplits(tx, v.ID, v.Splits); err != nil {
		return err
	}
	return s.audit(tx, userID, v.GroupID, "expense.created", "expense", v.ID, "success", encodeAuditSummary(map[string]any{"title": v.Title, "amount_minor": v.AmountMinor, "currency": string(v.Currency), "incurred_on": v.IncurredOn.Format("2006-01-02"), "split_mode": v.SplitMode}, nil))
}
func (s *Service) ListPersonalExpenses(ctx context.Context, userID string, page ports.PageRequest) (ports.Page[domain.Expense], error) {
	result, err := s.Stores.Expenses.ListPersonal(ctx, userID, page)
	if err != nil {
		return result, err
	}
	for i := range result.Items {
		if err = s.hydrateExpense(ctx, &result.Items[i]); err != nil {
			return result, err
		}
	}
	return result, nil
}
func (s *Service) ListExpenses(ctx context.Context, userID, groupID string, page ports.PageRequest) (ports.Page[domain.Expense], error) {
	if err := s.groupPermission(ctx, userID, groupID, "ledger.expenses.read"); err != nil {
		return ports.Page[domain.Expense]{}, err
	}
	result, err := s.Stores.Expenses.List(ctx, groupID, page)
	if err != nil {
		return result, err
	}
	for i := range result.Items {
		if err = s.hydrateExpense(ctx, &result.Items[i]); err != nil {
			return result, err
		}
	}
	return result, nil
}

// UpdateExpense writes exactly one failure audit for whatever stops the update;
// the details map carries anything the refusing step wants recorded.
func (s *Service) UpdateExpense(ctx context.Context, userID string, v domain.Expense) (*domain.Expense, error) {
	current, err := s.Stores.Expenses.Get(ctx, v.ID)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "expense.updated", "expense", v.ID, failureReason(err), err)
	}
	details := map[string]any{}
	updated, err := s.updateExpense(ctx, userID, current, v, details)
	if err != nil {
		return nil, s.auditedFailureDetails(ctx, userID, current.GroupID, "expense.updated", "expense", current.ID, details, err)
	}
	return updated, nil
}

func (s *Service) updateExpense(ctx context.Context, userID string, current *domain.Expense, v domain.Expense, details map[string]any) (*domain.Expense, error) {
	var err error
	historicalUpdate := false
	v.GroupID = current.GroupID
	v.OwnerID = current.OwnerID
	// Mirrors the same fallback UpdateSubscription applies to StartsOn: an
	// omitted date keeps the exact stored instant instead of forcing the
	// caller to resend one, which a timezone-lossy client could shift by a
	// day relative to what is actually stored.
	if v.IncurredOn.IsZero() {
		v.IncurredOn = current.IncurredOn
	}
	if current.GroupID == "" {
		if current.OwnerID != userID {
			return nil, domain.ErrForbidden
		}
		v.PaidBy = userID
		if v.Currency == "" {
			v.Currency = current.Currency
		}
		v.SplitMode = domain.SplitAmount
		v.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: userID, AmountMinor: v.AmountMinor}}}
	} else {
		if err = s.groupPermission(ctx, userID, current.GroupID, "ledger.expenses.write"); err != nil {
			return nil, err
		}
		currentHistorical, historicalErr := s.expenseIsHistorical(ctx, userID, current)
		if historicalErr != nil {
			return nil, historicalErr
		}
		requestedHistorical := false
		if !v.IncurredOn.IsZero() {
			requestedHistorical, historicalErr = s.expenseIsHistorical(ctx, userID, &v)
			if historicalErr != nil {
				return nil, historicalErr
			}
		}
		historicalUpdate = currentHistorical || requestedHistorical
		if historicalUpdate {
			if err = s.groupPermission(ctx, userID, current.GroupID, "ledger.records.historical_write"); err != nil {
				maps.Copy(details, map[string]any{"current": historicalExpenseDetails(current), "requested": historicalExpenseDetails(&v)})
				return nil, err
			}
		}
		members, memberErr := s.memberIDs(ctx, current.GroupID)
		if memberErr != nil {
			return nil, memberErr
		}
		group, groupErr := s.Stores.Groups.Get(ctx, current.GroupID)
		if groupErr != nil {
			return nil, groupErr
		}
		v.BaseCurrency = group.Currency
		// A payer who has since left may stay; a new one must be a member.
		if v.PaidBy != current.PaidBy && !slices.Contains(members, v.PaidBy) {
			return nil, domain.ErrInvalid
		}
		if len(v.Splits) == 0 {
			v.Splits = current.Splits
		}
		v.Splits, err = domain.CanonicalSplits(v.AmountMinor, v.PaidBy, v.SplitMode, v.Splits, members)
		if err != nil {
			return nil, err
		}
	}
	if v.Currency == "" {
		v.Currency = current.Currency
	}
	if v.BaseCurrency == "" {
		v.BaseCurrency = current.BaseCurrency
	}
	if v.RateMode == "" {
		v.RateMode = current.RateMode
		if v.RateMode == "" {
			v.RateMode = domain.RateAutomatic
		}
	}
	if v.CategoryID == "" {
		v.CategoryID = current.CategoryID
	}
	if _, err = s.validateCategory(ctx, userID, v.GroupID, v.CategoryID); err != nil {
		return nil, err
	}
	baseAmount, rate, rateText, rateDate, conversionErr := s.conversion(ctx, v.Currency, v.BaseCurrency, v.AmountMinor, v.RateMode, v.ExchangeRate, v.IncurredOn)
	if conversionErr != nil {
		return nil, conversionErr
	}
	v.BaseAmountMinor, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = baseAmount, rate, rateText, rateDate
	for i := range v.Splits {
		v.Splits[i].BaseAmountMinor, err = domain.ConvertMinor(v.Splits[i].AmountMinor, v.Currency, v.BaseCurrency, rate)
		if err != nil {
			return nil, err
		}
	}
	v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.PaidBy, v.Splits)
	if !validExpense(&v) {
		return nil, domain.ErrInvalid
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Expenses.Update(tx, &v); updateErr != nil {
			return updateErr
		}
		if replaceErr := s.Stores.Expenses.ReplaceSplits(tx, v.ID, v.Splits); replaceErr != nil {
			return replaceErr
		}
		return s.audit(tx, userID, v.GroupID, "expense.updated", "expense", v.ID, "success", historicalExpenseChangeSummary(current, &v))
	}); err != nil {
		return nil, err
	}
	return &v, nil
}
func (s *Service) DeleteExpense(ctx context.Context, userID, id string) error {
	v, err := s.Stores.Expenses.Get(ctx, id)
	if err != nil {
		return err
	}
	if v.GroupID == "" {
		if v.OwnerID != userID {
			return domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, v.GroupID, "ledger.expenses.delete"); err != nil {
		return err
	}
	return s.removeExpense(ctx, userID, v)
}

// removeExpense deletes an expense whose delete authority the caller has
// already checked. The historical-record and attachment rules apply here.
func (s *Service) removeExpense(ctx context.Context, userID string, v *domain.Expense) (err error) {
	id := v.ID
	historical, historicalErr := s.expenseIsHistorical(ctx, userID, v)
	if historicalErr != nil {
		return historicalErr
	}
	if historical {
		if err = s.groupPermission(ctx, userID, v.GroupID, "ledger.records.historical_write"); err != nil {
			return s.auditedFailureDetails(ctx, userID, v.GroupID, "expense.deleted", "expense", id, historicalExpenseDetails(v), err)
		}
	}
	typ, targetID, billing := "expense", id, time.Time{}
	if v.SubscriptionID != "" {
		typ, targetID, billing = "subscription_period", v.SubscriptionID, v.IncurredOn
	}
	items, err := s.Stores.Attachments.List(ctx, typ, targetID, billing)
	if err != nil {
		return err
	}
	if len(items) > 0 && v.GroupID != "" {
		for _, permission := range []string{"ledger.attachments.read", "ledger.attachments.delete"} {
			if err = s.groupPermission(ctx, userID, v.GroupID, permission); err != nil {
				if auditErr := s.audit(ctx, userID, v.GroupID, "expense.deleted", "expense", id, "failure", encodeAuditSummary(map[string]any{"reason": "attachment_permission_denied"}, nil)); auditErr != nil {
					return auditErr
				}
				return err
			}
		}
	}
	return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if typ == "subscription_period" {
			err = s.Stores.Attachments.DeletePeriod(tx, typ, targetID, billing)
		} else {
			err = s.Stores.Attachments.DeleteTarget(tx, typ, targetID)
		}
		if err != nil {
			return err
		}
		if err = s.Stores.Expenses.Delete(tx, id); err != nil {
			return err
		}
		return s.audit(tx, userID, v.GroupID, "expense.deleted", "expense", id, "success", encodeAuditSummary(historicalExpenseDetails(v), nil))
	})
}

func (s *Service) Dashboard(ctx context.Context, userID, groupID string) (domain.DashboardSummary, error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.view"); err != nil {
		return domain.DashboardSummary{}, err
	}
	for _, permission := range []string{"ledger.expenses.read", "ledger.subscriptions.read"} {
		if err := s.groupPermission(ctx, userID, groupID, permission); err != nil {
			return domain.DashboardSummary{}, err
		}
	}
	subs, err := s.Stores.Subscriptions.List(ctx, groupID, ports.PageRequest{Page: 1, PerPage: 100, Sort: "next_billing"})
	if err != nil {
		return domain.DashboardSummary{}, err
	}
	expenses, err := s.Stores.Expenses.List(ctx, groupID, ports.PageRequest{Page: 1, PerPage: 100, Sort: "-incurred_on"})
	if err != nil {
		return domain.DashboardSummary{}, err
	}
	now := s.Now()
	result := domain.DashboardSummary{}
	for _, v := range subs.Items {
		if v.Status == domain.SubscriptionActive {
			result.ActiveSubscriptions++
			m, _ := domain.MonthlyEquivalentWithInterval(v.AmountMinor, v.BillingCycle, v.BillingInterval)
			result.MonthlySubscriptionMinor += m
			if !v.NextBilling.Before(now) && v.NextBilling.Before(now.AddDate(0, 1, 0)) {
				result.Upcoming = append(result.Upcoming, v)
			}
		}
	}
	for _, v := range expenses.Items {
		if v.IncurredOn.Year() == now.Year() && v.IncurredOn.Month() == now.Month() {
			result.MonthExpenseMinor += v.AmountMinor
		}
	}
	return result, nil
}
