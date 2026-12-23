package chatbot

import (
	"fmt"
	"strings"

	"subflow/internal/application"
)

// Lang is a reply language.
type Lang string

const (
	LangZH Lang = "zh-TW"
	LangEN Lang = "en"
)

// language follows the platform's locale, else the language of the command.
func language(locale string, fallback Lang) Lang {
	switch {
	case locale == "":
		return fallback
	case strings.HasPrefix(strings.ToLower(locale), "zh"):
		return LangZH
	}
	return LangEN
}

func translate(lang Lang, key string, args ...any) string {
	pair, ok := messages[key]
	if !ok {
		pair = messages["failed"]
	}
	text := pair[0]
	if lang == LangEN {
		text = pair[1]
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// errorReply explains a refusal by its reason code, never by the error text.
func errorReply(i *Invocation, err error) Reply {
	reason := application.FailureReason(err)
	if _, ok := messages[reason]; !ok {
		reason = "failed"
	}
	return i.say(reason)
}

// messages holds {zh-TW, en} pairs.
var messages = map[string][2]string{
	"help": {
		"SubFlow 分帳指令\n/new 名稱 [幣別] 開團\n/bind 群組名稱 綁定既有群組\n/add 金額 [幣別] 品項 [@成員] 記帳\n/list 最近明細\n/edit 代號 [金額] [品項] 修改\n/delete 代號 刪除\n/balance 查餘額\n/settle 結算建議\n/paid 金額 成員 記錄還款\n/web 開啟網頁\n/link 代碼 連結 SubFlow 帳號：代碼在網頁產生、僅限私訊，核對帳號後輸入 /link 代碼 confirm（/unlink 取消）\n/unbind 解除綁定\n/push on|off 新紀錄通知\n中文指令亦可：記帳、餘額、結算、還款、明細、修改、刪除、開團、網頁、說明",
		"SubFlow commands\n/new name [CUR] - open a group\n/bind group name - bind an existing group\n/add amount [CUR] title [@member] - add an expense\n/list - recent expenses\n/edit ref [amount] [title]\n/delete ref\n/balance\n/settle - suggested repayments\n/paid amount member - record a repayment\n/web - open the web page\n/link code - link your SubFlow account: get the code on the web, send it in a private chat, check the account, then /link code confirm (/unlink)\n/unbind\n/push on|off - new record notices",
	},
	"private_only":     {"為了保護你的帳號，請私訊我輸入 %s。", "To protect your account, send me %s in a private chat."},
	"link_help":        {"請登入 SubFlow 網頁，在聊天帳號設定產生連結代碼，再私訊我：/link 代碼。我會先顯示帳號讓你核對。", "Sign in to SubFlow on the web, create a linking code under chat accounts, then send me: /link CODE. I show you the account to check first."},
	"link_private":     {"請私訊我輸入 /link 代碼。不要在群組貼出代碼。", "Send me /link CODE in a private chat. Never post the code in a group."},
	"linked":           {"已連結 SubFlow 帳號 %s（%s）。", "Linked to the SubFlow account %s (%s)."},
	"link_preview":     {"即將把你的聊天身分連結到 SubFlow 帳號：%s（%s）。\n只有這是你自己的帳號才可確認；如果代碼是別人給你的，請不要確認。", "This links your chat identity to the SubFlow account %s (%s).\nConfirm only if the account is yours; do not confirm a code someone else gave you."},
	"link_moves":       {"・你在「%s」的紀錄會移到該帳號", "- your history in \"%s\" moves to that account"},
	"link_moves_owner": {"・「%s」的擁有權和你的紀錄會移到該帳號", "- ownership of \"%s\" and your history move to that account"},
	"link_confirm":     {"確認請輸入：/link %s confirm", "To confirm, send: /link %s confirm"},
	"code_exposed":     {"這組連結代碼已被群組成員看到，為了安全已作廢。請在網頁重新產生，並私訊給我。", "That linking code was visible to the group, so it has been cancelled. Create a new one and send it to me privately."},
	"code_invalid":     {"連結代碼不正確。", "That linking code is not valid."},
	"token_used":       {"這組代碼已使用或已作廢，請重新產生。", "That code was already used or cancelled. Create a new one."},
	"token_expired":    {"代碼已過期，請重新產生。", "That code has expired. Create a new one."},
	"too_many_attempts": {"錯誤次數過多，請 10 分鐘後再試。", "Too many wrong codes. Try again in 10 minutes."},
	"unlinked":         {"已取消帳號連結。", "Your account is unlinked."},
	"web":              {"開啟分帳網頁：", "Open the group page:"},
	"web_button":       {"開啟網頁", "Open"},
	"web_group_button": {"開啟 %s", "Open %s"},
	"created":          {"已建立群組「%s」（%s）。現在可以用 /add 記帳。", "Created group \"%s\" (%s). Add expenses with /add."},
	"bound":            {"此聊天室已綁定群組「%s」。", "This chat is now bound to \"%s\"."},
	"unbound":          {"已解除綁定。", "This chat is unbound."},
	"push_on":          {"已開啟新紀錄通知。", "New record notices are on."},
	"push_off":         {"已關閉新紀錄通知。", "New record notices are off."},
	"added":            {"已記帳 #%s：%s %s %s，%d 人分攤。", "Added #%s: %s %s %s, split between %d."},
	"edited":           {"已修改 #%s：%s %s %s。", "Updated #%s: %s %s %s."},
	"deleted":          {"已刪除 #%s：%s %s %s。", "Deleted #%s: %s %s %s."},
	"delete_button":    {"刪除這筆", "Delete"},
	"balance_button":   {"查餘額", "Balances"},
	"list_title":       {"最近支出：", "Recent expenses:"},
	"list_line":        {"#%s %s %s %s %s", "#%s %s %s %s %s"},
	"list_empty":       {"目前沒有支出。", "There are no expenses yet."},
	"balance_title":    {"「%s」餘額：", "Balances of \"%s\":"},
	"balance_receives": {"%s 應收 %s %s", "%s is owed %s %s"},
	"balance_owes":     {"%s 應付 %s %s", "%s owes %s %s"},
	"balance_even":     {"%s 已結清 %s %s", "%s is settled %s %s"},
	"settle_button":    {"結算建議", "Settle up"},
	"settle_title":     {"建議還款：", "Suggested repayments:"},
	"settle_line":      {"%s → %s %s %s", "%s → %s %s %s"},
	"settle_none":      {"目前不需要還款。", "Nothing to settle."},
	"paid_button":      {"已還 %s %s", "Paid %s %s"},
	"paid":             {"已記錄還款給 %s：%s %s。", "Recorded your repayment to %s: %s %s."},
	"paid_pending":     {"還款給 %s 的 %s %s 已送出，待對方確認。", "Your repayment to %s of %s %s awaits their approval."},

	"notice_expense":    {"新支出：%s %s %s（%s 付款）", "New expense: %s %s %s (paid by %s)"},
	"notice_settlement": {"新還款：%s → %s %s %s", "New repayment: %s → %s %s %s"},

	"rate_limited":      {"指令太頻繁，請稍後再試。", "Too many commands. Please wait a moment."},
	"not_bound":         {"此聊天室尚未綁定群組。用 /new 開團，或 /bind 綁定既有群組。", "This chat has no group yet. Use /new or /bind."},
	"already_bound":     {"此聊天室或群組已經綁定。", "This chat or group is already bound."},
	"account_required":  {"此操作需要先連結 SubFlow 帳號：私訊我輸入 /link 查看方法。", "Link your SubFlow account first: send me /link in a private chat to see how."},
	"link_required":     {"你的紀錄已屬於一個 SubFlow 帳號，私訊我輸入 /link 查看連結方法。", "Your history belongs to a SubFlow account: send me /link in a private chat to see how."},
	"already_linked":    {"此身分已連結帳號。", "This identity is already linked."},
	"removed_member":    {"你已不在此群組中。", "You are no longer a member of this group."},
	"member_not_found":  {"找不到該成員。", "No such member."},
	"member_ambiguous":  {"有多位同名成員，請用網頁操作。", "Several members share that name; use the web page."},
	"group_not_found":   {"找不到你可管理的群組。", "No group you manage matches."},
	"group_ambiguous":   {"有多個同名群組，請改用群組代號。", "Several groups match; use the group id."},
	"expense_not_found": {"找不到這筆支出。", "No such expense."},
	"not_owner":         {"只能修改或刪除自己記的支出。", "You can only change expenses you recorded."},
	"splits_required":   {"這筆支出是指定金額分攤，請用網頁修改。", "This expense has fixed amounts; change it on the web page."},
	"invalid_amount":    {"金額格式不正確。例如 120、1,200 或 12.50。", "Invalid amount. Use for example 120, 1,200 or 12.50."},
	"rate_unavailable":  {"目前無法取得匯率，請稍後再試。", "No exchange rate is available right now."},
	"application_url":   {"伺服器尚未設定公開網址。", "The server has no public URL configured."},
	"forbidden":         {"沒有權限執行此操作。", "You are not allowed to do that."},
	"invalid_input":     {"輸入不正確。", "Invalid input."},
	"not_found":         {"找不到指定資料。", "Not found."},
	"conflict":          {"資料狀態衝突，請再試一次。", "The data changed; try again."},
	"failed":            {"操作未完成，請稍後再試。", "That did not work. Please try again."},

	"usage_new":    {"用法：/new 名稱 [幣別]", "Usage: /new name [CUR]"},
	"usage_bind":   {"用法：/bind 群組名稱", "Usage: /bind group name"},
	"usage_add":    {"用法：/add 金額 [幣別] 品項 [@成員]", "Usage: /add amount [CUR] title [@member]"},
	"usage_edit":   {"用法：/edit 代號 [金額] [品項]", "Usage: /edit ref [amount] [title]"},
	"usage_delete": {"用法：/delete 代號", "Usage: /delete ref"},
	"usage_paid":   {"用法：/paid 金額 成員（使用群組幣別）", "Usage: /paid amount member (group currency)"},
	"usage_push":   {"用法：/push on 或 /push off", "Usage: /push on or /push off"},
}
