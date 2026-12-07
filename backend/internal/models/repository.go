package models

import "time"

type GitHubInstallation struct {
	InstallationID    int64      `json:"installation_id"`
	AccountLogin      string     `json:"account_login"`
	AccountType       string     `json:"account_type"`
	InstalledByUserID *string    `json:"installed_by_user_id"`
	SuspendedAt       *time.Time `json:"suspended_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Repository struct {
	GitHubRepoID     int64     `json:"github_repo_id"`
	InstallationID   *int64    `json:"installation_id"`
	FullName         string    `json:"full_name"`
	HookUUID         string    `json:"hook_uuid"`
	WebhookSecretEnc string    `json:"-"`
	HasWebhookSecret bool      `json:"has_webhook_secret"`
	IsActive         bool      `json:"is_active"`
	CreatedByUserID  *string   `json:"created_by_user_id"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type NotificationChannel struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	ChannelType     string    `json:"channel_type"`
	WebhookURL      string    `json:"webhook_url"`
	SecretEnc       string    `json:"-"`
	HasSecret       bool      `json:"has_secret"`
	KeyVersion      int       `json:"key_version"`
	IsEnabled       bool      `json:"is_enabled"`
	CreatedByUserID *string   `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ConfigAuditLog struct {
	ID         string    `json:"id"`
	ActorID    *string   `json:"actor_id"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	Action     string    `json:"action"`
	OldValue   any       `json:"old_value"`
	NewValue   any       `json:"new_value"`
	CreatedAt  time.Time `json:"created_at"`
}
