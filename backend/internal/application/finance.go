package application

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

type DashboardQuery struct {
	Scope, GroupID, Month string
	BalanceAsOf           time.Time
}
type BillingDatePage struct {
	Dates      []time.Time `json:"dates"`
	NextCursor string      `json:"nextCursor,omitempty"`
}

// SubscriptionPeriod is one billing period of a subscription with the price
// that governs it already resolved, so the UI can show what each period cost
// without re-implementing revision resolution client-side. Status mirrors the
// occurrence record: "posted" once it has become an expense, "failed" when
// posting could not produce one, and "pending" for periods not yet billed.
type SubscriptionPeriod struct {
	BillingAt       time.Time              `json:"billingAt"`
	AmountMinor     int64                  `json:"amountMinor"`
	Currency        domain.Currency        `json:"currency"`
	BaseAmountMinor int64                  `json:"baseAmountMinor"`
	BaseCurrency    domain.Currency        `json:"baseCurrency"`
	PaidBy          string                 `json:"paidBy"`
	Splits          []*domain.ExpenseSplit `json:"splits,omitempty"`
	Status          string                 `json:"status"`
	ExpenseID       string                 `json:"expenseId,omitempty"`
	Error           string                 `json:"error,omitempty"`
}

type SubscriptionPeriodPage struct {
	Periods    []SubscriptionPeriod `json:"periods"`
	NextCursor string               `json:"nextCursor,omitempty"`
}

// maxBillingDatesPerWindow bounds how many billing dates one query may
// materialise. It applies to the requested window rather than to the whole
// schedule, so an old subscription stays as cheap to query as a new one.
const maxBillingDatesPerWindow = 12000

// billingIndexAt returns the first schedule index whose billing date is not
// before `from`. Billing dates increase monotonically with the index, so this
// binary-searches for the window instead of walking every period since
// StartsOn: an hourly subscription older than about a year and a half used to
// exhaust the iteration cap before it ever reached the requested month and
// then reported no billing dates at all, silently dropping the subscription
// from the dashboard.
func billingIndexAt(start time.Time, cycle domain.BillingCycle, interval int, from time.Time) (int, error) {
	if !start.Before(from) {
		return 0, nil
	}
	low, high := 0, 1
	for {
		value, err := domain.BillingDateWithInterval(start, cycle, interval, high)
		if err != nil {
			return 0, err
		}
		if !value.Before(from) {
			break
		}
		if high > 1<<40 {
			return 0, domain.ErrInvalid
		}
		low, high = high, high*2
	}
	for low < high {
		mid := low + (high-low)/2
		value, err := domain.BillingDateWithInterval(start, cycle, interval, mid)
		if err != nil {
			return 0, err
		}
		if value.Before(from) {
			low = mid + 1
		} else {
			high = mid
		}
	}
	return low, nil
}

func billingDatesBetween(start time.Time, cycle domain.BillingCycle, interval int, from, to time.Time) ([]time.Time, error) {
	if !from.Before(to) {
		return nil, nil
	}
	first, err := billingIndexAt(start, cycle, interval, from)
	if err != nil {
		return nil, err
	}
	dates := make([]time.Time, 0)
	for count := 0; count < maxBillingDatesPerWindow; count++ {
		value, err := domain.BillingDateWithInterval(start, cycle, interval, first+count)
		if err != nil {
			return nil, err
		}
		if !value.Before(to) {
			break
		}
		dates = append(dates, value)
	}
	return dates, nil
}

func subscriptionOccurrenceAt(subscription domain.Subscription, billingAt time.Time) (domain.SubscriptionOccurrence, bool) {
	for _, occurrence := range subscription.Occurrences {
		if occurrence.BillingAt.Equal(billingAt) {
			return occurrence, true
		}
	}
	return domain.SubscriptionOccurrence{}, false
}

func subscriptionHasPostedOccurrence(subscription domain.Subscription, billingAt time.Time) bool {
	occurrence, ok := subscriptionOccurrenceAt(subscription, billingAt)
	return ok && occurrence.ExpenseID != ""
}

func subscriptionExpenseOccurrence(subscription domain.Subscription, billingAt time.Time) domain.Expense {
	result := domain.Expense{GroupID: subscription.GroupID, OwnerID: subscription.OwnerID, SubscriptionID: subscription.ID, Title: subscription.Name, Category: subscription.Category, CategoryID: subscription.CategoryID, AmountMinor: subscription.AmountMinor, Currency: subscription.Currency, BaseCurrency: subscription.BaseCurrency, BaseAmountMinor: subscription.BaseAmountMinor, ExchangeRate: subscription.ExchangeRate, RateScaled: subscription.RateScaled, ExchangeRateDate: subscription.ExchangeRateDate, RateMode: subscription.RateMode, PaidBy: subscription.PaidBy, IncurredOn: billingAt, Notes: subscription.Notes, SplitMode: subscription.SplitMode, Splits: append([]*domain.ExpenseSplit(nil), subscription.Splits...)}
	revision, ok := subscriptionRevisionAt(subscription.Revisions, billingAt)
	if !ok {
		// No revision has ever claimed this date — it predates every
		// revision's own range, including the subscription's own
		// creation-time one (e.g. a period between a backdated StartsOn and
		// the first NextBilling). subscription.* above represents "what
		// NextBilling currently costs", which a later historical edit can
		// legitimately have changed to something quite different from this
		// date's true original price; the earliest revision ever recorded
		// — the original, unedited settings — is the honest fallback, not
		// today's live price.
		revision, ok = earliestCreatedRevision(subscription.Revisions)
	}
	if ok {
		result.Title = revision.Name
		result.Category = revision.Category
		result.CategoryID = revision.CategoryID
		result.AmountMinor = revision.AmountMinor
		result.Currency = revision.Currency
		result.BaseCurrency = revision.BaseCurrency
		result.BaseAmountMinor = revision.BaseAmountMinor
		result.ExchangeRate = revision.ExchangeRate
		result.RateScaled = revision.RateScaled
		result.ExchangeRateDate = revision.ExchangeRateDate
		result.RateMode = revision.RateMode
		result.PaidBy = revision.PaidBy
		result.Notes = revision.Notes
		result.SplitMode = revision.SplitMode
		// A revision without splits must not discard the subscription's own,
		// otherwise the fallback below charges the payer the full amount.
		if len(revision.Splits) > 0 {
			result.Splits = append([]*domain.ExpenseSplit(nil), revision.Splits...)
		}
	}
	if len(result.Splits) == 0 {
		result.SplitMode = domain.SplitAmount
		result.Splits = []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: result.PaidBy, AmountMinor: result.AmountMinor, BaseAmountMinor: result.BaseAmountMinor}}}
	}
	return result
}

