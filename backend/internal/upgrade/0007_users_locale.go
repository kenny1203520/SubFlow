package upgrade

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/domain"
)

const (
	UsersLocaleID       = "0007_users_locale"
	UsersLocaleChecksum = "sha256:4d0ddd4d906d27eb4efadd48ba3062402f895a309f5231e29ea53a86742ad1fc"
)

// usersLocale adds the optional email-language preference. Existing users
// keep an empty value, which means "no preference" and falls back to the
// request language or zh-TW, so no backfill is needed. The owner can set it
// through the profile update (it is not a privileged field).
func usersLocale() Migration {
	return Migration{
		ID:       UsersLocaleID,
		Checksum: UsersLocaleChecksum,
		Requires: []string{UsersCollectionRulesID},
		Up: func(app core.App) error {
			users, err := app.FindCollectionByNameOrId("users")
			if err != nil {
				return fmt.Errorf("users collection is missing: %w", err)
			}
			if users.Fields.GetByName("locale") != nil {
				return nil
			}
			users.Fields.Add(&core.SelectField{Name: "locale", Values: []string{domain.LocaleZhTW, domain.LocaleEN}, MaxSelect: 1})
			return app.Save(users)
		},
		Verify: func(app core.App) error {
			users, err := app.FindCollectionByNameOrId("users")
			if err != nil {
				return err
			}
			if _, ok := users.Fields.GetByName("locale").(*core.SelectField); !ok {
				return fmt.Errorf("users locale field is missing")
			}
			return nil
		},
	}
}
