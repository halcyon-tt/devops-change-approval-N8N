package services

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	defaultGitHubAPIBase  = "https://api.github.com"
	installTokenCacheTTL  = 50 * time.Minute
	installTokenKeyPrefix = "gh:install_token:"
)

// GitHubAppService 负责签发 GitHub App RS256 JWT，并基于 Redis + singleflight 缓存短期 Installation Token。
type GitHubAppService struct {
	appID      string
	privateKey *rsa.PrivateKey
	redis      *redis.Client
	httpClient *http.Client
	apiBaseURL string
	sf         singleflight.Group
}

// NewGitHubAppService 解析 PEM 私钥并初始化 GitHubAppService。
func NewGitHubAppService(appID, privateKeyPEM string, rdb *redis.Client) (*GitHubAppService, error) {
	appID = strings.TrimSpace(appID)
	privateKeyPEM = strings.TrimSpace(privateKeyPEM)
	if appID == "" || privateKeyPEM == "" {
		return nil, errors.New("github app id and private key are required")
	}

	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(privateKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse github app private key: %w", err)
	}

	return &GitHubAppService{
		appID:      appID,
		privateKey: key,
		redis:      rdb,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		apiBaseURL: defaultGitHubAPIBase,
	}, nil
}

// GenerateAppJWT 使用 RS256 签发用于向 GitHub 换取 Installation Token 的短期 JWT。
func (s *GitHubAppService) GenerateAppJWT() (string, error) {
	if s == nil || s.privateKey == nil {
		return "", errors.New("github app service is not configured")
	}

	now := time.Now().UTC()

	// TODO 1: 构造 jwt.RegisteredClaims：
	// - IssuedAt:  jwt.NewNumericDate(now.Add(-60 * time.Second))  (防时钟偏移)
	// - ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute))     (GitHub 规定最长 10 分钟)
	// - Issuer:    s.appID

	claims := jwt.RegisteredClaims{
		IssuedAt:  jwt.NewNumericDate(now.Add(-60 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
		Issuer:    s.appID,
	}
	// TODO 2: 使用 jwt.NewWithClaims(jwt.SigningMethodRS256, claims) 创建 token，
	// 再调用 token.SignedString(s.privateKey) 返回签名字符串
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	JWT, err := token.SignedString(s.privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to create JWT: %w", err)
	}
	return JWT, nil
}

// GetInstallationToken 获取指定 installationID 的短期访问令牌（优先读 Redis，未命中走 singleflight 刷新）。
func (s *GitHubAppService) GetInstallationToken(ctx context.Context, installationID int64) (string, error) {
	if s == nil {
		return "", errors.New("github app service is not configured")
	}
	if installationID <= 0 {
		return "", errors.New("invalid installation id")
	}

	cacheKey := fmt.Sprintf("%s%d", installTokenKeyPrefix, installationID)

	// TODO 3: 如果 s.redis != nil，尝试 s.redis.Get(ctx, cacheKey).Result()
	// 如果 err == nil 且 token != ""，直接 return token, nil

	if s.redis != nil {
		token, err := s.redis.Get(ctx, cacheKey).Result()
		if err == nil && token != "" {
			return token, nil
		}
	}
	// TODO 4: 使用 s.sf.Do(cacheKey, func() (any, error) { ... }) 包裹刷新逻辑：
	// 1) 为防上游 ctx 取消影响其他等待协程，用 bgCtx := context.WithoutCancel(ctx)
	// 2) 调用 s.fetchInstallationToken(bgCtx, installationID) 获取新 token
	// 3) 如果 s.redis != nil，用 s.redis.Set(bgCtx, cacheKey, token, installTokenCacheTTL) 写入缓存（忽略写入报错以免影响主流程）
	// 4) 返回 token, nil

	val, err, _ := s.sf.Do(cacheKey, func() (any, error) {
		bgCtx := context.WithoutCancel(ctx)

		token, err := s.fetchInstallationToken(bgCtx, installationID)
		if err != nil {
			return "", err
		}

		if s.redis != nil {
			_ = s.redis.Set(bgCtx, cacheKey, token, installTokenCacheTTL).Err()
		}
		return token, nil
	})

	// TODO 5: 处理 s.sf.Do 返回的 (val, err, _)，将 val 断言为 string 返回

	if err != nil {
		return "", err
	}
	token, ok := val.(string)
	if !ok {
		return "", errors.New("unexpected installation token type")
	}
	return token, nil
}

type installationTokenResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

type GitHubAppInstallationSummary struct {
	InstallationID int64
	AccountLogin   string
	AccountType    string
	Repositories   []struct {
		ID       int64
		FullName string
	}
}

// ListInstallationsAndRepos 使用 App JWT 列出所有安装实例及其已授权仓库（用于主动同步与 Webhook 丢包兜底）。
func (s *GitHubAppService) ListInstallationsAndRepos(ctx context.Context) ([]GitHubAppInstallationSummary, error) {
	if s == nil {
		return nil, errors.New("github app service is not configured")
	}
	appJWT, err := s.GenerateAppJWT()
	if err != nil {
		return nil, err
	}

	instURL := fmt.Sprintf("%s/app/installations?per_page=50", strings.TrimRight(s.apiBaseURL, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, instURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build list installations request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+appJWT)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list installations: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("read installations response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github installations api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rawInstalls []struct {
		ID      int64 `json:"id"`
		Account struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"account"`
	}
	if err := json.Unmarshal(body, &rawInstalls); err != nil {
		return nil, fmt.Errorf("decode installations: %w", err)
	}

	out := make([]GitHubAppInstallationSummary, 0, len(rawInstalls))
	for _, inst := range rawInstalls {
		if inst.ID <= 0 {
			continue
		}
		tok, tokErr := s.GetInstallationToken(ctx, inst.ID)
		if tokErr != nil {
			return nil, tokErr
		}
		reposURL := fmt.Sprintf("%s/installation/repositories?per_page=100", strings.TrimRight(s.apiBaseURL, "/"))
		rReq, err := http.NewRequestWithContext(ctx, http.MethodGet, reposURL, nil)
		if err != nil {
			return nil, err
		}
		rReq.Header.Set("Authorization", "Bearer "+tok)
		rReq.Header.Set("Accept", "application/vnd.github+json")
		rReq.Header.Set("X-GitHub-Api-Version", "2022-11-28")

		rResp, err := s.httpClient.Do(rReq)
		if err != nil {
			return nil, fmt.Errorf("list installation repos: %w", err)
		}
		rBody, readErr := io.ReadAll(io.LimitReader(rResp.Body, 2<<20))
		rResp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if rResp.StatusCode < 200 || rResp.StatusCode >= 300 {
			return nil, fmt.Errorf("github installation repos api returned %d: %s", rResp.StatusCode, strings.TrimSpace(string(rBody)))
		}

		var reposResp struct {
			Repositories []struct {
				ID       int64  `json:"id"`
				FullName string `json:"full_name"`
			} `json:"repositories"`
		}
		if err := json.Unmarshal(rBody, &reposResp); err != nil {
			return nil, fmt.Errorf("decode installation repos: %w", err)
		}

		summary := GitHubAppInstallationSummary{
			InstallationID: inst.ID,
			AccountLogin:   inst.Account.Login,
			AccountType:    inst.Account.Type,
		}
		for _, r := range reposResp.Repositories {
			if r.ID > 0 && r.FullName != "" {
				summary.Repositories = append(summary.Repositories, struct {
					ID       int64
					FullName string
				}{ID: r.ID, FullName: r.FullName})
			}
		}
		out = append(out, summary)
	}
	return out, nil
}

// fetchInstallationToken 调用 GitHub API 换取指定安装实例的 1 小时有效 Token。
func (s *GitHubAppService) fetchInstallationToken(ctx context.Context, installationID int64) (string, error) {
	appJWT, err := s.GenerateAppJWT()
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/app/installations/%d/access_tokens", strings.TrimRight(s.apiBaseURL, "/"), installationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+appJWT)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request installation token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("github token api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed installationTokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode token response: %w", err)
	}
	if strings.TrimSpace(parsed.Token) == "" {
		return "", errors.New("github returned empty installation token")
	}
	return parsed.Token, nil
}
