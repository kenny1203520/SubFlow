# 聊天分帳 Bot 設定指南

支援 Telegram、Discord、LINE。三者可同時啟用，每個平台使用你自己建立的 Bot；SubFlow 不經過任何中繼服務。

## 共同前置條件

1. **公開 HTTPS 網址**：平台只會呼叫公開且憑證受信任的 HTTPS 端點。SubFlow 自動產生的自簽憑證不能直接對外使用，請由反向代理提供公開憑證（見 [deployment.md](deployment.md)）。
2. **Application URL**：在 PocketBase Admin（`/_/`）→ Settings → Application 填入同一個公開 HTTPS 網址。Bot 產生的網頁連結以此為準。
3. **Webhook 網址**：`https://你的網域/api/subflow/v1/chat/webhooks/<平台>`，`<平台>` 為 `telegram`、`discord` 或 `line`。Application URL 設定後，聊天 Bot 設定頁會直接顯示完整網址。

反向代理請保留 SubFlow 回應的 `Content-Security-Policy` 與框架標頭，不要另外加上 `X-Frame-Options`：`/chat-web` 需要載入 LINE LIFF SDK，也需允許 Telegram Web 以框架嵌入，其他頁面則維持嚴格政策。
4. **儲存設定**：由具備系統設定權限的管理員，在系統管理的聊天 Bot 設定填寫下列欄位並啟用。金鑰加密儲存，之後不會再顯示；欄位留白代表沿用原值。
5. **timezone**（各平台皆可選填）：在聊天室以指令開新群組時使用的時區，填 IANA 名稱，例如 `Asia/Taipei`。

請勿把 token 或 secret 貼到聊天室、issue 或版本控制中。下面的 `curl` 範例用環境變數帶入，避免金鑰留在指令歷史。

## Telegram

### 建立 Bot

