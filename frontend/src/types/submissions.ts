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
  auto_approve_low_risk: boolean;
  auto_merge_low_risk: boolean;
  require_tests: boolean;
  sensitive_paths: string[];
  custom_rules: string;
  freeze_friday_evening: boolean;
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

export type UpdateSubmissionStatusResponse = {
  submission: Submission;
};
