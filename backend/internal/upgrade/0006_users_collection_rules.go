package upgrade

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	UsersCollectionRulesID       = "0006_users_collection_rules"
	UsersCollectionRulesChecksum = "sha256:f8b48beac27e2e8ccafa4600e6c77f6f21579eec15d6d17653cf93afb9e50823"
)

// usersPrivilegedFieldsGuard rejects any request body that names a field only
// the server may assign. PocketBase's default users rules let the record owner
// write every field, which allowed a signed-in user to set system_role.
const usersPrivilegedFieldsGuard = `@request.body.system_role:isset = false && @request.body.placeholder:isset = false && @request.body.linked_user_id:isset = false`

const (
	UsersOwnerRule  = `id = @request.auth.id`
	UsersCreateRule = `@request.context = "oauth2" && ` + usersPrivilegedFieldsGuard
	// Password changes go through the audited reset flow, which also sends the
	// security notice, so the profile update path never accepts one.
	UsersUpdateRule = UsersOwnerRule + ` && ` + usersPrivilegedFieldsGuard + ` && @request.body.password:isset = false`
)

// usersCollectionRules replaces the PocketBase default users rules. Password
// registration uses /api/subflow/v1/auth/register (a server-side save), so the
// public create rule only has to keep OAuth2 sign-up working. Deletion becomes
// superuser-only because SubFlow has no self-service account deletion and a
// user delete cascades to the groups that user owns. Only collection rules
// change; existing user records are not touched.
func usersCollectionRules() Migration {
	return Migration{
		ID:       UsersCollectionRulesID,
		Checksum: UsersCollectionRulesChecksum,
		Requires: []string{PasswordResetSettingsID},
		Up: func(app core.App) error {
			users, err := app.FindCollectionByNameOrId("users")
			if err != nil {
				return fmt.Errorf("users collection is missing: %w", err)
			}
			owner, create, update := UsersOwnerRule, UsersCreateRule, UsersUpdateRule
			users.ListRule = &owner
			users.ViewRule = &owner
			users.CreateRule = &create
			users.UpdateRule = &update
			users.DeleteRule = nil
			return app.Save(users)
		},
		Verify: func(app core.App) error {
			users, err := app.FindCollectionByNameOrId("users")
			if err != nil {
				return err
			}
			if !ruleIs(users.ListRule, UsersOwnerRule) || !ruleIs(users.ViewRule, UsersOwnerRule) || !ruleIs(users.CreateRule, UsersCreateRule) || !ruleIs(users.UpdateRule, UsersUpdateRule) || users.DeleteRule != nil {
				return fmt.Errorf("users collection rules were not restricted")
			}
			return nil
		},
	}
}

func ruleIs(rule *string, want string) bool {
	return rule != nil && *rule == want
}