// earliestCreatedRevision returns whichever revision was saved first,
// regardless of which billing date it's effective from. That's always the
// revision created alongside the subscription itself (see
// Service.CreateSubscription), so it's the closest thing to "the original,
// unedited settings" available once later edits have moved the live
// top-level fields on.
func earliestCreatedRevision(values []domain.SubscriptionRevision) (domain.SubscriptionRevision, bool) {
	var earliest domain.SubscriptionRevision
	found := false
	for _, value := range values {
		if !found || value.CreatedAt.Before(earliest.CreatedAt) {
			earliest, found = value, true
		}
	}
	return earliest, found
}

func subscriptionExpensesBetween(subscription domain.Subscription, from, to time.Time, location *time.Location) ([]domain.Expense, error) {
	if location == nil {
		location = time.UTC
	}
	dates, err := billingDatesBetween(subscription.StartsOn.In(location), subscription.BillingCycle, subscription.BillingInterval, from, to)
	if err != nil {
		return nil, err
	}
	values := make([]domain.Expense, 0, len(dates))
	for _, date := range dates {
		if subscription.EndsOn != nil && date.After(*subscription.EndsOn) {
			break
		}
		if subscriptionHasPostedOccurrence(subscription, date) {
			continue
		}
		values = append(values, subscriptionExpenseOccurrence(subscription, date))
	}
	return values, nil
}

// subscriptionRateFor resolves the price actually in effect during the month
// being viewed: the first billing date inside that month when there is one,
// otherwise the rate standing at the month's end (for cadences that don't bill
// every month, such as yearly). It deliberately goes through
// subscriptionExpenseOccurrence, the same resolver the month's cash-flow
// figures use, so the "monthly average" cards can never disagree with the
// cash-flow cards sitting beside them.
func subscriptionRateFor(subscription domain.Subscription, monthDates []time.Time, monthEnd time.Time) domain.Expense {
	reference := monthEnd.Add(-time.Nanosecond)
	if len(monthDates) > 0 {
		reference = monthDates[0]
	}
	return subscriptionExpenseOccurrence(subscription, reference)
}

// subscriptionUserShare returns the portion of a subscription's displayAmount
// that belongs to userID's split, so the dashboard can show the viewer's own
// monthly subscription commitment alongside the group's total. Splits are
// passed in rather than read off the subscription so callers can supply the
// splits of the revision governing the period in question. Personal
// subscriptions (no groupID) belong entirely to their owner.
func subscriptionUserShare(splits []*domain.ExpenseSplit, groupID, userID, scope string, displayAmount int64) int64 {
	if groupID == "" {
		return displayAmount
	}
	for _, split := range splits {
		if split.UserID == userID {
			if scope == "group" {
				return split.BaseAmountMinor
			}
			return split.AmountMinor
		}
	}
	return 0
}

func (s *Service) accountingLocation(ctx context.Context, userID, groupID string) *time.Location {
	location := time.UTC
	zone := ""
	if groupID != "" {
		if group, err := s.Stores.Groups.Get(ctx, groupID); err == nil {
			zone = group.Timezone
		}
	}
	if zone == "" {
		if user, err := s.Stores.Users.Get(ctx, userID); err == nil {
			zone = user.Timezone
		}
	}
	if zone != "" {
		if value, loadErr := time.LoadLocation(zone); loadErr == nil {
			location = value
		}
	}
	return location
}

func (s *Service) monthRange(ctx context.Context, userID, groupID, month string) (time.Time, time.Time, error) {
	location := s.accountingLocation(ctx, userID, groupID)
	if month == "" {
		month = s.Now().In(location).Format("2006-01")
	}
	start, err := time.ParseInLocation("2006-01", month, location)
	if err != nil {
		return time.Time{}, time.Time{}, domain.ErrInvalid
	}
	return start, start.AddDate(0, 1, 0), nil
}

