package application

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"

	"subflow/internal/domain"
)

const maxChatSetting = 2048

// ChatPlatformView is a platform's configuration without any secret value.
type ChatPlatformView struct {
	domain.ChatPlatformSpec
	Enabled  bool              `json:"enabled"`
	Settings map[string]string `json:"settings"`
	// SecretsSet names the secrets that already hold a value.
	SecretsSet map[string]bool `json:"secretsSet"`
}

// ChatPlatformConfig is a platform's decrypted configuration, for building its
// adapter. It never leaves the backend.
type ChatPlatformConfig struct {
	Enabled  bool
	Secrets  map[string]string
	Settings map[string]string
}

func (s *ChatService) platformSpec(name string) (domain.ChatPlatformSpec, error) {
	if s.Platforms != nil {
		for _, spec := range s.Platforms.ChatPlatforms() {
			if spec.Name == name {
				return spec, nil
			}
		}
	}
	return domain.ChatPlatformSpec{}, domain.ErrNotFound
}

// PlatformConfig returns domain.ErrNotFound for a platform never configured.
func (s *ChatService) PlatformConfig(ctx context.Context, name string) (ChatPlatformConfig, error) {
	setting, err := s.Base.Stores.Chat.GetPlatform(ctx, name)
	if err != nil {
		return ChatPlatformConfig{}, err
	}
	config := ChatPlatformConfig{Enabled: setting.Enabled, Secrets: map[string]string{}, Settings: setting.Settings}
	if setting.EncryptedSecrets != "" {
		plain, err := s.Base.Cipher.Decrypt(setting.EncryptedSecrets)
		if err != nil {
			return ChatPlatformConfig{}, errors.Join(domain.ErrConfiguration, err)
		}
		if err := json.Unmarshal([]byte(plain), &config.Secrets); err != nil {
			return ChatPlatformConfig{}, errors.Join(domain.ErrConfiguration, err)
		}
	}
	return config, nil
}

func (s *ChatService) AdminPlatforms(ctx context.Context, userID string) ([]ChatPlatformView, error) {
	if err := s.Base.systemPermission(ctx, userID, "system.settings.manage"); err != nil {
		return nil, err
	}
	views := []ChatPlatformView{}
	if s.Platforms == nil {
		return views, nil
	}
	for _, spec := range s.Platforms.ChatPlatforms() {
		view, err := s.platformView(ctx, spec)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *ChatService) platformView(ctx context.Context, spec domain.ChatPlatformSpec) (ChatPlatformView, error) {
	view := ChatPlatformView{ChatPlatformSpec: spec, Settings: map[string]string{}, SecretsSet: map[string]bool{}}
	config, err := s.PlatformConfig(ctx, spec.Name)
	if errors.Is(err, domain.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	view.Enabled = config.Enabled
	for _, field := range spec.Fields {
		if field.Secret {
			view.SecretsSet[field.Key] = config.Secrets[field.Key] != ""
		} else if value := config.Settings[field.Key]; value != "" {
			view.Settings[field.Key] = value
		}
	}
	return view, nil
}

// SavePlatform stores a platform's configuration. A secret left out or empty
// keeps its stored value; settings are replaced.
func (s *ChatService) SavePlatform(ctx context.Context, userID, name string, enabled bool, secrets, settings map[string]string) (*ChatPlatformView, error) {
	details := map[string]any{"enabled": enabled}
	view, err := s.savePlatform(ctx, userID, name, enabled, secrets, settings, details)
	if err != nil {
		return nil, s.fail(ctx, userID, "", AuditChatSettings, details, err)
	}
	return view, nil
}

func (s *ChatService) savePlatform(ctx context.Context, userID, name string, enabled bool, secrets, settings map[string]string, details map[string]any) (*ChatPlatformView, error) {
	if err := s.Base.systemPermission(ctx, userID, "system.settings.manage"); err != nil {
		return nil, err
	}
	spec, err := s.platformSpec(name)
	if err != nil {
		return nil, err
	}
	details["platform"] = spec.Name
	stored, err := s.Base.Stores.Chat.GetPlatform(ctx, name)
	if errors.Is(err, domain.ErrNotFound) {
		stored, err = &domain.ChatPlatformSetting{Platform: name}, nil
	}
	if err != nil {
		return nil, err
	}
	merged := map[string]string{}
	if stored.EncryptedSecrets != "" {
		// An unreadable old value (changed encryption key) is simply replaced.
		if config, err := s.PlatformConfig(ctx, name); err == nil {
			merged = config.Secrets
		}
	}
	kept := map[string]string{}
	changed := []string{}
	for _, field := range spec.Fields {
		source := settings
		if field.Secret {
			source = secrets
		}
		value := strings.TrimSpace(source[field.Key])
		if len(value) > maxChatSetting {
			return nil, domain.ErrInvalid
		}
		switch {
		case !field.Secret:
			if value != stored.Settings[field.Key] {
				changed = append(changed, field.Key)
			}
			if value != "" {
				kept[field.Key] = value
			}
		case value != "":
			merged[field.Key] = value
			changed = append(changed, field.Key)
		}
		if enabled && field.Required && (field.Secret && merged[field.Key] == "" || !field.Secret && value == "") {
			return nil, withReason("missing_field", domain.ErrInvalid)
		}
	}
	for key := range secrets {
		if !slices.ContainsFunc(spec.Fields, func(f domain.ChatPlatformField) bool { return f.Secret && f.Key == key }) {
			return nil, domain.ErrInvalid
		}
	}
	plain, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	encrypted, err := s.Base.Cipher.Encrypt(string(plain))
	if err != nil {
		return nil, errors.Join(domain.ErrConfiguration, err)
	}
	stored.Enabled, stored.EncryptedSecrets, stored.Settings = enabled, encrypted, kept
	sort.Strings(changed)
	// Only field names reach the audit row.
	details["changed"] = strings.Join(changed, ",")
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.Stores.Chat.SavePlatform(tx, stored); err != nil {
			return err
		}
		return s.Base.audit(tx, userID, "", AuditChatSettings, chatResource, spec.Name, "success", encodeAuditSummary(details, nil))
	})
	if err != nil {
		return nil, err
	}
	view, err := s.platformView(ctx, spec)
	return &view, err
}
