export type Currency = string
export type RateMode = 'automatic'|'manual'
export interface CurrencyInfo { code:Currency;digits:number }
export interface Category { id:string;kind?:'income'|'expense';scope:'system'|'personal'|'group';ownerId?:string;groupId?:string;systemKey?:string;customName?:string;iconKey?:string;createdBy?:string;archived:boolean;createdAt:string;updatedAt:string }
export interface ExchangeRate { baseCurrency:Currency;quoteCurrency:Currency;rate:string;effectiveDate:string;provider:string;fetchedAt:string;stale?:boolean }
export interface CurrencyChangePreview { incomeCurrencyRepairIds?:string[]; from:Currency;to:Currency;affected:number;missing:{resource:string;id:string;from:Currency;to:Currency;date:string}[] }
export type Role = 'owner' | 'member'
export type BillingCycle = 'daily' | 'every_n_days' | 'weekly' | 'every_n_weeks' | 'every_n_hours' | 'monthly' | 'quarterly' | 'yearly'
export type SubscriptionStatus = 'active' | 'paused' | 'cancelled'

export interface Group { id:string;name:string;description:string;currency:Currency;timezone:string;color:string;attachmentMaxSize?:number;attachmentMaxCount?:number;attachmentLimitsInherited?:boolean;settlementApprovalEnabled?:boolean;ownerId:string;createdAt:string;updatedAt:string }
export interface SettlementReview { id:string;groupId:string;settlementId:string;action:'create'|'change'|'void';proposal:Settlement;submittedBy:string;status:'pending'|'accepted'|'rejected'|'withdrawn';decidedBy?:string;reason?:string;expectedVersion:number;canRespond?:boolean;canManage?:boolean;fromName?:string;toName?:string;groupName?:string;createdAt:string;updatedAt:string }
export interface SettlementSuggestion { groupId:string;fromUserId:string;toUserId:string;amountMinor:number;currency:Currency;label:string;version:string }
export interface HomeMonthlyCashflow { groupId?:string;groupName?:string;month:string;timezone:string;currency:Currency;incomeReceivedMinor:number;expensePaidMinor:number;settlementReceivedMinor:number;settlementPaidMinor:number;beneficialIncomeMinor:number;personalExpenseShareMinor:number }
export interface HomeGroupPosition { groupId:string;groupName:string;timezone:string;currency:Currency;balanceMinor:number;balanceAvailable:boolean }
export interface HomeUpcoming { id:string;groupId?:string;kind:'subscription'|'income';name:string;nextBilling:string;amountMinor:number;currency:Currency;timezone:string }
export interface HomeAction { id:string;type:string;groupId?:string;resourceId?:string;title?:string;message?:string;status:string;createdAt?:string;scheduledOn?:string;amountMinor?:number;currency?:Currency }
export interface HomeDashboard { asOf:string;month:string;receivables:Array<{currency:Currency;amountMinor:number}>;payables:Array<{currency:Currency;amountMinor:number}>;groups:HomeGroupPosition[];monthly:HomeMonthlyCashflow[];upcoming:HomeUpcoming[];reviews:SettlementReview[];actions:HomeAction[];incompleteGroupIds?:string[] }
export type ShareAccessMode='link'|'password'|'accounts'
export type ShareRangeMode='all'|'rolling'|'fixed'
export interface ShareViewer { id?:string;shareId?:string;userId:string;email:string;name:string }
export interface Contact { id:string;ownerId:string;name:string;email:string;createdAt:string;updatedAt:string }
export interface Share { id:string;groupId?:string;ownerId?:string;name:string;accessMode:ShareAccessMode;enabled:boolean;expiresAt?:string;rangeMode:ShareRangeMode;rollingDays?:number;startsOn?:string;endsOn?:string;showSummary:boolean;showIncomes:boolean;showRecurringIncome:boolean;showPendingIncome:boolean;showExpenses:boolean;showSubscriptions:boolean;showSettlements:boolean;showIdentities:boolean;showNotes:boolean;showAttachments:boolean;viewers?:ShareViewer[];url?:string;createdAt:string;updatedAt:string }
export type ShareRecordType = 'expense'|'income'|'recurring_income'|'pending_income'|'subscription'|'settlement'
export interface ShareRecord extends Record<string, unknown> { type:ShareRecordType; occurredOn?:string; attachmentReference?:string; attachmentCount?:number }
export interface SharePage { name:string;currency:Currency;rangeLabel:string;showSummary:boolean;summary?:{expenseCount?:number;incomeCount?:number;recurringIncomeCount?:number;pendingIncomeCount?:number;subscriptionCount?:number;settlementCount?:number;expenseTotals?:Record<string,number>;incomeTotals?:Record<string,number>};records?:ShareRecord[];recordCounts?:Record<'all'|'expenses'|'incomes'|'recurring_income'|'pending_income'|'subscriptions'|'settlements',number>;expenses?:Array<Record<string,unknown>>;incomes?:Array<Record<string,unknown>>;subscriptions?:Array<Record<string,unknown>>;settlements?:Array<Record<string,unknown>>;balances?:Array<Record<string,unknown>>;page?:number;perPage?:number;totalItems?:number;totalPages?:number;nextPage?:number;requiresPassword?:boolean;requiresLogin?:boolean }
export interface User { id:string;email:string;name:string;avatar?:string;timezone:string;defaultCurrency?:Currency;locale?:'zh-TW'|'en';systemRoleId?:string;placeholder?:boolean;linkedUserId?:string }
export interface SystemAccess { permissions:string[] }
export interface GroupAccess { permissions:string[] }
export interface Membership { id:string;groupId:string;userId:string;role:Role;roleId?:string;roleName?:string;user?:User;createdAt:string }
export interface AccessRole { id:string;scope:'system'|'group';groupId?:string;name:string;category:string;key:string;permissions:string[];protected:boolean;createdBy?:string;createdAt:string;updatedAt:string }
export interface AuditLog { id:string;actorId:string;actorName?:string;groupId?:string;scope:'system'|'group';action:string;resource:string;resourceId:string;outcome:'success'|'failure';summary?:string;ip?:string;userAgent?:string;createdAt:string }
export interface Invitation { id:string;groupId:string;email:string;status:'pending'|'delivery_failed'|'accepted'|'declined'|'revoked'|'expired';invitedBy:string;acceptedBy?:string;expiresAt:string;debugUrl?:string;groupInfo?:Group;createdAt:string;updatedAt:string }
export interface OwnershipTransfer { id:string;groupId:string;fromUserId:string;toUserId:string;status:'pending'|'accepted'|'declined'|'cancelled';createdAt:string;updatedAt:string }
export interface MemberTransfer { id:string;groupId:string;fromUserId:string;toUserId:string;status:'pending'|'accepted'|'declined'|'cancelled';createdAt:string;updatedAt:string }
export type CaptchaTrigger = 'load'|'submit'
export type CaptchaMode = 'invisible'|'interactive'
export interface CaptchaFlowConfig { enabled:boolean; trigger:CaptchaTrigger; mode:CaptchaMode }
export interface CaptchaFlowSettings { register:CaptchaFlowConfig; passwordReset:CaptchaFlowConfig; otpRequest:CaptchaFlowConfig; login:CaptchaFlowConfig }
export interface CaptchaProviderSettings { siteKey?:string; challengeUrl?:string; verifyUrl?:string; secret?:string; configured:boolean; clear?:boolean }
export interface Notification { id:string;userId:string;type:string;category:'task'|'exception'|'security';eventKey?:string;title?:string;message?:string;groupId?:string;resourceId?:string;readAt?:string;viewedAt?:string;status:'pending'|'resolved'|'invalid';resolvedAt?:string;outcome?:string;createdAt:string;updatedAt:string }
export interface NotificationSummary { unread:number;pending:number;unseen:number }
export interface NotificationPreferences { tasksToast:boolean;tasksEmail:boolean;exceptionsToast:boolean;exceptionsEmail:boolean;securityToast:boolean;securityEmail:boolean }
export type SplitMode='equal'|'amount'|'percentage'|'shares'
export interface BaseSplit  { id?:string;userId:string;amountMinor:number;baseAmountMinor?:number;percentageBasisPoints?:number;shares?:number }
export interface ExpenseSplit extends BaseSplit { expenseId?:string }
export interface IncomeSplit extends BaseSplit { incomeId?:string }
export interface SubscriptionRevision { id:string;subscriptionId:string;scope:'future'|'one_off';effectiveBillingAt:string;endBillingAt?:string;name:string;category:string;categoryId?:string;amountMinor:number;currency:Currency;baseCurrency:Currency;baseAmountMinor:number;exchangeRate:string;rateScaled:number;exchangeRateDate:string;rateMode:RateMode;paidBy:string;splitMode:SplitMode;splits:ExpenseSplit[];createdAt:string }
export interface SubscriptionOccurrence { id:string;subscriptionId:string;revisionId:string;expenseId?:string;billingAt:string;status:'pending'|'posted'|'failed';error?:string;createdAt:string;updatedAt:string }
interface ConvertedRecord { categoryId?:string;categoryInfo?:Category;baseCurrency:Currency;baseAmountMinor:number;exchangeRate:string;exchangeRateDate:string;rateMode:RateMode }
// pendingSync/syncError exist only on the client: set on a record that was
// created/changed/deleted locally while offline and hasn't round-tripped to
// the server yet (or failed to). The server never sends these fields.
export interface OfflineState { pendingSync?:boolean;syncError?:string }
export interface Subscription extends ConvertedRecord, OfflineState { id:string;groupId?:string;ownerId?:string;paidBy:string;name:string;category:string;amountMinor:number;currency:Currency;billingCycle:BillingCycle;billingInterval?:number;startsOn:string;endsOn?:string;nextBilling:string;status:SubscriptionStatus;lifecycleStatus?:'active'|'paused'|'ending'|'ended'|'cancelled';notes:string;splitMode?:SplitMode;splits?:ExpenseSplit[];revisionScope?:'future'|'one_off';effectiveBillingAt?:string;endBillingAt?:string;revisions?:SubscriptionRevision[];occurrences?:SubscriptionOccurrence[];createdAt:string;updatedAt:string }
export interface Expense extends ConvertedRecord, OfflineState { id:string;groupId?:string;ownerId?:string;title:string;category:string;amountMinor:number;currency:Currency;paidBy:string;incurredOn:string;notes:string;splitMode?:SplitMode;splits?:ExpenseSplit[];createdAt:string;updatedAt:string }
export interface Income extends ConvertedRecord, OfflineState { id:string;groupId?:string;ownerId?:string;title:string;category:string;amountMinor:number;currency:Currency;earnedBy?:string;receivedOn:string;notes:string;splitMode?:SplitMode;splits?:IncomeSplit[];createdAt:string;updatedAt:string }
export interface RecurringIncome { id:string;ownerId?:string;groupId?:string;template:Income;timezone:string;cycle:BillingCycle;interval:number;startsOn:string;endsOn?:string;nextOn:string;postingMode:'automatic'|'manual';status:'active'|'paused'|'ended';pendingSync?:boolean;syncError?:string;createdAt:string;updatedAt:string }
export interface IncomeOccurrence { id:string;recurringIncomeId:string;revisionId?:string;scheduledOn:string;status:'pending'|'posted'|'skipped'|'failed'|'deleted';postingMode:'automatic'|'manual';incomeId?:string;template:Income;manualOverride?:boolean;reason?:string;createdAt:string;updatedAt:string }
export interface IncomePeriodPreview { periods:IncomeOccurrence[];total:number;token:string }
export type RecurringIncomeInput = Omit<RecurringIncome,'id'|'createdAt'|'updatedAt'|'pendingSync'|'syncError'|'template'> & { template:Omit<Income,'id'|'createdAt'|'updatedAt'|'pendingSync'|'syncError'> }
export type LedgerKind = "expense"|"income"|"subscription"
export type LedgerStatus = "recorded"|"scheduled"|"pending"|"failed"
export interface LedgerItem { earnedBy?:string;personalIncomeMinor?:number;receivedIncomeMinor?:number; id:string;kind:LedgerKind;recordId?:string;subscriptionId?:string;groupId?:string;occurredAt:string;title:string;category?:string;categoryId?:string;amountMinor:number;currency:Currency;baseCurrency?:Currency;baseAmountMinor?:number;notes?:string;status:LedgerStatus }
export interface DailyLedgerCurrencySummary { beneficialIncomeMinor?:number;receivedIncomeMinor?:number; currency:Currency;incomeMinor:number;expenseMinor:number;subscriptionMinor:number;netMinor:number;count:number }
export interface DailyLedger { date:string;timezone:string;summaries:DailyLedgerCurrencySummary[];items:LedgerItem[] }
export interface Settlement extends OfflineState { id:string;groupId:string;fromUserId:string;toUserId:string;createdBy:string;amountMinor:number;currency:Currency;baseCurrency:Currency;baseAmountMinor:number;exchangeRate:string;exchangeRateDate:string;settledOn:string;notes:string;suggestionVersion?:string;status?:'confirmed'|'pending'|'rejected'|'voided'|'withdrawn';approvalRequired?:boolean;version?:number;createdAt:string;updatedAt:string }
export interface CurrencyDashboard { beneficialIncomeMinor?:number;receivedIncomeMinor?:number; currency:Currency;cashInflowMinor?:number;cashOutflowMinor:number;personalShareMinor:number;reimbursableMinor:number;monthlySubscriptionMinor:number;personalMonthlySubscriptionMinor:number;activeSubscriptions:number;chargeCount?:number }
export interface MemberBalance { userId:string;amountMinor:number }
export interface DashboardSummary { incomeCurrencyRepairIds?:string[]; monthReceivedIncomeMinor?:number; month?:string;monthlySubscriptionMinor:number;monthExpenseMinor:number;monthIncomeMinor?:number;activeSubscriptions:number;upcoming:Subscription[];currencies?:CurrencyDashboard[];balances?:MemberBalance[];reportingCurrency?:Currency;originalCurrencies?:CurrencyDashboard[] }
export interface BillingDates { dates:string[];nextCursor?:string }
export interface SubscriptionPeriod { billingAt:string;amountMinor:number;currency:Currency;baseAmountMinor:number;baseCurrency:Currency;paidBy:string;splits?:ExpenseSplit[];status:'pending'|'posted'|'failed';expenseId?:string;error?:string }
export interface SubscriptionPeriods { periods:SubscriptionPeriod[];nextCursor?:string }
export interface Attachment { id:string;groupId?:string;ownerId?:string;targetType:string;targetId:string;billingAt?:string;uploadedBy:string;fileName:string;mediaType:string;size:number;createdAt:string }
export interface AttachmentAccess { canRead:boolean;canUpload:boolean;canDelete:boolean;canRename:boolean;modificationRequiresReview?:boolean }
export interface AttachmentLimits { maxSize:number;maxCount:number }
export interface AttachmentPage { items:Attachment[];access:AttachmentAccess;limits:AttachmentLimits }
export interface SubFlowEvent { type:string;groupId:string;resource:string;resourceId:string;occurredAt:string }
export interface Meta { page:number;perPage:number;totalItems:number;totalPages:number }
export interface Envelope<T> { data:T;meta?:Meta }
export interface ApiFailure { error:{code:string;message:string;fields?:Record<string,string>;details?:string;requestId?:string} }

