# Changelog

本檔案記錄 SubFlow 的所有重要變更。

格式依循 [Keep a Changelog](https://keepachangelog.com/zh-TW/1.1.0/)，版本編號依循 [Semantic Versioning](https://semver.org/lang/zh-TW/)。

## [Unreleased]

### 新增

- 群組支出可一次性匯入 CSV（SubFlow 匯出檔或自行對應欄位的一般 CSV）：先預覽、比對成員與分類，確認後整批寫入或全部不寫入；重複匯入的列會略過；與帳本現有紀錄相同的列標示為疑似重複，預設不匯入。SubFlow 匯出檔的還款也可匯入。新增 migration `0009_import_records`。
- CSV 匯出新增「匯率」與「匯率基準幣別」欄位。
- 支出、訂閱與固定收入的分攤新增「份數」模式（equal、amount、percentage 之外）。
- 聊天分帳 Bot（Telegram、Discord、LINE）：各自使用自行建立的 Bot，不經中繼服務。可在聊天室開新群組或綁定既有群組、記帳與拆帳、查明細與餘額、取得結算建議與記錄還款，並選擇是否推播新紀錄。尚未連結帳號的成員也能記帳；帳號以網頁產生的一次性代碼在私訊中連結。新增 migration `0010`。設定方式見 `docs/chat-bot-setup.md`。
- 聊天內嵌網頁 `/chat-web`（Telegram Mini App、LINE LIFF 或一次性連結）：查看餘額與支出、新增及修改自己的支出。僅此頁面放寬 CSP 以載入 LINE LIFF SDK，並允許 `https://web.telegram.org` 以框架嵌入。
- 系統管理新增聊天 Bot 設定頁（金鑰加密儲存且不再回傳），帳號設定可管理聊天帳號連結，群組可管理聊天室綁定。

### 修正

- CSV 匯出的金額改依幣別小數位數呈現（例如 JPY 不再少兩位、KWD 使用三位）。
- CSV 匯出的文字欄位加上公式注入防護。
- 訂閱入帳失敗的錯誤代碼現在顯示翻譯後的訊息。

## [0.2.0-rc.1] - 2026-12-02

### Security

- Locked `system_role`, `placeholder`, `linked_user_id` and password changes on the native users collection, restricted direct account creation to OAuth sign-up, limited account deletion to superusers, and audited native user writes and email verification.
- Required sign-in for the TLS certificate routes so anonymous requests can no longer write audit rows.
- Audited rejected PocketBase batch requests (`batch.rejected`) and each users sub-request a failed batch rolled back.
- Audited every rejected group and system role update, delete and assignment, successful native users creation (`account.created.native`, batched too), and rejected native record writes on other collections (`record.{created,updated,deleted}.native`).
- Audited successful native record writes on every collection other than users, `audit_logs` included, by collection, record id and field names only.
- Capped anonymous audit rows at 30 per client IP per minute. The 31st row becomes one `audit.anonymous.suppressed` marker naming the flooded action, and the rest of that minute's anonymous rows are dropped. The flood stays on record but its exact size does not. Requests are never blocked, and signed-in callers and superusers are never limited.
- Category and notification failure rows now carry a generic reason (`invalid_input`, `conflict`, `forbidden`, `not_found`, `audit_unavailable`, `operation_failed`).

### Added

- Audited failure outcomes for group, member, subscription, expense, registration, setup, admin recovery, invitation and malformed-request paths, and added `invitation.resent`.
- Audited validation, conflict and not-found failures when creating invitations, group roles, system roles and member or ownership transfers, when updating system roles, and when updating or deleting contacts.
- Localized invitation and notification emails in zh-TW and English, chosen from the new `users.locale` profile field, and synced the interface language to it.
- Added a localized 404 page.

### Fixed

- Printed the first-run setup link after the server banner so later startup output no longer hides it, and issued a new one-time link on every start until setup completes, which invalidates the previous link.
- Showed a retryable error on the admin page when the access check itself fails, separate from the no-permission message.
- Made the WebKit layout e2e wait for the viewport resize to render before measuring, which removes the intermittent 320px topbar overflow reading.
- Defined the missing translation keys, type-checked translation keys and localized backend error codes instead of showing raw messages.
- Fixed zero-decimal currency amounts on ledgers and share pages.
- Associated every form label with its control, announced errors to assistive technology and used theme tokens for notices in dark mode.
- Replaced native confirm and prompt dialogs, and guarded settlement, group, subscription, role and profile actions against repeat submits and failed saves.

## [0.2.0-beta.3] - 2026-11-15

### Changed

- Labelled every OAuth sign-in option with its provider name and gave them one button style; Google no longer shows a separate phrase and colours.

### Fixed

- Stopped recording serve errors that happen after a completed upgrade as a failed upgrade; the process now exits for its supervisor to restart instead of locking the next start in maintenance mode.
- Recovered installations that 0.2.0-beta.1 or beta.2 locked with a failure recorded after completion, such as `backup_failed` for a recovery snapshot that was already gone, and audited the recovery.
- Kept an ordinary restart that is interrupted during startup from being mistaken for an interrupted upgrade.
- Prevented a crash when a failed startup released the database while the initial exchange-rate refresh was still running.
- Classified upgrade problem codes at the source of the failure instead of by words in the error message.
- Kept upgrade recovery snapshots out of PocketBase backup archives, checked free space before copying, and removed the snapshot once an upgrade succeeds, so scheduled backups no longer multiply disk usage.
- Refreshed reference exchange rates for every supported currency and base instead of stopping at the first currency SubFlow does not support.
- Set explicit button types and statically analysable autocomplete values on sign-in, setup, dashboard and share forms.
- Stopped the maintenance listener from reporting readiness in the moment before it hands the port to the application, so `/api/health` and `/api/ready` only pass once the business API is served.

## [0.2.0-beta.2] - 2026-11-13

### Added

- Added a read-only upgrade preflight, a lightweight status command, and progress and completion messages for startup and manual retries.
- Added published beta and beta.1 images to the release upgrade rehearsal.

### Fixed

- Preserved the original upgrade failure across restarts and compared prerelease versions according to SemVer.
- Bounded browser status checks and distinguished confirmed maintenance from network, proxy and response errors.

## [0.2.0-beta.1] - 2026-11-12

### Added
- Added audited password recovery with an administrator switch and PocketBase password-policy enforcement.
- Added verified sign-in email changes with security alerts to the previous address.
- Added PocketBase Email OTP and MFA continuation after password or OIDC sign-in.

### Security
- Applied CAPTCHA and rate limits to recovery and OTP requests while preserving generic responses for account-existence privacy.
- Kept reset and email-change tokens in URL fragments and submitted them only in request bodies; audited request, delivery, confirmation, and failure outcomes without storing secrets.

## [0.2.0-beta] - 2026-10-29

This is the first 0.2.0 beta for broader acceptance testing. See the [beta testing guide](https://github.com/kenny1203520/SubFlow/blob/v0.2.0-beta/docs/releases/0.2.0-beta.md).

### Added
- Added an actionable home view and group settlement proposal and approval workflows.
- Added administrator-managed HTTPS certificate upload and reset controls with audited settings changes.

### Changed
- Preserve each CAPTCHA provider's settings when switching providers or disabling verification; add an explicit provider-data clearing action and migration from the Alpha settings format.
- Harden application URL validation, share-cookie signing, upgrade recovery, and the production container runtime.

### Fixed
- Fixed provider selection for older settings responses and added spacing between personal-ledger date navigation and summary cards.

### Beta testing focus
- Test upgrades from an Alpha data copy, including restart and backup/restore procedures.
- Exercise personal and group ledger workflows, settlement approvals, and access permissions.
- Configure multiple CAPTCHA providers, disable and re-enable verification, and verify that clearing one provider leaves the others intact.
- Exercise certificate upload/reset and the supported browser layouts on your deployment setup.

### Validation limits
- CI covers Chromium, Firefox and WebKit with touch emulation; it does not cover physical devices.
- CI does not validate delivery through external SMTP services or real CAPTCHA provider accounts. Test those integrations with non-production credentials.

## [0.2.0-alpha.6] - 2026-10-28

### Added
- Added a pre-bootstrap upgrade coordinator with an exclusive data-volume lock, verified SHA-256 backups, immutable migration journal, maintenance status endpoints, and `upgrade status`, `upgrade retry`, and `upgrade restore` commands.
- Added a maintenance screen that pauses API, SSE, and outbox synchronization without discarding local forms or queued writes.

### Changed
- Upgrade PocketBase to v0.41.0 from its new `ganigeorgiev.com` module path and retain the existing image-decoder security fix.
- Add readiness and liveness checks and document the stop-old-instance, upgrade, and restore procedure.

## [0.2.0-alpha.5] - 2026-10-27

### Security
- Reject TIFF files with invalid palette references before PocketBase image processing; add a decoder regression test.
- Use Vue-generated stable IDs for form controls to remove the CodeQL insecure-randomness findings.

### Changed
- Sync merged Go, frontend and GitHub Actions dependency updates into the prerelease line.
- Update the frontend lockfile to remove the `serialize-javascript` XSS advisory.

## [0.2.0-alpha.4] - 2026-10-23

This is an alpha pre-release. It includes the mobile interface, shared attachment, form and PDF preview repairs merged after Alpha 3. See [Alpha 4 qualification](docs/releases/0.2.0-alpha.4.md) and [functional coverage limits](frontend/e2e/COVERAGE.md).

### Fixed
- Restored production PDF previews by allowing authorized blob reads in CSP; PDF main and worker bundles now use the matching compatibility build.
- Kept category, currency and nested icon menus interactive inside native modal forms, with viewport-aware placement and Escape focus return.
- Made group participant binding reveal and focus the invitation form, without sending an invitation until submitted.
- Gave overview metric cards readable responsive tracks and touch text controls a minimum 16px font, while preserving browser zoom.
- Split overview month navigation from month selection so the picker keeps a readable width and controls remain at least 44px high.
- Removed mobile page-wide overflow clipping; constrained profile/admin/group form grids and dropdowns, and let list toolbars wrap so controls stay on screen.
- Kept long unbroken group names within cards and page headings, including Firefox with the pinned Linux fonts.
- Added real-backend form cancellation and uploaded PDF preview checks across all five browser projects.
- Fixed shared ledger amounts and attachment actions overlapping on narrow screens; long record titles now wrap and attachment actions have their own row.
- Fixed attachment dialogs appearing while closed and covering shared ledgers, introduced in Alpha 3. Dialog layout now applies only while open; closing restores focus to its trigger in WebKit too.
- Added populated attachment-share checks for all sharing modes and a required production-container regression.

## [0.2.0-alpha.3] - 2026-10-23

This is an alpha pre-release. Includes the attachment improvements and fixes merged after Alpha 2. See [Alpha 3 qualification](docs/releases/0.2.0-alpha.3.md) and [functional coverage limits](frontend/e2e/COVERAGE.md).

### Added
- Added reusable attachment dropzones and draft file lists to expense, income and dashboard forms. Selecting files does not upload them before the record is saved; cancelling clears the draft selection.
- Added in-app PDF page rendering and basic DOCX text, XLSX cell and PPTX text previews, including shared attachments. Office previews do not reproduce the original document layout.
- Added browser regressions for attachment draft selection/cancellation and real PDF canvas rendering across all five browser projects.

### Fixed
- Fixed valid ledger edits losing their save action during an SSE background refresh. A drawer's own pending write now controls duplicate-submit prevention; rejected writes retain values for retry.
- Corrected PDF navigation to say previous/next page in both supported languages.

### Changed
- Isolated browser fixtures by unique names and separate temporary PocketBase instances per CI job, preventing failed attempts from contaminating other browsers.
- Pinned all five browser jobs to the matching official Playwright runtime and set its Firefox container home explicitly. Every browser job remains a required publishing gate.

### Validation limits
- Browser tests use desktop engines and touch emulation, not physical devices. The complete route/role/failure matrix and reviewed visual baselines remain unfinished.
- Office extraction has unit coverage; full upload-to-preview flows for every document format, malformed-file permutation and large document remain outside browser coverage. PDF canvas rendering is tested with a component harness.

## [0.2.0-alpha.2] - 2026-10-23

This is an alpha pre-release. Data model and behavior may change before 0.2.0. Release preparation and outstanding validation are tracked in [the Alpha 2 plan](docs/releases/0.2.0-alpha.2.md).

### Added
- Added a notification center with unread, pending and resolved filters, notification preferences, and separate viewed/read and action-resolution states.
- Added persistent notification email delivery with scheduled retries and an administrator view for failed jobs. Security notifications include password resets and system-role changes; subscription and recurring-income posting failures provide actionable notices.
- Added Playwright checks for 28 route targets at six viewport widths across Chromium, Firefox and WebKit, with screenshots retained by CI and an explicit functional coverage matrix.
- Added Chromium and WebKit touch-emulation projects, production-container setup/registration checks, real loopback SMTP integration tests, and an Alpha 1 upgrade/offline restore rehearsal.
- Added strict release metadata and publication checks, manual retry against existing tags, immutable image references, and an explicit final release outcome.

### Changed
- Unified personal and group ledger date navigation, preserved selected dates and other URL queries, and used each workspace's effective timezone for today's date.
- Improved shared page spacing, 44px square theme controls, mobile group navigation, audit layouts, long-text wrapping, and native confirmation-dialog focus behavior.

### Fixed
- Fixed empty income lists and ledger refreshes that incorrectly sent ISO timestamps where a local calendar date was required.
- Fixed direct reloads of notification-email administration redirecting to the personal ledger; admin sections now load their own resources and show distinct loading, failure, retry and success states.
- Fixed overflow in shared-page management and improved notification preferences on narrow screens.
- Removed random username collisions from the large-group permission pagination test without weakening its permission assertions.
- Fixed the hidden share-enabled checkbox widening the mobile layout and obstructing touch actions; compact language controls now retain an accessible name.
- Explicit sign-out now records a backend audit before clearing the local session, with visible failure feedback and duplicate-submit prevention.
- Resolved frontend dependency audit findings and made the moderate-or-higher audit gate mandatory.

### Validation limits
- Route rendering checks are not complete functional verification. Restricted group roles, several mutation/failure paths and full reviewed visual baselines remain incomplete. SMTP tests use loopback transport; external provider deliverability and physical devices were not verified. See [Playwright coverage](frontend/e2e/COVERAGE.md) and the release plan.

## [0.2.0-alpha.1] - 2026-10-21

This is an alpha pre-release. Data model and behavior may change before 0.2.0.

### Added
- Added a personal ledger and group income records with allocation splits, recurring income, forecasts, and CSV export support.
- Added file attachments for ledger records and subscriptions, with scoped access, audited file operations, and historical subscription-period support.
- Added optional attachment listing, preview, and download to shared pages while preserving each share's access rules. Attachment sharing remains disabled by default; batch downloads and visitor uploads are not included.

### Changed
- Separated income categories from expense categories and expanded income, settlement, and dashboard calculations for split income.
- Updated PocketBase collections and fields for income splits, recurring income, attachments, and share attachment permissions. Existing share records do not expose attachments unless an owner or eligible group manager enables the setting.

## [0.1.19] - 2026-08-26

### Fixed
- Resolved Go staticcheck and unused-function findings in the public share implementation.
- Promoted the validated share-page release through the release branch and master workflow.


## [0.1.18] - 2026-08-26

### Fixed
- Improved public share page responsive layout for wide screens, tablets, and mobile devices.
- Added clickable SubFlow branding that returns to the dashboard.
- Replaced broken share-page glyphs with accessible inline SVG icons and completed share translations.
- Added icon rendering coverage for public share states and record types.


## [0.1.17] - 2026-08-24

### Added
- 還款紀錄支援伺服器端分頁、成員／日期篩選、排序與編輯，並改善付款人、收款人、金額、日期及建立者的資訊呈現。
- 支出與訂閱清單支援伺服器端分頁及每頁筆數選擇。
- 網站名稱與 PocketBase Application name 共用同一設定，避免重複維護造成不一致。

### Fixed
- 修正群組帳本、還款、支出、訂閱、成員與角色管理的後端權限檢查，防止透過直接 API 或 URL 越權操作。
- 禁止自訂角色使用 `*` 萬用權限，角色管理者只能授與自己已擁有的權限。
- 修正大型群組成員超過 100 人時權限解析不完整的問題。
- 補齊成功與失敗安全操作的稽核交易，稽核寫入失敗時主要更新會回滾。
- 無權限的群組子頁現在會顯示一致的拒絕狀態，並隱藏不可執行的前端操作入口。

## [0.1.16] - 2026-08-17

### Added
- 反機器人驗證新增各流程獨立設定：註冊、密碼重設請求、Email OTP 登入請求、密碼登入（先前未受保護）現在都可個別開關，並可分別設定載入時機（表單出現時／送出時才觸發）與顯示模式（互動式／隱藏式，依供應商實際支援情況套用正確參數）。既有安裝在管理員主動變更設定前，行為完全不變。

### Fixed
- 修正個人設定頁在平板寬度下「外觀」與「登入與安全性」卡片重疊的問題。
- 修正群組成員頁在平板寬度下，成員名稱與 Email 在特定情況（角色選單、標籤、操作按鈕都存在時）會被擠壓到完全看不見的問題。
- 修正總覽頁工具列在特定視窗寬度下（含平板常見寬度）會超出可視範圍、導致側邊選單被推出畫面外的問題。
- 修正手機版支出／訂閱列表仍會顯示（僅供桌面表格使用的）欄位標題列的問題。
- 修正月曆跳轉按鈕旁原生日期選擇圖示過小、與其他控制項比例不一致的問題。
- 修正管理後台「各流程驗證設定」UI 版面錯亂（勾選框與其設定選單被拉開一大段空白）的問題，並重新設計為對齊整齊的表格版面。

## [0.1.15] - 2026-08-16

### Fixed
- 修正手機版排版問題：群組成員列表的 Email 文字會與角色下拉選單重疊、支出／訂閱的分帳編輯在多數手機尺寸下仍過於擁擠；並修正平板尺寸（768–1024px）過去會直接套用手機單欄卡片版面、無法顯示較完整表格的問題，新增專屬平板版面。
- 修正臨時成員綁定正式帳號後，歷史支出、訂閱、還款紀錄仍停留在舊臨時成員、無法正確顯示的問題：綁定時現在會將所有歷史紀錄一併轉移到正式帳號，並移除臨時成員。

### Added
- 新增「轉移成員身份」功能：具備成員管理權限者可將某位正式成員在群組內的支出、訂閱、還款紀錄整批轉移給另一位成員，對方需接受邀請後才會正式生效，原成員將移出群組。

## [0.1.14] - 2026-08-16

### Fixed
- 修正個人訂閱「期數紀錄」在補記歷史或每期自動入帳後，畫面仍持續顯示「尚未入帳」的問題：後端在讀取個人訂閱的期數與清單資料時，一直略過載入其實際的版本與入帳紀錄，導致畫面看不到真正已經入帳的期數。

## [0.1.13] - 2026-08-16

### Added
- 個人（無群組）訂閱現在會自動產生真實的帳目紀錄，行為與群組訂閱一致：新增後每期扣款會自動入帳，也可補記過去尚未入帳的歷史期數，不再只是一個顯示用的假設性佔位紀錄。

## [0.1.12] - 2026-08-16

### Fixed
- 修正稽核日誌內容不完整的問題：金額紀錄未附上幣別、付款方／收款方顯示為原始使用者 ID、部分操作類型（重新產生訂閱入帳紀錄、新增暫時成員）未翻譯、以及稽核日誌篩選列在特定捲動位置會與群組頁籤重疊顯示。
- 修正個人訂閱「期數紀錄」中「補記歷史」按鈕在個人（非群組）訂閱上一定會失敗的問題：後端本來就不支援為個人訂閱補記歷史紀錄，現在按鈕只會在群組訂閱上顯示。
- 修正個人財務總覽在「個人」範圍時，看不到「本人訂閱份額」的問題：當個人範圍內含有使用者代為支付的群組訂閱時，畫面只會顯示未依分帳比例計算的總額，容易誤以為金額被重複計算。

## [0.1.11] - 2026-08-15

### Added
- 訂閱期別歷史紀錄（drawer）現在也支援純個人（無群組）訂閱，不再侷限於群組訂閱才能查看。
- 停止訂閱時可回溯選擇過去的停用日期，適用於補登實際上已經結束的訂閱；群組訂閱需具備歷史紀錄編輯權限。
- 新增後端與前端的完整自動化測試涵蓋（權限管理、邀請流程、稽核紀錄、分類與匯率變更、訂閱自動入帳排程、HTTP API 層），以及 CI 流程（測試涵蓋率報告、程式碼風格檢查、相依套件漏洞掃描），強化專案穩定性與安全性。

### Fixed
- 修正期別歷史紀錄從個人頁面開啟群組訂閱時，付款人顯示為原始使用者／暫時成員 ID 而非姓名的問題。
- 修正排程自動入帳可能在訂閱剛好於排程執行當下到期時漏抓該筆訂閱，導致未能如期自動入帳的問題。
- 修正手動或自動更新匯率快取時，同一天但時間戳稍有差異可能建立重複紀錄而非更新既有紀錄的問題。
- 修正即時通知（SSE）短時間內密集觸發時會逐一觸發重新整理造成不必要負載的問題，現在會合併為單次重新整理。
- 修正清空日期欄位後儲存可能導致頁面發生錯誤的問題。

## [0.1.10] - 2026-08-15

### Fixed
- 修正個人（非群組）支出與訂閱完全無法新增或編輯的問題：表單的分帳驗證邏輯要求至少選擇一位參與者才能送出，但參與者選擇區塊只在群組紀錄才會顯示，導致純個人紀錄的「新增」／「儲存變更」按鈕永遠停用。
- 修正離線時新增或編輯個人支出／訂閱後，項目會從畫面上消失的問題：儲存後緊接著的重新整理，在離線狀態下會直接讀取尚未更新的本機快取，蓋掉剛剛完成的離線異動；現在離線異動會立即寫回本機快取，恢復連線後再正常同步。

## [0.1.9] - 2026-08-15

### Changed
- 匯出功能改稱「匯出帳目明細」；檔案名稱格式改為 `[站台名稱]-ledger-[group|personal]-[群組ID或使用者ID]-[匯出時間+時區]`（時間採匯出者本人的時區），並支援依目前介面語言（繁中／英文）翻譯匯出內容的欄位標題、類型、狀態與分類名稱；內文開頭新增一列註明日期時間所採用的時區（群組匯出為群組記帳時區，個人匯出為個人時區）。

### Fixed
- 修正匯出的流水帳在訂閱已補記或已正常入帳、每期都已有對應支出紀錄時，仍會多出一列重複金額的「訂閱」列（固定出現在第一期，理論上任何一期都可能發生）。
- 修正匯出結果中「分類」欄位幾乎永遠是空的問題：先前讀取的是已棄用的舊分類欄位，未解析實際設定的系統分類或自訂分類名稱。
- 修正訂閱歷史修改「此期往後」在鎖定為未來期數（例如直接修改目前生效中的期數）時會被誤判成只套用單一期的問題：當新的修改生效日與既有設定的生效日剛好相同（最常見於「從現在這期開始往後」的一般編輯情境）時，解析邏輯會保留舊設定而非採用剛儲存的新設定；改為在生效日相同時，一律以最近一次儲存的版本為準，涵蓋新增／新增區間（含歷史至歷史、歷史至現在或未來、現在或未來至現在或未來）等情境。
- 修正部分情況下「補記歷史期數」會回報「輸入資料不正確」而中斷的問題：檢查是否有版本涵蓋補記區間時，先前只檢查了開始日期，若剛好有一筆只針對開始日期的單期修改紀錄，會誤判整個區間都已涵蓋，導致後續期數在入帳時找不到可用版本而失敗。
- 修正稽核日誌頁面篩選列在特定視窗寬度下，「套用篩選」／「清除篩選」按鈕會被過度壓縮、文字逐字換行的版面問題。

## [0.1.8] - 2026-08-15

### Added
- 群組訂閱新增「補記歷史期數」：新增訂閱時若開始日早於今天，可勾選同時補記從開始日到今天的期數；既有訂閱也可在期數紀錄抽屜中手動補記。補記會依當時設定的金額與分攤產生真實支出紀錄，讓「把舊帳本搬進系統」時過去的帳目也能完整顯示在支出列表與匯出結果中，而不只是畫面上即時試算的虛擬資料。
- PWA 離線支援：離線時仍可檢視個人與群組的支出、訂閱、還款紀錄（顯示最近一次同步的資料），也可以離線新增、編輯、刪除，操作會在恢復連線後自動送出同步。尚未同步與同步失敗的紀錄會有明確圖示標示（並附說明），頂列另提供離線狀態指示與手動「同步」按鈕；離線時無法使用的功能（成員邀請、角色與分類管理、群組設定、匯出等）會直接停用並說明原因。

### Fixed
- 修正訂閱期數查詢在特定情況下會誤判「尚未入帳」的問題：比對扣款時間時使用了與資料庫儲存格式不一致的比較方式，導致明明已入帳的期數被誤認為找不到而重複入帳。
- 修正裝置離線時開啟應用程式會被誤判為登入逾期並登出的問題：驗證登入狀態時，單純連不上伺服器（離線）原本會與「憑證已失效」一併處理成登出，導致離線支援形同虛設。
- 修正響應式版面在多處螢幕寬度下的顯示問題：支出／訂閱表格在平板寬度（701–1100px）會出現不必要的表格內捲動軸；儀表板指標、分帳金額欄位與極窄螢幕（400px 以下）擠壓變形；外觀主題選項在特定寬度下錯誤地維持三欄；離線與更新提示等固定元件在手機版會被底部導覽列遮擋；成員列表與月份切換元件在窄螢幕下不會換行；並將時區／幣別／分類／付款人／角色與其餘下拉選單於手機版統一改為由下往上滑出的選單。

## [0.1.7] - 2026-08-14

### Added
- Added viewer share and period-history details to finance views.
- Added subscription range editing, ownership transfer, and per-period price timelines.

### Changed
- Improved currency-aware calculations, exchange-rate cache coverage, and dashboard pagination.
- Expanded expense export details and tightened owner-role and settlement permissions.

### Fixed
- Fixed billing-window lookup, even-period rounding, subscription aggregation, and owner-role assignment rules.

## [0.1.6] - 2026-08-12

### Fixed
- 已綁定真實帳號的臨時成員，在「成員」列表中仍會以獨立一列顯示（標示「已綁定」），讓群組看起來人數比實際多；現在成員列表會隱藏已綁定的臨時成員，只顯示真實帳號那一列（分帳與歷史紀錄仍會正確透過綁定關係解析，不受影響）。
- 同一個臨時成員可以同時被兩筆邀請瞄準（例如先邀請 B、還沒接受又邀請 C），若兩邊都點選接受，會各自成功、且都被標記為「已接受」，實際上臨時成員只會綁到其中一人，造成資料不一致且沒有任何錯誤提示。現在：邀請時若該臨時成員已有其他待接受的邀請，會直接拒絕建立第二筆；且綁定當下也會確認尚未被別人綁定，確保「先接受者獲勝、後接受者收到明確錯誤」而不是靜默覆蓋。

## [0.1.5] - 2026-08-12

### Changed
- 重新設計群組邀請信：改為 HTML 郵件（保留純文字版本供不支援 HTML 的信箱），版面比照 PocketBase 內建的密碼重設／驗證信樣式（白底、圓角黑色按鈕），並內嵌 SubFlow 圖示、顯示邀請人與群組名稱、群組簡介與邀請到期日；主旨也改為包含群組名稱，不再是容易被當作垃圾信的通用文字。寄件者名稱仍沿用 PocketBase 後台設定的 Sender name。

## [0.1.4] - 2026-08-12

### Added
- 個人設定頁新增「第三方登入」：可將 Google／Spotify／OIDC 等登入方式連結到目前帳號（即使該登入方式回報的 Email 與帳號 Email 不同），之後即可用該方式直接登入，不需再輸入密碼；同一頁也可以查看已連結項目並取消連結。

### Fixed
- 個人設定頁的「帳號管理」卡片（0.1.2 新增）沒有標題與說明，且「登出」按鈕因為置於格線版面中被拉伸成整排寬度、文字置中，看起來像是排版錯誤：補上與其他卡片一致的標題區塊，並將按鈕改用彈性排版，不再被拉伸。
- 群組邀請信寄送失敗（一律回報伺服器錯誤）：邀請信原本使用獨立的 SMTP 寄信邏輯，需要另外設定一組環境變數，與 PocketBase 自身（透過管理後台設定、密碼重設信也使用）的郵件設定互不相通；現在邀請信改用 PocketBase 內建的寄信機制，只要 PocketBase 本身的郵件設定正常即可寄送。

## [0.1.3] - 2026-08-11

### Fixed
- 已安裝 PWA 的瀏覽器連到 `/_/` 會被導回 SubFlow 自己的首頁，而非 PocketBase 後台：Service Worker 的導覽快取回退規則（`navigateFallbackDenylist`）只排除了 `/api/`，未排除 `/_/`，導致已安裝過 Service Worker 的瀏覽器一律把該路徑的導覽請求改回應用程式首頁；停用瀏覽器快取無法繞過此問題，只有無痕視窗（未安裝過 Service Worker）或直接繞過瀏覽器才不受影響。現已將 `/_/` 加入排除清單。**此修正需要瀏覽器安裝到新版 Service Worker 才會生效**：既有訪客可透過既有的更新提示、或手動重新整理兩次／清除該網站的 Service Worker 來套用新版。

## [0.1.2] - 2026-08-11

### Fixed
- 手機版（螢幕寬度 900px 以下）完全無法使用「個人資料」「系統管理」與「登出」：底部導覽列取代側邊欄後，原本放置這些項目的區塊被整個隱藏且沒有替代入口。現在底部導覽列新增第 5 個「個人設定」分頁，並將系統管理連結與登出按鈕移至個人資料頁，桌面版側邊欄行為不變。

## [0.1.1] - 2026-08-11

### Fixed
- 以 `docker compose` 搭配 bind mount（如 `./pb_data:/app/pb_data`）啟動時，PocketBase 回報 `unable to open database file`：容器內建的 `nonroot` 使用者對 host 建立的目錄（通常是 root 所有）沒有寫入權限。容器現在預設以 root 啟動、由新增的 `entrypoint.sh` 一次性修正 `/app/pb_data` 的擁有者後才切換回 `nonroot` 執行實際程式，維持執行期非 root 的安全性，同時讓一般 `docker compose up` 不需要使用者手動調整 volume 權限。

## [0.1.0] - 2026-08-11

首個公開版本。SubFlow 是個人與群組共用的記帳系統，用於追蹤共同支出、訂閱與分帳結果。

### Added

#### 記帳核心
- 個人與群組帳本，支援支出、訂閱、還款與月結餘額。
- 支出分帳：平均分攤、固定金額、百分比三種模式。
- 訂閱管理：彈性計費週期（每日／每 N 日／每週／每 N 週／每 N 小時／每月／每季／每年）、排程停用，以及可版本化的分帳設定（此期及往後／僅此期）。
- 具備「編輯歷史記錄」權限者可選擇過去的扣款日，修正該期訂閱的分攤方式與金額。修改僅套用於該期，不影響之後的扣款設定；已入帳期數仍維持不可變更，需改為編輯對應支出。
- 多幣別群組，含系統匯率查詢、手動匯率，與群組報表幣別轉換。
- 群組會計時區，讓帳期與扣款日依群組設定計算。
- 分類管理與分類圖示。
- 個人與群組流水帳可匯出 CSV，涵蓋支出、訂閱、還款的全部歷史紀錄。

#### 群組協作
- 群組建立、成員邀請（含 Email 邀請信與邀請收件匣）與即時事件推播。
- 以角色為基礎的權限控制（RBAC），支援系統層級與群組層級角色。
- 稽核日誌，記錄操作者、範圍、動作、資源、結果與來源資訊，並可篩選與分頁瀏覽。
- 群組可以新增「臨時成員」（僅需名稱、無須真實帳號），讓分帳可以在對方實際加入前就開始進行；之後可邀請真實帳號與其綁定，歷史分攤與餘額會正確併入綁定後的帳號。

#### 帳號與安全
- 首次啟動的管理員設定精靈，採一次性安裝連結。
- Email／密碼與 OIDC 登入，含 Email OTP 與雙步驟驗證。
- 反機器人驗證，支援 Cloudflare Turnstile、hCaptcha、reCAPTCHA 與 ALTCHA。
- 註冊政策控制（可分別開關密碼註冊與 OIDC 註冊）。

#### 介面
- 響應式儀表板，個人／單一群組／所有群組三種檢視範圍。
- 繁體中文與英文介面，可切換佈景主題與時區。
- 使用者登入或開啟 App 時，若偵測到裝置目前時區與個人設定不同，會跳出提示並提供一鍵更新。
- 主要操作（訂閱、支出、群組、邀請、結算等）成功或失敗時會顯示 toast 通知。
- 可安裝的 PWA，含新版本更新提示。
- 關於系統頁面，顯示版本號與專案資源連結。

#### 部署
- 單一容器映像檔，前端資源直接嵌入 Go 執行檔。
- `docker compose` 部署設定與健康檢查。
- 由版本 tag 觸發的 GitHub Actions 發布流程，自動建置映像檔並開立 Release。

### Fixed
- 訂閱分帳資料在讀取時遺失，導致每位參與者都被計為負擔全額。
- 反機器人元件因 Content-Security-Policy 未允許供應商網域而完全無法載入。
- 群組角色管理的「新增角色」無法開啟編輯表單，權限勾選框排版錯誤。
- 系統匯率來源改用持續更新的服務，取代已停止更新的舊資料來源。
- 切換每頁筆數後未立即重新查詢。
- 新建立的群組在應用程式重啟前沒有種入角色，導致群組擁有者的權限檢查全數被拒。
- 個人設定頁的自訂分類管理元件因 Vue 對 boolean prop 的預設值推斷，在未顯式傳入 `canManage` 時一律視為 `false`，導致新增／編輯／刪除分類的介面完全不會顯示。
- 匯出流水帳的訂閱紀錄只會寫出一列（且日期與金額可能對不上同一期），現在會依實際扣款期數列出每一筆已發生的紀錄；所有匯出日期改用群組時區（個人匯出則用使用者時區）顯示，不再一律顯示 UTC。
- ALTCHA Community 驗證一律顯示「Verification failed. Try again later.」：後端誤用了與前端 widget 不相容的 KDF v2 挑戰格式，已改回與 widget 相符的傳統協定。
- Docker 映像檔改用 Docker Hardened Images 後建置失敗（執行期基底映像沒有 `apk`、也無法以非 root 身分建立使用者）：改在 `-dev` 映像的獨立階段安裝 `tzdata` 並只複製時區資料進最終映像，執行期直接沿用基底映像內建的 `nonroot`（65532）使用者，不再嘗試建立自訂使用者。

[Unreleased]: https://github.com/kenny1203520/SubFlow/compare/v0.2.0-alpha.4...HEAD
[0.2.0-alpha.4]: https://github.com/kenny1203520/SubFlow/compare/v0.2.0-alpha.3...v0.2.0-alpha.4
[0.1.15]: https://github.com/kenny1203520/SubFlow/compare/v0.1.14...v0.1.15
[0.1.14]: https://github.com/kenny1203520/SubFlow/compare/v0.1.13...v0.1.14
[0.1.13]: https://github.com/kenny1203520/SubFlow/compare/v0.1.12...v0.1.13
[0.1.12]: https://github.com/kenny1203520/SubFlow/compare/v0.1.11...v0.1.12
[0.1.11]: https://github.com/kenny1203520/SubFlow/compare/v0.1.10...v0.1.11
[0.1.10]: https://github.com/kenny1203520/SubFlow/compare/v0.1.9...v0.1.10
[0.1.9]: https://github.com/kenny1203520/SubFlow/compare/v0.1.8...v0.1.9
[0.1.8]: https://github.com/kenny1203520/SubFlow/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/kenny1203520/SubFlow/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/kenny1203520/SubFlow/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/kenny1203520/SubFlow/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/kenny1203520/SubFlow/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/kenny1203520/SubFlow/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/kenny1203520/SubFlow/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/kenny1203520/SubFlow/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/kenny1203520/SubFlow/releases/tag/v0.1.0
