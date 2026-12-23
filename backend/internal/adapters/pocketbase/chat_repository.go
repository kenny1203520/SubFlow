package pocketbase

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"subflow/internal/domain"
)

// The chat collections are created by migration 0010, not by EnsureSchema.
const (
	CollectionChatPlatforms    = "chat_platforms"
	CollectionChatBindings     = "chat_bindings"
	CollectionChatAccounts     = "chat_accounts"
	CollectionChatParticipants = "chat_participants"
	CollectionChatRecords      = "chat_records"
	CollectionChatTokens       = "chat_tokens"
	CollectionChatEvents       = "chat_events"
	CollectionChatRemovals     = "chat_removals"
	CollectionChatOptOuts      = "chat_optouts"
)

type ChatRepo struct{ *Repository }

func (r *ChatRepo) find(ctx context.Context, collection, filter string, params dbx.Params) (*core.Record, error) {
	record, err := r.app(ctx).FindFirstRecordByFilter(collection, filter, params)
	if err != nil {
		return nil, mapError(err)
	}
	return record, nil
}

func (r *ChatRepo) all(ctx context.Context, collection, filter, sort string, params dbx.Params) ([]*core.Record, error) {
	return r.app(ctx).FindRecordsByFilter(collection, filter, sort, 0, 0, params)
}

func (r *ChatRepo) save(ctx context.Context, collection, id string, values map[string]any) (string, error) {
	var record *core.Record
	var err error
	if id == "" {
		record, err = newRecord(r.app(ctx), collection)
	} else {
		record, err = r.app(ctx).FindRecordById(collection, id)
	}
	if err != nil {
		return "", mapError(err)
	}
	for key, value := range values {
		record.Set(key, value)
	}
	if err = r.app(ctx).Save(record); err != nil {
		return "", err
	}
	return record.Id, nil
}

func (r *ChatRepo) remove(ctx context.Context, collection, filter string, params dbx.Params) error {
	records, err := r.all(ctx, collection, filter, "", params)
	if err != nil {
		return err
	}
	for _, record := range records {
		if err := r.app(ctx).Delete(record); err != nil {
			return err
		}
	}
	return nil
}

func (r *ChatRepo) GetPlatform(ctx context.Context, platform string) (*domain.ChatPlatformSetting, error) {
	record, err := r.find(ctx, CollectionChatPlatforms, "platform={:platform}", dbx.Params{"platform": platform})
	if err != nil {
		return nil, err
	}
	value := &domain.ChatPlatformSetting{ID: record.Id, Platform: platform, Enabled: record.GetBool("enabled"), EncryptedSecrets: record.GetString("secrets"), Settings: map[string]string{}}
	if raw := record.GetString("settings"); raw != "" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &value.Settings); err != nil {
			return nil, err
		}
	}
	return value, nil
}

func (r *ChatRepo) SavePlatform(ctx context.Context, value *domain.ChatPlatformSetting) error {
	id, err := r.save(ctx, CollectionChatPlatforms, value.ID, map[string]any{"platform": value.Platform, "enabled": value.Enabled, "secrets": value.EncryptedSecrets, "settings": value.Settings})
	value.ID = id
	return err
}

func bindingFrom(record *core.Record) *domain.ChatBinding {
	return &domain.ChatBinding{ID: record.Id, Platform: record.GetString("platform"), ChatID: record.GetString("chat_id"), GroupID: record.GetString("group"), PushEnabled: record.GetBool("push_enabled"), CreatedBy: record.GetString("created_by"), CreatedAt: record.GetDateTime("created").Time()}
}

func (r *ChatRepo) CreateBinding(ctx context.Context, value *domain.ChatBinding) error {
	if _, err := r.BindingByChat(ctx, value.Platform, value.ChatID); !errors.Is(err, domain.ErrNotFound) {
		if err != nil {
			return err
		}
		return domain.ErrConflict
	}
	bound, err := r.BindingsByGroup(ctx, value.GroupID)
	if err != nil {
		return err
	}
	if len(bound) > 0 {
		return domain.ErrConflict
	}
	id, err := r.save(ctx, CollectionChatBindings, "", map[string]any{"platform": value.Platform, "chat_id": value.ChatID, "group": value.GroupID, "push_enabled": value.PushEnabled, "created_by": value.CreatedBy})
	value.ID = id
	return err
}

func (r *ChatRepo) GetBinding(ctx context.Context, id string) (*domain.ChatBinding, error) {
	record, err := r.app(ctx).FindRecordById(CollectionChatBindings, id)
	if err != nil {
		return nil, mapError(err)
	}
	return bindingFrom(record), nil
}

