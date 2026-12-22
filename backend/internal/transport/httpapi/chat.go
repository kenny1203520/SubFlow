package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/application"
	"subflow/internal/auditflood"
	"subflow/internal/chatbot"
	"subflow/internal/domain"
)

const (
	chatWebhookPath = "/api/subflow/v1/chat/webhooks/"
	// ChatTokenHeader carries the chat web session token. It is separate
	// from Authorization, which belongs to PocketBase logins.
	ChatTokenHeader   = "X-SubFlow-Chat-Token"
	maxChatBody       = 64 << 10
	chatSessionLimit  = 20
	chatRequestLimit  = 120
	chatCodeLimit     = 5
	chatRequestWindow = time.Minute
)

// ChatAPI serves the platform webhooks, the chat web page and the settings
// pages of the chat bot.
type ChatAPI struct {
	Chat       *application.ChatService
	Dispatcher *chatbot.Dispatcher

	exchanges *auditflood.Limiter
	requests  *auditflood.Limiter
	codes     *auditflood.Limiter
}

func (a *ChatAPI) RegisterRoutes(e *core.ServeEvent) {
	a.exchanges = auditflood.New(chatSessionLimit, chatRequestWindow)
	a.requests = auditflood.New(chatRequestLimit, chatRequestWindow)
	a.codes = auditflood.New(chatCodeLimit, 10*time.Minute)
	bind := apis.RequireAuth("users")
	e.Router.POST(chatWebhookPath+"{platform}", a.webhook)

	e.Router.POST("/api/subflow/v1/chat-web/sessions", a.codeSession)
	e.Router.POST("/api/subflow/v1/chat-web/sessions/platform", a.platformSession)
	e.Router.GET("/api/subflow/v1/chat-web/group", a.webGroup)
	e.Router.GET("/api/subflow/v1/chat-web/balances", a.webBalances)
	e.Router.GET("/api/subflow/v1/chat-web/expenses", a.webExpenses)
	e.Router.POST("/api/subflow/v1/chat-web/expenses", a.webCreateExpense)
	e.Router.PATCH("/api/subflow/v1/chat-web/expenses/{id}", a.webUpdateExpense)

	e.Router.GET("/api/subflow/v1/system/chatbot/platforms", a.listPlatforms).Bind(bind)
	e.Router.PUT("/api/subflow/v1/system/chatbot/platforms/{platform}", a.savePlatform).Bind(bind)
	e.Router.GET("/api/subflow/v1/chat/identities", a.listIdentities).Bind(bind)
	e.Router.DELETE("/api/subflow/v1/chat/identities/{id}", a.removeIdentity).Bind(bind)
	e.Router.POST("/api/subflow/v1/chat/link/codes", a.issueLinkCode).Bind(bind)
	e.Router.GET("/api/subflow/v1/groups/{groupId}/chat-bindings", a.listBindings).Bind(bind)
	e.Router.PATCH("/api/subflow/v1/groups/{groupId}/chat-bindings/{id}", a.updateBinding).Bind(bind)
	e.Router.DELETE("/api/subflow/v1/groups/{groupId}/chat-bindings/{id}", a.deleteBinding).Bind(bind)
}

func (a *ChatAPI) webhook(e *core.RequestEvent) error {
	body, err := io.ReadAll(io.LimitReader(e.Request.Body, chatbot.MaxWebhookBytes+1))
	if err != nil {
		return chatError(e, domain.ErrInvalid)
	}
	response, err := a.Dispatcher.Handle(e.Request.Context(), e.Request.PathValue("platform"), chatbot.Inbound{Header: e.Request.Header.Clone(), Body: body})
	if err != nil {
		return chatError(e, err)
	}
	if response.Status == 0 {
		response.Status = http.StatusOK
	}
	if response.ContentType != "" {
		e.Response.Header().Set("Content-Type", response.ContentType)
	}
	e.Response.WriteHeader(response.Status)
	_, err = e.Response.Write(response.Body)
	return err
}

