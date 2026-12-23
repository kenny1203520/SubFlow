package domain

// ChatPlatformField is one setting a platform adapter asks an administrator
// for. Secret values are stored encrypted and never returned.
type ChatPlatformField struct {
	Key      string `json:"key"`
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
}

// ChatPlatformSpec describes a registered platform adapter.
type ChatPlatformSpec struct {
	Name   string              `json:"platform"`
	Fields []ChatPlatformField `json:"fields"`
}