func (r *ChatRepo) BindingByChat(ctx context.Context, platform, chatID string) (*domain.ChatBinding, error) {
	record, err := r.find(ctx, CollectionChatBindings, "platform={:platform} && chat_id={:chat}", dbx.Params{"platform": platform, "chat": chatID})
	if err != nil {
		return nil, err
	}
	return bindingFrom(record), nil
}

func (r *ChatRepo) BindingsByGroup(ctx context.Context, groupID string) ([]domain.ChatBinding, error) {
	records, err := r.all(ctx, CollectionChatBindings, "group={:group}", "created", dbx.Params{"group": groupID})
	if err != nil {
		return nil, err
	}
	values := make([]domain.ChatBinding, 0, len(records))
	for _, record := range records {
		values = append(values, *bindingFrom(record))
	}
	return values, nil
}

func (r *ChatRepo) SetBindingPush(ctx context.Context, id string, enabled bool) error {
	_, err := r.save(ctx, CollectionChatBindings, id, map[string]any{"push_enabled": enabled})
	return err
}

func (r *ChatRepo) DeleteBinding(ctx context.Context, id string) error {
	return r.remove(ctx, CollectionChatBindings, "id={:id}", dbx.Params{"id": id})
}

func (r *ChatRepo) MoveChat(ctx context.Context, platform, from, to string) error {
	for _, collection := range []string{CollectionChatBindings, CollectionChatParticipants, CollectionChatRecords} {
		records, err := r.all(ctx, collection, "platform={:platform} && chat_id={:chat}", "", dbx.Params{"platform": platform, "chat": from})
		if err != nil {
			return err
		}
		for _, record := range records {
			record.Set("chat_id", to)
			if err := r.app(ctx).Save(record); err != nil {
				return err
			}
		}
	}
	return nil
}

func accountFrom(record *core.Record) domain.ChatAccount {
	return domain.ChatAccount{ID: record.Id, Platform: record.GetString("platform"), ExternalID: record.GetString("external_id"), UserID: record.GetString("user"), DisplayName: record.GetString("display_name"), CreatedAt: record.GetDateTime("created").Time()}
}

func (r *ChatRepo) CreateAccount(ctx context.Context, value *domain.ChatAccount) error {
	id, err := r.save(ctx, CollectionChatAccounts, "", map[string]any{"platform": value.Platform, "external_id": value.ExternalID, "user": value.UserID, "display_name": value.DisplayName})
	value.ID = id
	return err
}

func (r *ChatRepo) Account(ctx context.Context, platform, externalID string) (*domain.ChatAccount, error) {
	record, err := r.find(ctx, CollectionChatAccounts, "platform={:platform} && external_id={:external}", dbx.Params{"platform": platform, "external": externalID})
	if err != nil {
		return nil, err
	}
	value := accountFrom(record)
	return &value, nil
}

func (r *ChatRepo) AccountsByUser(ctx context.Context, userID string) ([]domain.ChatAccount, error) {
	records, err := r.all(ctx, CollectionChatAccounts, "user={:user}", "created", dbx.Params{"user": userID})
	if err != nil {
		return nil, err
	}
	values := make([]domain.ChatAccount, 0, len(records))
	for _, record := range records {
		values = append(values, accountFrom(record))
	}
	return values, nil
}

func (r *ChatRepo) DeleteAccount(ctx context.Context, id string) error {
	return r.remove(ctx, CollectionChatAccounts, "id={:id}", dbx.Params{"id": id})
}

func participantFrom(record *core.Record) domain.ChatParticipant {
	return domain.ChatParticipant{ID: record.Id, Platform: record.GetString("platform"), ExternalID: record.GetString("external_id"), GroupID: record.GetString("group"), ChatID: record.GetString("chat_id"), UserID: record.GetString("user_id"), DisplayName: record.GetString("display_name")}
}

func (r *ChatRepo) Participant(ctx context.Context, platform, externalID, groupID string) (*domain.ChatParticipant, error) {
	record, err := r.find(ctx, CollectionChatParticipants, "platform={:platform} && external_id={:external} && group={:group}", dbx.Params{"platform": platform, "external": externalID, "group": groupID})
	if err != nil {
		return nil, err
	}
	value := participantFrom(record)
	return &value, nil
}

