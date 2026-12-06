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
}

type FeishuCardInput struct {
	Title      string
	Template   string
	RepoName   string
	BranchName string
	Author     string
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
	}
}

func (s *FeishuService) SendChangeCard(ctx context.Context, input FeishuCardInput) error {
	if s.webhookURL == "" {
		return nil
	}
	mdContent := fmt.Sprintf(
		"**仓库**：%s\n**分支**：`%s`\n**提交人**：@%s\n**风险等级**：%s　|　**状态**：%s\n\n**AI 摘要 / 意见**：\n%s",
		valueOrDash(input.RepoName),
		valueOrDash(input.BranchName),
		valueOrDash(input.Author),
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
	if s.secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sign, err := genFeishuSign(s.secret, ts)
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("create feishu request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call feishu webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("feishu returned %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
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
