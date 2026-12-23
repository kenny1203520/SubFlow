import { incomeAttachmentMessages } from './incomeAttachments'
import { notificationMessages } from './notifications'
import { homeMessages } from './home'
export const zhTW = {
  captchaEnabled:'啟用反機器人驗證',captchaClearProvider:'清除此供應商資料',captchaClearConfirm:'要清除此 CAPTCHA 供應商已儲存的所有設定嗎？若目前選用此供應商，將同時關閉驗證。',captchaChallengeUrl:'Sentinel 挑戰網址',captchaChallengeUrlHelp:'公開的 ALTCHA Sentinel challenge 端點。',captchaVerifyUrl:'Sentinel 驗證網址',captchaVerifyUrlHelp:'伺服器端 /v1/verify/signature 端點。',captchaTurnstileHelp:'Site key 和 Secret key 必須屬於同一個 Turnstile widget，允許的網域必須符合 PocketBase 的 Application URL。只有設定加密金鑰時，密鑰才會加密儲存。',captchaCommunityHelp:'ALTCHA Community 簽章金鑰由 SubFlow 產生；設定加密金鑰時會加密儲存。',
  ...incomeAttachmentMessages['zh-TW'],
  ...notificationMessages['zh-TW'],
  ...homeMessages['zh-TW'],
  incomeCurrencyRepair:'有收入的統計幣別需要修復；修復前暫不顯示收入合計與結算餘額。請至群組設定預覽重算。',previewCurrencyRepair:'預覽幣別重算／修復',
  beneficialIncome:'我的受益收入',receivedIncome:'我實際收款',shareIncomes:'收入',shareIncomeDesc:'已收款收入明細與合計',shareForecastDesc:'週期收入計畫與預計收款日期',sharePendingIncomeDesc:'等待確認的收入期數',exportSourcesHelp:'選擇要匯出的個人帳簿與群組；伺服器會逐一檢查群組存取權限。',exportForecastIncome:'包含週期收入預計與待確認期數（不列入實收）',
  incomeViews:'收入檢視',incomeDetails:'收入明細',recurringIncome:'週期收入',pendingIncome:'待確認',createRecurringIncome:'新增週期收入',recurringIncomeDescription:'設定固定週期的收入計畫。',recurringIncomeOnlyPostsWhenReceived:'只有實際收款後才列入收入',incomeBackfill:'補登漏掉的期數',incomeBackfillDescription:'先檢視漏掉的期數，再確認補登；已存在的期數會保留。',backfillThrough:'補登至',previewBackfill:'預覽期數',applyBackfill:'補登期數',backfillPeriods:'將檢查 {count} 期',endDate:'結束日期',postingMode:'入帳方式',automaticPosting:'自動入帳',manualConfirmation:'人工確認',nextReceipt:'下次收款',actualAmount:'實際金額',confirmReceived:'確認收款',skipReason:'略過原因',skipOccurrence:'略過本期',incomePeriods:'期數紀錄',noRecurringIncome:'尚無週期收入',noIncomePeriods:'尚無期數紀錄',
  category_income_salary:'薪資',category_income_bonus:'獎金',category_income_freelance:'接案',category_income_investment:'投資',category_income_rental:'租金',category_income_gifts:'贈與',category_income_other:'其他收入',categoryKind:'分類用途',
  deleteSubscriptionAttachmentsWarning:'已入帳期數的附件會保留在對應支出；共用附件及未入帳期數附件會刪除。',deleteGroupAttachmentsWarning:'刪除群組會一併永久刪除群組交易與訂閱附件。',
  attachmentSelected:'已選取 {count} 個檔案，儲存交易後開始上傳。',
  subscriptionSharedAttachments:'訂閱共用附件',
  permission_ledger_attachments_read:'檢視、預覽及下載附件',permission_ledger_attachments_upload:'上傳及重新命名附件',permission_ledger_attachments_delete:'刪除附件',permissionDesc_ledger_attachments_read:'可查看、預覽及下載帳務記錄的附件。',permissionDesc_ledger_attachments_upload:'可上傳及重新命名附件；同時需要附件檢視權限。',permissionDesc_ledger_attachments_delete:'可刪除附件；同時需要附件檢視權限。',attachmentDefaultSizeMiB:'預設單檔大小（MiB）',attachmentDefaultCount:'預設每處附件數量',attachmentMaximumSizeMiB:'最高單檔大小（MiB）',attachmentMaximumCount:'最高每處附件數量',attachmentMaxSizeMiB:'群組單檔上限（MiB）',attachmentMaxCount:'群組每處附件上限',attachmentGroupLimitsHelp:'輸入 0 表示沿用系統預設值；群組設定不能超過系統最高值。',attachmentSystemLimitsHelp:'預設值供個人帳本和未自訂群組使用。最高值限制所有群組可設定的上限。',
  attachments:'附件',attachmentChooseFiles:'選擇附件',attachmentDropHint:'將檔案拖曳至此，或點選選擇檔案',attachmentDropNow:'放開即可加入檔案',attachmentDropDisabled:'目前無法新增附件',attachmentFileTypes:'支援 JPG、PNG、WebP、HEIC、PDF、Word、Excel、PowerPoint',attachmentRemoveSelected:'移除待上傳附件 {name}',attachmentDownload:'下載',attachmentUploading:'上傳進度',attachmentEmpty:'尚無附件。',attachmentSizeEach:'每個檔案最多 {size} MB',attachmentLoadFailed:'無法載入附件。',attachmentUploadFailed:'上傳失敗，請重試。',attachmentDeleteFailed:'無法刪除附件。',attachmentOpenFailed:'無法開啟附件。',attachmentDeleteConfirm:'確定刪除「{name}」？',attachmentSizeLimit:'檔案超過目前大小限制。',attachmentCountLimit:'已達附件數量上限。',attachmentPreview:'附件預覽',attachmentPreviewLoading:'正在準備預覽…',attachmentPreviewFailed:'無法預覽此檔案，請下載後使用其他應用程式開啟。',attachmentPreviewEmpty:'沒有可預覽的文字內容。',attachmentSpreadsheetPreview:'試算表預覽',attachmentSpreadsheetTruncated:'每個工作表最多顯示前 100 列和 30 欄。',attachmentSlide:'第 {number} 張投影片',
  logoutFailed: '無法確認登出，請檢查連線後重試。',
  appName: 'SubFlow', workspace: '工作空間', overview: '總覽', personalLedger: '個人帳本', share: '分享', groups: '群組', accountSettings: '帳號設定', logout: '登出', personalGroupFinance: '個人與群組記帳', syncing: '同步中', forbidden: '你沒有權限查看目前群組。', refresh: '重新整理', retry: '重試', unexpectedError: '發生未預期錯誤', routeError: '頁面載入失敗', routeErrorDesc: '這個頁面暫時無法顯示，請重試或返回總覽。', backToDashboard: '返回總覽',
  profile: '個人設定', profileDesc: '管理你的個人資料與顯示偏好。', email: 'Email', displayName: '顯示名稱', timezone: '時區', save: '儲存設定', saveChanges: '儲存變更', saved: '已儲存', searchTimezone: '搜尋時區或城市…', noTimezone: '找不到符合的時區', currentTimezone: '目前時區', language: '語言', chooseLanguage: '選擇語言', chooseLanguageDesc: '選擇 SubFlow 介面使用的語言。', traditionalChinese: '繁體中文', traditionalChineseNative: '繁體中文', english: 'English', englishNative: '英文', close: '關閉', searchLanguage: '搜尋語言…', noLanguage: '找不到符合的語言', theme: '外觀主題', themeDesc: '選擇介面的顯示模式。', systemTheme: '跟隨系統', lightTheme: '明亮模式', darkTheme: '深色模式', switchToLight: '切換為明亮模式', switchToDark: '切換為深色模式', accountInfo: '帳號資料', appearance: '外觀', userFallback: '使用者', notSignedIn: '尚未登入',
  login: '登入', register: '建立帳號', welcomeBack: '歡迎回來', startSubFlow: '開始使用 SubFlow', sharedFinance: '共享財務，清楚管理', sharedFinanceDesc: '與團隊一起管理支出、訂閱與共同財務。', sharedMoneyClearly: '共享財務，清楚管理', 
  password: '密碼', // NOSONAR - localized UI copy, not a credential.
   processing: '處理中…', 
  dashboardPersonal: '個人財務總覽', dashboardAll: '所有群組總覽', dashboardGroup: '群組總覽', dashboardDesc: '依個人、單一群組或所有群組查看財務資訊。', addExpense: '新增支出', personal: '個人', singleGroup: '單一群組', currentGroup: '目前群組', allGroups: '所有群組', chooseGroup: '選擇群組', previousMonth: '上個月', nextMonth: '下個月', currentMonth: '本月', cashOutflow: '現金流出', personalShare: '本人份額', reimbursable: '待收回', monthlySubscription: '訂閱月均額', personalMonthlySubscription: '本人訂閱份額', activeSubscriptions: '啟用中訂閱',charges: '扣款數量', upcoming: '即將扣款', manageSubscriptions: '管理訂閱', noUpcoming: '近期沒有扣款', noUpcomingDesc: '新增訂閱後，近期扣款會出現在這裡。', noSummary: '尚無摘要資料', receivable: '應收', payable: '應付', settled: '已結清', source: '來源', privateRecord: '私人',
  groupSpace: '群組空間', groupSpaceDesc: '不同家庭、旅程或團隊可以各自擁有獨立帳本。', noDescription: '尚無說明', edit: '編輯', noGroups: '尚未建立群組。', noGroupsDesc: '建立第一個群組，開始共同記帳與分帳。', createGroup: '建立新群組', groupName: '群組名稱', groupNamePlaceholder: '例如：我們家', groupDescription: '簡短說明', groupDescriptionPlaceholder: '這個群組用來管理…', currency: '幣別', color: '代表色', cancel: '取消', deleteGroup: '刪除群組', deleteGroupConfirm: '確定刪除「{name}」？此操作無法復原。', openGroup: '進入群組', allGroupsLink: '所有群組', groupWorkspace: '群組工作區', groupWorkspaceDesc: '管理共同支出、訂閱、成員與群組設定。', groupOverview: '群組總覽', splitExpenses: '支出與分帳', subscriptions: '訂閱', members: '成員', settings: '設定',
  expensePersonal: '個人支出', expenseGroup: '共同支出', expenseDesc: '記錄支出並掌握每筆費用。', recentExpenses: '近期支出', records: '{count} 筆', uncategorized: '未分類', noExpenses: '還沒有支出', noExpensesDesc: '新增第一筆支出來開始記錄。', editExpense: '編輯支出', createExpense: '新增支出', exportLedger: '匯出帳目明細', exportFailed: '匯出失敗', item: '項目',itemPlaceholder: '例如：午餐', category: '分類', amount: '金額', payer: '付款人', myself: '我自己', date: '日期', notes: '備註', remove: '移除', removeExpenseConfirm: '確定要移除「{name}」嗎？', sharedRecordWarning: '這筆資料來自「{group}」，儲存後會同步更新群組帳目。', splitMode: '分攤方式', splitEqual: '平均分攤', splitAmount: '固定金額', splitPercentage: '百分比', splitShares: '依份數', participants: '參與者', splitValid: '分攤金額正確', splitInvalidAmount: '分攤總和必須等於支出金額', splitInvalidPercentage: '百分比總和必須為 100%', splitZeroShare: '有參與者分到的金額不足最小單位，請調高比重或移除該參與者', splitInvalidShares: '份數必須是 1 到 1,000,000 的整數', 
  subscriptionPersonal: '個人訂閱', subscriptionGroup: '群組訂閱', subscriptionDesc: '以第一個扣款日推算週期，並可排程停止。', allSubscriptions: '所有訂閱', noSubscriptions: '還沒有訂閱', noSubscriptionsDesc: '加入第一筆固定扣款。', editSubscription: '編輯訂閱', createSubscription: '新增訂閱', name: '名稱', namePlaceholder: '例如 Netflix', cycle: '週期', status: '狀態', monthly: '每月', quarterly: '每季', yearly: '每年', firstBilling: '第一個扣款日', nextBilling: '下次扣款', stop: '停止訂閱', cancelStop: '取消停止排程', stopSubscription: '排程停止訂閱', chooseFinalBilling: '選擇最後一期扣款日', loadMore: '載入更多期數', noBillingDates: '沒有可選的扣款日期', finalBilling: '最後一期', deleteSubscriptionConfirm: '確定刪除「{name}」？', active: '啟用', paused: '暫停', cancelled: '已取消', ending: '即將停止', ended: '已結束', subscriptionChangeScope:'套用變更範圍', subscriptionOnlyThisPeriod:'僅此一期', subscriptionThisAndFuture:'此期及往後', subscriptionThroughPeriod:'此期到指定期為止', effectiveBillingDate:'生效扣款日', endBillingDate:'結束扣款日', subscriptionChangeScopeHelp:'已入帳期數會保留原始快照；如需修改，請直接編輯對應支出。', subscriptionBoundedHelp:'只有生效扣款日到結束扣款日之間（含頭尾）的期數會套用此變更，範圍外的期數維持原設定；已入帳的期數也會一併回溯覆寫。',
  periodHistory:'期數紀錄', periodHistoryDesc:'各期實際適用的金額與入帳狀態。同一筆訂閱在不同期數可能有不同價格。', noPeriods:'尚無期數資料', periodPosted:'已入帳', periodPending:'尚未入帳', periodFailed:'入帳失敗', periodHasFailures:'有期數入帳失敗', loadMorePeriods:'載入更多期數', currentPeriodPrice:'目前期數價格',
  subscriptionBackfillCheckbox:'同時補記從開始日到今天的期數', subscriptionBackfillCheckboxHelp:'將開始日到今天之間尚未入帳的期數，依目前設定的金額與分攤補上真實支出紀錄，讓過去帳目也能完整顯示於支出列表與匯出結果。', subscriptionBackfillButton:'補記 {count} 期歷史', subscriptionBackfillDone:'已補記 {count} 期',
  offlineMode:'離線模式', offlineIndicatorHelp:'目前離線，畫面顯示的是最近一次同步的資料。新增、編輯、刪除仍可進行，會在恢復連線後自動送出。', pendingSyncCount:'{count} 筆待同步', pendingSyncHelp:'點擊立即同步', 
  pendingSyncBadge:'尚未同步', pendingSyncBadgeHelp:'這筆資料目前只存在本機，會在恢復連線後自動同步到伺服器。', syncErrorBadge:'同步失敗', syncErrorBadgeHelp:'同步失敗：{reason}。將於下次同步時重試，或可手動點擊同步按鈕。',
  syncLegendTitle:'同步狀態說明', syncLegendPending:'尚未同步：只存在本機，恢復連線後會自動送出。', syncLegendError:'同步失敗：請稍後重試，或檢查資料是否已被他人變更。',
  offlineActionDisabled:'離線時無法使用此功能，請恢復連線後再試。',
  membersInvites: '成員與邀請', membersDesc: '邀請連結有效七天，只能由相同 Email 的帳號接受一次。', groupMembers: '群組成員', unnamedMember: '未命名成員', owner: '擁有者', member: '成員', thisMember: '此成員', removeMemberConfirm: '確定要移除「{name}」？', noMemberData: '沒有成員資料', noMemberDataDesc: '進入群組後即可查看。', inviteMember: '邀請新成員', sendInvitation: '寄送邀請', tempMember: '臨時成員', tempMemberBound: '臨時成員．已綁定', addTempMember: '新增臨時成員', addTempMemberDesc: '只需輸入名稱即可新增佔位參與者，讓分帳可以在對方實際加入前就開始進行；之後可邀請真實帳號與其綁定。', bindTempMember: '邀請並綁定', bindingInviteNotice: '這封邀請被接受後將會綁定至「{name}」。',invitationHistory: '邀請紀錄', resend: '重送', revoke: '撤銷', noInvitations: '尚無邀請紀錄。', memberManagement: '成員管理', developmentLink: '開發測試連結', pending: '待接受', deliveryFailed: '寄送失敗', accepted: '已接受', revoked: '已撤銷', expired: '已過期', invitation: '邀請', joinGroup: '加入 SubFlow 群組', inviteDesc: '系統會確認目前登入帳號的 Email 與邀請對象一致。', acceptInvitation: '接受邀請', joined: '已加入，正在前往群組…',
  transferOwnership: '轉移擁有權', transferOwnershipDesc: '擁有者只能有一位，且只能透過邀請轉移；對方接受後才會正式生效。', transferTo: '轉移對象', chooseMember: '選擇成員', startTransfer: '發送轉移邀請', transferPendingFor: '轉移邀請待「{name}」接受中。', cancelTransfer: '取消轉移', transferOfferedBy: '「{name}」邀請你成為群組擁有者。', acceptTransfer: '接受', declineTransfer: '婉拒',
  memberTransfer: '轉移成員身份', memberTransferDesc: '將某位成員在本群組的所有支出、訂閱、還款紀錄整批轉移給另一位成員，並將原成員移出群組；對方需接受邀請才會正式生效。', transferMemberFrom: '原成員', transferMemberTo: '新成員', startMemberTransfer: '發送轉移邀請', pendingMemberTransfers: '進行中的轉移', memberTransferPendingFor: '「{from}」的資料轉移邀請，待「{to}」接受中。', memberTransferOfferedBy: '「{by}」提議將「{from}」的資料轉移給你。', noMemberTransfers: '目前沒有進行中的轉移。',
  balances: '成員餘額', balanceAsOfMonth: '截至月底餘額', balanceAsOfMonthDesc: '以下餘額為截至 {month} 月底的累計結果。', settlements: '還款紀錄', recordSettlement: '記錄還款', fromMember: '付款人', toMember: '收款人', recordedBy: '記錄者', settlementDate: '還款日期', noSettlements: '尚無還款紀錄', noBalances: '目前沒有應收應付', deleteSettlementConfirm: '確定刪除這筆還款紀錄嗎？', editSettlement: '編輯還款紀錄', settlementMemberFilter: '成員', settlementSort: '排序方式', settlementSortNewest: '還款日期（最新）', settlementSortOldest: '還款日期（最舊）', settlementSortCreatedNewest: '建立時間（最新）', settlementSortCreatedOldest: '建立時間（最舊）',
  confirm: '確認', delete: '刪除', actionSucceeded: '操作成功', actionFailed: '操作失敗：{reason}', networkError: '網路連線失敗，請稍後重試', invalidResponse: '伺服器回應格式錯誤', requestFailed: '請求失敗', invalidRequest: '輸入資料不正確', conflict: '資料狀態衝突', notFound: '找不到指定資源', internalError: '服務暫時無法處理請求', forbiddenError: '沒有權限執行此操作',
  languageZhMarker: '繁', languageEnMarker: 'A', groupTimezone: '群組時區', groupTimezoneDesc: '群組月份、訂閱週期與共同帳務以此時區為準。', originalTimezone: '原始群組時間：{date} · {timezone}', yourTimezone: '你的時區：{timezone}', groupTimezoneValue: '群組帳務時區：{timezone}', timezoneMismatchTitle: '你的時區似乎變更了', timezoneMismatchSaved: '個人設定目前儲存的時區：{timezone}', timezoneMismatchCurrent: '目前裝置偵測到的時區：{timezone}', updateTimezone: '更新為目前時區', later: '稍後再說',
  search:'搜尋',add:'新增',addCategory:'新增分類',rateUnavailable:'找不到可用匯率，請輸入手動匯率',exchangeRate:'匯率',automaticRate:'系統匯率',manualRate:'手動匯率',rateLoading:'正在取得系統匯率…',rateStale:'使用最近可用資料',rateManualHint:'此匯率將隨這筆紀錄一併保存。',rateManualInvalid:'請輸入大於 0 的手動匯率。',sameCurrencyRate:'相同幣別，無需換匯。',convertedAmount:'換算後統計金額：{amount}',reportingAmount:'統計金額',reportingCurrency:'統計幣別',rateEffectiveDate:'匯率日期',rateProvider:'匯率來源',currencyChangeConfirm:'將重算 {count} 筆群組紀錄，確定變更統計幣別？',currencyChangeBlocked:'尚有 {count} 筆紀錄缺少匯率，無法變更統計幣別。',category_food_dining:'餐飲',category_transport:'交通',category_housing:'住家',category_utilities:'水電與帳單',category_shopping:'購物',category_entertainment:'娛樂',category_health:'健康',category_education:'教育',category_travel:'旅行',category_insurance:'保險',category_software_digital:'軟體與數位服務',category_memberships:'會員',category_taxes_fees:'稅務與手續費',category_gifts_donations:'禮物與捐款',category_other:'其他',
  setup:'初始化設定', setupTitle:'建立管理員', setupDesc:'設定第一位管理員與系統預設值。完成後此程序將永久關閉。', siteName:'站點名稱', applicationName:'PocketBase 應用程式名稱', applicationNameHelp:'與 PocketBase 後台的 Application name 使用同一個設定值。', allowRegistration:'允許新使用者註冊', setupLinkRequired:'需要初始化連結', setupLinkRequiredDesc:'請使用伺服器首次啟動日誌中的一次性初始化連結。', completeSetup:'完成初始化', 
  showPassword:'顯示密碼', // NOSONAR - localized UI copy, not a credential.
   
  hidePassword:'隱藏密碼', // NOSONAR - localized UI copy, not a credential.
   setupCompleted:'初始化完成', setupRedirecting:'正在開啟你的財務總覽…',
  roleManagement:'角色管理',groupRoleManagementDesc:'建立與指派群組內的存取權限。',createRole:'新增角色',editRole:'編輯角色',roleName:'角色名稱',roleGroup:'角色分組',roleGroupHelp:'選擇既有分組或輸入新分組。',permissions:'權限',noPermissions:'尚無權限',protectedRole:'受保護',noRoles:'尚無角色',deleteRoleConfirm:'確定刪除「{name}」嗎？',memberManagePermissionRequired:'你沒有管理成員的權限。',categoryManagementDesc:'管理自訂分類與辨識圖示。',editCategory:'編輯分類',categoryIcon:'分類圖示',noCategories:'尚無自訂分類',notifications:'通知',pendingInvitations:'待確認邀請',pendingInvitationsDesc:'你可以直接接受或婉拒群組邀請。',declineInvitation:'婉拒邀請',declined:'已婉拒',ungrouped:'未分組',
  permission_group_view:'檢視群組',permission_group_settings_manage:'管理群組設定',permission_group_members_manage:'管理成員與邀請',permission_group_roles_manage:'管理群組角色',permission_group_audit_read:'檢視稽核日誌',permission_ledger_expenses_read:'檢視支出',permission_ledger_expenses_write:'建立與編輯支出',permission_ledger_records_historical_write:'編輯歷史記錄',permission_ledger_expenses_delete:'刪除支出',permission_ledger_subscriptions_read:'檢視訂閱',permission_ledger_subscriptions_write:'建立與編輯訂閱',permission_ledger_subscriptions_delete:'刪除訂閱',permission_ledger_settlements_read:'檢視還款',permission_ledger_settlements_write:'建立與編輯還款',permission_ledger_settlements_delete:'刪除還款',permission_categories_manage:'管理分類',
  permissionDesc_group_view:'可檢視群組內資訊。',permissionDesc_group_settings_manage:'可更新群組設定。',permissionDesc_group_members_manage:'可邀請、移除成員與管理邀請。',permissionDesc_group_roles_manage:'可建立角色與指派成員角色。',permissionDesc_group_audit_read:'可檢視群組稽核日誌。',permissionDesc_ledger_expenses_read:'可檢視群組支出。',permissionDesc_ledger_expenses_write:'可建立與更新群組支出。',permissionDesc_ledger_records_historical_write:'可編輯已經結束的過去紀錄。',permissionDesc_ledger_expenses_delete:'可刪除群組支出。',permissionDesc_ledger_subscriptions_read:'可檢視群組訂閱。',permissionDesc_ledger_subscriptions_write:'可建立與更新訂閱。',permissionDesc_ledger_subscriptions_delete:'可刪除訂閱。',permissionDesc_ledger_settlements_read:'可檢視還款。',permissionDesc_ledger_settlements_write:'可建立與更新還款。',permissionDesc_ledger_settlements_delete:'可刪除還款。',permissionDesc_categories_manage:'可管理群組分類。',
  emailOtpLogin:'以 Email 驗證碼登入',oauthLoginOptions:'或使用第三方帳號登入',mfaVerification:'第二步驗證',verificationCode:'驗證碼',verify:'驗證',resendCode:'重新寄送驗證碼',sendVerificationCode:'寄送驗證碼',emailOtpRequestTitle:'以 Email 驗證碼登入',emailOtpRequestDesc:'輸入 Email 後，我們會寄送一次性驗證碼。',emailOtpVerificationTitle:'輸入驗證碼',emailOtpVerificationDesc:'請輸入寄到你 Email 的驗證碼。',mfaVerificationDesc:'請輸入第二步登入驗證碼。',
  backToPasswordLogin:'返回密碼登入', // NOSONAR - localized UI copy, not a credential.
  otpInvalidOrExpired:'驗證碼無效或已過期。',invalidCredentials:'Email 或密碼不正確。',otpRequestFailed:'無法寄送驗證信，請確認 Email 後重試。',mfaExpired:'第二步驗證已過期，請重新登入。',registrationDisabled:'目前不開放建立新帳號。',authenticationUnavailable:'驗證服務暫時無法使用，請稍後再試。',or:'或',oidcVerifiedEmailRequired:'此 OIDC 帳號未提供已驗證的 Email，無法建立帳號。',captchaVerificationFailed:'反機器人驗證失敗，請重試。',loginSecurity:'登入與安全性',
  resetPassword:'設定／重設密碼', // NOSONAR - localized UI copy, not a credential.
  
  resetPasswordSent:'已寄出密碼重設信，請檢查 Email。', // NOSONAR - localized UI copy, not a credential.
  
  passwordResetUnavailable:'目前無法使用密碼重設。', // NOSONAR - localized UI copy, not a credential.
  
  allowPasswordRegistration:'允許 Email／密碼註冊', // NOSONAR - localized UI copy, not a credential.
  allowOidcRegistration:'允許 OIDC 新帳號建立',captcha:'反機器人驗證',captchaProvider:'CAPTCHA 供應商',captchaSiteKey:'Site key',captchaSecret:'Secret key',captchaConfigured:'已設定密鑰',captchaNotConfigured:'尚未設定密鑰',captchaFlows:'各流程驗證設定',captchaFlowsHelp:'選擇哪些登入相關流程需要反機器人驗證、何時載入驗證元件，以及採用隱藏式還是互動式。',captchaFlowRegister:'註冊', // NOSONAR - localized UI copy, not a credential.
  captchaFlowPasswordReset:'密碼重設請求', // NOSONAR - localized UI copy, not a credential.
  captchaFlowOtpRequest:'Email OTP 登入請求',captchaFlowLogin:'密碼登入',captchaTrigger:'載入時機',captchaTriggerLoad:'表單出現時立即載入',captchaTriggerSubmit:'僅於送出時觸發',captchaMode:'顯示模式',captchaModeInteractive:'互動式',captchaModeInvisible:'隱藏式',
  auditSearch:'搜尋稽核日誌',auditSearchPlaceholder:'依據操作、資源或操作者搜尋',auditAction:'操作',auditResource:'資源',auditOutcome:'結果',auditFrom:'起始日期',auditTo:'結束日期',allAuditValues:'全部',applyFilters:'套用篩選',clearFilters:'清除篩選',previousPage:'上一頁',nextPage:'下一頁',auditResults:'共 {count} 筆紀錄',pagination:'分頁',pageSize:'每頁筆數',pageSizeCount:'{count} 筆/頁',pwaUpdateAvailable:'有新版本可用。',pwaOfflineReady:'SubFlow 已可離線使用。',pwaReload:'重新整理',pwaInstall:'安裝應用程式',pwaInstallDesc:'加入主畫面或桌面，像原生 App 一樣開啟',
  memberCount:'{count} 位成員',daily:'每日',everyNDays:'每 N 天',weekly:'每週',everyNWeeks:'每 N 週',everyNHours:'每 N 小時',billingInterval:'重複間隔',everyNDaysValue:'每 {count} 天',everyNWeeksValue:'每 {count} 週',everyNHoursValue:'每 {count} 小時',
  subscriptionPastPeriod: '已過期數', subscriptionHistoricalHelp: '你具有編輯歷史記錄權限，可選擇過去的扣款日修正該期的分攤方式。已入帳期數會保留原始快照；如需修改，請直接編輯對應支出。', subscriptionPastScopeLocked: '修改過去期數時只會套用到該期，不會變更之後的扣款設定。',
  about: '關於系統', aboutTagline: 'SubFlow 是一套個人與群組共用的記帳系統，用於追蹤共同支出、訂閱與分帳結果。', aboutVersion: '版本', aboutDeveloper: '開發者', aboutResources: '資源與連結', aboutChangelog: '更新日誌', aboutChangelogDetail: '查看各版本的變更內容', aboutSource: 'GitHub 原始碼', aboutImage: 'Docker Image', aboutSupport: '聯絡支援', aboutSupportDetail: '回報問題或提出建議', aboutCopyright: '© {year} SubFlow. 保留所有權利。',
  accountActions: '帳號管理', accountActionsDesc: '前往系統管理後台，或登出目前帳號。',
  connectedProviders: '第三方登入', connectedProvidersDesc: '將其他登入方式連結到目前帳號，之後即可用該方式直接登入，不需要再輸入密碼。', providerConnected: '已連結', providerNotConnected: '未連結', connectProvider: '連結', disconnectProvider: '取消連結', providerLinked: '已連結第三方帳號。', providerUnlinked: '已取消連結。', providerLinkedElsewhere: '這個帳號已經連結到其他 SubFlow 使用者，無法連結到目前帳號。', providerUnlinkFailed: '取消連結失敗，請稍後再試。', providerLinkFailed: '連結失敗，請稍後再試。',
  permission_ledger_settlements_create:'新增還款',permission_ledger_settlements_update:'編輯自己建立的還款',permission_ledger_settlements_manage:'管理所有還款',permissionDesc_ledger_settlements_create:'可新增付款人為自己的還款。',permissionDesc_ledger_settlements_update:'可編輯自己建立的還款。',permissionDesc_ledger_settlements_manage:'可代他人新增還款並管理所有還款。',
  permission_ledger_share_manage: '管理分享頁面',
  permissionDesc_ledger_share_manage: '可建立與管理唯讀分享連結。',
  shareLedgerGroup: '群組帳本', shareLedgerPersonal: '個人帳本', exportAllGroups:'選取所有群組', sharePages: '分享頁面', sharePagesDesc: '建立私密、密碼保護或限指定帳號檢視的唯讀帳本連結。',
  createShare: '建立分享', newShare: '建立分享頁', shareName: '名稱', shareNamePlaceholder: '例如：旅行支出', shareAccess: '檢視權限', shareAccessLink: '私密連結', 
  shareAccessPassword: '連結＋密碼', // NOSONAR - localized UI copy, not a credential.
   shareAccessAccounts: '指定 SubFlow 帳號', 
  sharePassword: '密碼', // NOSONAR - localized UI copy, not a credential.
   
  sharePasswordNew: '新密碼（留白則保持不變）', // NOSONAR - localized UI copy, not a credential.
   
  shareEnabled: '啟用', shareExpires: '到期日（選填）', shareRange: '資料期間', shareRangeAll: '全部歷史', shareRangeRolling: '最近期間', shareRangeFixed: '固定日期', shareRecentDays: '最近天數', shareFrom: '起始日期', shareTo: '結束日期', shareContent: '分享內容', shareSummary: '摘要', shareExpenses: '支出', shareSubscriptions: '訂閱', shareSettlements: '結算與成員欠款', shareIdentities: '成員與付款人姓名', shareNotes: '備註', shareAttachments: '允許檢視及下載附件', shareAttachmentsDesc: '包含之後新增的附件，檢視者可下載保存。', shareAttachmentCount: '{count} 個附件', shareAttachmentLoading: '正在載入附件…', shareAttachmentError: '無法載入附件。', shareAttachmentPreview: '預覽', shareAttachmentDownload: '下載', shareAttachmentPeriod: '帳期 {date}', 
  shareLinkCopied: '分享連結已複製：{url}', shareEdit: '編輯', shareRegenerate: '重建連結', shareDelete: '刪除', shareDeleteConfirm: '確定要刪除「{name}」嗎？', noShares: '尚未建立分享頁面。', shareLoading: '載入中…', shareStatusEnabled: '已啟用', shareStatusDisabled: '已停用',
  shareEditorNewTitle:'建立可分享的檢視頁',shareEditorEditTitle:'調整分享設定',shareEditorDesc:'選擇誰能查看、哪些資料可見，以及連結的有效時間。',
  shareKeyMissing:'分享功能無法使用：後端未載入 SUBFLOW_SETTINGS_ENCRYPTION_KEY。請在後端環境設定原有金鑰並重新啟動。',shareUrlUnreadable:'既有分享連結無法解密。請恢復原本的 SUBFLOW_SETTINGS_ENCRYPTION_KEY；分享連結與加密的 CAPTCHA 設定都依賴此金鑰。',shareLoadFailed:'無法載入分享連結，請檢查後端服務後重試。',
  shareAccessDesc:'為這張分享頁選擇最合適的讀取方式。',shareAccessDescLink:'持有連結的人皆可查看。',
  shareAccessDescPassword:'每次查看都需要密碼。', // NOSONAR - localized UI copy, not a credential.
  shareAccessDescAccounts:'僅限指定的 SubFlow 帳號。',
  shareAccessPasswordHelp:'密碼只會以安全雜湊形式儲存。更改後，既有存取階段會立即失效。', // NOSONAR - localized UI copy, not a credential.
  shareAccessAccountsHelp:'請以逗點或換行分隔 Email；對方必須是現有的 SubFlow 帳號。',
  shareRangeDesc:'僅顯示符合選定期間的帳務與摘要。',shareRangeRollingValue:'最近 {days} 天',shareRangeFixedValue:'{from} 至 {to}',shareAvailability:'連結狀態',shareAvailabilityDesc:'可隨時停用連結，或設定自動到期。',shareNoExpiry:'不設到期日',shareExpiryValue:'於 {date} 到期',shareStartRequired:'請選擇起始日期。',shareEndRequired:'請選擇結束日期。',shareEndBeforeStart:'結束日期不可早於起始日期。',shareValidationError:'請檢查此欄位。',shareLinkCopyManual:'分享已建立。請手動複製連結：{url}',
  shareContentDesc:'選擇讀者在分享頁中可以看到的區塊。',shareContentSummaryDesc:'期間內的快速總覽',shareContentExpensesDesc:'每筆支出的明細',shareContentSubscriptionsDesc:'訂閱與後續扣款資訊',shareContentSettlementsDesc:'成員間的結算紀錄與目前欠款餘額',sharePrivacy:'隱私欄位',sharePrivacyDesc:'預設會隱藏身分與個人備註。',shareIdentitiesDesc:'顯示付款人、成員與分帳對象',shareNotesDesc:'顯示每筆帳務的備註內容',
  shareSaving:'儲存中…',shareActiveLinks:'分享連結',shareListTitle:'已建立的分享頁',shareListDesc:'每個連結有獨立的存取與資料顯示設定。',shareViewerCount:'{count} 位讀者',noSharesDesc:'建立只讀連結，以安全地分享您想顯示的帳務內容。',createFirstShare:'建立第一個分享頁',
  sharePublicLoading:'正在開啟分享帳本…',sharePublicUnavailable:'此分享頁目前無法存取',sharePublicUnavailableDesc:'連結可能已失效、已關閉，或您沒有檢視權限。',sharePublicRetry:'重新載入',shareCurrentBalances:'成員目前餘額',shareCurrentBalancesDesc:'獨立整理本期間各成員應收與應付的金額。',sharePublicProtected:'此分享已受保護',sharePublicProtectedDesc:'請輸入擁有者提供的密碼以繼續。',sharePublicOpen:'開啟分享頁',sharePublicLedger:'分享帳本',shareHome:'回到 SubFlow 首頁',sharePublicReadOnly:'唯讀檢視',sharePublicSummary:'期間摘要',sharePublicRecords:'帳務明細',sharePublicNoRecords:'此分享期間沒有可顯示的資料。',sharePublicPaidBy:'付款人：{value}',sharePublicFromTo:'{from} → {to}',
shareAllRecords:"全部明細",shareBalances:"成員欠款",shareBalanceReceivable:"待收回",shareBalancePayable:"待支付",shareRecordsHelp:"可搜尋明細，或切換區塊快速查看。",shareRecordFilter:"明細區塊",shareSearchRecords:"搜尋名稱、類別、成員或狀態",shareSortNewest:"最新在前",shareSortOldest:"最舊在前",shareNoMatches:"找不到符合條件的明細。",
  sharePasswordHelp:'請使用至少 8 碼。可使用切換顯示或隱藏密碼。', // NOSONAR - localized UI copy, not a credential.
  shareReaders:'指定讀者',shareReaderSearchPlaceholder:'搜尋群組成員、聯絡人或輸入 Email',shareAddReader:'加入讀者',shareNoReaders:'尚未選擇讀者',shareAddContact:'快速新增聯絡人',shareReaderValidation:'無法驗證部分讀者',contactName:'聯絡人名稱',contactEmail:'Email',contactSave:'儲存聯絡人',contactSaveFailed:'無法儲存聯絡人',contacts:'聯絡人',contactManagement:'個人聯絡人',contactManagementDesc:'管理私人聯絡人，建立分享時可快速選擇。',contactSearch:'搜尋聯絡人',noContacts:'聯絡人',deleteContactConfirm:'確定要刪除此聯絡人？',deleteContactAction:'刪除',shareReaderRequired:'建立分享連結前請先選擇至少一位讀者。',shareCopyLink:'複製連結',shareOpenLink:'開啟分享頁',shareRememberLink:'記憶既有連結',shareRemembered:'既有連結已保存。',shareRememberUrlPrompt:'請貼上既有分享 URL 以記憶連結：',shareRememberUrlInvalid:'請輸入有效的 SubFlow 分享 URL。',shareRegenerateConfirm:'重建後目前的 URL 將失效，確定要繼續嗎？',  income:'收入',incomePersonal:'個人收入',incomeDesc:'記錄收入並掌握每一筆帳務的狀況。',recentIncomes:'近期收入',createIncome:'新增收入',noIncomes:'尚無收入紀錄',noIncomesDesc:'新增第一筆收入，開始記帳。',expense:'支出',editIncome:'編輯收入',deleteIncome:'刪除收入',deleteIncomeConfirm:'確定要刪除收入「{name}」？',timeline:'時間軸',personalLedgerDesc:'依日檢視支出、收入與訂閱扣款。',addRecord:'新增紀錄',quickAdd:'快速新增',noRecords:'尚無紀錄',noRecordsDesc:'新增支出、收入或訂閱開始記帳。',saveRecord:'儲存紀錄',ledger:'帳簿',groupLedger:'群組帳簿',groupIncomes:'群組收入',addGroupIncome:'新增群組收入',groupLedgerDesc:'依日查看群組支出、收入與訂閱扣款。',today:'今天',chooseDate:'選擇日期',previousDay:'前一天',nextDay:'後一天',backToToday:'回到今天',ledgerRecords:'{count} 筆紀錄',ledgerEmpty:'這一天尚無紀錄。',ledgerEmptyDesc:'新增支出、收入或訂閱開始記帳。',recorded:'已入帳',scheduled:'待扣款',pendingLedger:'同步中',failed:'同步失敗',receivedBy:'收款人',
  loading:'載入中…',
  pause:'暫停',
  resume:'繼續',
  period:'期間',
  removeIncomeConfirm:'確定要移除收入「{name}」？',

  periodSkipped:'已略過',
  periodDeleted:'已刪除',

  errorRateLimited:'嘗試次數過多，請稍後再試。',
  errorAuditUnavailable:'稽核紀錄暫時無法寫入，操作未完成。請稍後再試。',
  errorConfigurationError:'伺服器尚未完成此功能的設定，請聯絡管理員。',
  errorSetupDisabled:'初始設定已完成，此頁面已停用。',
  errorSetupTokenInvalid:'設定連結無效或已過期，請使用伺服器記錄中的最新連結。', // NOSONAR - localized UI copy, not a credential.
  errorClientUpdateRequired:'請重新載入頁面以使用最新版本。',
  errorMaintenance:'系統維護中，請稍後再試。',
  errorInvalidUpload:'上傳的檔案無效，請重新選擇。',
  errorShareKeyMissing:'伺服器缺少分享連結加密金鑰，無法保存連結。請聯絡管理員。',

  sharePasswordIncorrect:'密碼不正確，或嘗試次數過多。請確認密碼後稍後再試。', // NOSONAR - localized UI copy, not a credential.

  errorSubscriptionVersionMissing:'找不到此期適用的訂閱版本，請檢查訂閱設定。',
  errorSubscriptionSplitInvalid:'此期的分攤設定無效，請檢查成員與分攤比例。',errorSubscriptionPostFailed:'訂閱自動入帳失敗，請檢查訂閱的付款人與分攤設定。',

  inviteEmailPlaceholder:'name@example.com',

  inviteInvalidTitle:'這個邀請已無法使用',
  inviteInvalidDesc:'連結可能已過期、已被使用或已被撤銷。請向群組擁有者索取新的邀請。',
  inviteWrongAccountTitle:'此邀請屬於其他帳號',
  inviteWrongAccountDesc:'請使用收到邀請的電子郵件登入後再接受。',
  backToHome:'返回首頁',
  notFoundTitle:'找不到此頁面',
  notFoundDesc:'網址可能有誤，或頁面已移動。',
  adminAccessCheckFailed:'目前無法確認管理權限，請檢查連線後再試一次。',
  adminAccessDenied:'你沒有系統管理權限。',
  roleNameRequired:'請輸入角色名稱。',
  rolesLoadFailed:'無法載入角色。',
} as const

export type MessageKey = keyof typeof zhTW