func (r *ChatRepo) Participations(ctx context.Context, platform, externalID string) ([]domain.ChatParticipant, error) {
	records, err := r.all(ctx, CollectionChatParticipants, "platform={:platform} && external_id={:external}", "created", dbx.Params{"platform": platform, "external": externalID})
	if err != nil {
		return nil, err
	}
	values := make([]domain.ChatParticipant, 0, len(records))
	for _, record := range records {
		values = append(values, participantFrom(record))
	}
	return values, nil
}

func (r *ChatRepo) SaveParticipant(ctx context.Context, value *domain.ChatParticipant) error {
	id, err := r.save(ctx, CollectionChatParticipants, value.ID, map[string]any{"platform": value.Platform, "external_id": value.ExternalID, "group": value.GroupID, "chat_id": value.ChatID, "user_id": value.UserID, "display_name": value.DisplayName})
	if err == nil {
		value.ID = id
	}
	return err
}

func (r *ChatRepo) DeleteParticipant(ctx context.Context, id string) error {
	return r.remove(ctx, CollectionChatParticipants, "id={:id}", dbx.Params{"id": id})
}

func (r *ChatRepo) MarkRemoved(ctx context.Context, groupID, userID string) error {
	removed, err := r.Removed(ctx, groupID, userID)
	if err != nil || removed {
		return err
	}
	_, err = r.save(ctx, CollectionChatRemovals, "", map[string]any{"group": groupID, "user_id": userID})
	return err
}

func (r *ChatRepo) ClearRemoved(ctx context.Context, groupID, userID string) error {
	return r.remove(ctx, CollectionChatRemovals, "group={:group} && user_id={:user}", dbx.Params{"group": groupID, "user": userID})
}

func (r *ChatRepo) Removed(ctx context.Context, groupID, userID string) (bool, error) {
	_, err := r.find(ctx, CollectionChatRemovals, "group={:group} && user_id={:user}", dbx.Params{"group": groupID, "user": userID})
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *ChatRepo) RemovedGroups(ctx context.Context, userID string) ([]string, error) {
	records, err := r.all(ctx, CollectionChatRemovals, "user_id={:user}", "created", dbx.Params{"user": userID})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.GetString("group"))
	}
	return ids, nil
}

func (r *ChatRepo) ExternalAuthUser(ctx context.Context, provider, providerID string) (string, error) {
	users, err := r.app(ctx).FindCollectionByNameOrId("users")
	if err != nil {
		return "", err
	}
	auth, err := r.app(ctx).FindFirstExternalAuthByExpr(dbx.HashExp{"collectionRef": users.Id, "provider": provider, "providerId": providerID})
	if err != nil {
		return "", mapError(err)
	}
	return auth.RecordRef(), nil
}

func (r *ChatRepo) CreateRecord(ctx context.Context, value *domain.ChatRecord) error {
	id, err := r.save(ctx, CollectionChatRecords, "", map[string]any{"record_id": value.RecordID, "kind": value.Kind, "group": value.GroupID, "user_id": value.UserID, "platform": value.Platform, "chat_id": value.ChatID})
	value.ID = id
	return err
}

func (r *ChatRepo) Record(ctx context.Context, recordID string) (*domain.ChatRecord, error) {
	record, err := r.find(ctx, CollectionChatRecords, "record_id={:record}", dbx.Params{"record": recordID})
	if err != nil {
		return nil, err
	}
	return &domain.ChatRecord{ID: record.Id, RecordID: recordID, Kind: record.GetString("kind"), GroupID: record.GetString("group"), UserID: record.GetString("user_id"), Platform: record.GetString("platform"), ChatID: record.GetString("chat_id")}, nil
}

func (r *ChatRepo) DeleteRecord(ctx context.Context, recordID string) error {
	return r.remove(ctx, CollectionChatRecords, "record_id={:record}", dbx.Params{"record": recordID})
}

func (r *ChatRepo) Reassign(ctx context.Context, groupID, fromUserID, toUserID string) error {
	for _, collection := range []string{CollectionChatParticipants, CollectionChatRecords} {
		records, err := r.all(ctx, collection, "group={:group} && user_id={:user}", "", dbx.Params{"group": groupID, "user": fromUserID})
		if err != nil {
			return err
		}
		for _, record := range records {
			record.Set("user_id", toUserID)
			if err := r.app(ctx).Save(record); err != nil {
				return err
			}
		}
	}
	return nil
}

