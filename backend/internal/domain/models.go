package domain

import "time"

type Currency string

const ExchangeRateScale int64 = 100000000

const (
	CurrencyTWD Currency = "TWD"
	CurrencyUSD Currency = "USD"
	CurrencyJPY Currency = "JPY"
	CurrencyEUR Currency = "EUR"
)

type NotificationPreferences struct {
	UserID          string `json:"userId,omitempty"`
	TasksToast      bool   `json:"tasksToast"`
	TasksEmail      bool   `json:"tasksEmail"`
	ExceptionsToast bool   `json:"exceptionsToast"`
	ExceptionsEmail bool   `json:"exceptionsEmail"`
	SecurityToast   bool   `json:"securityToast"`
	SecurityEmail   bool   `json:"securityEmail"`
}

type NotificationEmailJob struct {
	ID             string     `json:"id"`
	NotificationID string     `json:"notificationId"`
	UserID         string     `json:"userId"`
	RecipientEmail string     `json:"-"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"nextAttemptAt,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

const (
	NotificationEmailQueued    = "queued"
	NotificationEmailSending   = "sending"
	NotificationEmailSent      = "sent"
	NotificationEmailFailed    = "failed"
	NotificationEmailCancelled = "cancelled"
)

func DefaultNotificationPreferences(userID string) NotificationPreferences {
	return NotificationPreferences{UserID: userID, TasksToast: true, TasksEmail: true, ExceptionsToast: true, ExceptionsEmail: true, SecurityToast: true, SecurityEmail: true}
}

type MemberRole string

const (
	RoleOwner  MemberRole = "owner"
	RoleMember MemberRole = "member"
)

type InvitationStatus string

const (
	InvitationPending        InvitationStatus = "pending"
	InvitationDeliveryFailed InvitationStatus = "delivery_failed"
	InvitationAccepted       InvitationStatus = "accepted"
	InvitationRevoked        InvitationStatus = "revoked"
	InvitationExpired        InvitationStatus = "expired"
	InvitationDeclined       InvitationStatus = "declined"
)

type SubscriptionStatus string

const (
	SubscriptionActive    SubscriptionStatus = "active"
	SubscriptionPaused    SubscriptionStatus = "paused"
	SubscriptionCancelled SubscriptionStatus = "cancelled"
)

type BillingCycle string

const (
	BillingDaily       BillingCycle = "daily"
	BillingEveryNDays  BillingCycle = "every_n_days"
	BillingWeekly      BillingCycle = "weekly"
	BillingEveryNWeeks BillingCycle = "every_n_weeks"
	BillingEveryNHours BillingCycle = "every_n_hours"
	BillingMonthly     BillingCycle = "monthly"
	BillingQuarterly   BillingCycle = "quarterly"
	BillingYearly      BillingCycle = "yearly"
)

type SplitMode string

const (
	SplitEqual      SplitMode = "equal"
	SplitAmount     SplitMode = "amount"
	SplitPercentage SplitMode = "percentage"
	SplitShares     SplitMode = "shares"
)

type RateMode string

const (
	RateAutomatic RateMode = "automatic"
	RateManual    RateMode = "manual"
)

type Category struct {
	ID               string    `json:"id"`
	Kind             string    `json:"kind"`
	IncomeCategoryID string    `json:"-"`
	Scope            string    `json:"scope"`
	OwnerID          string    `json:"ownerId,omitempty"`
	GroupID          string    `json:"groupId,omitempty"`
	SystemKey        string    `json:"systemKey,omitempty"`
	CustomName       string    `json:"customName,omitempty"`
	IconKey          string    `json:"iconKey,omitempty"`
	CreatedBy        string    `json:"createdBy,omitempty"`
	Archived         bool      `json:"archived"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type CurrencyInfo struct {
	Code   Currency `json:"code"`
	Digits int      `json:"digits"`
}

type ExchangeRate struct {
	ID            string    `json:"id,omitempty"`
	BaseCurrency  Currency  `json:"baseCurrency"`
	QuoteCurrency Currency  `json:"quoteCurrency"`
	RateScaled    int64     `json:"-"`
	Rate          string    `json:"rate"`
	EffectiveDate time.Time `json:"effectiveDate"`
	Provider      string    `json:"provider"`
	FetchedAt     time.Time `json:"fetchedAt"`
	Stale         bool      `json:"stale,omitempty"`
}

type User struct {
	ID              string   `json:"id"`
	Email           string   `json:"email"`
	Name            string   `json:"name"`
	Avatar          string   `json:"avatar,omitempty"`
	Timezone        string   `json:"timezone"`
	DefaultCurrency Currency `json:"defaultCurrency"`
	SystemRoleID    string   `json:"systemRoleId,omitempty"`
	// Locale is the stored email-language preference; empty means none.
	Locale string `json:"locale,omitempty"`
	// Placeholder marks a login-incapable stand-in identity created for a
	// group member who hasn't joined yet (see Service.CreateTempMember).
	Placeholder bool `json:"placeholder,omitempty"`
	// LinkedUserID is set once a placeholder has been bound to a real
	// account (see CollaborationService.accept), which eagerly repoints every
	// historical expense_split/subscription/settlement reference to the real
	// account and deletes the placeholder row (see Service.repointUserReferences).
	// A placeholder found with this set is legacy data from before that
	// rewrite existed; Service.resolvePlaceholderAliases exists only to keep
	// such pre-existing rows readable, not as steady-state behavior.
	LinkedUserID string `json:"linkedUserId,omitempty"`
}

// Contact is a private address-book entry owned by one user. Contacts may
// refer to people who have not registered yet; share access validation still
// requires an existing SubFlow account.
type Contact struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LinkedProvider is an OAuth2 provider linked to a user's account (see
// Service.ListLinkedProviders / UnlinkProvider), letting them sign in with
// that provider directly instead of email/password.
type LinkedProvider struct {
	Provider string    `json:"provider"`
	Created  time.Time `json:"created"`
}

// Flow identifiers for CaptchaFlowSettings/Service.VerifyCaptcha. OIDC login
// is deliberately not one of these -- the OAuth provider already handles its
// own bot defense, so SubFlow never gates it with a captcha of its own.
const (
	CaptchaFlowRegister      = "register"
	CaptchaFlowPasswordReset = "passwordReset"
	CaptchaFlowOTPRequest    = "otpRequest"
	CaptchaFlowLogin         = "login"
)

// CaptchaFlowConfig controls one authentication flow's captcha gate
// independently: whether it's gated at all, when the widget mounts and
// starts solving (Trigger: "load" as soon as the form appears, or "submit"
// only once the user clicks through), and whether it solves silently
// (Mode: "invisible") or requires visible interaction ("interactive"),
// wherever the configured CaptchaProvider supports both.
type CaptchaFlowConfig struct {
	Enabled bool   `json:"enabled"`
	Trigger string `json:"trigger"` // "load" | "submit"
	Mode    string `json:"mode"`    // "invisible" | "interactive"
}

// CaptchaFlowSettings holds one CaptchaFlowConfig per gate-able flow. All
// flows share the single global CaptchaProvider/credentials on
// SystemSettings -- only whether/when/how each flow applies that provider is
// per-flow.
type CaptchaFlowSettings struct {
	Register      CaptchaFlowConfig `json:"register"`
	PasswordReset CaptchaFlowConfig `json:"passwordReset"`
	OTPRequest    CaptchaFlowConfig `json:"otpRequest"`
	Login         CaptchaFlowConfig `json:"login"`
}

// For looks up the config for a flow identifier (one of the CaptchaFlow*
// constants). An unrecognized flow returns a disabled config, so an unknown
// or mistyped flow name fails safe (never gates) rather than failing open.
func (s CaptchaFlowSettings) For(flow string) CaptchaFlowConfig {
	switch flow {
	case CaptchaFlowRegister:
		return s.Register
	case CaptchaFlowPasswordReset:
		return s.PasswordReset
	case CaptchaFlowOTPRequest:
		return s.OTPRequest
	case CaptchaFlowLogin:
		return s.Login
	default:
		return CaptchaFlowConfig{}
	}
}

// SystemSettings is the single installation-wide configuration record. It is
// intentionally separate from a user profile so the initial setup can be
// completed exactly once.
type SystemSettings struct {
	Initialized               bool                               `json:"initialized"`
	SiteName                  string                             `json:"siteName"`
	DefaultTimezone           string                             `json:"defaultTimezone"`
	DefaultCurrency           Currency                           `json:"defaultCurrency"`
	AllowRegistration         bool                               `json:"allowRegistration"` // legacy response compatibility
	AllowPasswordRegistration bool                               `json:"allowPasswordRegistration"`
	AllowPasswordReset        bool                               `json:"allowPasswordReset"`
	AllowOIDCRegistration     bool                               `json:"allowOidcRegistration"`
	CaptchaProvider           string                             `json:"captchaProvider,omitempty"`
	CaptchaEnabled            bool                               `json:"captchaEnabled"`
	CaptchaProviders          map[string]CaptchaProviderSettings `json:"captchaProviders,omitempty"`
	CaptchaSiteKey            string                             `json:"captchaSiteKey,omitempty"`
	CaptchaChallengeURL       string                             `json:"captchaChallengeUrl,omitempty"`
	CaptchaVerifyURL          string                             `json:"captchaVerifyUrl,omitempty"`
	CaptchaSecret             string                             `json:"captchaSecret,omitempty"`
	CaptchaConfigured         bool                               `json:"captchaConfigured"`
	CaptchaFlows              CaptchaFlowSettings                `json:"captchaFlows"`
	CaptchaSecretCiphertext   string                             `json:"-"`
	AttachmentDefaultMaxSize  int64                              `json:"attachmentDefaultMaxSize"`
	AttachmentDefaultMaxCount int                                `json:"attachmentDefaultMaxCount"`
	AttachmentLimitMaxSize    int64                              `json:"attachmentLimitMaxSize"`
	AttachmentLimitMaxCount   int                                `json:"attachmentLimitMaxCount"`
	SetupTokenHash            string                             `json:"-"`
	SetupTokenIssued          bool                               `json:"-"`
}

// CaptchaProviderSettings stores one provider's configuration. Secrets are
// accepted on writes but never returned by settings reads.
type CaptchaProviderSettings struct {
	SiteKey      string `json:"siteKey,omitempty"`
	ChallengeURL string `json:"challengeUrl,omitempty"`
	VerifyURL    string `json:"verifyUrl,omitempty"`
	Secret       string `json:"secret,omitempty"`
	Configured   bool   `json:"configured"`
	Clear        bool   `json:"clear,omitempty"`
}

type SetupInput struct {
	AdminName                 string   `json:"adminName"`
	Email                     string   `json:"email"`
	Password                  string   `json:"password"`
	SiteName                  string   `json:"siteName"`
	DefaultTimezone           string   `json:"defaultTimezone"`
	DefaultCurrency           Currency `json:"defaultCurrency"`
	AllowRegistration         bool     `json:"allowRegistration"`
	AllowPasswordRegistration bool     `json:"allowPasswordRegistration"`
	AllowOIDCRegistration     bool     `json:"allowOidcRegistration"`
	CaptchaToken              string   `json:"captchaToken"`
	Token                     string   `json:"token"`
}

type Role struct {
	ID          string    `json:"id"`
	Scope       string    `json:"scope"`
	GroupID     string    `json:"groupId,omitempty"`
	Name        string    `json:"name"`
	Category    string    `json:"category,omitempty"`
	Key         string    `json:"key"`
	Permissions []string  `json:"permissions"`
	Protected   bool      `json:"protected"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type AuditLog struct {
	ID            string    `json:"id"`
	SourceEventID string    `json:"-"`
	ActorID       string    `json:"actorId,omitempty"`
	ActorName     string    `json:"actorName,omitempty"`
	GroupID       string    `json:"groupId,omitempty"`
	Scope         string    `json:"scope"`
	Action        string    `json:"action"`
	Resource      string    `json:"resource"`
	ResourceID    string    `json:"resourceId,omitempty"`
	Outcome       string    `json:"outcome"`
	Summary       string    `json:"summary,omitempty"`
	IP            string    `json:"ip,omitempty"`
	UserAgent     string    `json:"userAgent,omitempty"`
	Hash          string    `json:"hash"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Share exposes a deliberately limited, read-only projection of either a
// personal ledger or a group ledger. TokenHash and PasswordHash are never
// returned by management APIs.
type Share struct {
	ID                  string        `json:"id"`
	GroupID             string        `json:"groupId,omitempty"`
	OwnerID             string        `json:"ownerId,omitempty"`
	Name                string        `json:"name"`
	TokenHash           string        `json:"-"`
	TokenCiphertext     string        `json:"-"`
	URL                 string        `json:"url,omitempty"`
	AccessMode          string        `json:"accessMode"`
	PasswordHash        string        `json:"-"`
	Enabled             bool          `json:"enabled"`
	ExpiresAt           time.Time     `json:"expiresAt,omitempty"`
	RangeMode           string        `json:"rangeMode"`
	RollingDays         int           `json:"rollingDays,omitempty"`
	StartsOn            time.Time     `json:"startsOn,omitempty"`
	EndsOn              time.Time     `json:"endsOn,omitempty"`
	ShowSummary         bool          `json:"showSummary"`
	ShowIncomes         bool          `json:"showIncomes"`
	ShowRecurringIncome bool          `json:"showRecurringIncome"`
	ShowPendingIncome   bool          `json:"showPendingIncome"`
	ShowExpenses        bool          `json:"showExpenses"`
	ShowSubscriptions   bool          `json:"showSubscriptions"`
	ShowSettlements     bool          `json:"showSettlements"`
	ShowIdentities      bool          `json:"showIdentities"`
	ShowNotes           bool          `json:"showNotes"`
	ShowAttachments     bool          `json:"showAttachments"`
	AttachmentOwnerID   string        `json:"-"`
	AccessVersion       int           `json:"-"`
	Viewers             []ShareViewer `json:"viewers,omitempty"`
	CreatedAt           time.Time     `json:"createdAt"`
	UpdatedAt           time.Time     `json:"updatedAt"`
}

type ShareViewer struct {
	ID      string `json:"id,omitempty"`
	ShareID string `json:"shareId,omitempty"`
	UserID  string `json:"userId"`
	Email   string `json:"email,omitempty"`
	Name    string `json:"name,omitempty"`
}

// SharePage is the public, redacted response shape. It intentionally uses
// maps for ledger rows so no internal IDs or fields leak by accident.
type SharePage struct {
	Name          string           `json:"name"`
	Currency      Currency         `json:"currency"`
	RangeLabel    string           `json:"rangeLabel"`
	ShowSummary   bool             `json:"showSummary"`
	Summary       map[string]any   `json:"summary,omitempty"`
	Records       []map[string]any `json:"records,omitempty"`
	Incomes       []map[string]any `json:"incomes,omitempty"`
	RecordCounts  map[string]int   `json:"recordCounts,omitempty"`
	Expenses      []map[string]any `json:"expenses,omitempty"`
	Subscriptions []map[string]any `json:"subscriptions,omitempty"`
	Settlements   []map[string]any `json:"settlements,omitempty"`
	Balances      []map[string]any `json:"balances,omitempty"`
	Page          int              `json:"page"`
	PerPage       int              `json:"perPage"`
	TotalItems    int              `json:"totalItems"`
	TotalPages    int              `json:"totalPages"`
	NextPage      int              `json:"nextPage,omitempty"`
}

type ShareAttachment struct {
	Reference string    `json:"reference"`
	FileName  string    `json:"fileName"`
	MediaType string    `json:"mediaType"`
	Size      int64     `json:"size"`
	BillingAt time.Time `json:"billingAt,omitempty"`
}

type Group struct {
	ID                        string    `json:"id"`
	Name                      string    `json:"name"`
	Description               string    `json:"description"`
	Currency                  Currency  `json:"currency"`
	Timezone                  string    `json:"timezone"`
	Color                     string    `json:"color"`
	AttachmentMaxSize         int64     `json:"attachmentMaxSize,omitempty"`
	AttachmentMaxCount        int       `json:"attachmentMaxCount,omitempty"`
	AttachmentLimitsInherited bool      `json:"attachmentLimitsInherited,omitempty"`
	SettlementApprovalEnabled bool      `json:"settlementApprovalEnabled"`
	OwnerID                   string    `json:"ownerId"`
	CreatedAt                 time.Time `json:"createdAt"`
	UpdatedAt                 time.Time `json:"updatedAt"`
}

type Attachment struct {
	ID         string    `json:"id"`
	GroupID    string    `json:"groupId,omitempty"`
	OwnerID    string    `json:"ownerId,omitempty"`
	TargetType string    `json:"targetType"`
	TargetID   string    `json:"targetId"`
	BillingAt  time.Time `json:"billingAt,omitempty"`
	UploadedBy string    `json:"uploadedBy"`
	FileName   string    `json:"fileName"`
	MediaType  string    `json:"mediaType"`
	Size       int64     `json:"size"`
	CreatedAt  time.Time `json:"createdAt"`
	RequestID  string    `json:"-"`
}

type AttachmentLimits struct {
	MaxSize  int64 `json:"maxSize"`
	MaxCount int   `json:"maxCount"`
}

type AttachmentAccess struct {
	CanRead                    bool `json:"canRead"`
	CanUpload                  bool `json:"canUpload"`
	CanDelete                  bool `json:"canDelete"`
	CanRename                  bool `json:"canRename"`
	ModificationRequiresReview bool `json:"modificationRequiresReview,omitempty"`
}

type AttachmentPage struct {
	Items  []Attachment     `json:"items"`
	Limits AttachmentLimits `json:"limits"`
	Access AttachmentAccess `json:"access"`
}

type Membership struct {
	ID        string     `json:"id"`
	GroupID   string     `json:"groupId"`
	UserID    string     `json:"userId"`
	Role      MemberRole `json:"role"`
	RoleID    string     `json:"roleId,omitempty"`
	RoleName  string     `json:"roleName,omitempty"`
	User      *User      `json:"user,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

type OwnershipTransferStatus string

const (
	OwnershipTransferPending   OwnershipTransferStatus = "pending"
	OwnershipTransferAccepted  OwnershipTransferStatus = "accepted"
	OwnershipTransferDeclined  OwnershipTransferStatus = "declined"
	OwnershipTransferCancelled OwnershipTransferStatus = "cancelled"
)

// OwnershipTransfer is an invite-and-accept handoff of a group's single
// owner slot: the current owner proposes a target member, and only that
// member accepting actually moves Group.OwnerID (see
// CollaborationService-style flow in application.Service). A group can have
// at most one pending transfer at a time.
type OwnershipTransfer struct {
	ID         string                  `json:"id"`
	GroupID    string                  `json:"groupId"`
	FromUserID string                  `json:"fromUserId"`
	ToUserID   string                  `json:"toUserId"`
	Status     OwnershipTransferStatus `json:"status"`
	CreatedAt  time.Time               `json:"createdAt"`
	UpdatedAt  time.Time               `json:"updatedAt"`
}

type MemberTransferStatus string

const (
	MemberTransferPending   MemberTransferStatus = "pending"
	MemberTransferAccepted  MemberTransferStatus = "accepted"
	MemberTransferDeclined  MemberTransferStatus = "declined"
	MemberTransferCancelled MemberTransferStatus = "cancelled"
)

// MemberTransfer is an invite-and-accept handoff of one real member's entire
// group-scoped history (expenses, subscriptions incl. every revision,
// settlements, group-scope categories) to another real member, followed by
// removing FromUserID from the group -- a full identity handover, conceptually
// the same repointing a temp-member bind does (see
// Service.repointUserReferences), just between two already-real accounts and
// requiring ToUserID's consent. Unlike OwnershipTransfer, a group may have
// several of these pending at once for different member pairs, so pending
// conflicts are scoped per FromUserID rather than per group.
type MemberTransfer struct {
	ID         string               `json:"id"`
	GroupID    string               `json:"groupId"`
	FromUserID string               `json:"fromUserId"`
	ToUserID   string               `json:"toUserId"`
	Status     MemberTransferStatus `json:"status"`
	CreatedAt  time.Time            `json:"createdAt"`
	UpdatedAt  time.Time            `json:"updatedAt"`
}

type Invitation struct {
	ID         string           `json:"id"`
	GroupID    string           `json:"groupId"`
	Email      string           `json:"email"`
	TokenHash  string           `json:"-"`
	Status     InvitationStatus `json:"status"`
	InvitedBy  string           `json:"invitedBy"`
	AcceptedBy string           `json:"acceptedBy,omitempty"`
	ExpiresAt  time.Time        `json:"expiresAt"`
	CreatedAt  time.Time        `json:"createdAt"`
	UpdatedAt  time.Time        `json:"updatedAt"`
	DebugURL   string           `json:"debugUrl,omitempty"`
	Group      *Group           `json:"groupInfo,omitempty"`
	// TargetPlaceholderID, when set, is the user ID of a placeholder "temp
	// member" (see Service.CreateTempMember). Accepting this invitation
	// binds that placeholder to the accepting user rather than only
	// creating a fresh membership.
	TargetPlaceholderID string `json:"targetPlaceholderId,omitempty"`
}

// Notification is deliberately small and resource-oriented so its displayed
// wording remains localised by the client.  The first notification producer is
// group invitations, while the type can be extended without changing the UI
// contract.
type Notification struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	Type       string     `json:"type"`
	Category   string     `json:"category"`
	EventKey   string     `json:"eventKey,omitempty"`
	Title      string     `json:"title,omitempty"`
	Message    string     `json:"message,omitempty"`
	GroupID    string     `json:"groupId,omitempty"`
	ResourceID string     `json:"resourceId,omitempty"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	ViewedAt   *time.Time `json:"viewedAt,omitempty"`
	Status     string     `json:"status"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
	Outcome    string     `json:"outcome,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

const (
	NotificationCategoryTask      = "task"
	NotificationCategoryException = "exception"
	NotificationCategorySecurity  = "security"
	NotificationStatusPending     = "pending"
	NotificationStatusResolved    = "resolved"
	NotificationStatusInvalid     = "invalid"
)

type Subscription struct {
	ID                 string             `json:"id"`
	GroupID            string             `json:"groupId,omitempty"`
	OwnerID            string             `json:"ownerId,omitempty"`
	PaidBy             string             `json:"paidBy"`
	Name               string             `json:"name"`
	Category           string             `json:"category"`
	CategoryID         string             `json:"categoryId,omitempty"`
	CategoryInfo       *Category          `json:"categoryInfo,omitempty"`
	AmountMinor        int64              `json:"amountMinor"`
	Currency           Currency           `json:"currency"`
	BaseCurrency       Currency           `json:"baseCurrency"`
	BaseAmountMinor    int64              `json:"baseAmountMinor"`
	ExchangeRate       string             `json:"exchangeRate"`
	RateScaled         int64              `json:"-"`
	ExchangeRateDate   time.Time          `json:"exchangeRateDate"`
	RateMode           RateMode           `json:"rateMode"`
	BillingCycle       BillingCycle       `json:"billingCycle"`
	BillingInterval    int                `json:"billingInterval"`
	StartsOn           time.Time          `json:"startsOn"`
	EndsOn             *time.Time         `json:"endsOn,omitempty"`
	NextBilling        time.Time          `json:"nextBilling"`
	Status             SubscriptionStatus `json:"status"`
	LifecycleStatus    string             `json:"lifecycleStatus,omitempty"`
	Notes              string             `json:"notes"`
	SplitMode          SplitMode          `json:"splitMode,omitempty"`
	Splits             []*ExpenseSplit    `json:"splits,omitempty"`
	RevisionScope      string             `json:"revisionScope,omitempty"`
	EffectiveBillingAt time.Time          `json:"effectiveBillingAt,omitempty"`
	// EndBillingAt, when set alongside RevisionScope "future", bounds the
	// edit to a closed range (EffectiveBillingAt through EndBillingAt
	// inclusive) instead of applying from EffectiveBillingAt onward
	// indefinitely. See Service.UpdateSubscription.
	EndBillingAt *time.Time               `json:"endBillingAt,omitempty"`
	Revisions    []SubscriptionRevision   `json:"revisions,omitempty"`
	Occurrences  []SubscriptionOccurrence `json:"occurrences,omitempty"`
	CreatedAt    time.Time                `json:"createdAt"`
	UpdatedAt    time.Time                `json:"updatedAt"`
}

// SubscriptionRevision is an immutable accounting snapshot.  A future
// revision applies from EffectiveBillingAt onward, while an one_off revision
// only applies to that exact legal billing date. When EndBillingAt is set, a
// future-scoped revision only applies through that billing date (a closed
// A-through-B range) instead of indefinitely.
type SubscriptionRevision struct {
	ID                 string          `json:"id"`
	SubscriptionID     string          `json:"subscriptionId"`
	Scope              string          `json:"scope"`
	EffectiveBillingAt time.Time       `json:"effectiveBillingAt"`
	EndBillingAt       *time.Time      `json:"endBillingAt,omitempty"`
	Name               string          `json:"name"`
	Category           string          `json:"category"`
	CategoryID         string          `json:"categoryId,omitempty"`
	AmountMinor        int64           `json:"amountMinor"`
	Currency           Currency        `json:"currency"`
	BaseCurrency       Currency        `json:"baseCurrency"`
	BaseAmountMinor    int64           `json:"baseAmountMinor"`
	ExchangeRate       string          `json:"exchangeRate"`
	RateScaled         int64           `json:"-"`
	ExchangeRateDate   time.Time       `json:"exchangeRateDate"`
	RateMode           RateMode        `json:"rateMode"`
	PaidBy             string          `json:"paidBy"`
	SplitMode          SplitMode       `json:"splitMode"`
	Splits             []*ExpenseSplit `json:"splits,omitempty"`
	Notes              string          `json:"notes,omitempty"`
	CreatedAt          time.Time       `json:"createdAt"`
}

type SubscriptionOccurrence struct {
	ID             string    `json:"id"`
	SubscriptionID string    `json:"subscriptionId"`
	RevisionID     string    `json:"revisionId"`
	ExpenseID      string    `json:"expenseId,omitempty"`
	BillingAt      time.Time `json:"billingAt"`
	Status         string    `json:"status"`
	Error          string    `json:"error,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Expense struct {
	ID               string          `json:"id"`
	GroupID          string          `json:"groupId,omitempty"`
	OwnerID          string          `json:"ownerId,omitempty"`
	Title            string          `json:"title"`
	Category         string          `json:"category"`
	CategoryID       string          `json:"categoryId,omitempty"`
	CategoryInfo     *Category       `json:"categoryInfo,omitempty"`
	AmountMinor      int64           `json:"amountMinor"`
	Currency         Currency        `json:"currency"`
	BaseCurrency     Currency        `json:"baseCurrency"`
	BaseAmountMinor  int64           `json:"baseAmountMinor"`
	ExchangeRate     string          `json:"exchangeRate"`
	RateScaled       int64           `json:"-"`
	ExchangeRateDate time.Time       `json:"exchangeRateDate"`
	RateMode         RateMode        `json:"rateMode"`
	PaidBy           string          `json:"paidBy"`
	IncurredOn       time.Time       `json:"incurredOn"`
	Notes            string          `json:"notes"`
	SplitMode        SplitMode       `json:"splitMode,omitempty"`
	SubscriptionID   string          `json:"subscriptionId,omitempty"`
	Splits           []*ExpenseSplit `json:"splits,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type Income struct {
	ID               string         `json:"id"`
	GroupID          string         `json:"groupId,omitempty"`
	OwnerID          string         `json:"ownerId"`
	EarnedBy         string         `json:"earnedBy,omitempty"`
	Title            string         `json:"title"`
	Category         string         `json:"category"`
	CategoryID       string         `json:"categoryId,omitempty"`
	CategoryInfo     *Category      `json:"categoryInfo,omitempty"`
	AmountMinor      int64          `json:"amountMinor"`
	Currency         Currency       `json:"currency"`
	BaseCurrency     Currency       `json:"baseCurrency"`
	BaseAmountMinor  int64          `json:"baseAmountMinor"`
	ExchangeRate     string         `json:"exchangeRate"`
	RateScaled       int64          `json:"-"`
	ExchangeRateDate time.Time      `json:"exchangeRateDate"`
	RateMode         RateMode       `json:"rateMode"`
	ReceivedOn       time.Time      `json:"receivedOn"`
	Notes            string         `json:"notes"`
	SplitMode        SplitMode      `json:"splitMode,omitempty"`
	Splits           []*IncomeSplit `json:"splits,omitempty"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}
type DailyLedger struct {
	Date      string                       `json:"date"`
	Timezone  string                       `json:"timezone"`
	Summaries []DailyLedgerCurrencySummary `json:"summaries"`
	Items     []LedgerItem                 `json:"items"`
}
type DailyLedgerCurrencySummary struct {
	BeneficialIncomeMinor int64    `json:"beneficialIncomeMinor"`
	ReceivedIncomeMinor   int64    `json:"receivedIncomeMinor"`
	Currency              Currency `json:"currency"`
	IncomeMinor           int64    `json:"incomeMinor"`
	ExpenseMinor          int64    `json:"expenseMinor"`
	SubscriptionMinor     int64    `json:"subscriptionMinor"`
	NetMinor              int64    `json:"netMinor"`
	Count                 int      `json:"count"`
}
type LedgerItem struct {
	EarnedBy            string    `json:"earnedBy,omitempty"`
	PersonalIncomeMinor int64     `json:"personalIncomeMinor"`
	ReceivedIncomeMinor int64     `json:"receivedIncomeMinor"`
	ID                  string    `json:"id"`
	Kind                string    `json:"kind"`
	RecordID            string    `json:"recordId,omitempty"`
	SubscriptionID      string    `json:"subscriptionId,omitempty"`
	GroupID             string    `json:"groupId,omitempty"`
	OccurredAt          time.Time `json:"occurredAt"`
	Title               string    `json:"title"`
	Category            string    `json:"category,omitempty"`
	CategoryID          string    `json:"categoryId,omitempty"`
	AmountMinor         int64     `json:"amountMinor"`
	Currency            Currency  `json:"currency"`
	BaseCurrency        Currency  `json:"baseCurrency,omitempty"`
	BaseAmountMinor     int64     `json:"baseAmountMinor,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	Status              string    `json:"status"`
}

type BaseSplit struct {
	ID                    string `json:"id,omitempty"`
	UserID                string `json:"userId"`
	AmountMinor           int64  `json:"amountMinor"`
	BaseAmountMinor       int64  `json:"baseAmountMinor"`
	PercentageBasisPoints int    `json:"percentageBasisPoints,omitempty"`
	Shares                int    `json:"shares,omitempty"`
}

type ExpenseSplit struct {
	BaseSplit
	ExpenseID string `json:"expenseId,omitempty"`
}

type IncomeSplit struct {
	BaseSplit
	IncomeID string `json:"incomeId,omitempty"`
}

type Split interface {
	GetBaseSplit() *BaseSplit
}

// Attach the method to BaseSplit so all embedding types inherit it automatically
func (b *BaseSplit) GetBaseSplit() *BaseSplit {
	return b
}

type Settlement struct {
	ID                string    `json:"id"`
	GroupID           string    `json:"groupId"`
	FromUserID        string    `json:"fromUserId"`
	ToUserID          string    `json:"toUserId"`
	CreatedBy         string    `json:"createdBy"`
	AmountMinor       int64     `json:"amountMinor"`
	Currency          Currency  `json:"currency"`
	BaseCurrency      Currency  `json:"baseCurrency"`
	BaseAmountMinor   int64     `json:"baseAmountMinor"`
	ExchangeRate      string    `json:"exchangeRate"`
	RateScaled        int64     `json:"-"`
	ExchangeRateDate  time.Time `json:"exchangeRateDate"`
	SettledOn         time.Time `json:"settledOn"`
	Notes             string    `json:"notes"`
	Status            string    `json:"status,omitempty"`
	ApprovalRequired  bool      `json:"approvalRequired,omitempty"`
	Version           int       `json:"version,omitempty"`
	SuggestionVersion string    `json:"suggestionVersion,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// SettlementReview preserves the proposal and its decision independently of
// the effective settlement row. A pending correction never changes balances.
type SettlementReview struct {
	ID              string     `json:"id"`
	GroupID         string     `json:"groupId"`
	SettlementID    string     `json:"settlementId"`
	Action          string     `json:"action"` // create, change, or void
	Proposal        Settlement `json:"proposal"`
	SubmittedBy     string     `json:"submittedBy"`
	Status          string     `json:"status"` // pending, accepted, rejected, withdrawn
	DecidedBy       string     `json:"decidedBy,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	ExpectedVersion int        `json:"expectedVersion"`
	CanRespond      bool       `json:"canRespond,omitempty"`
	CanManage       bool       `json:"canManage,omitempty"`
	FromName        string     `json:"fromName,omitempty"`
	ToName          string     `json:"toName,omitempty"`
	GroupName       string     `json:"groupName,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type CurrencyDashboard struct {
	BeneficialIncomeMinor            int64    `json:"beneficialIncomeMinor"`
	ReceivedIncomeMinor              int64    `json:"receivedIncomeMinor"`
	Currency                         Currency `json:"currency"`
	CashInflowMinor                  int64    `json:"cashInflowMinor"`
	CashOutflowMinor                 int64    `json:"cashOutflowMinor"`
	PersonalShareMinor               int64    `json:"personalShareMinor"`
	ReimbursableMinor                int64    `json:"reimbursableMinor"`
	MonthlySubscriptionMinor         int64    `json:"monthlySubscriptionMinor"`
	PersonalMonthlySubscriptionMinor int64    `json:"personalMonthlySubscriptionMinor"`
	ActiveSubscriptions              int      `json:"activeSubscriptions"`
	ChargeCount                      int      `json:"chargeCount"`
}

type MemberBalance struct {
	UserID      string `json:"userId"`
	AmountMinor int64  `json:"amountMinor"`
}

type DashboardSummary struct {
	IncomeCurrencyRepairIDs          []string            `json:"incomeCurrencyRepairIds,omitempty"`
	MonthReceivedIncomeMinor         int64               `json:"monthReceivedIncomeMinor"`
	Month                            string              `json:"month,omitempty"`
	MonthlySubscriptionMinor         int64               `json:"monthlySubscriptionMinor"`
	PersonalMonthlySubscriptionMinor int64               `json:"personalMonthlySubscriptionMinor"`
	MonthExpenseMinor                int64               `json:"monthExpenseMinor"`
	MonthIncomeMinor                 int64               `json:"monthIncomeMinor"`
	ActiveSubscriptions              int                 `json:"activeSubscriptions"`
	Upcoming                         []Subscription      `json:"upcoming"`
	Currencies                       []CurrencyDashboard `json:"currencies,omitempty"`
	Balances                         []MemberBalance     `json:"balances,omitempty"`
	ReportingCurrency                Currency            `json:"reportingCurrency,omitempty"`
	OriginalCurrencies               []CurrencyDashboard `json:"originalCurrencies,omitempty"`
}

type CurrencyAmount struct {
	Currency    Currency `json:"currency"`
	AmountMinor int64    `json:"amountMinor"`
}

type HomeGroupPosition struct {
	GroupID          string   `json:"groupId"`
	GroupName        string   `json:"groupName"`
	Timezone         string   `json:"timezone"`
	Currency         Currency `json:"currency"`
	BalanceMinor     int64    `json:"balanceMinor"`
	BalanceAvailable bool     `json:"balanceAvailable"`
}

type HomeUpcoming struct {
	ID          string    `json:"id"`
	GroupID     string    `json:"groupId,omitempty"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	NextBilling time.Time `json:"nextBilling"`
	AmountMinor int64     `json:"amountMinor"`
	Currency    Currency  `json:"currency"`
	Timezone    string    `json:"timezone"`
}

type HomeAction struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	GroupID     string    `json:"groupId,omitempty"`
	ResourceID  string    `json:"resourceId,omitempty"`
	Title       string    `json:"title,omitempty"`
	Message     string    `json:"message,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt,omitempty"`
	ScheduledOn time.Time `json:"scheduledOn,omitempty"`
	AmountMinor int64     `json:"amountMinor,omitempty"`
	Currency    Currency  `json:"currency,omitempty"`
}

type HomeMonthlyCashflow struct {
	GroupID                   string   `json:"groupId,omitempty"`
	GroupName                 string   `json:"groupName,omitempty"`
	Month                     string   `json:"month"`
	Timezone                  string   `json:"timezone"`
	Currency                  Currency `json:"currency"`
	IncomeReceivedMinor       int64    `json:"incomeReceivedMinor"`
	ExpensePaidMinor          int64    `json:"expensePaidMinor"`
	SettlementReceivedMinor   int64    `json:"settlementReceivedMinor"`
	SettlementPaidMinor       int64    `json:"settlementPaidMinor"`
	BeneficialIncomeMinor     int64    `json:"beneficialIncomeMinor"`
	PersonalExpenseShareMinor int64    `json:"personalExpenseShareMinor"`
}

type HomeDashboard struct {
	AsOf          time.Time             `json:"asOf"`
	Month         string                `json:"month"`
	Receivables   []CurrencyAmount      `json:"receivables"`
	Payables      []CurrencyAmount      `json:"payables"`
	Groups        []HomeGroupPosition   `json:"groups"`
	Monthly       []HomeMonthlyCashflow `json:"monthly"`
	Upcoming      []HomeUpcoming        `json:"upcoming"`
	Reviews       []SettlementReview    `json:"reviews"`
	Actions       []HomeAction          `json:"actions"`
	IncompleteIDs []string              `json:"incompleteGroupIds,omitempty"`
}

type SettlementSuggestion struct {
	GroupID     string   `json:"groupId"`
	FromUserID  string   `json:"fromUserId"`
	ToUserID    string   `json:"toUserId"`
	AmountMinor int64    `json:"amountMinor"`
	Currency    Currency `json:"currency"`
	Label       string   `json:"label"`
	Version     string   `json:"version"`
}

type CurrencyChangeMissing struct {
	Resource string   `json:"resource"`
	ID       string   `json:"id"`
	From     Currency `json:"from"`
	To       Currency `json:"to"`
	Date     string   `json:"date"`
}

type CurrencyChangePreview struct {
	IncomeCurrencyRepairIDs []string                `json:"incomeCurrencyRepairIds,omitempty"`
	From                    Currency                `json:"from"`
	To                      Currency                `json:"to"`
	Affected                int                     `json:"affected"`
	Missing                 []CurrencyChangeMissing `json:"missing"`
}

type Event struct {
	Type       string    `json:"type"`
	GroupID    string    `json:"groupId"`
	UserID     string    `json:"userId,omitempty"`
	Resource   string    `json:"resource"`
	ResourceID string    `json:"resourceId"`
	OccurredAt time.Time `json:"occurredAt"`
}
