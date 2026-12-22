package application

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

type RateProvider interface {
	Quote(context.Context, domain.Currency, domain.Currency, time.Time) (*domain.ExchangeRate, error)
	// QuoteAll returns every quote currency the provider knows for a single
	// base currency in one call, letting RefreshReferenceRates pre-warm broad
	// cache coverage without one HTTP round trip per currency pair.
	QuoteAll(context.Context, domain.Currency, time.Time) (map[domain.Currency]*domain.ExchangeRate, error)
}

func (s *Service) Currencies() []domain.CurrencyInfo { return domain.ActiveCurrencies() }

func (s *Service) QuoteRate(ctx context.Context, from, to domain.Currency, date time.Time) (*domain.ExchangeRate, error) {
	if !domain.IsCurrency(from) || !domain.IsCurrency(to) || date.IsZero() {
		return nil, domain.ErrInvalid
	}
	if from == to {
		return &domain.ExchangeRate{BaseCurrency: from, QuoteCurrency: to, RateScaled: domain.ExchangeRateScale, Rate: "1", EffectiveDate: date, Provider: "identity", FetchedAt: s.Now()}, nil
	}
	cached, cachedErr := s.Stores.ExchangeRates.LatestOnOrBefore(ctx, from, to, date)
	if cachedErr == nil && cached.EffectiveDate.Format("2006-01-02") == date.Format("2006-01-02") {
		rate := cached
		rate.Rate = domain.FormatRate(rate.RateScaled)
		return rate, nil
	}
	if s.Rates == nil {
		if cachedErr == nil {
			cached.Rate = domain.FormatRate(cached.RateScaled)
			cached.Stale = true
			return cached, nil
		}
		return nil, domain.ErrRateUnavailable
	}
	rate, err := s.Rates.Quote(ctx, from, to, date)
	if err != nil {
		if cachedErr == nil {
			cached.Rate = domain.FormatRate(cached.RateScaled)
			cached.Stale = true
			return cached, nil
		}
		return nil, err
	}
	if err = s.Stores.ExchangeRates.Upsert(ctx, rate); err != nil {
		return nil, err
	}
	rate.Rate = domain.FormatRate(rate.RateScaled)
	return rate, nil
}

// referenceRateBases are pre-warmed as base currencies each refresh cycle.
// Because the upstream feed returns every quote currency for a single base
// in one call (see OpenERAPIProvider.QuoteAll), warming a handful of common
// bases yields broad, largely bidirectional cache coverage (TWD-quoted,
// USD-quoted, etc.) instead of only the 4 fixed TWD pairs this used to warm,
// without making one HTTP call per currency pair.
var referenceRateBases = []domain.Currency{domain.CurrencyUSD, domain.CurrencyEUR, domain.CurrencyJPY, "GBP", domain.CurrencyTWD}

