package models

import "time"

const (
	ReadinessStatusReady       = "ready"
	ReadinessStatusMissingInfo = "missing_info"
	ReadinessStatusFailed      = "failed"
	ReadinessStatusAnalyzing   = "analyzing"

	AdminStatusPending      = "pending"
	AdminStatusApproved     = "approved"
	AdminStatusRejected     = "rejected"
	AdminStatusAutoApproved = "auto_approved"

	RiskLevelLow    = "low"
	RiskLevelMedium = "medium"
	RiskLevelHigh   = "high"
)

type Submission struct {
	ID                    string    `json:"id"`
	UserID                string    `json:"user_id"`
	ClientName            string    `json:"client_name"`
	ClientEmail           string    `json:"client_email"`
	ServicePackage        string    `json:"service_package"`
	ProjectGoal           string    `json:"project_goal"`
	DesiredTimeline       string    `json:"desired_timeline"`
	AssetsProvided        string    `json:"assets_provided"`
	ReadinessStatus       string    `json:"readiness_status"`
	MissingItems          []string  `json:"missing_items"`
	AISummary             string    `json:"ai_summary"`
	RecommendedNextAction string    `json:"recommended_next_action"`
	AdminStatus           string    `json:"admin_status"`
	Source                string    `json:"source"`
	RepoName              string    `json:"repo_name"`
	BranchName            string    `json:"branch_name"`
	CommitSHA             string    `json:"commit_sha"`
	PRNumber              int       `json:"pr_number"`
	PRURL                 string    `json:"pr_url"`
	ChangedFiles          []string  `json:"changed_files"`
	RiskLevel             string    `json:"risk_level"`
	ReviewComment         string    `json:"review_comment"`
	DiffSummary           string    `json:"diff_summary"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}
