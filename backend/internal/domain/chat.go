package domain

import "time"

// ChatIdentity is one person on one chat platform, as the platform reports them.
type ChatIdentity struct {
	Platform    string
	ExternalID  string
	DisplayName string
}

// ChatPlatformSetting is the stored configuration of one chat platform.
// EncryptedSecrets is the settings-cipher output of a JSON object.
type ChatPlatformSetting struct {
	ID               string
	Platform         string
	Enabled          bool
	EncryptedSecrets string
	Settings         map[string]string
}

// ChatBinding ties one chat room to one group.
type ChatBinding struct {
	ID          string    `json:"id"`
	Platform    string    `json:"platform"`
	ChatID      string    `json:"-"`
	GroupID     string    `json:"groupId"`
	PushEnabled bool      `json:"pushEnabled"`
	CreatedBy   string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ChatAccount links a platform identity to a real SubFlow account.
type ChatAccount struct {
	ID          string    `json:"id"`
	Platform    string    `json:"platform"`
	ExternalID  string    `json:"-"`
	UserID      string    `json:"-"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ChatParticipant records that an identity took part in a group's chat.
// UserID stays empty until the identity first writes, when it names the
// group member the identity acts as.
type ChatParticipant struct {
	ID          string
	Platform    string
	ExternalID  string
	GroupID     string
	ChatID      string
	UserID      string
	DisplayName string
}

const (
	ChatRecordExpense    = "expense"
	ChatRecordSettlement = "settlement"
)

// ChatRecord remembers which member created a ledger record from which chat.
type ChatRecord struct {
	ID       string
	RecordID string
	Kind     string
	GroupID  string
	UserID   string
	Platform string
	ChatID   string
}

const (
	ChatTokenLink = "link"
	ChatTokenWeb  = "web"
)

// ChatToken is a single-use linking code or web link. Only its hash is stored.
type ChatToken struct {
	ID      string
	Hash    string
	Purpose string
	// UserID is the account that generated a linking code.
	UserID      string
	Platform    string
	ExternalID  string
	ChatID      string
	GroupID     string
	DisplayName string
	ExpiresAt   time.Time
	UsedAt      time.Time
}
