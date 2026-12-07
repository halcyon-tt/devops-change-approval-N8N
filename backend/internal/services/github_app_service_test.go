package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func generateTestRSAPEM(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	block := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	}
	return priv, string(pem.EncodeToMemory(block))
}

func TestGitHubAppService_GenerateAppJWT(t *testing.T) {
	priv, pemStr := generateTestRSAPEM(t)
	svc, err := NewGitHubAppService("123456", pemStr, nil)
	if err != nil {
		t.Fatalf("NewGitHubAppService failed: %v", err)
	}

	tokenStr, err := svc.GenerateAppJWT()
	if err != nil {
		t.Fatalf("GenerateAppJWT failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &jwt.RegisteredClaims{}, func(token *jwt.Token) (any, error) {
		return &priv.PublicKey, nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("expected valid JWT, got err=%v", err)
	}

	claims := parsed.Claims.(*jwt.RegisteredClaims)
	if claims.Issuer != "123456" {
		t.Fatalf("expected iss=123456, got %q", claims.Issuer)
	}
	if claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 10*time.Minute {
		t.Fatalf("expected 10m span between iat(-60s) and exp(+9m), got %v", claims.ExpiresAt.Sub(claims.IssuedAt.Time))
	}
}

func TestGitHubAppService_SingleflightPreventsStampede(t *testing.T) {
	_, pemStr := generateTestRSAPEM(t)

	var apiCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/installations/999/access_tokens" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		apiCalls.Add(1)
		time.Sleep(40 * time.Millisecond) // 模拟网络耗时，放大并发重叠窗口
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":      "ghs_test_installation_token",
			"expires_at": "2099-01-01T00:00:00Z",
		})
	}))
	defer srv.Close()

	svc, err := NewGitHubAppService("123456", pemStr, nil)
	if err != nil {
		t.Fatalf("NewGitHubAppService failed: %v", err)
	}
	svc.apiBaseURL = srv.URL

	const workers = 20
	var wg sync.WaitGroup
	wg.Add(workers)
	results := make([]string, workers)
	errs := make([]error, workers)

	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			tok, e := svc.GetInstallationToken(context.Background(), 999)
			results[idx] = tok
			errs[idx] = e
		}(i)
	}
	wg.Wait()

	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d failed: %v", i, errs[i])
		}
		if results[i] != "ghs_test_installation_token" {
			t.Fatalf("worker %d got unexpected token %q", i, results[i])
		}
	}

	if got := apiCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 20 calls into 1 API request, got %d", got)
	}
}