func tokenFrom(record *core.Record) *domain.ChatToken {
	return &domain.ChatToken{ID: record.Id, Hash: record.GetString("token_hash"), Purpose: record.GetString("purpose"), UserID: record.GetString("user_id"), Platform: record.GetString("platform"), ExternalID: record.GetString("external_id"), ChatID: record.GetString("chat_id"), GroupID: record.GetString("group_id"), DisplayName: record.GetString("display_name"), ExpiresAt: record.GetDateTime("expires_at").Time(), UsedAt: record.GetDateTime("used_at").Time()}
}

func (r *ChatRepo) CreateToken(ctx context.Context, value *domain.ChatToken) error {
	id, err := r.save(ctx, CollectionChatTokens, "", map[string]any{"token_hash": value.Hash, "purpose": value.Purpose, "user_id": value.UserID, "platform": value.Platform, "external_id": value.ExternalID, "chat_id": value.ChatID, "group_id": value.GroupID, "display_name": value.DisplayName, "expires_at": value.ExpiresAt})
	value.ID = id
	return err
}

func (r *ChatRepo) SetTokenIdentity(ctx context.Context, id, platform, externalID string) error {
	_, err := r.save(ctx, CollectionChatTokens, id, map[string]any{"platform": platform, "external_id": externalID})
	return err
}

func (r *ChatRepo) RevokeTokens(ctx context.Context, purpose, userID string, at time.Time) error {
	records, err := r.all(ctx, CollectionChatTokens, "purpose={:purpose} && user_id={:user} && used_at=''", "", dbx.Params{"purpose": purpose, "user": userID})
	if err != nil {
		return err
	}
	for _, record := range records {
		record.Set("used_at", at)
		if err := r.app(ctx).Save(record); err != nil {
			return err
		}
	}
	return nil
}

func (r *ChatRepo) SetAutoLinkOptOut(ctx context.Context, platform, externalID string, optedOut bool) error {
	current, err := r.AutoLinkOptedOut(ctx, platform, externalID)
	if err != nil || current == optedOut {
		return err
	}
	if !optedOut {
		return r.remove(ctx, CollectionChatOptOuts, "platform={:platform} && external_id={:external}", dbx.Params{"platform": platform, "external": externalID})
	}
	_, err = r.save(ctx, CollectionChatOptOuts, "", map[string]any{"platform": platform, "external_id": externalID})
	return err
}

func (r *ChatRepo) AutoLinkOptedOut(ctx context.Context, platform, externalID string) (bool, error) {
	_, err := r.find(ctx, CollectionChatOptOuts, "platform={:platform} && external_id={:external}", dbx.Params{"platform": platform, "external": externalID})
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *ChatRepo) TokenByHash(ctx context.Context, hash string) (*domain.ChatToken, error) {
	record, err := r.find(ctx, CollectionChatTokens, "token_hash={:hash}", dbx.Params{"hash": hash})
	if err != nil {
		return nil, err
	}
	return tokenFrom(record), nil
}

func (r *ChatRepo) ConsumeToken(ctx context.Context, id string, at time.Time) error {
	record, err := r.app(ctx).FindRecordById(CollectionChatTokens, id)
	if err != nil {
		return mapError(err)
	}
	if !record.GetDateTime("used_at").IsZero() {
		return domain.ErrConflict
	}
	record.Set("used_at", at)
	return r.app(ctx).Save(record)
}

func (r *ChatRepo) ClaimEvent(ctx context.Context, platform, eventID string) (bool, error) {
	params := dbx.Params{"platform": platform, "event": eventID}
	_, saveErr := r.save(ctx, CollectionChatEvents, "", map[string]any{"platform": platform, "event_id": eventID})
	if saveErr == nil {
		return true, nil
	}
	// The unique index rejected it, unless the save failed for another reason.
	if _, err := r.find(ctx, CollectionChatEvents, "platform={:platform} && event_id={:event}", params); err == nil {
		return false, nil
	}
	return false, saveErr
}

// prune deletes rows of a collection whose date column is older than before.
func (r *ChatRepo) prune(ctx context.Context, collection, column string, before time.Time) error {
	cutoff, err := types.ParseDateTime(before)
	if err != nil {
		return err
	}
	_, err = r.app(ctx).DB().NewQuery("DELETE FROM " + collection + " WHERE " + column + " < {:before}").Bind(dbx.Params{"before": cutoff.String()}).Execute()
	return err
}

func (r *ChatRepo) PruneEvents(ctx context.Context, before time.Time) error {
	return r.prune(ctx, CollectionChatEvents, "created", before)
}

func (r *ChatRepo) PruneTokens(ctx context.Context, expiredBefore time.Time) error {
	return r.prune(ctx, CollectionChatTokens, "expires_at", expiredBefore)
}