func (s *Service) WorkspaceDashboard(ctx context.Context, userID string, query DashboardQuery) (domain.DashboardSummary, error) {
	if query.Scope == "" {
		query.Scope = "personal"
	}
	if query.Scope != "personal" && query.Scope != "group" && query.Scope != "all" {
		return domain.DashboardSummary{}, domain.ErrInvalid
	}
	rangeGroup := ""
	if query.Scope == "group" {
		rangeGroup = query.GroupID
	}
	start, end, err := s.monthRange(ctx, userID, rangeGroup, query.Month)
	if err != nil {
		return domain.DashboardSummary{}, err
	}
	balanceEnd := end
	if !query.BalanceAsOf.IsZero() && query.BalanceAsOf.Before(balanceEnd) {
		balanceEnd = query.BalanceAsOf
	}
	result := domain.DashboardSummary{Month: start.Format("2006-01")}
	var expenses []domain.Expense
	var subscriptions []domain.Subscription
	var incomes []domain.Income
	groupTimezone := map[string]string{}
	// Every load below walks all pages: a single 100-row page silently
	// truncated the inputs to the month's totals and, worse, to
	// domain.MemberBalances, so any group past 100 expenses reported wrong
	// amounts owed.
	loadGroup := func(groupID string) error {
		groupExpenses, loadErr := listAllExpenses(ctx, s, userID, groupID)
		if loadErr != nil {
			return loadErr
		}
		groupSubscriptions, loadErr := listAllSubscriptions(ctx, s, userID, groupID)
		if loadErr != nil {
			return loadErr
		}
		groupIncomes, loadErr := listAllGroupIncomes(ctx, s, userID, groupID)
		if loadErr != nil {
			return loadErr
		}
		group, loadErr := s.Stores.Groups.Get(ctx, groupID)
		if loadErr != nil {
			return loadErr
		}
		groupTimezone[groupID] = group.Timezone
		if query.Scope == "group" {
			for _, income := range groupIncomes {
				if income.BaseCurrency != group.Currency {
					result.IncomeCurrencyRepairIDs = append(result.IncomeCurrencyRepairIDs, income.ID)
				}
			}
		}
		expenses = append(expenses, groupExpenses...)
		subscriptions = append(subscriptions, groupSubscriptions...)
		incomes = append(incomes, groupIncomes...)
		return nil
	}
	switch query.Scope {
	case "personal":
		expenses, err = listAllPersonalExpenses(ctx, s, userID)
		if err != nil {
			return result, err
		}
		subscriptions, err = listAllPersonalSubscriptions(ctx, s, userID)
		if err != nil {
			return result, err
		}
		incomes, err = listAllPersonalIncomes(ctx, s, userID)
		if err != nil {
			return result, err
		}
	case "group":
		if query.GroupID == "" {
			return result, domain.ErrInvalid
		}
		if err = loadGroup(query.GroupID); err != nil {
			return result, err
		}
	case "all":
		groups, loadErr := listAllGroups(ctx, s, userID)
		if loadErr != nil {
			return result, loadErr
		}
		for _, group := range groups {
			if err = loadGroup(group.ID); err != nil {
				return result, err
			}
		}
	}
	buckets := map[domain.Currency]*domain.CurrencyDashboard{}
	bucket := func(currency domain.Currency) *domain.CurrencyDashboard {
		if currency == "" {
			currency = domain.CurrencyTWD
		}
		if buckets[currency] == nil {
			buckets[currency] = &domain.CurrencyDashboard{Currency: currency}
		}
		return buckets[currency]
	}
	recordRange := func(groupID string) (time.Time, time.Time) {
		if groupID == "" || query.Scope == "group" {
			return start, end
		}
		zone := groupTimezone[groupID]
		if zone == "" {
			if group, groupErr := s.Stores.Groups.Get(ctx, groupID); groupErr == nil {
				zone = group.Timezone
				groupTimezone[groupID] = zone
			}
		}
		location := time.UTC
		if value, loadErr := time.LoadLocation(zone); loadErr == nil {
			location = value
		}
		value, _ := time.ParseInLocation("2006-01", start.Format("2006-01"), location)
		return value, value.AddDate(0, 1, 0)
	}
	consumeExpense := func(expense domain.Expense) {
		recordStart, recordEnd := recordRange(expense.GroupID)
		if expense.IncurredOn.Before(recordStart) || !expense.IncurredOn.Before(recordEnd) {
			return
		}
		displayCurrency, displayAmount := expense.Currency, expense.AmountMinor
		if query.Scope == "group" {
			displayCurrency, displayAmount = expense.BaseCurrency, expense.BaseAmountMinor
		}
		item := bucket(displayCurrency)
		share := int64(0)
		for _, split := range expense.Splits {
			if split.UserID == userID {
				share = split.AmountMinor
				if query.Scope == "group" {
					share = split.BaseAmountMinor
				}
				break
			}
		}
		if expense.GroupID == "" {
			share = displayAmount
		}
		if query.Scope == "group" {
			item.CashOutflowMinor += displayAmount
		} else if expense.PaidBy == userID {
			item.CashOutflowMinor += displayAmount
		}
		item.PersonalShareMinor += share
		if expense.PaidBy == userID && displayAmount > share {
			item.ReimbursableMinor += displayAmount - share
		}
		result.MonthExpenseMinor += displayAmount
	}
	for _, expense := range expenses {
		consumeExpense(expense)
	}
	for _, income := range incomes {
		if query.Scope == "group" && len(result.IncomeCurrencyRepairIDs) > 0 {
			// Do not publish partially converted income totals as complete totals.
			continue
		}
		recordStart, recordEnd := recordRange(income.GroupID)
		if income.ReceivedOn.Before(recordStart) || !income.ReceivedOn.Before(recordEnd) {
			continue
		}
		displayCurrency, displayAmount := income.Currency, income.AmountMinor
		if query.Scope == "group" {
			displayCurrency, displayAmount = income.BaseCurrency, income.BaseAmountMinor
		}
		share, received := domain.IncomeAmounts(income, userID, query.Scope == "group")
		item := bucket(displayCurrency)
		item.BeneficialIncomeMinor += share
		item.ReceivedIncomeMinor += received
		result.MonthReceivedIncomeMinor += received
		if query.Scope == "group" {
			item.CashInflowMinor += displayAmount
			result.MonthIncomeMinor += displayAmount
		} else {
			item.CashInflowMinor += received
			result.MonthIncomeMinor += share
		}
	}
	now := s.Now()
	monthSubscriptionExpenses := make([]domain.Expense, 0)
	historicalSubscriptionExpenses := make([]domain.Expense, 0)
	for _, subscription := range subscriptions {
		lifecycle := domain.SubscriptionLifecycle(subscription, now)
		if lifecycle != "active" && lifecycle != "ending" {
			continue
		}
		recordStart, recordEnd := recordRange(subscription.GroupID)
		location := s.accountingLocation(ctx, userID, subscription.GroupID)
		dates, _ := billingDatesBetween(subscription.StartsOn.In(location), subscription.BillingCycle, subscription.BillingInterval, recordStart, recordEnd)
		// Price the monthly figures off the revision governing the month being
		// viewed, not off the subscription's current (NextBilling) settings —
		// otherwise looking at an earlier month reports today's price next to
		// that month's real cash flow.
		rate := subscriptionRateFor(subscription, dates, recordEnd)
		displayCurrency, displayAmount := rate.Currency, rate.AmountMinor
		if query.Scope == "group" {
			displayCurrency, displayAmount = rate.BaseCurrency, rate.BaseAmountMinor
		}
		item := bucket(displayCurrency)
		monthly, _ := domain.MonthlyEquivalentWithInterval(displayAmount, subscription.BillingCycle, subscription.BillingInterval)
		subscriptionShare := subscriptionUserShare(rate.Splits, subscription.GroupID, userID, query.Scope, displayAmount)
		personalMonthly, _ := domain.MonthlyEquivalentWithInterval(subscriptionShare, subscription.BillingCycle, subscription.BillingInterval)
		item.MonthlySubscriptionMinor += monthly
		item.PersonalMonthlySubscriptionMinor += personalMonthly
		item.ActiveSubscriptions++
		result.MonthlySubscriptionMinor += monthly
		result.PersonalMonthlySubscriptionMinor += personalMonthly
		result.ActiveSubscriptions++
		addedUpcoming := false
		for _, date := range dates {
			if subscription.EndsOn == nil || !date.After(*subscription.EndsOn) {
				item.ChargeCount++
				if !addedUpcoming {
					result.Upcoming = append(result.Upcoming, subscription)
					addedUpcoming = true
				}
			}
		}
		monthExpenses, err := subscriptionExpensesBetween(subscription, recordStart, recordEnd, location)
		if err != nil {
			return result, err
		}
		monthSubscriptionExpenses = append(monthSubscriptionExpenses, monthExpenses...)
		if query.Scope == "group" {
			historicalExpenses, err := subscriptionExpensesBetween(subscription, subscription.StartsOn.In(location), balanceEnd, location)
			if err != nil {
				return result, err
			}
			historicalSubscriptionExpenses = append(historicalSubscriptionExpenses, historicalExpenses...)
		}
	}
	for _, expense := range monthSubscriptionExpenses {
		consumeExpense(expense)
	}
	// Ordered here rather than relying on the load order, so the soonest
	// charge stays first no matter how the paginated list happened to sort.
	sort.SliceStable(result.Upcoming, func(i, j int) bool {
		return result.Upcoming[i].NextBilling.Before(result.Upcoming[j].NextBilling)
	})
	keys := make([]string, 0, len(buckets))
	for currency := range buckets {
		keys = append(keys, string(currency))
	}
	sort.Strings(keys)
	for _, currency := range keys {
		result.Currencies = append(result.Currencies, *buckets[domain.Currency(currency)])
	}
	if query.Scope == "group" {
		if group, groupErr := s.Stores.Groups.Get(ctx, query.GroupID); groupErr == nil {
			result.ReportingCurrency = group.Currency
		}
		allExpenses, loadErr := listAllExpenses(ctx, s, userID, query.GroupID)
		if loadErr != nil {
			return result, loadErr
		}
		balanceExpenses := append(allExpenses, historicalSubscriptionExpenses...)
		filteredExpenses := make([]domain.Expense, 0, len(balanceExpenses))
		for _, expense := range balanceExpenses {
			if expense.IncurredOn.Before(balanceEnd) {
				filteredExpenses = append(filteredExpenses, expense)
			}
		}
		allSettlements, loadErr := listAllSettlements(ctx, s, userID, query.GroupID)
		if loadErr != nil {
			return result, loadErr
		}
		allIncomes, loadErr := listAllGroupIncomes(ctx, s, userID, query.GroupID)
		if loadErr != nil {
			return result, loadErr
		}
		filteredIncomes := make([]domain.Income, 0, len(allIncomes))
		for _, income := range allIncomes {
			if income.ReceivedOn.Before(balanceEnd) {
				filteredIncomes = append(filteredIncomes, income)
			}
		}
		filteredSettlements := make([]domain.Settlement, 0, len(allSettlements))
		for _, settlement := range allSettlements {
			if settlement.SettledOn.Before(balanceEnd) {
				filteredSettlements = append(filteredSettlements, settlement)
			}
		}
		resolvedExpenses, resolvedSettlements := s.resolvePlaceholderAliases(ctx, filteredExpenses, filteredSettlements)
		if len(result.IncomeCurrencyRepairIDs) == 0 {
			result.Balances = domain.MemberBalancesWithIncomes(resolvedExpenses, filteredIncomes, resolvedSettlements)
		}
	}
	return result, nil
}

