ALTER TABLE users
  ADD COLUMN IF NOT EXISTS github_id BIGINT UNIQUE,
  ADD COLUMN IF NOT EXISTS github_username VARCHAR UNIQUE;

ALTER TABLE submissions DROP CONSTRAINT IF EXISTS submissions_readiness_status_check;
ALTER TABLE submissions
  ADD CONSTRAINT submissions_readiness_status_check
  CHECK (readiness_status IN('analyzing', 'ready', 'missing_info', 'failed'));

ALTER TABLE submissions DROP CONSTRAINT IF EXISTS submissions_admin_status_check;
ALTER TABLE submissions
    ADD CONSTRAINT submissions_admin_status_check
    CHECK (admin_status IN ('pending', 'approved', 'auto_approved', 'rejected'));

    -- 3. 新增 Git 变更与风险评估字段
ALTER TABLE submissions
      ADD COLUMN IF NOT EXISTS source VARCHAR NOT NULL DEFAULT 'manual', -- 'manual' | 'github_webhook'
      ADD COLUMN IF NOT EXISTS repo_name VARCHAR DEFAULT '',
      ADD COLUMN IF NOT EXISTS branch_name VARCHAR DEFAULT '',
      ADD COLUMN IF NOT EXISTS commit_sha VARCHAR DEFAULT '',
      ADD COLUMN IF NOT EXISTS pr_number INT DEFAULT 0,
      ADD COLUMN IF NOT EXISTS pr_url VARCHAR DEFAULT '',
      ADD COLUMN IF NOT EXISTS changed_files TEXT[] NOT NULL DEFAULT '{}',
      ADD COLUMN IF NOT EXISTS risk_level VARCHAR NOT NULL DEFAULT 'medium'
        CHECK (risk_level IN ('low', 'medium', 'high')),
      ADD COLUMN IF NOT EXISTS delivery_id VARCHAR DEFAULT '';

 -- 4. 幂等索引：防止 GitHub Webhook 超时重试导致同一 commit/PR 重复建单
CREATE UNIQUE INDEX IF NOT EXISTS idx_submissions_github_dedup
    ON submissions (repo_name, commit_sha)
    WHERE source = 'github_webhook' AND commit_sha <> '';

CREATE TABLE IF NOT EXISTS n8n_jobs (
      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
      job_type VARCHAR NOT NULL, -- 'compliance_check' | 'post_approval_notify'
      status VARCHAR NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'succeeded', 'failed')),
      attempts INT NOT NULL DEFAULT 0,
      max_attempts INT NOT NULL DEFAULT 3,
      last_error TEXT DEFAULT '',
      next_run_at TIMESTAMP NOT NULL DEFAULT NOW(),
      created_at TIMESTAMP NOT NULL DEFAULT NOW(),
      updated_at TIMESTAMP NOT NULL DEFAULT NOW()
    );

CREATE INDEX IF NOT EXISTS idx_n8n_jobs_poll
      ON n8n_jobs (status, next_run_at)
      WHERE status = 'pending';


CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL, -- NULL 表示系统自动执行
    action VARCHAR NOT NULL, -- 'webhook_received' | 'ai_checked' | 'auto_approved' | 'admin_approved' | 'admin_rejected'
    detail JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);
