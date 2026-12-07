package services

import (
	"strings"
	"testing"
)

func TestFilterAndNormalizeFiles(t *testing.T) {
	hugePatch := strings.Repeat("+line\n", 4000) // > 16KB
	raw := []GitHubAPIFile{
		{
			Filename:  "package-lock.json",
			Status:    "modified",
			Additions: 5000,
			Deletions: 3000,
			Patch:     "+lockfile noise",
		},
		{
			Filename:         "backend/internal/auth/jwt_new.go",
			PreviousFilename: "backend/internal/auth/jwt.go",
			Status:           "renamed",
			Additions:        12,
			Deletions:        4,
			Patch:            "@@ -1,4 +1,12 @@\n+func Verify() {}",
		},
		{
			Filename:  "frontend/src/generated/huge.ts",
			Status:    "added",
			Additions: 4000,
			Patch:     hugePatch,
		},
	}

	got := FilterAndNormalizeFiles(raw, []string{"auth/", "migrations/"})
	if len(got) != 3 {
		t.Fatalf("expected 3 files, got %d", len(got))
	}

	// 1. lockfile 必须剥离 patch
	if got[0].Patch != "" || got[0].TruncatedReason != "ignored_lock_or_generated" {
		t.Fatalf("expected lockfile patch stripped, got patch=%q reason=%q", got[0].Patch, got[0].TruncatedReason)
	}

	// 2. renamed + sensitive 标记保留
	if got[1].Status != "renamed" || got[1].PreviousPath != "backend/internal/auth/jwt.go" || !got[1].IsSensitive {
		t.Fatalf("expected renamed sensitive file preserved, got %+v", got[1])
	}

	// 3. 超大 patch 必须截断
	if got[2].TruncatedReason != "patch_too_large" || !strings.HasSuffix(got[2].Patch, "... [truncated]") {
		t.Fatalf("expected oversized patch truncated, got reason=%q len=%d", got[2].TruncatedReason, len(got[2].Patch))
	}
}