// resolvePlaceholderAliases is a legacy-data safety net, not steady-state
// behavior: CollaborationService.accept now eagerly repoints every
// expense_split/settlement reference when a placeholder "temp member" (see
// Service.CreateTempMember) is bound, so a freshly-bound placeholder never
// reaches this function at all. It exists only so a placeholder that was
// bound under the old lazy-alias design -- LinkedUserID set, but its
// historical rows never rewritten -- still folds into its linked account's
// balance instead of silently vanishing from it.
func (s *Service) resolvePlaceholderAliases(ctx context.Context, expenses []domain.Expense, settlements []domain.Settlement) ([]domain.Expense, []domain.Settlement) {
	aliases := map[string]string{}
	resolve := func(id string) string {
		if id == "" {
			return id
		}
		if linked, ok := aliases[id]; ok {
			return linked
		}
		linked := id
		if user, err := s.Stores.Users.Get(ctx, id); err == nil && user.Placeholder && user.LinkedUserID != "" {
			linked = user.LinkedUserID
		}
		aliases[id] = linked
		return linked
	}
	resolvedExpenses := make([]domain.Expense, len(expenses))
	for i, expense := range expenses {
		expense.PaidBy = resolve(expense.PaidBy)
		if len(expense.Splits) > 0 {
			splits := make([]*domain.ExpenseSplit, len(expense.Splits))
			for j, split := range expense.Splits {
				split.UserID = resolve(split.UserID)
				splits[j] = split
			}
			expense.Splits = splits
		}
		resolvedExpenses[i] = expense
	}
	resolvedSettlements := make([]domain.Settlement, len(settlements))
	for i, settlement := range settlements {
		settlement.FromUserID = resolve(settlement.FromUserID)
		settlement.ToUserID = resolve(settlement.ToUserID)
		resolvedSettlements[i] = settlement
	}
	return resolvedExpenses, resolvedSettlements
}

