package adapters

import (
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
	"subflow/internal/auditflood"
	"subflow/internal/ports"
)

type Stores struct {
	Groups             ports.GroupRepository
	Memberships        ports.MembershipRepository
	Invitations        ports.InvitationRepository
	OwnershipTransfers ports.OwnershipTransferRepository
	MemberTransfers    ports.MemberTransferRepository
	Notifications      ports.NotificationRepository
	NotificationEmails ports.NotificationEmailRepository
	Subscriptions      ports.SubscriptionRepository
	Expenses           ports.ExpenseRepository
	Incomes            ports.IncomeRepository
	RecurringIncomes   ports.RecurringIncomeRepository
	Settlements        ports.SettlementRepository
	SettlementReviews  ports.SettlementReviewRepository
	Attachments        ports.AttachmentRepository
	Categories         ports.CategoryRepository
	ExchangeRates      ports.ExchangeRateRepository
	Roles              ports.RoleRepository
	Audits             ports.AuditRepository
	Shares             ports.ShareRepository
	Contacts           ports.ContactRepository
	ImportRecords      ports.ImportRecordRepository
	Chat               ports.ChatRepository
	Users              ports.UserDirectory
	Settings           ports.SystemSettingsRepository
	Transactions       ports.TransactionManager
	// AnonymousAudits limits actor-less audit rows from unauthenticated
	// requests. Nil means no limit.
	AnonymousAudits *auditflood.Limiter
}

const anonymousAuditLimiterKey = "subflow.anonymousAuditLimiter"

// Anonymous audit rows are capped per client IP and window. One app shares
// one limiter, since a Stores value is rebuilt for many single requests.
const (
	anonymousAuditLimit  = 30
	anonymousAuditWindow = time.Minute
)

func New(driver string, app core.App) (Stores, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "pocketbase":
		s := pbadapter.NewStores(app)
		return Stores{Groups: s.Groups, Memberships: s.Memberships, Invitations: s.Invitations, OwnershipTransfers: s.OwnershipTransfers, MemberTransfers: s.MemberTransfers, Notifications: s.Notifications, NotificationEmails: s.NotificationEmails, Subscriptions: s.Subscriptions, Expenses: s.Expenses, Incomes: s.Incomes, RecurringIncomes: s.RecurringIncomes, Settlements: s.Settlements, SettlementReviews: s.SettlementReviews, Attachments: s.Attachments, Categories: s.Categories, ExchangeRates: s.ExchangeRates, Roles: s.Roles, Audits: s.Audits, Shares: s.Shares, Contacts: s.Contacts, ImportRecords: s.ImportRecords, Chat: s.Chat, Users: s.Users, Settings: s.Settings, Transactions: s.Transactions, AnonymousAudits: anonymousAuditLimiter(app)}, nil
	case "postgres", "mysql":
		return Stores{}, fmt.Errorf("database adapter %q is not implemented", driver)
	default:
		return Stores{}, fmt.Errorf("unsupported database adapter %q", driver)
	}
}

func anonymousAuditLimiter(app core.App) *auditflood.Limiter {
	if app == nil {
		return nil
	}
	limiter, _ := app.Store().GetOrSet(anonymousAuditLimiterKey, func() any {
		return auditflood.New(anonymousAuditLimit, anonymousAuditWindow)
	}).(*auditflood.Limiter)
	return limiter
}