// RefreshReferenceRates is a best-effort cache warm-up: every base and every
// rate is attempted independently, so one bad rate or one failing base cannot
// keep the others from being stored. Failure semantics:
//
//   - A quote currency SubFlow does not support (the feed lists more codes
//     than domain.IsCurrency accepts, e.g. CLF) is skipped before it reaches
//     the store. That is the expected steady state, not a failed operation,
//     so it is neither audited nor reported.
//   - The feed being unavailable for a base is audited as
//     exchange_rate.refresh_failed and not returned (expected, transient).
//   - Any other provider error, and any store error, is audited the same way
//     (one entry per affected base) and also returned, joined across bases,
//     so the caller logs it.
//   - A failed audit write is returned as domain.ErrAuditUnavailable.
//   - A cancelled context stops further work and is returned.
func (s *Service) RefreshReferenceRates(ctx context.Context) error {
	if s.Rates == nil {
		return nil
	}
	today := s.Now().UTC()
	var failures []error
	for _, base := range referenceRateBases {
		if ctx.Err() != nil {
			break
		}
		if err := s.refreshReferenceBase(ctx, base, today); err != nil {
			failures = append(failures, err)
		}
	}
	if err := ctx.Err(); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func (s *Service) refreshReferenceBase(ctx context.Context, base domain.Currency, today time.Time) error {
	rates, err := s.Rates.QuoteAll(ctx, base, today)
	if err != nil {
		if ctx.Err() != nil {
			// Shutdown, not a feed failure; the caller reports the cancellation.
			return nil
		}
		if errors.Is(err, domain.ErrRateUnavailable) {
			return s.auditRefreshFailure(ctx, base, map[string]any{"reason": "rate_unavailable"})
		}
		return errors.Join(
			fmt.Errorf("refresh %s reference rates: %w", base, err),
			s.auditRefreshFailure(ctx, base, map[string]any{"reason": "provider_error"}),
		)
	}
	// Sorted so a run is deterministic regardless of map iteration order.
	quotes := make([]domain.Currency, 0, len(rates))
	for quote, rate := range rates {
		if rate == nil || !domain.IsCurrency(rate.BaseCurrency) || !domain.IsCurrency(rate.QuoteCurrency) {
			continue
		}
		quotes = append(quotes, quote)
	}
	sort.Slice(quotes, func(i, j int) bool { return quotes[i] < quotes[j] })
	stored, failed := 0, 0
	var firstErr error
	for _, quote := range quotes {
		if ctx.Err() != nil {
			break
		}
		if err = s.Stores.ExchangeRates.Upsert(ctx, rates[quote]); err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		stored++
	}
	if failed == 0 {
		return nil
	}
	// The raw store error goes to the caller's log only; the audit summary
	// keeps to counts.
	return errors.Join(
		fmt.Errorf("refresh %s reference rates: %d of %d rates could not be stored: %w", base, failed, len(quotes), firstErr),
		s.auditRefreshFailure(ctx, base, map[string]any{"reason": "store_error", "failed": failed, "stored": stored}),
	)
}

func (s *Service) auditRefreshFailure(ctx context.Context, base domain.Currency, details map[string]any) error {
	details["base"] = base
	if err := s.audit(ctx, "", "", "exchange_rate.refresh_failed", "exchange_rate", string(base), "failure", encodeAuditSummary(details, nil)); err != nil {
		return errors.Join(domain.ErrAuditUnavailable, err)
	}
	return nil
}

func (s *Service) RefreshAutomaticSubscriptions(ctx context.Context) error {
	values, err := s.Stores.Subscriptions.ListAutomatic(ctx)
	if err != nil {
		return err
	}
	for i := range values {
		v := &values[i]
		baseAmount, rate, text, effective, quoteErr := s.conversion(ctx, v.Currency, v.BaseCurrency, v.AmountMinor, domain.RateAutomatic, "", s.Now())
		if quoteErr != nil {
			continue
		}
		v.BaseAmountMinor, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = baseAmount, rate, text, effective
		if updateErr := s.Stores.Subscriptions.Update(ctx, v); updateErr != nil {
			return updateErr
		}
	}
	return nil
}

// PostDueSubscriptions turns every due group subscription into the immutable
// expense that represents that billing occurrence.  The occurrence record is
// created in the same transaction as the expense and has a unique
// (subscription, billing_at) index, so repeated scheduler runs are safe.
func (s *Service) PostDueSubscriptions(ctx context.Context) error {
	values, err := s.Stores.Subscriptions.ListDue(ctx, s.Now())
	if err != nil {
		return err
	}
	// One subscription that cannot be posted must not starve the ones after it.
	var failures []error
	for i := range values {
		billingAt := values[i].NextBilling
		if err := s.postSubscriptionOccurrence(ctx, &values[i]); err != nil {
			failures = append(failures, fmt.Errorf("post subscription %s: %w", values[i].ID, err))
			if recordErr := s.recordOccurrenceFailure(ctx, &values[i], billingAt, "subscription_post_failed"); recordErr != nil {
				failures = append(failures, fmt.Errorf("record subscription %s failure: %w", values[i].ID, recordErr))
			}
		}
	}
	return errors.Join(failures...)
}

// revisionSplits computes the per-member split for a revision, converted to
// base currency. Shared by postSubscriptionOccurrence (a new billing period)
// and regeneratePostedOccurrences (rewriting an already-posted period after
// a historical edit changes which revision now governs it), so both paths
// compute amounts identically.
func revisionSplits(revision domain.SubscriptionRevision, members []string) ([]*domain.ExpenseSplit, error) {
	splits, err := domain.CanonicalSplits(revision.AmountMinor, revision.PaidBy, revision.SplitMode, revision.Splits, members)
	if err != nil {
		return nil, err
	}
	for i := range splits {
		splits[i].BaseAmountMinor, err = domain.ConvertMinor(splits[i].AmountMinor, revision.Currency, revision.BaseCurrency, revision.RateScaled)
		if err != nil {
			return nil, err
		}
	}
	return domain.CanonicalBaseSplits(revision.BaseAmountMinor, revision.PaidBy, splits), nil
}

func (s *Service) postSubscriptionOccurrence(ctx context.Context, subscription *domain.Subscription) error {
	if domain.SubscriptionLifecycle(*subscription, s.Now()) == "ended" {
		return nil
	}
	billingAt := subscription.NextBilling
	// Self-heals a subscription created before every subscription got an
	// initial revision (or one that otherwise has a gap): without this, the
	// very first cron tick for such a subscription would hard-fail with
	// "subscription_version_missing" instead of posting.
	if err := s.ensureBaseRevisionCovers(ctx, subscription, []time.Time{billingAt}); err != nil {
		return err
	}
	created, err := s.postOccurrenceAt(ctx, subscription, billingAt, "")
	if err != nil {
		return err
	}
	if !created {
		// An occurrence for this date already existed, or its failure was
		// just recorded — either way, the schedule must not advance past a
		// period that isn't cleanly resolved (a failed one is retried by the
		// next cron tick instead of being silently skipped).
		return nil
	}
	next, nextErr := domain.NextBillingWithInterval(subscription.StartsOn, subscription.BillingCycle, subscription.BillingInterval, billingAt.Add(time.Nanosecond))
	if nextErr != nil {
		return nextErr
	}
	subscription.NextBilling = next
	return s.Stores.Subscriptions.Update(ctx, subscription)
}

// postOccurrenceAt creates the expense + occurrence for one billing date
// under whichever revision governs it, inside a transaction. It's shared by
// the regular due-date posting above (which only ever targets the
// subscription's current NextBilling) and Service.BackfillSubscriptionPeriods
// (which targets historical dates before it), so both price and split a
// period identically regardless of which path posts it. actorID is
// attributed on the audit entry; the background cron passes "" since nothing
// triggered it. Returns whether a *new* occurrence was created, so a caller
// can safely re-run this for a date that already has one — idempotent by the
// same (subscription, billing_at) uniqueness the due-date path already
// relied on.
func (s *Service) postOccurrenceAt(ctx context.Context, subscription *domain.Subscription, billingAt time.Time, actorID string) (bool, error) {
	revisions, err := s.Stores.Subscriptions.ListRevisions(ctx, subscription.ID)
	if err != nil {
		return false, err
	}
	revision, ok := subscriptionRevisionAt(revisions, billingAt)
	if !ok {
		return false, s.recordOccurrenceFailure(ctx, subscription, billingAt, "subscription_version_missing")
	}
	// A personal subscription has no memberships to look up -- it's just its
	// own owner/payer, matching the single-split construction
	// CreateSubscription/UpdateSubscription already build for it.
	members := []string{revision.PaidBy}
	if subscription.GroupID != "" {
		members, err = s.memberIDs(ctx, subscription.GroupID)
		if err != nil {
			return false, err
		}
	}
	splits, err := revisionSplits(revision, members)
	if err != nil {
		return false, s.recordOccurrenceFailure(ctx, subscription, billingAt, "subscription_split_invalid")
	}
	created := false
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		existing, findErr := s.Stores.Subscriptions.GetOccurrence(tx, subscription.ID, billingAt)
		if findErr == nil && existing.Status != "failed" {
			return nil
		} else if findErr != nil && !errors.Is(findErr, domain.ErrNotFound) {
			return findErr
		}
		expense := domain.Expense{
			GroupID: subscription.GroupID, OwnerID: subscription.OwnerID, SubscriptionID: subscription.ID,
			Title: revision.Name, Category: revision.Category, CategoryID: revision.CategoryID,
			AmountMinor: revision.AmountMinor, Currency: revision.Currency,
			BaseCurrency: revision.BaseCurrency, BaseAmountMinor: revision.BaseAmountMinor,
			RateScaled: revision.RateScaled, ExchangeRate: revision.ExchangeRate,
			ExchangeRateDate: revision.ExchangeRateDate, RateMode: revision.RateMode,
			PaidBy: revision.PaidBy, IncurredOn: billingAt, SplitMode: revision.SplitMode,
			Notes: revision.Notes, Splits: splits,
		}
		if createErr := s.Stores.Expenses.Create(tx, &expense); createErr != nil {
			return createErr
		}
		if splitErr := s.Stores.Expenses.ReplaceSplits(tx, expense.ID, splits); splitErr != nil {
			return splitErr
		}
		if existing != nil {
			failedRevisionID := existing.RevisionID
			existing.RevisionID = revision.ID
			existing.ExpenseID = expense.ID
			existing.Status = "posted"
			existing.Error = ""
			if updateErr := s.Stores.Subscriptions.UpdateOccurrence(tx, existing); updateErr != nil {
				return updateErr
			}
			recipient := ""
			for _, previousRevision := range revisions {
				if previousRevision.ID == failedRevisionID {
					recipient = previousRevision.PaidBy
					break
				}
			}
			if recipient == "" {
				recipient = subscription.OwnerID
			}
			if recipient != "" {
				if err := s.Stores.Notifications.SetEventStatus(tx, recipient, "subscription_occurrence:"+existing.ID, domain.NotificationStatusResolved, "posted", s.Now().UTC()); err != nil {
					return err
				}
			}
		} else {
			occurrence := domain.SubscriptionOccurrence{SubscriptionID: subscription.ID, RevisionID: revision.ID, ExpenseID: expense.ID, BillingAt: billingAt, Status: "posted"}
			if createErr := s.Stores.Subscriptions.CreateOccurrence(tx, &occurrence); createErr != nil {
				return createErr
			}
		}
		if err := s.audit(tx, actorID, subscription.GroupID, "subscription.occurrence_posted", "subscription", subscription.ID, "success", encodeAuditSummary(map[string]any{"billing_at": billingAt.Format("2006-01-02"), "amount_minor": expense.AmountMinor, "currency": string(expense.Currency), "expense_id": expense.ID}, nil)); err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}

func subscriptionRevisionAt(values []domain.SubscriptionRevision, billingAt time.Time) (domain.SubscriptionRevision, bool) {
	var selected domain.SubscriptionRevision
	found := false
	for _, value := range values {
		if value.EffectiveBillingAt.After(billingAt) {
			continue
		}
		if value.Scope == "one_off" && !value.EffectiveBillingAt.Equal(billingAt) {
			continue
		}
		// A bounded (A-through-B) future revision only governs billing dates
		// through its EndBillingAt; once billingAt moves past that, the
		// period reverts to whatever revision (or the subscription's own
		// defaults) would otherwise apply, as if this revision didn't exist.
		if value.EndBillingAt != nil && value.EndBillingAt.Before(billingAt) {
			continue
		}
		if !found || subscriptionRevisionOutranks(value, selected) {
			selected, found = value, true
		}
	}
	return selected, found
}

// subscriptionRevisionOutranks decides which of two revisions that both
// cover the same billing date governs it. Each revision records what the
// editor believed should apply as of the moment it was saved, so the most
// recently created one wins whenever two qualifying revisions overlap on a
// date — a "last write wins" rule, same as any other edit. This
// deliberately does not prefer a later EffectiveBillingAt: a historical
// edit's entire point is to say "this period onward, indefinitely" and
// override whatever already governed those dates, including a revision
// whose own EffectiveBillingAt happens to be later (e.g. the subscription's
// current live settings) — a backdated "此期往後" edit must supersede it,
// not lose to it. Without this, two same-dated revisions used to resolve by
// whichever the store happened to return first (undefined order on a tie),
// which silently dropped a live edit that started exactly on the
// subscription's own current billing date, and could also lose a bounded
// historical range's own end date to an unrelated revision that happened to
// start there.
func subscriptionRevisionOutranks(candidate, current domain.SubscriptionRevision) bool {
	if candidate.CreatedAt.After(current.CreatedAt) {
		return true
	}
	if candidate.CreatedAt.Before(current.CreatedAt) {
		return false
	}
	return candidate.EffectiveBillingAt.After(current.EffectiveBillingAt)
}

// regeneratePostedOccurrences re-resolves which revision now governs each
// already-posted (has a real Expense) billing period after an edit, and
// rewrites that Expense + its splits in place for any period whose governing
// revision changed. This is what makes a historical edit's "this period
// onward" (or a bounded A-through-B range) retroactively apply to periods
// that had already billed, instead of only affecting future ones. Ordinary,
// present-day edits never touch a posted period here since nothing at or
// after NextBilling has posted yet.
func (s *Service) regeneratePostedOccurrences(ctx context.Context, subscription *domain.Subscription, userID string) error {
	revisions, err := s.Stores.Subscriptions.ListRevisions(ctx, subscription.ID)
	if err != nil {
		return err
	}
	occurrences, err := s.Stores.Subscriptions.ListOccurrences(ctx, subscription.ID)
	if err != nil {
		return err
	}
	members, err := s.memberIDs(ctx, subscription.GroupID)
	if err != nil {
		return err
	}
	for _, occurrence := range occurrences {
		if occurrence.Status != "posted" || occurrence.ExpenseID == "" {
			continue
		}
		revision, ok := subscriptionRevisionAt(revisions, occurrence.BillingAt)
		if !ok || revision.ID == occurrence.RevisionID {
			continue
		}
		expense, getErr := s.Stores.Expenses.Get(ctx, occurrence.ExpenseID)
		if getErr != nil {
			return getErr
		}
		splits, splitErr := revisionSplits(revision, members)
		if splitErr != nil {
			return splitErr
		}
		before := *expense
		expense.Title, expense.Category, expense.CategoryID = revision.Name, revision.Category, revision.CategoryID
		expense.AmountMinor, expense.Currency = revision.AmountMinor, revision.Currency
		expense.BaseCurrency, expense.BaseAmountMinor = revision.BaseCurrency, revision.BaseAmountMinor
		expense.RateScaled, expense.ExchangeRate, expense.ExchangeRateDate, expense.RateMode = revision.RateScaled, revision.ExchangeRate, revision.ExchangeRateDate, revision.RateMode
		expense.PaidBy, expense.SplitMode, expense.Notes = revision.PaidBy, revision.SplitMode, revision.Notes
		expense.Splits = splits
		if updateErr := s.Stores.Expenses.Update(ctx, expense); updateErr != nil {
			return updateErr
		}
		if replaceErr := s.Stores.Expenses.ReplaceSplits(ctx, expense.ID, splits); replaceErr != nil {
			return replaceErr
		}
		occurrence.RevisionID = revision.ID
		if updateErr := s.Stores.Subscriptions.UpdateOccurrence(ctx, &occurrence); updateErr != nil {
			return updateErr
		}
		if err = s.audit(ctx, userID, subscription.GroupID, "subscription.occurrence_regenerated", "expense", expense.ID, "success", occurrenceRegenerationSummary(&before, expense, occurrence.BillingAt)); err != nil {
			return err
		}
	}
	return nil
}

func occurrenceRegenerationSummary(before, after *domain.Expense, billingAt time.Time) string {
	var changes changeSet
	changes.addInt64("amount_minor", before.AmountMinor, after.AmountMinor)
	changes.addString("currency", string(before.Currency), string(after.Currency))
	changes.addString("paid_by", before.PaidBy, after.PaidBy)
	changes.addString("split_mode", string(before.SplitMode), string(after.SplitMode))
	changes.addAny("splits", before.Splits, after.Splits)
	// currency also goes in the stable details (not just the changeSet) so the
	// frontend can always pair it with amount_minor even when the currency
	// itself didn't change and addString above skipped it.
	return encodeAuditSummary(map[string]any{"billing_at": billingAt.Format("2006-01-02"), "expense_id": after.ID, "currency": string(after.Currency)}, changes)
}

// recordOccurrenceFailure persists a "failed" occurrence for one billing date
// so it stays visible in the subscription's period history instead of
// vanishing silently, whether that date is the current NextBilling (the
// regular due-date path) or a historical date being backfilled.
func (s *Service) recordOccurrenceFailure(ctx context.Context, subscription *domain.Subscription, billingAt time.Time, reason string) error {
	occurrence := domain.SubscriptionOccurrence{SubscriptionID: subscription.ID, BillingAt: billingAt, Status: "failed", Error: reason}
	var notification *domain.Notification
	var failureRevision *domain.SubscriptionRevision
	err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if _, findErr := s.Stores.Subscriptions.GetOccurrence(tx, subscription.ID, billingAt); findErr == nil {
			return nil
		} else if !errors.Is(findErr, domain.ErrNotFound) {
			return findErr
		}
		// A failed record has no revision relation. Persist a copy of the latest
		// version so the failure remains diagnosable without mutating history.
		revisions, listErr := s.Stores.Subscriptions.ListRevisions(tx, subscription.ID)
		if listErr != nil {
			return listErr
		}
		if revision, ok := subscriptionRevisionAt(revisions, billingAt); ok {
			occurrence.RevisionID = revision.ID
			failureRevision = &revision
		}
		if occurrence.RevisionID == "" {
			return domain.ErrInvalid
		}
		if err := s.Stores.Subscriptions.CreateOccurrence(tx, &occurrence); err != nil {
			return err
		}
		recipient := ""
		if failureRevision != nil {
			recipient = failureRevision.PaidBy
		}
		if recipient == "" {
			recipient = subscription.OwnerID
		}
		if recipient != "" {
			canNotify := true
			if subscription.GroupID != "" {
				if _, roleErr := s.Stores.Memberships.GetRole(tx, subscription.GroupID, recipient); errors.Is(roleErr, domain.ErrNotFound) {
					canNotify = false
				} else if roleErr != nil {
					return roleErr
				}
			}
			if canNotify {
				var createErr error
				notification, createErr = s.createNotification(tx, recipient, domain.NotificationCategoryException, "subscription_occurrence:"+occurrence.ID, "subscription_post_failed", subscription.GroupID, subscription.ID)
				if createErr != nil {
					return createErr
				}
			}
		}
		return s.audit(tx, "", subscription.GroupID, "subscription.occurrence_failed", "subscription", subscription.ID, "failure", encodeAuditSummary(map[string]any{"billing_at": billingAt.Format("2006-01-02"), "reason": reason}, nil))
	})
	if err != nil {
		if auditErr := s.audit(ctx, "", subscription.GroupID, "subscription.occurrence_failed", "subscription", subscription.ID, "failure", encodeAuditSummary(map[string]any{"billing_at": billingAt.Format("2006-01-02"), "reason": reason}, nil)); auditErr != nil {
			return errors.Join(domain.ErrAuditUnavailable, auditErr)
		}
		return err
	}
	s.publishNotification(ctx, notification, "created")
	return nil
}