// includePast lists billing dates that have already gone by, so a caller with
// ledger.records.historical_write can revise a closed period. It is ignored for
// anyone without that permission rather than failing, so the picker degrades to
// upcoming dates instead of erroring.
func (s *Service) BillingDates(ctx context.Context, userID, id, cursor string, limit int, includePast bool) (BillingDatePage, error) {
	subscription, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return BillingDatePage{}, err
	}
	if subscription.GroupID == "" {
		// A personal subscription has no group permission system to gate
		// against, so its owner can always browse past dates (used by the
		// stop-subscription picker to schedule a historical stop). The
		// group branch below still requires ledger.records.historical_write.
		if subscription.OwnerID != userID {
			return BillingDatePage{}, domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, subscription.GroupID, "ledger.subscriptions.read"); err != nil {
		return BillingDatePage{}, err
	} else if includePast && s.groupPermission(ctx, userID, subscription.GroupID, "ledger.records.historical_write") != nil {
		includePast = false
	}
	location := s.accountingLocation(ctx, userID, subscription.GroupID)
	from := subscription.NextBilling.In(location)
	if includePast {
		from = subscription.StartsOn.In(location)
	}
	if cursor != "" {
		value, parseErr := time.ParseInLocation("2006-01-02", cursor, location)
		if parseErr != nil {
			return BillingDatePage{}, domain.ErrInvalid
		}
		from = value.AddDate(0, 0, 1)
	}
	dates, err := domain.BillingDatesWithInterval(subscription.StartsOn.In(location), subscription.BillingCycle, subscription.BillingInterval, from, limit)
	if err != nil {
		return BillingDatePage{}, err
	}
	result := BillingDatePage{Dates: dates}
	if len(dates) == limit {
		result.NextCursor = dates[len(dates)-1].Format("2006-01-02")
	}
	return result, nil
}

// SubscriptionPeriods walks a subscription's schedule from the start and
// reports what each period costs, which revision-scoped price changes make
// impossible to read off the subscription's current fields alone. It also
// surfaces occurrences that failed to post, which nothing else exposes to the
// user. Resolution reuses subscriptionExpenseOccurrence so these figures match
// the dashboard's, and a posted period reports its real expense so a directly
// edited charge isn't misreported as the revision's price.
func (s *Service) SubscriptionPeriods(ctx context.Context, userID, id, cursor string, limit int) (SubscriptionPeriodPage, error) {
	subscription, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return SubscriptionPeriodPage{}, err
	}
	if subscription.GroupID == "" {
		if subscription.OwnerID != userID {
			return SubscriptionPeriodPage{}, domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, subscription.GroupID, "ledger.subscriptions.read"); err != nil {
		return SubscriptionPeriodPage{}, err
	}
	if limit < 1 || limit > 100 {
		limit = 24
	}
	s.hydrateSubscription(ctx, subscription)

	location := s.accountingLocation(ctx, userID, subscription.GroupID)
	from := subscription.StartsOn.In(location)
	if cursor != "" {
		// Nanosecond precision rather than a date, so hourly cadences that
		// bill many times a day don't skip the rest of the day's periods.
		value, parseErr := time.Parse(time.RFC3339Nano, cursor)
		if parseErr != nil {
			return SubscriptionPeriodPage{}, domain.ErrInvalid
		}
		from = value.In(location).Add(time.Nanosecond)
	}
	dates, err := domain.BillingDatesWithInterval(subscription.StartsOn.In(location), subscription.BillingCycle, subscription.BillingInterval, from, limit)
	if err != nil {
		return SubscriptionPeriodPage{}, err
	}

	periods := make([]SubscriptionPeriod, 0, len(dates))
	for _, date := range dates {
		if subscription.EndsOn != nil && date.After(*subscription.EndsOn) {
			break
		}
		resolved := subscriptionExpenseOccurrence(*subscription, date)
		period := SubscriptionPeriod{
			BillingAt: date, Status: "pending",
			AmountMinor: resolved.AmountMinor, Currency: resolved.Currency,
			BaseAmountMinor: resolved.BaseAmountMinor, BaseCurrency: resolved.BaseCurrency,
			PaidBy: resolved.PaidBy, Splits: resolved.Splits,
		}
		if occurrence, ok := subscriptionOccurrenceAt(*subscription, date); ok {
			period.Status, period.ExpenseID, period.Error = occurrence.Status, occurrence.ExpenseID, occurrence.Error
			if occurrence.ExpenseID != "" {
				// Splits live in their own collection, so the expense has to be
				// hydrated before its breakdown is readable.
				if expense, expenseErr := s.Stores.Expenses.Get(ctx, occurrence.ExpenseID); expenseErr == nil && s.hydrateExpense(ctx, expense) == nil {
					period.AmountMinor, period.Currency = expense.AmountMinor, expense.Currency
					period.BaseAmountMinor, period.BaseCurrency = expense.BaseAmountMinor, expense.BaseCurrency
					period.PaidBy, period.Splits = expense.PaidBy, expense.Splits
				}
			}
		}
		periods = append(periods, period)
	}
	result := SubscriptionPeriodPage{Periods: periods}
	if len(periods) == limit {
		result.NextCursor = periods[len(periods)-1].BillingAt.Format(time.RFC3339Nano)
	}
	return result, nil
}

