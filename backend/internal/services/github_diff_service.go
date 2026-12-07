package services

import (
	"backend/internal/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
)

// LookupRepository 支持输入 "owner/repo" 或完整 GitHub URL，调用 GitHub API 自动解析不可变数字 ID 和标准 full_name。
func (s *GitHubStatusService) LookupRepository(ctx context.Context, rawInput string) (int64, string, error) {
	normalized := normalizeRepoFullName(rawInput)
	if normalized == "" {
		return 0, "", errors.New("invalid repository format, expected owner/repo or GitHub URL")
	}

	endpoint := fmt.Sprintf("%s/repos/%s", s.baseURL, normalized)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, "", fmt.Errorf("build lookup repo request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "auto-pr-gate")
	if tok, tokErr := s.resolveToken(ctx, normalized); tokErr == nil && tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("lookup github repo: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, "", fmt.Errorf("read lookup repo response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return 0, "", fmt.Errorf("repository %q not found on GitHub (or private without token)", normalized)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, "", fmt.Errorf("github lookup returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, "", fmt.Errorf("decode github repo: %w", err)
	}
	if parsed.ID <= 0 || parsed.FullName == "" {
		return 0, "", errors.New("github returned invalid repository metadata")
	}
	return parsed.ID, parsed.FullName, nil
}

func normalizeRepoFullName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		if u, err := url.Parse(s); err == nil {
			s = strings.Trim(u.Path, "/")
		}
	}
	s = strings.TrimSuffix(s, ".git")
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

const maxFilePatchBytes = 16 * 1024

type GitHubAPIFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Patch            string `json:"patch"`
}

// FetchSubmissionFiles 从 GitHub API 拉取 Commit 或 PR 的文件级变更，并在入库前做降噪与大文件截断。
func (s *GitHubStatusService) FetchSubmissionFiles(
	ctx context.Context,
	repoName, commitSHA string,
	prNumber int,
	sensitivePaths []string,
) ([]models.SubmissionFile, error) {
	if strings.TrimSpace(repoName) == "" {
		return nil, nil
	}
	tok, err := s.resolveToken(ctx, repoName)
	if err != nil {
		return nil, err
	}
	if tok == "" {
		return nil, nil
	}

	var endpoint string
	isPR := prNumber > 0
	if isPR {
		endpoint = fmt.Sprintf("%s/repos/%s/pulls/%d/files?per_page=100", s.baseURL, strings.TrimSpace(repoName), prNumber)
	} else if strings.TrimSpace(commitSHA) != "" {
		endpoint = fmt.Sprintf("%s/repos/%s/commits/%s", s.baseURL, strings.TrimSpace(repoName), strings.TrimSpace(commitSHA))
	} else {
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build github files request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("User-Agent", "auto-pr-gate")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch github files: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read github files response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github files api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rawFiles []GitHubAPIFile
	if isPR {
		if err := json.Unmarshal(body, &rawFiles); err != nil {
			return nil, fmt.Errorf("decode pr files: %w", err)
		}
	} else {
		var commitResp struct {
			Files []GitHubAPIFile `json:"files"`
		}
		if err := json.Unmarshal(body, &commitResp); err != nil {
			return nil, fmt.Errorf("decode commit files: %w", err)
		}
		rawFiles = commitResp.Files
	}

	return FilterAndNormalizeFiles(rawFiles, sensitivePaths), nil
}

// FilterAndNormalizeFiles 过滤 lockfile/二进制/压缩产物，截断超大 patch，并标注敏感路径。
func FilterAndNormalizeFiles(rawFiles []GitHubAPIFile, sensitivePaths []string) []models.SubmissionFile {
	out := make([]models.SubmissionFile, 0, len(rawFiles))
	for _, f := range rawFiles {
		status := strings.ToLower(strings.TrimSpace(f.Status))
		switch status {
		case "added", "modified", "deleted", "renamed", "copied":
		default:
			status = "modified"
		}

		isSensitive := isSensitiveFilePath(f.Filename, sensitivePaths)
		patch := f.Patch
		truncatedReason := ""

		if isIgnoredLockOrAsset(f.Filename) {
			patch = ""
			truncatedReason = "ignored_lock_or_generated"
		} else if len(patch) > maxFilePatchBytes {
			patch = patch[:maxFilePatchBytes] + "\n... [truncated]"
			truncatedReason = "patch_too_large"
		} else if patch == "" {
			truncatedReason = "binary_or_empty"
		}

		out = append(out, models.SubmissionFile{
			Path:            f.Filename,
			PreviousPath:    f.PreviousFilename,
			Status:          status,
			Additions:       f.Additions,
			Deletions:       f.Deletions,
			Patch:           patch,
			TruncatedReason: truncatedReason,
			IsSensitive:     isSensitive,
		})
	}
	return out
}

func isIgnoredLockOrAsset(path string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(path)))
	switch base {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "cargo.lock", "poetry.lock", "composer.lock":
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(path))
	ignoredExts := []string{".min.js", ".min.css", ".map", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".woff", ".woff2", ".pdf", ".zip"}
	for _, ext := range ignoredExts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func isSensitiveFilePath(path string, sensitivePaths []string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), "\\", "/"))
	for _, prefix := range sensitivePaths {
		p := strings.ToLower(strings.TrimSpace(prefix))
		if p != "" && strings.Contains(normalized, p) {
			return true
		}
	}
	return false
}