// chatError answers with the refusal's reason code, which the chat pages
// translate.
func chatError(e *core.RequestEvent, err error) error {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, chatbot.ErrDisabled):
		status, code = http.StatusNotFound, "platform_disabled"
	case errors.Is(err, chatbot.ErrTooLarge):
		status, code = http.StatusRequestEntityTooLarge, "too_large"
	case errors.Is(err, chatbot.ErrUnauthorized):
		status, code = http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, domain.ErrAuditUnavailable):
		status, code = http.StatusServiceUnavailable, "audit_unavailable"
	default:
		reason := application.FailureReason(err)
		for sentinel, value := range map[error]int{
			domain.ErrInvalid: http.StatusBadRequest, domain.ErrForbidden: http.StatusForbidden,
			domain.ErrNotFound: http.StatusNotFound, domain.ErrConflict: http.StatusConflict,
			domain.ErrRateUnavailable: http.StatusUnprocessableEntity, domain.ErrConfiguration: http.StatusServiceUnavailable,
		} {
			if errors.Is(err, sentinel) {
				status, code = value, reason
				break
			}
		}
	}
	requestID, _ := e.Request.Context().Value(requestIDContextKey{}).(string)
	return e.JSON(status, errorEnvelope{Error: apiError{Code: code, Message: code, RequestID: requestID}})
}

func decodeChatBody(e *core.RequestEvent, value any) error {
	decoder := json.NewDecoder(io.LimitReader(e.Request.Body, maxChatBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return domain.ErrInvalid
	}
	return nil
}

func (a *ChatAPI) codeSession(e *core.RequestEvent) error {
	if refused, err := a.limited(e, a.exchanges, e.RealIP(), "", application.AuditChatWebSession); refused {
		return err
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeChatBody(e, &body); err != nil {
		return chatError(e, rejectBody(e, a.Chat.Base, application.AuditChatWebSession, "chatbot", ""))
	}
	session, err := a.Chat.ExchangeWebCode(e.Request.Context(), body.Code)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, session, nil)
}

func (a *ChatAPI) platformSession(e *core.RequestEvent) error {
	if refused, err := a.limited(e, a.exchanges, e.RealIP(), "", application.AuditChatWebSession); refused {
		return err
	}
	var body struct {
		Platform   string `json:"platform"`
		Binding    string `json:"binding"`
		Credential string `json:"credential"`
	}
	if err := decodeChatBody(e, &body); err != nil {
		return chatError(e, rejectBody(e, a.Chat.Base, application.AuditChatWebSession, "chatbot", ""))
	}
	identity, err := a.verifyCredential(e, body.Platform, body.Credential)
	if err != nil {
		if auditErr := a.Chat.Audit(e.Request.Context(), "", "", application.AuditChatWebSession, "failure", map[string]any{"method": "platform", "reason": "bad_credential"}); auditErr != nil {
			err = errors.Join(domain.ErrAuditUnavailable, auditErr)
		}
		return chatError(e, err)
	}
	session, err := a.Chat.PlatformWebSession(e.Request.Context(), identity, body.Binding)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, session, nil)
}

func (a *ChatAPI) verifyCredential(e *core.RequestEvent, name, credential string) (domain.ChatIdentity, error) {
	platform, _, err := a.Dispatcher.Factory().Platform(e.Request.Context(), name)
	if err != nil {
		return domain.ChatIdentity{}, err
	}
	verifier, supported := platform.(chatbot.CredentialVerifier)
	if !supported {
		return domain.ChatIdentity{}, chatbot.ErrDisabled
	}
	identity, err := verifier.VerifyCredential(e.Request.Context(), credential)
	if err != nil {
		return identity, errors.Join(chatbot.ErrUnauthorized, err)
	}
	identity.Platform = platform.Name()
	return identity, nil
}

// limited applies a rate limit. The first refusal of a window is audited; the
// rest are answered without growing the log.
func (a *ChatAPI) limited(e *core.RequestEvent, limiter *auditflood.Limiter, key, actorID, action string) (bool, error) {
	switch limiter.Admit(key, time.Now()) {
	case auditflood.Write:
		return false, nil
	case auditflood.Mark:
		if err := a.Chat.Audit(e.Request.Context(), actorID, "", action, "failure", map[string]any{"reason": "rate_limited"}); err != nil {
			return true, chatError(e, errors.Join(domain.ErrAuditUnavailable, err))
		}
	}
	return true, e.JSON(http.StatusTooManyRequests, errorEnvelope{Error: apiError{Code: "rate_limited", Message: "rate_limited"}})
}