// maxBackfillPeriods bounds one BackfillSubscriptionPeriods call: an hourly
// subscription backdated a couple of years would otherwise generate tens of
// thousands of real expense rows in one request.
const maxBackfillPeriods = 600

// BackfillSubscriptionPeriods posts real Expense + occurrence records for
// every period between a group subscription's StartsOn and its current
// NextBilling that never posted — which is every one of them, since
// CreateSubscription always initializes NextBilling to the first date on or
// after "now" (see Service.CreateSubscription), so a backdated StartsOn used
// to migrate an existing subscription into SubFlow otherwise never gets real
// records for its past periods: they only ever appear as on-the-fly
// synthesized data in the dashboard and SubscriptionPeriods, invisible to the
// expense list and the ledger export. Reuses postOccurrenceAt so a
// backfilled period is priced and split exactly like a regularly-posted one,
// and is idempotent against periods a previous backfill (or the cron) has
// already posted. Returns the number of periods newly created.
func (s *Service) BackfillSubscriptionPeriods(ctx context.Context, userID, id string) (int, error) {
	subscription, err := s.Stores.Subscriptions.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if subscription.GroupID == "" {
		// A personal subscription has no group permission system to gate
		// against; the owner check is the full authorization, same as
		// StopSubscription/SubscriptionPeriods for personal subscriptions.
		if subscription.OwnerID != userID {
			return 0, domain.ErrForbidden
		}
	} else if err = s.groupPermission(ctx, userID, subscription.GroupID, "ledger.subscriptions.write"); err != nil {
		if auditErr := s.audit(ctx, userID, subscription.GroupID, "subscription.backfilled", "subscription", subscription.ID, "failure"); auditErr != nil {
			return 0, auditErr
		}
		return 0, err
	} else if err = s.groupPermission(ctx, userID, subscription.GroupID, "ledger.records.historical_write"); err != nil {
		if auditErr := s.audit(ctx, userID, subscription.GroupID, "subscription.backfilled", "subscription", subscription.ID, "failure"); auditErr != nil {
			return 0, auditErr
		}
		return 0, err
	}
	location := s.accountingLocation(ctx, userID, subscription.GroupID)
	startsOn := subscription.StartsOn.In(location)
	dates, err := billingDatesBetween(startsOn, subscription.BillingCycle, subscription.BillingInterval, startsOn, subscription.NextBilling)
	if err != nil {
		return 0, err
	}
	if len(dates) > maxBackfillPeriods {
		return 0, s.auditedFailureDetails(ctx, userID, subscription.GroupID, "subscription.backfilled", "subscription", subscription.ID, map[string]any{"periods": len(dates), "limit": maxBackfillPeriods}, domain.ErrInvalid)
	}
	if len(dates) == 0 {
		return 0, nil
	}
	if err = s.ensureBaseRevisionCovers(ctx, subscription, dates); err != nil {
		return 0, err
	}
	created := 0
	for _, date := range dates {
		if subscription.EndsOn != nil && date.After(*subscription.EndsOn) {
			break
		}
		ok, postErr := s.postOccurrenceAt(ctx, subscription, date, userID)
		if postErr != nil {
			return created, postErr
		}
		if ok {
			created++
		}
	}
	if err = s.audit(ctx, userID, subscription.GroupID, "subscription.backfilled", "subscription", subscription.ID, "success", encodeAuditSummary(map[string]any{"created": created, "starts_on": startsOn.Format("2006-01-02"), "through": subscription.NextBilling.Format("2006-01-02")}, nil)); err != nil {
		slog.ErrorContext(ctx, "backfill success audit could not be persisted after periods committed", "subscription_id", subscription.ID, "created", created, "audit_error", err)
		return created, err
	}
	return created, nil
}

// ensureBaseRevisionCovers makes sure every one of dates resolves to some
// revision before a backfill starts posting historical periods. A freshly
// created subscription's only revision is effective from NextBilling onward
// (see Service.CreateSubscription), so a backdated StartsOn otherwise has no
// revision covering the earlier periods a backfill needs to price —
// postOccurrenceAt would then hard-fail on them, since unlike the
// display-only fallback in subscriptionExpenseOccurrence, a real posted (or
// even a recorded-failed) occurrence cannot leave its revision relation
// empty (the schema requires it).
//
// Checking only dates[0] (StartsOn) is not enough: a narrow one_off revision
// that happens to sit exactly on StartsOn (e.g. a past correction to just
// that first period) satisfies coverage there while leaving every later
// backfill date just as uncovered as before, since a one_off only ever
// matches its own exact date. So every date is checked, and the gap-filling
// revision — one real "future"-scoped revision snapshotting the
// subscription's current settings, effective from the first date, exactly
// what the display fallback already implies to the user before backfilling
// — is only created when an actual gap is found. That avoids creating an
// unnecessary, potentially overriding revision when the existing history
// already covers the whole range gaplessly through some other combination
// of revisions.
func (s *Service) ensureBaseRevisionCovers(ctx context.Context, subscription *domain.Subscription, dates []time.Time) error {
	if len(dates) == 0 {
		return nil
	}
	revisions, err := s.Stores.Subscriptions.ListRevisions(ctx, subscription.ID)
	if err != nil {
		return err
	}
	gap := false
	for _, date := range dates {
		if _, ok := subscriptionRevisionAt(revisions, date); !ok {
			gap = true
			break
		}
	}
	if !gap {
		return nil
	}
	base := subscriptionRevision(*subscription, "future", dates[0], nil)
	return s.Stores.Subscriptions.CreateRevision(ctx, &base)
}

