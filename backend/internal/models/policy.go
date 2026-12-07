package models

import "time"

type RepoPolicy struct {
	ID                    string     `json:"id"`
	RepoName              string     `json:"repo_name"`
	GitHubRepoID          *int64     `json:"github_repo_id"`
	NotificationChannelID *string    `json:"notification_channel_id"`
	Reviewers             []string   `json:"reviewers"`
	AutoApproveLowRisk    bool       `json:"auto_approve_low_risk"`
	AutoMergeLowRisk      bool       `json:"auto_merge_low_risk"`
	RequireTests          bool       `json:"require_tests"`
	SensitivePaths        []string   `json:"sensitive_paths"`
	CustomRules           string     `json:"custom_rules"`
	FreezeFridayEvening   bool       `json:"freeze_friday_evening"`
	FreezeUntil           *time.Time `json:"freeze_until"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}