// session authenticates a chat web request and applies its rate limit. It
// writes the error response itself when it fails.
func (a *ChatAPI) session(e *core.RequestEvent) (application.ChatActor, bool, error) {
	actor, err := a.Chat.SessionActor(e.Request.Context(), e.Request.Header.Get(ChatTokenHeader))
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return actor, false, e.JSON(http.StatusUnauthorized, errorEnvelope{Error: apiError{Code: application.FailureReason(err), Message: "unauthorized"}})
		}
		return actor, false, chatError(e, err)
	}
	if refused, err := a.limited(e, a.requests, actor.Identity.Platform+"|"+actor.Identity.ExternalID, actor.AuditID(), application.AuditChatWebSession); refused {
		return actor, false, err
	}
	e.Request = e.Request.WithContext(application.VerifiedChatContext(e.Request.Context(), actor.Identity.Platform))
	return actor, true, nil
}

func (a *ChatAPI) webGroup(e *core.RequestEvent) error {
	actor, valid, err := a.session(e)
	if !valid {
		return err
	}
	ctx := e.Request.Context()
	group, err := a.Chat.GroupInfo(ctx, actor)
	if err != nil {
		return chatError(e, err)
	}
	members, err := a.Chat.Members(ctx, actor)
	if err != nil {
		return chatError(e, err)
	}
	categories, err := a.Chat.Categories(ctx, actor)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, map[string]any{
		"group":   map[string]any{"id": group.ID, "name": group.Name, "currency": group.Currency, "timezone": group.Timezone},
		"me":      map[string]any{"memberId": actor.MemberID, "name": actor.Identity.DisplayName, "linked": actor.AccountID != ""},
		"members": members, "categories": categories,
	}, nil)
}

func (a *ChatAPI) webBalances(e *core.RequestEvent) error {
	actor, valid, err := a.session(e)
	if !valid {
		return err
	}
	balances, err := a.Chat.Balances(e.Request.Context(), actor)
	if err != nil {
		return chatError(e, err)
	}
	suggestions, err := a.Chat.Suggestions(e.Request.Context(), actor)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, map[string]any{"balances": balances, "suggestions": suggestions}, nil)
}

func (a *ChatAPI) webExpenses(e *core.RequestEvent) error {
	actor, valid, err := a.session(e)
	if !valid {
		return err
	}
	page, _ := strconv.Atoi(e.Request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(e.Request.URL.Query().Get("perPage"))
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	values, err := a.Chat.Expenses(e.Request.Context(), actor, max(page, 1), perPage)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, values.Items, pageMeta(values))
}

type chatExpenseBody struct {
	Title        string           `json:"title"`
	AmountMinor  int64            `json:"amountMinor"`
	Currency     domain.Currency  `json:"currency"`
	PaidBy       string           `json:"paidBy"`
	Participants []string         `json:"participants"`
	SplitMode    domain.SplitMode `json:"splitMode"`
	Splits       []struct {
		UserID                string `json:"userId"`
		AmountMinor           int64  `json:"amountMinor"`
		PercentageBasisPoints int    `json:"percentageBasisPoints"`
		Shares                int    `json:"shares"`
	} `json:"splits"`
	IncurredOn   string          `json:"incurredOn"`
	Notes        *string         `json:"notes"`
	CategoryID   string          `json:"categoryId"`
	RateMode     domain.RateMode `json:"rateMode"`
	ExchangeRate string          `json:"exchangeRate"`
}

func (a *ChatAPI) expenseInput(e *core.RequestEvent, actor application.ChatActor) (application.ChatExpenseInput, error) {
	var body chatExpenseBody
	if err := decodeChatBody(e, &body); err != nil {
		return application.ChatExpenseInput{}, err
	}
	input := application.ChatExpenseInput{Title: body.Title, AmountMinor: body.AmountMinor, Currency: body.Currency, PaidBy: body.PaidBy, Participants: body.Participants, SplitMode: body.SplitMode, Notes: body.Notes, CategoryID: body.CategoryID, RateMode: body.RateMode, ExchangeRate: body.ExchangeRate}
	for _, split := range body.Splits {
		input.Splits = append(input.Splits, &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{UserID: split.UserID, AmountMinor: split.AmountMinor, PercentageBasisPoints: split.PercentageBasisPoints, Shares: split.Shares}})
	}
	if body.IncurredOn != "" {
		group, err := a.Chat.GroupInfo(e.Request.Context(), actor)
		if err != nil {
			return input, err
		}
		if input.IncurredOn, err = a.Chat.Day(group, body.IncurredOn); err != nil {
			return input, err
		}
	}
	return input, nil
}