func (s *Service) conversion(ctx context.Context, currency, base domain.Currency, amount int64, mode domain.RateMode, supplied string, date time.Time) (int64, int64, string, time.Time, error) {
	if base == "" {
		base = currency
	}
	if currency == base {
		return amount, domain.ExchangeRateScale, "1", date, nil
	}
	if mode == "" {
		mode = domain.RateAutomatic
	}
	if mode == domain.RateManual {
		rate, err := domain.ParseRate(supplied)
		if err != nil {
			return 0, 0, "", time.Time{}, err
		}
		converted, err := domain.ConvertMinor(amount, currency, base, rate)
		return converted, rate, domain.FormatRate(rate), date, err
	}
	quote, err := s.QuoteRate(ctx, currency, base, date)
	if err != nil {
		return 0, 0, "", time.Time{}, err
	}
	converted, err := domain.ConvertMinor(amount, currency, base, quote.RateScaled)
	return converted, quote.RateScaled, domain.FormatRate(quote.RateScaled), quote.EffectiveDate, err
}

func (s *Service) ListCategories(ctx context.Context, userID, scope, groupID string, archived bool, kinds ...string) ([]domain.Category, error) {
	kind := "expense"
	if len(kinds) > 0 && kinds[0] != "" {
		kind = kinds[0]
	}
	if kind != "income" && kind != "expense" {
		return nil, domain.ErrInvalid
	}
	if scope != "personal" && scope != "group" {
		return nil, domain.ErrInvalid
	}
	if scope == "group" {
		if groupID == "" || s.groupPermission(ctx, userID, groupID, "group.view") != nil {
			return nil, domain.ErrForbidden
		}
	} else {
		groupID = ""
	}
	values, err := s.Stores.Categories.List(ctx, userID, groupID, archived)
	if err != nil {
		return nil, err
	}
	filtered := make([]domain.Category, 0, len(values))
	for _, value := range values {
		if value.Kind == kind || value.Kind == "" && kind == "expense" {
			filtered = append(filtered, value)
		}
	}
	return filtered, nil
}

