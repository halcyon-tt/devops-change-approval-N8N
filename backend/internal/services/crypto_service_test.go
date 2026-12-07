package services

import (
	"strings"
	"testing"
)

func TestCryptoService_EncryptDecrypt(t *testing.T) {
	svc := NewCryptoService("my-super-secret-master-key")
	if svc == nil {
		t.Fatal("expected non-nil crypto service")
	}

	plaintext := "feishu-webhook-secret-123456"
	c1, err := svc.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt c1 failed: %v", err)
	}
	c2, err := svc.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt c2 failed: %v", err)
	}

	if !strings.HasPrefix(c1, "v1:") {
		t.Fatalf("expected v1: prefix, got %q", c1)
	}
	if c1 == c2 {
		t.Fatalf("expected random nonce to produce distinct ciphertexts, both were %q", c1)
	}

	got1, err := svc.Decrypt(c1)
	if err != nil || got1 != plaintext {
		t.Fatalf("Decrypt c1 got (%q, %v), want (%q, nil)", got1, err, plaintext)
	}
	got2, err := svc.Decrypt(c2)
	if err != nil || got2 != plaintext {
		t.Fatalf("Decrypt c2 got (%q, %v), want (%q, nil)", got2, err, plaintext)
	}
}

func TestCryptoService_TamperAndKeyMismatch(t *testing.T) {
	svc := NewCryptoService("key-one")
	other := NewCryptoService("key-two")

	cipherText, err := svc.Encrypt("top-secret-token")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// 错误密钥必须解密失败
	if _, err := other.Decrypt(cipherText); err == nil {
		t.Fatal("expected error when decrypting with wrong key")
	}

	// 篡改密文末尾字符必须触发 GCM 认证失败
	tampered := cipherText[:len(cipherText)-1] + "A"
	if tampered == cipherText {
		tampered = cipherText[:len(cipherText)-1] + "B"
	}
	if _, err := svc.Decrypt(tampered); err == nil {
		t.Fatal("expected error when decrypting tampered ciphertext")
	}

	// 错误版本前缀必须拒绝
	if _, err := svc.Decrypt("v2:AAAA"); err == nil {
		t.Fatal("expected error for unsupported key version")
	}

	// 空值直接透传
	if out, err := svc.Encrypt(""); err != nil || out != "" {
		t.Fatalf("expected empty encrypt to return empty, got (%q, %v)", out, err)
	}
	if out, err := svc.Decrypt(""); err != nil || out != "" {
		t.Fatalf("expected empty decrypt to return empty, got (%q, %v)", out, err)
	}
}

func TestCryptoService_NilGuard(t *testing.T) {
	var nilSvc *CryptoService
	if NewCryptoService("   ") != nil {
		t.Fatal("expected nil for blank master key")
	}
	if _, err := nilSvc.Encrypt("abc"); err == nil {
		t.Fatal("expected error on nil Encrypt")
	}
	if _, err := nilSvc.Decrypt("v1:abc"); err == nil {
		t.Fatal("expected error on nil Decrypt")
	}
}
