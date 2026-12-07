package services

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestValidateWebhookURL(t *testing.T) {
	if _, err := ValidateWebhookURL("https://open.feishu.cn/open-apis/bot/v2/hook/abc", DefaultWebhookAllowedHosts); err != nil {
		t.Fatalf("expected valid feishu url, got %v", err)
	}
	if _, err := ValidateWebhookURL("http://open.feishu.cn/open-apis/bot/v2/hook/abc", DefaultWebhookAllowedHosts); err == nil {
		t.Fatal("expected error for non-https url")
	}
	if _, err := ValidateWebhookURL("https://evil.example.com/hook", DefaultWebhookAllowedHosts); err == nil {
		t.Fatal("expected error for host outside allowlist")
	}
	if _, err := ValidateWebhookURL("https://169.254.169.254/latest/meta-data/", DefaultWebhookAllowedHosts); err == nil {
		t.Fatal("expected error for metadata ip")
	}
}

func TestIsBlockedAddr(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"::1",
		"::ffff:127.0.0.1",
		"10.0.0.5",
		"172.16.10.1",
		"192.168.1.100",
		"169.254.169.254",
		"0.0.0.0",
	}
	for _, ip := range blocked {
		addr := netip.MustParseAddr(ip)
		if !isBlockedAddr(addr) {
			t.Fatalf("expected %s to be blocked", ip)
		}
	}

	allowed := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, ip := range allowed {
		addr := netip.MustParseAddr(ip)
		if isBlockedAddr(addr) {
			t.Fatalf("expected %s to be allowed", ip)
		}
	}
}

func TestNewSafeHTTPClient_BlocksLoopbackServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewSafeHTTPClient(2 * time.Second)
	_, err := client.Get(srv.URL)
	if err == nil {
		t.Fatal("expected safe http client to block loopback server")
	}
	if !strings.Contains(err.Error(), "blocked ssrf target ip") {
		t.Fatalf("expected ssrf block error, got %v", err)
	}
}
