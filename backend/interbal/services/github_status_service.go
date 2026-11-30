package services

import (
	"backend/interbal/config"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const commitStatusContext = "Auto-PR Gate"

type GitHubStatusService struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

func NewGitHubStatusService(cfg config.Config) *GitHubStatusService {
	return &GitHubStatusService{
		token:   strings.TrimSpace(cfg.GitHubStatusToken),
		baseURL: "https://api.github.com",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (s *GitHubStatusService) IsEnabled() bool {
	return s.token != ""
}

// SetCommitStatus 回写 GitHub Commit Status（pending / success / failure），配合分支保护可阻塞 PR 合并。
func (s *GitHubStatusService) SetCommitStatus(ctx context.Context, repoName, commitSHA, state, description, targetURL string) error {
	if s.token == "" || strings.TrimSpace(repoName) == "" || strings.TrimSpace(commitSHA) == "" {
		return nil
	}

	if len(description) > 140 {
		description = description[:137] + "..."
	}

	payload := map[string]string{
		"state":       state,
		"context":     commitStatusContext,
		"description": description,
	}
	if strings.TrimSpace(targetURL) != "" {
		payload["target_url"] = targetURL
	}

	endpoint := fmt.Sprintf("%s/repos/%s/statuses/%s", s.baseURL, strings.TrimSpace(repoName), strings.TrimSpace(commitSHA))
	return s.postGitHub(ctx, endpoint, payload)
}

// CreatePRComment 在关联的 PR 下发布审核意见或打回原因。
func (s *GitHubStatusService) CreatePRComment(ctx context.Context, repoName string, prNumber int, body string) error {
	if s.token == "" || strings.TrimSpace(repoName) == "" || prNumber <= 0 || strings.TrimSpace(body) == "" {
		return nil
	}

	endpoint := fmt.Sprintf("%s/repos/%s/issues/%d/comments", s.baseURL, strings.TrimSpace(repoName), prNumber)
	return s.postGitHub(ctx, endpoint, map[string]string{"body": body})
}

// MergePullRequest 自动合并低风险 PR（squash merge）。
func (s *GitHubStatusService) MergePullRequest(ctx context.Context, repoName string, prNumber int, commitTitle string) error {
	if s.token == "" || strings.TrimSpace(repoName) == "" || prNumber <= 0 {
		return nil
	}

	endpoint := fmt.Sprintf("%s/repos/%s/pulls/%d/merge", s.baseURL, strings.TrimSpace(repoName), prNumber)
	payload := map[string]string{
		"merge_method": "squash",
	}
	if strings.TrimSpace(commitTitle) != "" {
		payload["commit_title"] = strings.TrimSpace(commitTitle)
	}
	return s.doGitHub(ctx, http.MethodPut, endpoint, payload)
}

func (s *GitHubStatusService) postGitHub(ctx context.Context, url string, payload any) error {
	return s.doGitHub(ctx, http.MethodPost, url, payload)
}

func (s *GitHubStatusService) doGitHub(ctx context.Context, method, url string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal github payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("build github request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "auto-pr-gate")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call github api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("github api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return nil
}
