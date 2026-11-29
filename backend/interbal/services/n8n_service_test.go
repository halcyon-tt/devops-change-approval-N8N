// backend/interbal/services/n8n_service_test.go
package services

import (
	"backend/interbal/config"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestN8NService_CheckReadiness(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		respBody   string
		wantErr    bool
		wantRisk   string
	}{
		{
			name:       "success low risk",
			statusCode: http.StatusOK,
			respBody:   `{"readiness_status":"ready","risk_level":"low","missing_items":[],"ai_summary":"ok","recommended_next_action":"merge"}`,
			wantErr:    false,
			wantRisk:   "low",
		},
		{
			name:       "n8n 502 error",
			statusCode: http.StatusBadGateway,
			respBody:   `upstream error`,
			wantErr:    true,
		},
		{
			name:       "invalid json",
			statusCode: http.StatusOK,
			respBody:   `{bad json`,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.respBody))
			}))
			defer srv.Close()

			svc := NewN8NService(config.Config{N8NWebhookURL: srv.URL})
			res, err := svc.CheckReadiness(context.Background(), N8NReadinessInput{RepoName: "demo/repo"})

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && res.RiskLevel != tt.wantRisk {
				t.Fatalf("risk = %s, want %s", res.RiskLevel, tt.wantRisk)
			}
		})
	}
}
