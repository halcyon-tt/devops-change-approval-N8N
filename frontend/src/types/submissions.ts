export type ReadinessStatus = "analyzing" | "ready" | "missing_info" | "failed";
export type AdminStatus = "pending" | "approved" | "auto_approved" | "rejected";
export type RiskLevel = "low" | "medium" | "high";

export type Submission = {
  id: string;
  user_id: string;
  client_name: string;
  client_email: string;
  service_package: string;
  project_goal: string;
  desired_timeline: string;
  assets_provided: string;
  readiness_status: ReadinessStatus;
  missing_items: string[];
  ai_summary: string;
  recommended_next_action: string;
  admin_status: AdminStatus;
  source: string;
  repo_name: string;
  branch_name: string;
  commit_sha: string;
  pr_number: number;
  pr_url: string;
  changed_files: string[];
  risk_level: RiskLevel;
  review_comment: string;
  diff_summary: string;
  created_at: string;
  updated_at: string;
};

export type RepoPolicy = {
  id: string;
  repo_name: string;
  github_repo_id?: number | null;
  notification_channel_id?: string | null;
  reviewers?: string[];
  auto_approve_low_risk: boolean;
  auto_merge_low_risk: boolean;
  require_tests: boolean;
  sensitive_paths: string[];
  custom_rules: string;
  freeze_friday_evening: boolean;
  freeze_until?: string | null;
  created_at: string;
  updated_at: string;
};

export type PoliciesResponse = {
  policies: RepoPolicy[];
};

export type UpsertPolicyInput = {
  repo_name: string;
  github_repo_id?: number | null;
  notification_channel_id?: string | null;
  reviewers?: string[];
  auto_approve_low_risk: boolean;
  auto_merge_low_risk: boolean;
  require_tests: boolean;
  sensitive_paths: string[];
  custom_rules: string;
  freeze_friday_evening: boolean;
};

export type RepositoryItem = {
  github_repo_id: number;
  installation_id?: number | null;
  full_name: string;
  hook_uuid: string;
  has_webhook_secret: boolean;
  is_active: boolean;
  webhook_url: string;
  created_at: string;
  updated_at: string;
};

export type RepositoriesResponse = {
  repositories: RepositoryItem[];
  github_app_slug: string;
  install_url: string;
};

export type NotificationChannelItem = {
  id: string;
  name: string;
  channel_type: string;
  webhook_url: string;
  has_secret: boolean;
  key_version: number;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
};

export type NotificationChannelsResponse = {
  channels: NotificationChannelItem[];
};

export type ConfigAuditLogItem = {
  id: string;
  actor_id?: string | null;
  entity_type: string;
  entity_id: string;
  action: string;
  old_value: unknown;
  new_value: unknown;
  created_at: string;
};

export type ConfigAuditLogsResponse = {
  audit_logs: ConfigAuditLogItem[];
};

export type UpsertPolicyResponse = {
  policy: RepoPolicy;
};

export type CreateSubmissionInput = {
  client_name: string;
  client_email: string;
  service_package: string;
  project_goal: string;
  desired_timeline: string;
  assets_provided: string;
};

export type CreateSubmissionResponse = {
  submission: Submission;
};

export type SubmissionsResponse = {
  submissions: Submission[];
};

export type SubmissionFileItem = {
  id: string;
  submission_id: string;
  path: string;
  previous_path: string;
  status: "added" | "modified" | "deleted" | "renamed" | "copied" | string;
  additions: number;
  deletions: number;
  patch: string;
  truncated_reason: string;
  is_sensitive: boolean;
  created_at: string;
};

export type SubmissionFilesResponse = {
  files: SubmissionFileItem[];
};

export type UpdateSubmissionStatusResponse = {
  submission: Submission;
};