func (s *Service) createCategory(ctx context.Context, userID string, value domain.Category) (*domain.Category, error) {
	if value.Kind == "" {
		value.Kind = "expense"
	}
	if value.Kind != "income" && value.Kind != "expense" {
		return nil, domain.ErrInvalid
	}
	value.CustomName = strings.TrimSpace(value.CustomName)
	value.SystemKey = ""
	value.CreatedBy = userID
	if value.CustomName == "" || (value.Scope != "personal" && value.Scope != "group") {
		return nil, domain.ErrInvalid
	}
	if value.Scope == "personal" {
		value.OwnerID, value.GroupID = userID, ""
	} else {
		value.OwnerID = ""
		if value.GroupID == "" || s.groupPermission(ctx, userID, value.GroupID, "categories.manage") != nil {
			return nil, domain.ErrForbidden
		}
	}
	values, err := s.Stores.Categories.List(ctx, userID, value.GroupID, true)
	if err != nil {
		return nil, err
	}
	for _, current := range values {
		if current.Scope == value.Scope && current.Kind == value.Kind && strings.EqualFold(strings.TrimSpace(current.CustomName), value.CustomName) {
			return nil, domain.ErrConflict
		}
	}
	if err = s.Stores.Categories.Create(ctx, &value); err != nil {
		return nil, err
	}
	if err = s.audit(ctx, userID, value.GroupID, "category.created", "category", value.ID, "success", encodeAuditSummary(map[string]any{"name": value.CustomName, "scope": value.Scope, "kind": value.Kind, "icon": value.IconKey}, nil)); err != nil {
		return nil, err
	}
	return &value, nil
}