func (s *Service) ListSettlements(ctx context.Context, userID, groupID string, query ports.SettlementQuery) (ports.Page[domain.Settlement], error) {
	if err := s.groupPermission(ctx, userID, groupID, "ledger.settlements.read"); err != nil {
		return ports.Page[domain.Settlement]{}, err
	}
	return s.Stores.Settlements.List(ctx, groupID, query)
}
func (s *Service) CreateSettlement(ctx context.Context, userID string, value domain.Settlement) (*domain.Settlement, error) {
	if err := s.groupPermission(ctx, userID, value.GroupID, "ledger.settlements.create"); err != nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "missing_create_permission"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, err
	}
	if value.AmountMinor <= 0 || value.FromUserID == value.ToUserID || value.SettledOn.IsZero() {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "invalid_settlement"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrInvalid
	}
	if _, err := s.Stores.Memberships.GetRole(ctx, value.GroupID, value.FromUserID); err != nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "from_user_not_member"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrInvalid
	}
	if _, err := s.Stores.Memberships.GetRole(ctx, value.GroupID, value.ToUserID); err != nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "to_user_not_member"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrInvalid
	}
	group, err := s.Stores.Groups.Get(ctx, value.GroupID)
	if err != nil {
		return nil, err
	}
	// The basic create permission permits only recording a repayment made by
	// yourself. A treasurer can record on another member's behalf only with
	// the explicit management permission.
	if userID != value.FromUserID {
		if permErr := s.groupPermission(ctx, userID, value.GroupID, "ledger.settlements.manage"); permErr != nil {
			if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "payer_not_actor", "from_user_id": value.FromUserID, "to_user_id": value.ToUserID, "amount_minor": value.AmountMinor, "currency": string(group.Currency)}, nil)); auditErr != nil {
				return nil, auditErr
			}
			return nil, permErr
		}
	}
	applySettlementDefaults(&value, *group, userID)
	if value.ApprovalRequired && s.Stores.SettlementReviews == nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", "", "failure", encodeAuditSummary(map[string]any{"reason": "review_store_unavailable"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrAuditUnavailable
	}
	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if value.SuggestionVersion != "" {
			suggestions, suggestionErr := s.SettlementSuggestions(tx, userID, value.GroupID)
			if suggestionErr != nil {
				return suggestionErr
			}
			valid := false
			for _, suggestion := range suggestions {
				if suggestion.Version == value.SuggestionVersion && suggestion.FromUserID == value.FromUserID && suggestion.ToUserID == value.ToUserID && suggestion.AmountMinor == value.AmountMinor && suggestion.Currency == value.Currency {
					valid = true
					break
				}
			}
			if !valid {
				return domain.ErrConflict
			}
			value.SuggestionVersion = ""
		}
		return s.persistSettlement(tx, userID, &value)
	}); err != nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.created", "settlement", value.ID, "failure", encodeAuditSummary(map[string]any{"reason": "transaction_failed"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, err
	}
	return &value, nil
}

// applySettlementDefaults fills everything a new settlement takes from its
// group rather than from the caller.
func applySettlementDefaults(value *domain.Settlement, group domain.Group, userID string) {
	value.CreatedBy = userID
	value.Currency, value.BaseCurrency = group.Currency, group.Currency
	value.BaseAmountMinor, value.RateScaled, value.ExchangeRate, value.ExchangeRateDate = value.AmountMinor, domain.ExchangeRateScale, "1", value.SettledOn
	value.ApprovalRequired = group.SettlementApprovalEnabled
	value.Version = 1
	value.Status = "confirmed"
	if value.ApprovalRequired {
		value.Status = "pending"
	}
}

// persistSettlement stores a checked settlement, its review request when the
// group needs one, and the success audit row. The caller provides the
// transaction.
func (s *Service) persistSettlement(tx context.Context, userID string, value *domain.Settlement) error {
	if err := s.Stores.Settlements.Create(tx, value); err != nil {
		return err
	}
	if value.ApprovalRequired {
		review := domain.SettlementReview{GroupID: value.GroupID, SettlementID: value.ID, Action: "create", Proposal: *value, SubmittedBy: userID, Status: "pending", ExpectedVersion: value.Version}
		if err := s.Stores.SettlementReviews.Create(tx, &review); err != nil {
			return err
		}
		if err := s.notifySettlementReview(tx, value.ToUserID, *value, review.ID, "settlement_review_pending"); err != nil {
			return err
		}
	}
	return s.audit(tx, userID, value.GroupID, "settlement.created", "settlement", value.ID, "success", encodeAuditSummary(map[string]any{"from_user_id": value.FromUserID, "to_user_id": value.ToUserID, "amount_minor": value.AmountMinor, "currency": string(value.Currency), "settled_on": value.SettledOn.Format("2006-01-02"), "status": value.Status}, nil))
}

