package services

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

// DefaultWebhookAllowedHosts 默认允许的第三方通知 Webhook 域名白名单。
var DefaultWebhookAllowedHosts = []string{
	"open.feishu.cn",
	"open.larksuite.com",
	"oapi.dingtalk.com",
	"hooks.slack.com",
}

// ValidateWebhookURL 校验外部 Webhook 地址是否符合安全规范（仅 HTTPS + 白名单域名）。
func ValidateWebhookURL(rawURL string, allowedHosts []string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New("webhook url is required")
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid webhook url: %w", err)
	}

	// TODO 1: 校验 u.Scheme 必须等于 "https"，且 u.Hostname() 不为空（忽略大小写，统一转 strings.ToLower）
	hostname := strings.ToLower(u.Hostname())
	if strings.ToLower(u.Scheme) != "https" || hostname == "" {
		return nil, errors.New("webhook url must use https with a valid host")
	}
	// TODO 2: 如果 len(allowedHosts) > 0，校验 hostname 是否在 allowedHosts 中（可用 slices.Contains）
	// 若不在白名单内，返回明确错误
	if len(allowedHosts) > 0 && !slices.Contains(allowedHosts, hostname) {
		return nil, fmt.Errorf("webhook host %q is not in allowlist", hostname)
	}
	return u, nil
}

// isBlockedAddr 判断解析出的真实 IP 是否属于回环、私有内网、链路本地（云 Metadata）或保留地址。
func isBlockedAddr(addr netip.Addr) bool {
	// 兼容 IPv4-mapped IPv6（如 ::ffff:127.0.0.1），先 Unmap 成纯 IPv4 再判断
	addr = addr.Unmap()

	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified()
}

// NewSafeHTTPClient 创建一个防 SSRF 的 HTTP 客户端：
// 1. 底层 TCP 建连前拦截所有内网/保留 IP（防 DNS Rebinding）
// 2. 禁止自动跟随 HTTP 重定向（防 302 跳转到内网）
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {

			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("split host port: %w", err)
			}
			addr, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("parse target ip: %w", err)
			}
			if isBlockedAddr(addr) {
				return fmt.Errorf("blocked ssrf target ip: %s", addr.String())
			}
			return nil
		},
	}

	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
