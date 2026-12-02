package pocketbase

import (
	"crypto/rand"
	"encoding/base64"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// IssueSetupLink returns a fresh one-time setup link while the system is not
// initialized, replacing any earlier token, so every start before setup can
// show a working link even though only the token hash is stored. It returns
// "" once setup is complete or before the settings record exists. It lives
// outside schema.go because that file is part of the frozen baseline checksum.
func IssueSetupLink(app core.App, appURL string) (string, error) {
	record, err := app.FindFirstRecordByFilter(CollectionSystemSettings, "key='primary'", nil)
	if err != nil || record.GetBool("initialized") {
		return "", nil
	}
	secretBytes := make([]byte, 24)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(secretBytes)
	record.Set("setup_secret_hash", setupTokenHash(token))
	record.Set("setup_token_issued", true)
	if err := app.Save(record); err != nil {
		return "", err
	}
	return strings.TrimRight(appURL, "/") + "/setup?token=" + token, nil
}