func (s *Service) updateCategory(ctx context.Context, userID string, value domain.Category) (*domain.Category, error) {
	current, err := s.Stores.Categories.Get(ctx, value.ID)
	if err != nil {
		return nil, err
	}
	if current.Scope == "system" {
		return nil, domain.ErrForbidden
	}
	if value.Kind != "" && value.Kind != current.Kind {
		return nil, domain.ErrInvalid
	}
	if current.Scope == "personal" {
		if current.OwnerID != userID {
			return nil, domain.ErrForbidden
		}
	} else {
		if err = s.groupPermission(ctx, userID, current.GroupID, "categories.manage"); err != nil {
			return nil, err
		}
	}
	before := *current
	if name := strings.TrimSpace(value.CustomName); name != "" {
		values, listErr := s.Stores.Categories.List(ctx, userID, current.GroupID, true)
		if listErr != nil {
			return nil, listErr
		}
		for _, other := range values {
			if other.ID != current.ID && other.Scope == current.Scope && other.Kind == current.Kind && strings.EqualFold(strings.TrimSpace(other.CustomName), name) {
				return nil, domain.ErrConflict
			}
		}
		current.CustomName = name
	}
	current.Archived = value.Archived
	if value.IconKey != "" {
		current.IconKey = value.IconKey
	}
	if err = s.Stores.Categories.Update(ctx, current); err != nil {
		return nil, err
	}
	var categoryChanges changeSet
	categoryChanges.addString("name", before.CustomName, current.CustomName)
	categoryChanges.addBool("archived", before.Archived, current.Archived)
	categoryChanges.addString("icon", before.IconKey, current.IconKey)
	if err = s.audit(ctx, userID, current.GroupID, "category.updated", "category", current.ID, "success", encodeAuditSummary(nil, categoryChanges)); err != nil {
		return nil, err
	}
	return current, nil
}

