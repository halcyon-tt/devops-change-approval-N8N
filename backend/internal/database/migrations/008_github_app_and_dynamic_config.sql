-- 008: GitHub App 安装实例、不可变仓库主键、动态通知渠道与策略关联

CREATE TABLE IF NOT EXISTS github_installations (
  installation_id BIGINT PRIMARY KEY,
  account_login TEXT NOT NULL,
  account_type TEXT NOT NULL DEFAULT 'User',
  installed_by_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
  suspended_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS repositories (
  github_repo_id BIGINT PRIMARY KEY,
  installation_id BIGINT NULL REFERENCES github_installations(installation_id) ON DELETE SET NULL,
  full_name TEXT NOT NULL,
  hook_uuid UUID NOT NULL DEFAULT gen_random_uuid(),
  webhook_secret_enc TEXT NOT NULL DEFAULT '',
  is_active BOOLEAN NOT NULL DEFAULT true,
  created_by_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now(),
  UNIQUE (hook_uuid)
);

CREATE INDEX IF NOT EXISTS idx_repositories_full_name ON repositories(full_name);
CREATE INDEX IF NOT EXISTS idx_repositories_installation_id ON repositories(installation_id);

CREATE TABLE IF NOT EXISTS notification_channels (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  channel_type TEXT NOT NULL DEFAULT 'feishu',
  webhook_url TEXT NOT NULL,
  secret_enc TEXT NOT NULL DEFAULT '',
  key_version INTEGER NOT NULL DEFAULT 1,
  is_enabled BOOLEAN NOT NULL DEFAULT true,
  created_by_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMP NOT NULL DEFAULT now(),
  updated_at TIMESTAMP NOT NULL DEFAULT now()
);

ALTER TABLE repo_policies
  ADD COLUMN IF NOT EXISTS github_repo_id BIGINT NULL REFERENCES repositories(github_repo_id) ON DELETE CASCADE,
  ADD COLUMN IF NOT EXISTS notification_channel_id UUID NULL REFERENCES notification_channels(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS reviewers JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE UNIQUE INDEX IF NOT EXISTS idx_repo_policies_github_repo_id
  ON repo_policies(github_repo_id)
  WHERE github_repo_id IS NOT NULL;

ALTER TABLE submissions
  ADD COLUMN IF NOT EXISTS github_repo_id BIGINT NULL;

CREATE TABLE IF NOT EXISTS config_audit_logs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  action TEXT NOT NULL,
  old_value JSONB NOT NULL DEFAULT '{}'::jsonb,
  new_value JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMP NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_config_audit_logs_entity ON config_audit_logs(entity_type, entity_id, created_at DESC);
