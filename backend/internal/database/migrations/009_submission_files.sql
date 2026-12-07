-- 009: 拆分 submission_files 子表（文件级 Diff 与降噪标记）及显式 source_type

CREATE TABLE IF NOT EXISTS submission_files (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  previous_path TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'modified',
  additions INTEGER NOT NULL DEFAULT 0,
  deletions INTEGER NOT NULL DEFAULT 0,
  patch TEXT NOT NULL DEFAULT '',
  truncated_reason TEXT NOT NULL DEFAULT '',
  is_sensitive BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_submission_files_sub_path
  ON submission_files(submission_id, path);

ALTER TABLE submissions
  ADD COLUMN IF NOT EXISTS source_type VARCHAR NOT NULL DEFAULT 'manual_form';

UPDATE submissions
SET source_type = 'github_webhook'
WHERE source = 'github_webhook' AND source_type = 'manual_form';
