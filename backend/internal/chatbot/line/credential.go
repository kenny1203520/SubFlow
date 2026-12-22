package line

import (
	"context"
	"net/url"
	"time"

	"subflow/internal/chatbot"
	"subflow/internal/domain"
)

const (
	issuer            = "https://access.line.me"
	maxCredentialSize = 4 << 10
)

// VerifyCredential checks a LIFF ID token, the string from liff.getIDToken(),
// with LINE's verify endpoint.
func (p *platform) VerifyCredential(ctx context.Context, credential string) (domain.ChatIdentity, error) {
	refused := domain.ChatIdentity{}
	if p.loginAppID == "" || credential == "" || len(credential) > maxCredentialSize {
		return refused, chatbot.ErrUnauthorized
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Name     string `json:"name"`
	}
	values := url.Values{"id_token": {credential}, "client_id": {p.loginAppID}}
	if err := p.api.Form(ctx, apiHost+"/oauth2/v2.1/verify", values, &claims); err != nil {
		return refused, chatbot.ErrUnauthorized
	}
	if claims.Issuer != issuer || claims.Audience != p.loginAppID || claims.Expires <= time.Now().Unix() || !idShape.MatchString(claims.Subject) {
		return refused, chatbot.ErrUnauthorized
	}
	return domain.ChatIdentity{Platform: Name, ExternalID: claims.Subject, DisplayName: claims.Name}, nil
}
