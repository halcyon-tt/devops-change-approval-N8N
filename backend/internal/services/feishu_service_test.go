package services

import (
	"backend/internal/config"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFeishuService_SendChangeCard(t *testing.T) {
	t.Run("success with signature", func(t *testing.T) {
		var received map[string]any

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code":0}`))
		}))
		defer srv.Close()

		svc := NewFeishuService(config.Config{
			FeishuWebhookURL:    srv.URL,
			FeishuWebhookSecret: "test-secret",
		})

		err := svc.SendChangeCard(context.Background(), FeishuCardInput{
			Title:      "Auto-PR 待人工审批提醒",
			Template:   "red",
			RepoName:   "halcyon-tt/devops-change-approval-N8N",
			BranchName: "main",
			Author:     "halcyon-tt",
			RiskLevel:  "high",
			StatusText: "missing_info",
			Summary:    "修改了数据库迁移文件",
			AdminURL:   "http://localhost:3000/admin",
		})
		if err != nil {
			t.Fatalf("SendChangeCard failed: %v", err)
		}
		if received["msg_type"] != "interactive" {
			t.Fatalf("unexpected msg_type: %v", received["msg_type"])
		}
		if received["timestamp"] == "" || received["sign"] == "" {
			t.Fatalf("expected timestamp and sign when secret is set")
		}
	})

	t.Run("skip when webhook url empty", func(t *testing.T) {
		svc := NewFeishuService(config.Config{})
		if err := svc.SendChangeCard(context.Background(), FeishuCardInput{Title: "noop"}); err != nil {
			t.Fatalf("expected nil error when webhookURL is empty, got %v", err)
		}
	})

	t.Run("non-2xx returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`bad request`))
		}))
		defer srv.Close()

		svc := NewFeishuService(config.Config{FeishuWebhookURL: srv.URL})
		if err := svc.SendChangeCard(context.Background(), FeishuCardInput{Title: "fail"}); err == nil {
			t.Fatal("expected error for non-2xx status")
		}
	})

	t.Run("200 with nonzero feishu code returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code":19021,"msg":"sign match fail"}`))
		}))
		defer srv.Close()

		svc := NewFeishuService(config.Config{FeishuWebhookURL: srv.URL})
		if err := svc.SendChangeCard(context.Background(), FeishuCardInput{Title: "fail"}); err == nil {
			t.Fatal("expected error when feishu returns nonzero code")
		}
	})
}
