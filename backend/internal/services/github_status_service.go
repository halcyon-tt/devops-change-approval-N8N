package services

import (
	"backend/internal/config"
	"backend/internal/repositories"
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
	appService *GitHubAppService
	repoRepo   *repositories.RepositoryRepository
	baseURL    string
	httpClient *http.Client
}

func NewGitHubStatusService(cfg config.Config, opts ...func(*GitHubStatusService)) *GitHubStatusService {
	svc := &GitHubStatusService{
		token:   strings.TrimSpace(cfg.GitHubStatusToken),
		baseURL: "https://api.github.com",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc
}

func WithGitHubApp(appSvc *GitHubAppService, repoRepo *repositories.RepositoryRepository) func(*GitHubStatusService) {
	return func(s *GitHubStatusService) {
		s.appService = appSvc
		s.repoRepo = repoRepo
	}
}

func (s *GitHubStatusService) IsEnabled() bool {
	return s.token != "" || s.appService != nil
}

// resolveToken 优先通过仓库绑定的 GitHub App Installation ID 换取短期 Token，回退到全局 PAT。
func (s *GitHubStatusService) resolveToken(ctx context.Context, repoName string) (string, error) {
	if s.appService != nil && s.repoRepo != nil && strings.TrimSpace(repoName) != "" {
		repo, err := s.repoRepo.FindByFullName(ctx, repoName)
		if err == nil && repo != nil && repo.InstallationID != nil && *repo.InstallationID > 0 {
			tok, err := s.appService.GetInstallationToken(ctx, *repo.InstallationID)
			if err != nil {
				return "", fmt.Errorf("get installation token for %s: %w", repoName, err)
			}
			return tok, nil
		}
	}
	return s.token, nil
}

// SetCommitStatus 回写 GitHub Commit Status（pending / success / failure），配合分支保护可阻塞 PR 合并。
func (s *GitHubStatusService) SetCommitStatus(ctx context.Context, repoName, commitSHA, state, description, targetURL string) error {
	if strings.TrimSpace(repoName) == "" || strings.TrimSpace(commitSHA) == "" {
		return nil
	}
	tok, err := s.resolveToken(ctx, repoName)
	if err != nil {
		return err
	}
	if tok == "" {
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
	return s.doGitHub(ctx, tok, http.MethodPost, endpoint, payload)
}

// CreatePRComment 在关联的 PR 下发布审核意见或打回原因。
func (s *GitHubStatusService) CreatePRComment(ctx context.Context, repoName string, prNumber int, body string) error {
	if strings.TrimSpace(repoName) == "" || prNumber <= 0 || strings.TrimSpace(body) == "" {
		return nil
	}
	tok, err := s.resolveToken(ctx, repoName)
	if err != nil {
		return err
	}
	if tok == "" {
		return nil
	}

	endpoint := fmt.Sprintf("%s/repos/%s/issues/%d/comments", s.baseURL, strings.TrimSpace(repoName), prNumber)
	return s.doGitHub(ctx, tok, http.MethodPost, endpoint, map[string]string{"body": body})
}

// MergePullRequest 自动合并低风险 PR（squash merge）。
// 若传入 expectedSHA，GitHub 服务端会校验 PR HEAD 未变更才允许合并，避免审查期间新增 Commit 的竞态风险。
func (s *GitHubStatusService) MergePullRequest(ctx context.Context, repoName string, prNumber int, commitTitle string, expectedSHA ...string) error {
	if strings.TrimSpace(repoName) == "" || prNumber <= 0 {
		return nil
	}
	tok, err := s.resolveToken(ctx, repoName)
	if err != nil {
		return err
	}
	if tok == "" {
		return nil
	}

	endpoint := fmt.Sprintf("%s/repos/%s/pulls/%d/merge", s.baseURL, strings.TrimSpace(repoName), prNumber)
	payload := map[string]string{
		"merge_method": "squash",
	}
	if strings.TrimSpace(commitTitle) != "" {
		payload["commit_title"] = strings.TrimSpace(commitTitle)
	}
	if len(expectedSHA) > 0 && strings.TrimSpace(expectedSHA[0]) != "" {
		payload["sha"] = strings.TrimSpace(expectedSHA[0])
	}
	return s.doGitHub(ctx, tok, http.MethodPut, endpoint, payload)
}

func (s *GitHubStatusService) doGitHub(ctx context.Context, token, method, url string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal github payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("build github request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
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
