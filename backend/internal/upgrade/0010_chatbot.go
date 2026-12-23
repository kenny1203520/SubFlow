package upgrade

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

const (
	ChatbotID       = "0010_chatbot"
	ChatbotChecksum = "sha256:8c94f128208f5f3d49828d3ffe129992d2cebc8d4fb6e6ec4d1177c7c7c4bebf"
)

type chatCollection struct {
	name    string
	fields  []core.Field
	uniques map[string]string
}

func chatbotCollections(users, groups string) []chatCollection {
	text := func(name string, size int, required bool) core.Field {
		return &core.TextField{Name: name, Max: size, Required: required}
	}
	group := func() core.Field {
		return &core.RelationField{Name: "group", Required: true, CollectionId: groups, MaxSelect: 1, CascadeDelete: true}
	}
	return []chatCollection{
		{pbadapter.CollectionChatPlatforms, []core.Field{
			text("platform", 40, true), &core.BoolField{Name: "enabled"}, text("secrets", 8192, false), &core.JSONField{Name: "settings", MaxSize: 8192},
		}, map[string]string{"idx_chat_platforms_platform": "platform"}},
		{pbadapter.CollectionChatBindings, []core.Field{
			text("platform", 40, true), text("chat_id", 200, true), group(), &core.BoolField{Name: "push_enabled"}, text("created_by", 64, false),
		}, map[string]string{"idx_chat_bindings_chat": "platform, chat_id", "idx_chat_bindings_group": "`group`"}},
		{pbadapter.CollectionChatAccounts, []core.Field{
			text("platform", 40, true), text("external_id", 200, true), &core.RelationField{Name: "user", Required: true, CollectionId: users, MaxSelect: 1, CascadeDelete: true}, text("display_name", 120, false),
		}, map[string]string{"idx_chat_accounts_identity": "platform, external_id"}},
		{pbadapter.CollectionChatParticipants, []core.Field{
			text("platform", 40, true), text("external_id", 200, true), group(), text("chat_id", 200, false), text("user_id", 64, false), text("display_name", 120, false),
		}, map[string]string{"idx_chat_participants_identity": "platform, external_id, `group`"}},
		{pbadapter.CollectionChatRecords, []core.Field{
			text("record_id", 64, true), text("kind", 20, true), group(), text("user_id", 64, true), text("platform", 40, false), text("chat_id", 200, false),
		}, map[string]string{"idx_chat_records_record": "record_id"}},
		{pbadapter.CollectionChatTokens, []core.Field{
			text("token_hash", 128, true), text("purpose", 20, true), text("user_id", 64, false), text("platform", 40, false), text("external_id", 200, false), text("chat_id", 200, false), text("group_id", 64, false), text("display_name", 120, false), &core.DateField{Name: "expires_at", Required: true}, &core.DateField{Name: "used_at"},
		}, map[string]string{"idx_chat_tokens_hash": "token_hash"}},
		{pbadapter.CollectionChatRemovals, []core.Field{
			group(), text("user_id", 64, true),
		}, map[string]string{"idx_chat_removals_member": "user_id, `group`"}},
		{pbadapter.CollectionChatOptOuts, []core.Field{
			text("platform", 40, true), text("external_id", 200, true),
		}, map[string]string{"idx_chat_optouts_identity": "platform, external_id"}},
		{pbadapter.CollectionChatEvents, []core.Field{
			text("platform", 40, true), text("event_id", 200, true),
		}, map[string]string{"idx_chat_events_event": "platform, event_id"}},
	}
}

// chatbot adds the chat bot's collections. They have no API rules, so only
// the backend can read or write them, and they start empty.
func chatbot() Migration {
	return Migration{
		ID:       ChatbotID,
		Checksum: ChatbotChecksum,
		Requires: []string{ImportRecordsID},
		Up: func(app core.App) error {
			users, err := app.FindCollectionByNameOrId("users")
			if err != nil {
				return fmt.Errorf("users collection is missing: %w", err)
			}
			groups, err := app.FindCollectionByNameOrId(pbadapter.CollectionGroups)
			if err != nil {
				return fmt.Errorf("groups collection is missing: %w", err)
			}
			for _, spec := range chatbotCollections(users.Id, groups.Id) {
				if _, err := app.FindCollectionByNameOrId(spec.name); err == nil {
					continue
				}
				collection := core.NewBaseCollection(spec.name)
				collection.Fields.Add(spec.fields...)
				collection.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
				for index, columns := range spec.uniques {
					collection.AddIndex(index, true, columns, "")
				}
				if err := app.Save(collection); err != nil {
					return fmt.Errorf("create %s: %w", spec.name, err)
				}
			}
			return backfillChatRemovals(app)
		},
		Verify: func(app core.App) error {
			for _, spec := range chatbotCollections("", "") {
				collection, err := app.FindCollectionByNameOrId(spec.name)
				if err != nil {
					return fmt.Errorf("%s collection is missing: %w", spec.name, err)
				}
				for index := range spec.uniques {
					if collection.GetIndex(index) == "" {
						return fmt.Errorf("%s unique index %s is missing", spec.name, index)
					}
				}
			}
			return nil
		},
	}
}

// backfillChatRemovals records who left a group before chats existed, so
// linking a chat account cannot bring them back: members removed, from the
// audit trail, and the source of each accepted member transfer.
func backfillChatRemovals(app core.App) error {
	repository := &pbadapter.ChatRepo{Repository: &pbadapter.Repository{App: app}}
	for _, source := range []struct{ collection, filter, user string }{
		{pbadapter.CollectionAuditLogs, "action='member.removed' && outcome='success' && group!=''", "resource_id"},
		{pbadapter.CollectionMemberTransfers, "status='accepted'", "from_user"},
	} {
		records, err := app.FindRecordsByFilter(source.collection, source.filter, "", 0, 0)
		if err != nil {
			return fmt.Errorf("read departed members from %s: %w", source.collection, err)
		}
		for _, record := range records {
			groupID, userID := record.GetString("group"), record.GetString(source.user)
			if _, err := app.FindRecordById(pbadapter.CollectionGroups, groupID); err != nil || userID == "" {
				continue
			}
			if err := repository.MarkRemoved(context.Background(), groupID, userID); err != nil {
				return fmt.Errorf("record departed member: %w", err)
			}
		}
	}
	return nil
}
