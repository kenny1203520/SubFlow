package telegram

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"subflow/internal/chatbot"
	"subflow/internal/domain"
)

const (
	// Init data is signed once when the mini app opens.
	maxCredentialAge  = time.Hour
	maxClockSkew      = 5 * time.Minute
	maxCredentialSize = 8 << 10
)

// VerifyCredential checks Mini App initData, the query string in
// window.Telegram.WebApp.initData, sent unchanged.
func (p *platform) VerifyCredential(_ context.Context, credential string) (domain.ChatIdentity, error) {
	refused := domain.ChatIdentity{}
	if p.token == "" || len(credential) > maxCredentialSize {
		return refused, chatbot.ErrUnauthorized
	}
	values, err := url.ParseQuery(credential)
	if err != nil {
		return refused, chatbot.ErrUnauthorized
	}
	lines := make([]string, 0, len(values))
	for key, value := range values {
		if len(value) != 1 {
			return refused, chatbot.ErrUnauthorized
		}
		if key != "hash" {
			lines = append(lines, key+"="+value[0])
		}
	}
	slices.Sort(lines)
	got, err := hex.DecodeString(values.Get("hash"))
	if err != nil || !hmac.Equal(got, initDataMAC(p.token, strings.Join(lines, "\n"))) {
		return refused, chatbot.ErrUnauthorized
	}
	signed, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil {
		return refused, chatbot.ErrUnauthorized
	}
	if age := time.Since(time.Unix(signed, 0)); age > maxCredentialAge || age < -maxClockSkew {
		return refused, chatbot.ErrUnauthorized
	}
	var sender user
	if err := json.Unmarshal([]byte(values.Get("user")), &sender); err != nil || sender.ID <= 0 || sender.IsBot {
		return refused, chatbot.ErrUnauthorized
	}
	return domain.ChatIdentity{Platform: Name, ExternalID: strconv.FormatInt(sender.ID, 10), DisplayName: sender.displayName()}, nil
}

func initDataMAC(token, dataCheckString string) []byte {
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = mac.Write([]byte(dataCheckString))
	return mac.Sum(nil)
}
