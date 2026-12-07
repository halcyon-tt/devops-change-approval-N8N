package services

import (
	"backend/internal/config"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type FeishuService struct {
	webhookURL string
	secret     string
	httpClient *http.Client
	safeClient *http.Client
}

type FeishuCardInput struct {
	Title      string
	Template   string
	RepoName   string
	BranchName string
	Author     string
	Reviewers  []string
	RiskLevel  string
	StatusText string
	Summary    string
	ActionText string
	AdminURL   string
	GitHubURL  string
}

func NewFeishuService(cfg config.Config) *FeishuService {
	return &FeishuService{
		webhookURL: strings.TrimSpace(cfg.FeishuWebhookURL),
		secret:     strings.TrimSpace(cfg.FeishuWebhookSecret),
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
		safeClient: NewSafeHTTPClient(8 * time.Second),
	}
}

func (s *FeishuService) SendChangeCard(ctx context.Context, input FeishuCardInput) error {
	if s.webhookURL == "" {
		return nil
	}
	return s.sendWithClient(ctx, s.httpClient, s.webhookURL, s.secret, input)
}

// SendVerifiedCardTo 校验外部动态配置的 Webhook URL（域名白名单 + 防 SSRF 客户端）后发送卡片。
func (s *FeishuService) SendVerifiedCardTo(ctx context.Context, webhookURL, secret string, input FeishuCardInput) error {
	parsed, err := ValidateWebhookURL(webhookURL, DefaultWebhookAllowedHosts)
	if err != nil {
		return err
	}
	client := s.safeClient
	if client == nil {
		client = NewSafeHTTPClient(8 * time.Second)
	}
	return s.sendWithClient(ctx, client, parsed.String(), strings.TrimSpace(secret), input)
}

func (s *FeishuService) sendWithClient(ctx context.Context, client *http.Client, targetURL, secret string, input FeishuCardInput) error {
	if strings.TrimSpace(targetURL) == "" {
		return nil
	}

	reviewersLine := ""
	if len(input.Reviewers) > 0 {
		mentions := make([]string, 0, len(input.Reviewers))
		for _, r := range input.Reviewers {
			if trimmed := strings.TrimSpace(r); trimmed != "" {
				mentions = append(mentions, "@"+trimmed)
			}
		}
		if len(mentions) > 0 {
			reviewersLine = "\n**指定审查人**：" + strings.Join(mentions, " ")
		}
	}

	mdContent := fmt.Sprintf(
		"**仓库**：%s\n**分支**：`%s`\n**提交人**：@%s%s\n**风险等级**：%s　|　**状态**：%s\n\n**AI 摘要 / 意见**：\n%s",
		valueOrDash(input.RepoName),
		valueOrDash(input.BranchName),
		valueOrDash(input.Author),
		reviewersLine,
		valueOrDash(input.RiskLevel),
		valueOrDash(input.StatusText),
		valueOrDash(input.Summary),
	)
	if strings.TrimSpace(input.ActionText) != "" {
		mdContent += "\n\n**建议下一步**：" + input.ActionText
	}

	actions := make([]map[string]any, 0, 2)
	if strings.TrimSpace(input.AdminURL) != "" {
		actions = append(actions, map[string]any{
			"tag":  "button",
			"type": "primary",
			"text": map[string]string{"tag": "plain_text", "content": "前往 Auto-PR 审批"},
			"url":  input.AdminURL,
		})
	}
	if strings.TrimSpace(input.GitHubURL) != "" {
		actions = append(actions, map[string]any{
			"tag":  "button",
			"type": "default",
			"text": map[string]string{"tag": "plain_text", "content": "查看 GitHub"},
			"url":  input.GitHubURL,
		})
	}

	elements := []any{
		map[string]any{
			"tag":     "markdown",
			"content": mdContent,
		},
	}
	if len(actions) > 0 {
		elements = append(elements, map[string]any{
			"tag":     "action",
			"actions": actions,
		})
	}

	template := input.Template
	if template == "" {
		template = "blue"
	}

	bodyMap := map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"header": map[string]any{
				"template": template,
				"title": map[string]string{
					"tag":     "plain_text",
					"content": input.Title,
				},
			},
			"elements": elements,
		},
	}

	// 如果在飞书机器人安全设置中开启了“签名校验”，则附带 timestamp 和 sign
	if secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sign, err := genFeishuSign(secret, ts)
		if err != nil {
			return err
		}
		bodyMap["timestamp"] = ts
		bodyMap["sign"] = sign
	}

	raw, err := json.Marshal(bodyMap)
	if err != nil {
		return fmt.Errorf("marshal feishu card: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("create feishu request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call feishu webhook: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("feishu returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	// 飞书 Webhook 在签名失败、关键词不匹配或限流时 HTTP 状态码仍为 200，需要校验 JSON 中的 code / StatusCode
	if len(respBody) > 0 {
		var feishuResp struct {
			Code          int    `json:"code"`
			Msg           string `json:"msg"`
			StatusCode    int    `json:"StatusCode"`
			StatusMessage string `json:"StatusMessage"`
		}
		if json.Unmarshal(respBody, &feishuResp) == nil {
			if feishuResp.Code != 0 {
				return fmt.Errorf("feishu api error (code=%d): %s", feishuResp.Code, feishuResp.Msg)
			}
			if feishuResp.StatusCode != 0 {
				return fmt.Errorf("feishu api error (code=%d): %s", feishuResp.StatusCode, feishuResp.StatusMessage)
			}
		}
	}
	return nil
}

func genFeishuSign(secret string, timestamp string) (string, error) {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := mac.Write([]byte{}); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func valueOrDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}
