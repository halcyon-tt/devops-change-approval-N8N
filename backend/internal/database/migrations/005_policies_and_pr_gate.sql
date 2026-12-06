ALTER TABLE submissions
  ADD COLUMN IF NOT EXISTS review_comment TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS repo_policies (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  repo_name VARCHAR UNIQUE NOT NULL,
  auto_approve_low_risk BOOLEAN NOT NULL DEFAULT true,
  require_tests BOOLEAN NOT NULL DEFAULT true,
  sensitive_paths TEXT[] NOT NULL DEFAULT ARRAY['migrations/', 'auth/', 'middleware/'],
  custom_rules TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

INSERT INTO repo_policies (repo_name, auto_approve_low_risk, require_tests, sensitive_paths, custom_rules)
VALUES (
  'default',
  true,
  true,
  ARRAY['migrations/', 'auth/', 'middleware/'],
  'Commit 或 PR 说明需清晰描述改动目的；涉及数据库迁移需说明回滚方案；禁止提交硬编码密钥或 .env 文件。'
)
ON CONFLICT (repo_name) DO NOTHING;
