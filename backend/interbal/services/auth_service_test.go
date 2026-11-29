package services

import (
	"backend/interbal/config"
	"net/url"
	"testing"
)

func TestBuildGitHubAuthURL(t *testing.T) {
	service := NewAuthService(config.Config{
		GitHubClientID:     "client-id",
		GitHubClientSecret: "client-secret",
		GitHubRedirectURL:  "http://localhost:8080/auth/github/callback",
		AuthCookieName:     "test-token",
	})

	authURL, err := url.Parse(service.BuildGitHubAuthURL("state-value"))
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	if authURL.Host != "github.com" {
		t.Fatalf("unexpected auth host: %s", authURL.Host)
	}

	query := authURL.Query()
	if query.Get("client_id") != "client-id" {
		t.Fatalf("unexpected client_id: %s", query.Get("client_id"))
	}
	if query.Get("state") != "state-value" {
		t.Fatalf("unexpected state: %s", query.Get("state"))
	}
	if query.Get("redirect_uri") != "http://localhost:8080/auth/github/callback" {
		t.Fatalf("unexpected redirect_uri: %s", query.Get("redirect_uri"))
	}
	if query.Get("scope") != "read:user user:email" {
		t.Fatalf("unexpected scope: %s", query.Get("scope"))
	}
}

func TestPreferredGitHubEmail(t *testing.T) {
	emails := []GitHubEmail{
		{Email: "unverified@example.com", Primary: true, Verified: false},
		{Email: "secondary@example.com", Verified: true},
		{Email: "Primary@Example.com", Primary: true, Verified: true},
	}

	if got := preferredGitHubEmail(emails); got != "primary@example.com" {
		t.Fatalf("unexpected email: %s", got)
	}
}
