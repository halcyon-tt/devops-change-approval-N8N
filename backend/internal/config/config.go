package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                string
	Port                  string
	FrontendURL           string
	AppBaseURL            string
	DatabaseURL           string
	JWTSecret             string
	JWTExpiresInHours     int
	AuthCookieName        string
	GitHubClientID        string
	GitHubClientSecret    string
	GitHubRedirectURL     string
	CookieDomain          string
	CookieSecure          bool
	CookieSameSite        string
	N8NWebhookURL         string
	GitHubWebhookSecret   string
	N8NApprovalWebhookURL string
	GitHubStatusToken     string

	RedisAddr           string
	RedisPassword       string
	FeishuWebhookURL    string
	FeishuWebhookSecret string

	GitHubAppID             string
	GitHubAppSlug           string
	GitHubAppPrivateKey     string
	GitHubAppPrivateKeyPath string
	EncryptionMasterKey     string
}

func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		AppEnv:                getEnv("APP_ENV", "development"),
		Port:                  getEnv("PORT", "8080"),
		FrontendURL:           strings.TrimRight(getEnv("FRONTEND_URL", "http://localhost:3000"), "/"),
		AppBaseURL:            strings.TrimRight(getEnv("APP_BASE_URL", "http://localhost:8080"), "/"),
		DatabaseURL:           getEnv("DATABASE_URL", ""),
		JWTSecret:             getEnv("JWT_SECRET", ""),
		JWTExpiresInHours:     getEnvAsInt("JWT_EXPIRES_IN_HOURS", 168),
		AuthCookieName:        getEnv("AUTH_COOKIE_NAME", "n8n_saas_token"),
		GitHubClientID:        getEnv("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret:    getEnv("GITHUB_CLIENT_SECRET", ""),
		GitHubRedirectURL:     getEnv("GITHUB_REDIRECT_URL", ""),
		CookieDomain:          getEnv("COOKIE_DOMAIN", ""),
		CookieSecure:          getEnvAsBool("COOKIE_SECURE", false),
		CookieSameSite:        strings.ToLower(getEnv("COOKIE_SAME_SITE", "lax")),
		N8NWebhookURL:         getEnv("N8N_WEBHOOK_URL", ""),
		GitHubWebhookSecret:   getEnv("GITHUB_WEBHOOK_SECRET", ""),
		N8NApprovalWebhookURL: getEnv("N8N_APPROVAL_WEBHOOK_URL", ""),
		GitHubStatusToken:     getEnv("GITHUB_STATUS_TOKEN", ""),

		RedisAddr:           getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:       getEnv("REDIS_PASSWORD", ""),
		FeishuWebhookURL:    getEnv("FEISHU_WEBHOOK_URL", ""),
		FeishuWebhookSecret: getEnv("FEISHU_WEBHOOK_SECRET", ""),

		GitHubAppID:             getEnv("GITHUB_APP_ID", ""),
		GitHubAppSlug:           getEnv("GITHUB_APP_SLUG", ""),
		GitHubAppPrivateKey:     strings.ReplaceAll(getEnv("GITHUB_APP_PRIVATE_KEY", ""), `\n`, "\n"),
		GitHubAppPrivateKeyPath: getEnv("GITHUB_APP_PRIVATE_KEY_PATH", ""),
		EncryptionMasterKey:     getEnv("ENCRYPTION_MASTER_KEY", ""),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("db url is required")
	}

	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("jwt secret is required")
	}
	if cfg.GitHubRedirectURL == "" {
		cfg.GitHubRedirectURL = cfg.AppBaseURL + "/auth/github/callback"
	}

	// GitHub OAuth 是可选能力：以 CLIENT_ID / CLIENT_SECRET 是否配置为准。
	// 未配置时不阻断启动（例如只执行 migrate、或用其他登录方式）。
	githubOAuthEnabled := cfg.GitHubClientID != "" || cfg.GitHubClientSecret != ""
	if githubOAuthEnabled {
		if cfg.GitHubClientID == "" {
			return Config{}, fmt.Errorf("github client id is required when github oauth is enabled")
		}
		if cfg.GitHubClientSecret == "" {
			return Config{}, fmt.Errorf("github client secret is required when github oauth is enabled")
		}
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func getEnvAsInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvAsBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