func (a *ChatAPI) webCreateExpense(e *core.RequestEvent) error {
	actor, valid, err := a.session(e)
	if !valid {
		return err
	}
	input, err := a.expenseInput(e, actor)
	if err != nil {
		return chatError(e, rejectBody(e, a.Chat.Base, "expense.created", "expense", ""))
	}
	expense, _, err := a.Chat.CreateExpense(e.Request.Context(), actor, input)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusCreated, expense, nil)
}

func (a *ChatAPI) webUpdateExpense(e *core.RequestEvent) error {
	actor, valid, err := a.session(e)
	if !valid {
		return err
	}
	id := e.Request.PathValue("id")
	input, err := a.expenseInput(e, actor)
	if err != nil {
		return chatError(e, rejectBody(e, a.Chat.Base, "expense.updated", "expense", id))
	}
	expense, err := a.Chat.UpdateExpense(e.Request.Context(), actor, id, input)
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusOK, expense, nil)
}

type chatPlatformResponse struct {
	application.ChatPlatformView
	WebhookPath string `json:"webhookPath"`
	// WebhookURL is empty until a public application URL is configured.
	WebhookURL string `json:"webhookUrl"`
}

func (a *ChatAPI) platformResponse(view application.ChatPlatformView) chatPlatformResponse {
	path := chatWebhookPath + view.Name
	return chatPlatformResponse{ChatPlatformView: view, WebhookPath: path, WebhookURL: a.Chat.PublicURL(path)}
}

func (a *ChatAPI) listPlatforms(e *core.RequestEvent) error {
	views, err := a.Chat.AdminPlatforms(e.Request.Context(), authID(e))
	if err != nil {
		return fail(e, err)
	}
	response := make([]chatPlatformResponse, len(views))
	for i, view := range views {
		response[i] = a.platformResponse(view)
	}
	return ok(e, http.StatusOK, response, nil)
}

func (a *ChatAPI) savePlatform(e *core.RequestEvent) error {
	name := e.Request.PathValue("platform")
	var body struct {
		Enabled  bool              `json:"enabled"`
		Secrets  map[string]string `json:"secrets"`
		Settings map[string]string `json:"settings"`
	}
	if err := decodeChatBody(e, &body); err != nil {
		return rejectBody(e, a.Chat.Base, application.AuditChatSettings, "chatbot", "")
	}
	view, err := a.Chat.SavePlatform(e.Request.Context(), authID(e), name, body.Enabled, body.Secrets, body.Settings)
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusOK, a.platformResponse(*view), nil)
}

func (a *ChatAPI) listIdentities(e *core.RequestEvent) error {
	values, err := a.Chat.Identities(e.Request.Context(), authID(e))
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusOK, values, nil)
}

func (a *ChatAPI) removeIdentity(e *core.RequestEvent) error {
	if err := a.Chat.RemoveIdentity(e.Request.Context(), authID(e), e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return noContent(e)
}

func (a *ChatAPI) issueLinkCode(e *core.RequestEvent) error {
	if refused, err := a.limited(e, a.codes, authID(e), authID(e), application.AuditChatCodeIssued); refused {
		return err
	}
	code, err := a.Chat.IssueLinkCode(e.Request.Context(), authID(e))
	if err != nil {
		return chatError(e, err)
	}
	return ok(e, http.StatusCreated, code, nil)
}

func (a *ChatAPI) listBindings(e *core.RequestEvent) error {
	values, err := a.Chat.GroupBindings(e.Request.Context(), authID(e), groupID(e))
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusOK, values, nil)
}

func (a *ChatAPI) updateBinding(e *core.RequestEvent) error {
	var body struct {
		PushEnabled *bool `json:"pushEnabled"`
	}
	if err := decodeChatBody(e, &body); err != nil || body.PushEnabled == nil {
		return rejectBody(e, a.Chat.Base, application.AuditChatSettings, "chatbot", e.Request.PathValue("id"))
	}
	value, err := a.Chat.SetGroupBindingPush(e.Request.Context(), authID(e), groupID(e), e.Request.PathValue("id"), *body.PushEnabled)
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusOK, value, nil)
}

func (a *ChatAPI) deleteBinding(e *core.RequestEvent) error {
	if err := a.Chat.DeleteGroupBinding(e.Request.Context(), authID(e), groupID(e), e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return noContent(e)
}