1. 在 Telegram 找 [@BotFather](https://t.me/BotFather)，送出 `/newbot`，依指示取得 token 與 bot username。
2. 自行產生一組 webhook secret（只能使用 `A-Z a-z 0-9 _ -`，最長 256 字元），例如 `openssl rand -hex 32`。

### SubFlow 欄位

| 欄位 | 必填 | 內容 |
|---|---|---|
| `bot_token` | 是（秘密） | BotFather 給的 token |
| `webhook_secret` | 是（秘密） | 上面產生的字串 |
| `bot_username` | 是 | Bot 的 username，有無 `@` 皆可 |
| `mini_app_name` | 否 | Direct Link Mini App 的短名稱 |

### 註冊 Webhook

儲存並啟用設定後執行一次（網域或 secret 變更時重做）：

```sh
curl "https://api.telegram.org/bot$TELEGRAM_BOT_TOKEN/setWebhook" \
  -H "Content-Type: application/json" \
  -d "{\"url\":\"https://你的網域/api/subflow/v1/chat/webhooks/telegram\",\"secret_token\":\"$TELEGRAM_WEBHOOK_SECRET\",\"allowed_updates\":[\"message\",\"edited_message\",\"callback_query\"]}"
```

### 隱私模式（重要）

Telegram 預設開啟隱私模式，群組中的 Bot 只收得到指令（`/add …`）與回覆它的訊息。影響：

- 群組裡不帶斜線的中文指令（`記帳 120 午餐`、`餘額`）不會送到 Bot。
- 有人誤把連結代碼以一般訊息貼到群組時，Bot 看不到，無法自動作廢。

建議在 BotFather 送出 `/setprivacy` → 選擇 Bot → `Disable`，然後**把 Bot 移出群組再重新加入**才會生效。若保持開啟，請只用斜線指令。

### 指令選單（選用）

在 BotFather 使用 `/setcommands`，貼上：

```text
new - 開新群組
bind - 綁定既有群組
add - 記帳
list - 最近明細
edit - 修改支出
delete - 刪除支出
balance - 查餘額
settle - 結算建議
paid - 記錄還款
web - 開啟網頁
link - 連結帳號（限私訊）
unlink - 取消連結
unbind - 解除群組綁定
push - 新紀錄通知
help - 說明
```

### Mini App（選用）

群組中要直接開啟內嵌網頁時才需要；未設定時，`/web` 只在私訊提供一次性連結。

1. 在 BotFather 送出 `/newapp`，選擇 Bot，Web App URL 填 `https://你的網域/chat-web`，並取一個短名稱。
2. 把短名稱填入 `mini_app_name`。Bot 產生的連結為 `https://t.me/<bot_username>/<mini_app_name>?startapp=<綁定 ID>`。

群組升級為超級群組（supergroup）時，聊天室 ID 會改變；Bot 收到 Telegram 的通知後會自動把綁定移到新 ID。

## Discord

### 建立應用程式

1. 到 [Discord Developer Portal](https://discord.com/developers/applications) 建立 Application。
2. 在 General Information 記下 **Application ID** 與 **Public Key**。
3. 在 Bot 頁面取得 **token**。

### SubFlow 欄位

| 欄位 | 必填 | 內容 |
|---|---|---|
| `bot_token` | 是（秘密） | Bot token（推播通知使用） |
| `public_key` | 是 | Public Key（64 個十六進位字元） |
| `application_id` | 是 | Application ID |

### Interactions Endpoint URL

**先**在 SubFlow 儲存並啟用設定，**再**回 Developer Portal → General Information，把 `https://你的網域/api/subflow/v1/chat/webhooks/discord` 填入 Interactions Endpoint URL。Discord 儲存時會送出測試請求（含刻意錯誤的簽章），設定不正確就無法儲存。

### 邀請 Bot

以下列網址邀請到伺服器（權限 3072 為檢視頻道與傳送訊息，推播需要）：

```text
https://discord.com/oauth2/authorize?client_id=<Application ID>&scope=bot%20applications.commands&permissions=3072
```

### 註冊斜線指令（必要）

SubFlow 不會自動註冊。在 repository 根目錄執行一次（指令清單變更時重做；此請求會覆蓋該應用程式既有的全域指令）：

```sh
curl -X PUT "https://discord.com/api/v10/applications/$DISCORD_APPLICATION_ID/commands" \
  -H "Authorization: Bot $DISCORD_BOT_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @docs/chat-bot-discord-commands.json
```

指令的參數統一填在 `args` 欄位，例如 `/add args: 120 午餐`。

### 說明

- Discord 只把斜線指令與按鈕送給 Bot，一般訊息不會送達：中文指令別名不適用，貼在頻道裡的連結代碼也無法被偵測。請只在與 Bot 的私訊中使用 `/link`。
- `/link`、`/unlink`、`/web` 的回覆只有本人看得到。
- 若 SubFlow 已啟用 Discord OAuth 登入，以 Discord 登入過的使用者會自動對應帳號。

## LINE

### 建立頻道

1. 在 [LINE Developers Console](https://developers.line.biz/console/) 建立 Provider。
2. 建立 LINE Official Account 並啟用 Messaging API，取得 **Channel secret** 與 **Channel access token**（long-lived）。
3. 要使用 LIFF 時，在**同一個 Provider** 下建立 **LINE Login** 頻道。不同 Provider 的使用者 ID 不同，網頁登入的人會對不上聊天室成員。

### SubFlow 欄位

| 欄位 | 必填 | 內容 |
|---|---|---|
| `channel_secret` | 是（秘密） | Messaging API 頻道的 Channel secret |
| `channel_access_token` | 是（秘密） | Messaging API 頻道的 access token |
| `liff_id` | 否 | LIFF app ID，例如 `1234567890-AbCdEfGh` |
| `login_channel_id` | 否 | LINE Login 頻道的 Channel ID（數字），與 `liff_id` 須一起填 |

### Webhook

1. Messaging API 分頁填入 `https://你的網域/api/subflow/v1/chat/webhooks/line`，開啟 **Use webhook**，按 **Verify** 應成功（SubFlow 需已啟用此平台）。
2. 可開啟 **Webhook redelivery**；重送的事件以 `webhookEventId` 去重，不會重複記帳。
3. 到 LINE Official Account Manager 關閉自動回應訊息，並允許加入群組與多人聊天。

回覆優先使用免費的 reply token；token 失效時才改用 push。推播通知（`/push on`）使用 push，會計入帳號的訊息額度。

### LIFF（選用）

1. 在 LINE Login 頻道新增 LIFF app：Endpoint URL 填 `https://你的網域/chat-web`，Scope 勾選 `openid` 與 `profile`。
2. 將 LIFF ID 與該頻道的 Channel ID 填入 SubFlow。Bot 產生的連結為 `https://liff.line.me/<LIFF ID>?binding=<綁定 ID>&liffId=<LIFF ID>&platform=line`，其中不含任何秘密。
3. 頻道狀態若為 Developing，只有具權限的帳號能使用；要開放給其他成員需改為 Published。

## 連結個人帳號

三個平台相同：登入 SubFlow 網頁產生連結代碼，在與 Bot 的**私訊**中送出 `/link 代碼`，核對帳號後再送 `/link 代碼 confirm`。代碼若出現在群組會被立即作廢。

## 疑難排解

| 現象 | 檢查 |
|---|---|
| 平台回報 401 | secret、Public Key 是否填錯；反向代理是否改動了請求內容或移除簽章標頭 |
| 平台回報 404 | 該平台尚未啟用，或網址中的平台名稱錯誤 |
| Bot 回覆「設定」相關錯誤或沒有網頁連結 | Application URL 是否為公開 HTTPS 網址 |
| Telegram 群組中沒有反應 | 隱私模式（見上）；指令若帶 `@其他bot` 會被忽略 |
| Discord 看不到指令 | 是否已註冊斜線指令、邀請時是否含 `applications.commands` |
| LINE 內嵌網頁無法登入 | 兩個頻道是否在同一 Provider、LIFF scope 是否含 `openid` |

所有被拒絕的 webhook 請求都會記入稽核日誌（`chatbot.webhook_rejected`）。