func (s *Service) UpdateSettlement(ctx context.Context, userID, id string, patch domain.Settlement) (*domain.Settlement, error) {
	current, err := s.Stores.Settlements.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	group, err := s.Stores.Groups.Get(ctx, current.GroupID)
	if err != nil {
		return nil, err
	}
	if permErr := s.groupPermission(ctx, userID, current.GroupID, "ledger.settlements.update"); permErr != nil {
		if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "missing_update_permission"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, permErr
	}
	// A base update permission grants changes to records the caller created.
	// Managing another member's record requires the separate elevated grant.
	if current.CreatedBy != userID {
		if permErr := s.groupPermission(ctx, userID, current.GroupID, "ledger.settlements.manage"); permErr != nil {
			if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "forbidden", "from_user_id": current.FromUserID, "to_user_id": current.ToUserID, "amount_minor": current.AmountMinor}, nil)); auditErr != nil {
				return nil, auditErr
			}
			return nil, domain.ErrForbidden
		}
	}
	invalid := func(reason string) (*domain.Settlement, error) {
		if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": reason, "from_user_id": patch.FromUserID, "to_user_id": patch.ToUserID, "amount_minor": patch.AmountMinor}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrInvalid
	}
	if patch.AmountMinor <= 0 {
		return invalid("invalid_amount")
	}
	if patch.FromUserID == patch.ToUserID || patch.SettledOn.IsZero() {
		return invalid("invalid_settlement")
	}
	if _, err = s.Stores.Memberships.GetRole(ctx, current.GroupID, patch.FromUserID); err != nil {
		return invalid("from_user_not_member")
	}
	if _, err = s.Stores.Memberships.GetRole(ctx, current.GroupID, patch.ToUserID); err != nil {
		return invalid("to_user_not_member")
	}
	value := *current
	if current.ApprovalRequired && current.Status != "confirmed" {
		if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "settlement_not_confirmed"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrConflict
	}
	if current.ApprovalRequired && (patch.FromUserID != current.FromUserID || patch.ToUserID != current.ToUserID) {
		if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "participants_require_void_and_recreate"}, nil)); auditErr != nil {
			return nil, auditErr
		}
		return nil, domain.ErrConflict
	}
	value.FromUserID, value.ToUserID = patch.FromUserID, patch.ToUserID
	value.AmountMinor = patch.AmountMinor
	value.SettledOn = patch.SettledOn
	value.Notes = patch.Notes
	// Settlements always post at rate 1 in the group's own currency (see
	// CreateSettlement) -- an edit never touches currency/rate fields even if
	// the caller sent some, so it can't drift from that invariant.
	value.Currency, value.BaseCurrency = group.Currency, group.Currency
	value.BaseAmountMinor, value.RateScaled, value.ExchangeRate, value.ExchangeRateDate = value.AmountMinor, domain.ExchangeRateScale, "1", value.SettledOn
	if current.ApprovalRequired {
		if s.Stores.SettlementReviews == nil {
			return nil, domain.ErrAuditUnavailable
		}
		if _, pendingErr := s.Stores.SettlementReviews.FindPending(ctx, id); pendingErr == nil {
			if auditErr := s.audit(ctx, userID, current.GroupID, "settlement.updated", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "review_already_pending"}, nil)); auditErr != nil {
				return nil, auditErr
			}
			return nil, domain.ErrConflict
		} else if pendingErr != domain.ErrNotFound {
			return nil, pendingErr
		}
		review := domain.SettlementReview{GroupID: current.GroupID, SettlementID: id, Action: "change", Proposal: value, SubmittedBy: userID, Status: "pending", ExpectedVersion: current.Version}
		if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
			if createErr := s.Stores.SettlementReviews.Create(tx, &review); createErr != nil {
				return createErr
			}
			if notifyErr := s.notifySettlementReview(tx, current.ToUserID, value, review.ID, "settlement_review_pending"); notifyErr != nil {
				return notifyErr
			}
			return s.audit(tx, userID, current.GroupID, "settlement.change_requested", "settlement", id, "success", encodeAuditSummary(map[string]any{"amount_minor": value.AmountMinor, "settled_on": value.SettledOn.Format("2006-01-02")}, nil))
		}); err != nil {
			return nil, err
		}
		return current, nil
	}
	value.Version = current.Version + 1

	var changes changeSet
	changes.addString("from_user_id", current.FromUserID, value.FromUserID)
	changes.addString("to_user_id", current.ToUserID, value.ToUserID)
	changes.addInt64("amount_minor", current.AmountMinor, value.AmountMinor)
	changes.addString("settled_on", current.SettledOn.Format("2006-01-02"), value.SettledOn.Format("2006-01-02"))
	changes.addBool("notes_changed", false, current.Notes != value.Notes)

	if err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Settlements.Update(tx, &value); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, current.GroupID, "settlement.updated", "settlement", id, "success", encodeAuditSummary(nil, changes))
	}); err != nil {
		return nil, err
	}
	return &value, nil
}
func (s *Service) DeleteSettlement(ctx context.Context, userID, id string) error {
	value, err := s.Stores.Settlements.Get(ctx, id)
	if err != nil {
		return err
	}
	if _, err = s.Stores.Groups.Get(ctx, value.GroupID); err != nil {
		return err
	}
	if permErr := s.groupPermission(ctx, userID, value.GroupID, "ledger.settlements.delete"); permErr != nil {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.deleted", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "missing_delete_permission"}, nil)); auditErr != nil {
			return auditErr
		}
		return permErr
	}
	if value.CreatedBy != userID {
		if permErr := s.groupPermission(ctx, userID, value.GroupID, "ledger.settlements.manage"); permErr != nil {
			if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.deleted", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "not_creator", "from_user_id": value.FromUserID, "to_user_id": value.ToUserID, "amount_minor": value.AmountMinor, "currency": string(value.Currency)}, nil)); auditErr != nil {
				return auditErr
			}
			return permErr
		}
	}
	if value.ApprovalRequired {
		if auditErr := s.audit(ctx, userID, value.GroupID, "settlement.deleted", "settlement", id, "failure", encodeAuditSummary(map[string]any{"reason": "approval_workflow_required"}, nil)); auditErr != nil {
			return auditErr
		}
		return domain.ErrConflict
	}
	items, err := s.Stores.Attachments.List(ctx, "settlement", id, time.Time{})
	if err != nil {
		return err
	}
	if len(items) > 0 {
		if permErr := s.groupPermission(ctx, userID, value.GroupID, "ledger.attachments.read"); permErr != nil {
			return permErr
		}
		if permErr := s.groupPermission(ctx, userID, value.GroupID, "ledger.attachments.delete"); permErr != nil {
			return permErr
		}
	}
	return s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Attachments.DeleteTarget(tx, "settlement", id); deleteErr != nil {
			return deleteErr
		}
		if deleteErr := s.Stores.Settlements.Delete(tx, id); deleteErr != nil {
			return deleteErr
		}
		return s.audit(tx, userID, value.GroupID, "settlement.deleted", "settlement", id, "success", encodeAuditSummary(map[string]any{"from_user_id": value.FromUserID, "to_user_id": value.ToUserID, "amount_minor": value.AmountMinor, "currency": string(value.Currency)}, nil))
	})
}