func (s *Service) validateCategory(ctx context.Context, userID, groupID, id string, kinds ...string) (*domain.Category, error) {
	if id == "" {
		return nil, nil
	}
	category, err := s.Stores.Categories.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	kind := "expense"
	if len(kinds) > 0 {
		kind = kinds[0]
	}
	// Upgrade compatibility for an income queued before category splitting.
	if kind == "income" && category.Kind == "expense" && category.IncomeCategoryID != "" {
		category, err = s.Stores.Categories.Get(ctx, category.IncomeCategoryID)
		if err != nil {
			return nil, err
		}
	}
	if category.Kind != kind && !(category.Kind == "" && kind == "expense") {
		return nil, domain.ErrInvalid
	}
	if category.Archived {
		return nil, domain.ErrInvalid
	}
	if category.Scope == "system" {
		return category, nil
	}
	if groupID == "" && category.Scope == "personal" && category.OwnerID == userID {
		return category, nil
	}
	if groupID != "" && category.Scope == "group" && category.GroupID == groupID {
		return category, nil
	}
	return nil, domain.ErrForbidden
}

func (s *Service) hydrateCategory(ctx context.Context, id string) *domain.Category {
	if id == "" {
		return nil
	}
	value, _ := s.Stores.Categories.Get(ctx, id)
	return value
}

