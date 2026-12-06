package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func signPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyGitHubSignature(t *testing.T) {
	secret := "super-secret-key"
	body := []byte(`{"ref":"refs/heads/main","after":"abc123"}`)
	validSig := signPayload(secret, body)

	tests := []struct {
		name   string
		secret string
		body   []byte
		sig    string
		want   bool
	}{
		{
			name:   "valid signature",
			secret: secret,
			body:   body,
			sig:    validSig,
			want:   true,
		},
		{
			name:   "tampered body",
			secret: secret,
			body:   []byte(`{"ref":"refs/heads/evil"}`),
			sig:    validSig,
			want:   false,
		},
		{
			name:   "wrong secret",
			secret: "wrong-secret",
			body:   body,
			sig:    validSig,
			want:   false,
		},
		{
			name:   "missing sha256 prefix",
			secret: secret,
			body:   body,
			sig:    validSig[len("sha256="):],
			want:   false,
		},
		{
			name:   "empty secret",
			secret: "",
			body:   body,
			sig:    validSig,
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := verifyGitHubSignature(tt.secret, tt.body, tt.sig); got != tt.want {
				t.Fatalf("verifyGitHubSignature() = %v, want %v", got, tt.want)
			}
		})
	}
}
