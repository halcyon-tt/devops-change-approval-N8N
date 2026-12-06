package services

import (
	"backend/internal/models"
	"testing"
	"time"
)

func TestEvaluateStaticGuardrails(t *testing.T) {
	policy := &models.RepoPolicy{
		SensitivePaths: []string{"migrations/", "auth/"},
	}

	t.Run("sensitive path forces high risk", func(t *testing.T) {
		res := EvaluateStaticGuardrails(policy, []string{"backend/auth/jwt.go"}, "+ return nil")
		if !res.ForceHighRisk {
			t.Fatal("expected ForceHighRisk = true")
		}
		if res.ForceMissingInfo {
			t.Fatal("expected ForceMissingInfo = false for normal sensitive path edit")
		}
	})

	t.Run("hardcoded secret forces high risk and missing info", func(t *testing.T) {
		res := EvaluateStaticGuardrails(policy, []string{"config.go"}, `+ token := "ghp_1234567890abcdefghij123456"`)
		if !res.ForceHighRisk || !res.ForceMissingInfo {
			t.Fatalf("expected both ForceHighRisk and ForceMissingInfo, got %+v", res)
		}
	})

	t.Run("destructive sql blocked", func(t *testing.T) {
		res := EvaluateStaticGuardrails(policy, []string{"008.sql"}, `+ DROP TABLE users;`)
		if !res.ForceHighRisk || !res.ForceMissingInfo {
			t.Fatalf("expected destructive SQL to be blocked, got %+v", res)
		}
	})

	t.Run("safe readme change", func(t *testing.T) {
		res := EvaluateStaticGuardrails(policy, []string{"README.md"}, "+ # Docs")
		if res.ForceHighRisk || res.ForceMissingInfo || len(res.Findings) != 0 {
			t.Fatalf("expected clean result, got %+v", res)
		}
	})
}

func TestIsInFreezeWindow(t *testing.T) {
	fridayEvening := time.Date(2026, 12, 4, 19, 0, 0, 0, time.Local) // Friday 19:00
	policy := &models.RepoPolicy{FreezeFridayEvening: true}

	if frozen, _ := IsInFreezeWindow(policy, "feat/ui", fridayEvening); !frozen {
		t.Fatal("expected feat/ui to be frozen on Friday 19:00")
	}
	if frozen, _ := IsInFreezeWindow(policy, "hotfix/urgent-bug", fridayEvening); frozen {
		t.Fatal("expected hotfix/ branch to bypass Friday evening freeze")
	}
}