func (s *Service) previewGroupCurrency(ctx context.Context, userID, groupID string, target domain.Currency) (*domain.CurrencyChangePreview, error) {
	if err := s.groupPermission(ctx, userID, groupID, "group.settings.manage"); err != nil {
		return nil, err
	}
	group, err := s.Stores.Groups.Get(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if !domain.IsCurrency(target) {
		return nil, domain.ErrInvalid
	}
	preview := &domain.CurrencyChangePreview{From: group.Currency, To: target, Missing: []domain.CurrencyChangeMissing{}}
	expenses, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Expense], error) {
		return s.Stores.Expenses.List(ctx, groupID, p)
	}, "incurred_on")
	if err != nil {
		return nil, err
	}
	subs, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Subscription], error) {
		return s.Stores.Subscriptions.List(ctx, groupID, p)
	}, "next_billing")
	if err != nil {
		return nil, err
	}
	incomes, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Income], error) {
		return s.Stores.Incomes.List(ctx, groupID, p)
	}, "received_on")
	if err != nil {
		return nil, err
	}
	settlements, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Settlement], error) {
		return s.Stores.Settlements.List(ctx, groupID, ports.SettlementQuery{PageRequest: p})
	}, "settled_on")
	if err != nil {
		return nil, err
	}
	preview.Affected = len(expenses.Items) + len(subs.Items) + len(settlements.Items) + len(incomes.Items)
	check := func(resource, id string, from domain.Currency, date time.Time) {
		if from == target {
			return
		}
		if _, quoteErr := s.QuoteRate(ctx, from, target, date); quoteErr != nil {
			preview.Missing = append(preview.Missing, domain.CurrencyChangeMissing{Resource: resource, ID: id, From: from, To: target, Date: date.Format("2006-01-02")})
		}
	}
	for _, v := range expenses.Items {
		check("expense", v.ID, v.Currency, v.IncurredOn)
	}
	for _, v := range subs.Items {
		check("subscription", v.ID, v.Currency, v.StartsOn)
	}
	for _, v := range incomes.Items {
		if v.BaseCurrency != group.Currency {
			preview.IncomeCurrencyRepairIDs = append(preview.IncomeCurrencyRepairIDs, v.ID)
		}
		check("income", v.ID, v.Currency, v.ReceivedOn)
	}
	for _, v := range settlements.Items {
		check("settlement", v.ID, v.Currency, v.SettledOn)
	}
	sort.Slice(preview.Missing, func(i, j int) bool { return preview.Missing[i].Date < preview.Missing[j].Date })
	return preview, nil
}

func (s *Service) changeGroupCurrency(ctx context.Context, userID, groupID string, target domain.Currency) (*domain.Group, error) {
	preview, err := s.previewGroupCurrency(ctx, userID, groupID, target)
	if err != nil {
		return nil, err
	}
	if len(preview.Missing) > 0 {
		return nil, domain.ErrRateUnavailable
	}
	group, err := s.Stores.Groups.Get(ctx, groupID)
	if err != nil {
		return nil, err
	}
	expenses, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Expense], error) {
		return s.Stores.Expenses.List(ctx, groupID, p)
	}, "incurred_on")
	if err != nil {
		return nil, err
	}
	subs, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Subscription], error) {
		return s.Stores.Subscriptions.List(ctx, groupID, p)
	}, "next_billing")
	if err != nil {
		return nil, err
	}
	incomes, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Income], error) {
		return s.Stores.Incomes.List(ctx, groupID, p)
	}, "received_on")
	if err != nil {
		return nil, err
	}
	settlements, err := readAllRecords(func(p ports.PageRequest) (ports.Page[domain.Settlement], error) {
		return s.Stores.Settlements.List(ctx, groupID, ports.SettlementQuery{PageRequest: p})
	}, "settled_on")
	if err != nil {
		return nil, err
	}
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		for i := range expenses.Items {
			v := &expenses.Items[i]
			if hydrateErr := s.hydrateExpense(tx, v); hydrateErr != nil {
				return hydrateErr
			}
			quote, quoteErr := s.QuoteRate(tx, v.Currency, target, v.IncurredOn)
			if quoteErr != nil {
				return quoteErr
			}
			v.BaseCurrency, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = target, quote.RateScaled, domain.FormatRate(quote.RateScaled), quote.EffectiveDate
			v.BaseAmountMinor, quoteErr = domain.ConvertMinor(v.AmountMinor, v.Currency, target, quote.RateScaled)
			if quoteErr != nil {
				return quoteErr
			}
			for j := range v.Splits {
				v.Splits[j].BaseAmountMinor, quoteErr = domain.ConvertMinor(v.Splits[j].AmountMinor, v.Currency, target, quote.RateScaled)
				if quoteErr != nil {
					return quoteErr
				}
			}
			v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.PaidBy, v.Splits)
			if quoteErr = s.Stores.Expenses.Update(tx, v); quoteErr != nil {
				return quoteErr
			}
			if quoteErr = s.Stores.Expenses.ReplaceSplits(tx, v.ID, v.Splits); quoteErr != nil {
				return quoteErr
			}
		}

		for i := range incomes.Items {
			v := &incomes.Items[i]
			quote, err := s.QuoteRate(tx, v.Currency, target, v.ReceivedOn)
			if err != nil {
				return err
			}
			v.BaseCurrency, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = target, quote.RateScaled, domain.FormatRate(quote.RateScaled), quote.EffectiveDate
			v.BaseAmountMinor, err = domain.ConvertMinor(v.AmountMinor, v.Currency, target, quote.RateScaled)
			if err != nil {
				return err
			}
			for _, split := range v.Splits {
				split.BaseAmountMinor, err = domain.ConvertMinor(split.AmountMinor, v.Currency, target, quote.RateScaled)
				if err != nil {
					return err
				}
			}
			v.Splits = domain.CanonicalBaseSplits(v.BaseAmountMinor, v.EarnedBy, v.Splits)
			if err = s.Stores.Incomes.Update(tx, v); err != nil {
				return err
			}
			if err = s.Stores.Incomes.ReplaceSplits(tx, v.ID, v.Splits); err != nil {
				return err
			}
		}
		for i := range subs.Items {
			v := &subs.Items[i]
			quote, quoteErr := s.QuoteRate(tx, v.Currency, target, v.StartsOn)
			if quoteErr != nil {
				return quoteErr
			}
			v.BaseCurrency, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = target, quote.RateScaled, domain.FormatRate(quote.RateScaled), quote.EffectiveDate
			v.BaseAmountMinor, quoteErr = domain.ConvertMinor(v.AmountMinor, v.Currency, target, quote.RateScaled)
			if quoteErr != nil {
				return quoteErr
			}
			if quoteErr = s.Stores.Subscriptions.Update(tx, v); quoteErr != nil {
				return quoteErr
			}
		}
		for i := range settlements.Items {
			v := &settlements.Items[i]
			quote, quoteErr := s.QuoteRate(tx, v.Currency, target, v.SettledOn)
			if quoteErr != nil {
				return quoteErr
			}
			v.BaseCurrency, v.RateScaled, v.ExchangeRate, v.ExchangeRateDate = target, quote.RateScaled, domain.FormatRate(quote.RateScaled), quote.EffectiveDate
			v.BaseAmountMinor, quoteErr = domain.ConvertMinor(v.AmountMinor, v.Currency, target, quote.RateScaled)
			if quoteErr != nil {
				return quoteErr
			}
			if quoteErr = s.Stores.Settlements.Update(tx, v); quoteErr != nil {
				return quoteErr
			}
		}
		group.Currency = target
		return s.Stores.Groups.Update(tx, group)
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

func pageAll(sort string) ports.PageRequest {
	return ports.PageRequest{Page: 1, PerPage: 10000, Sort: sort}
}
