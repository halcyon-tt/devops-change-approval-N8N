package services

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const currentKeyVersion = "v1"

// CryptoService 提供基于 AES-256-GCM 的对称认证加密，用于保护入库的 Webhook Secret 等敏感字段。
type CryptoService struct {
	key []byte // 固定 32 字节（AES-256）
}

// NewCryptoService 根据主密钥创建加密服务。
// 如果 masterKey 为空，返回 nil（调用方需显式处理未配置主密钥的情况）。
func NewCryptoService(masterKey string) *CryptoService {
	if strings.TrimSpace(masterKey) == "" {
		return nil
	}
	// 用 SHA-256 把任意长度的 masterKey 规整为固定 32 字节（AES-256 要求）
	sum := sha256.Sum256([]byte(masterKey))
	return &CryptoService{key: sum[:]}
}

// Encrypt 使用 AES-256-GCM 加密明文，输出格式为 "v1:<base64(nonce + ciphertext)>"
func (s *CryptoService) Encrypt(plaintext string) (string, error) {
	if s == nil {
		return "", errors.New("crypto service is not configured")
	}
	if plaintext == "" {
		return "", nil
	}

	// TODO 1: 使用 aes.NewCipher(s.key) 创建 AES 分组密码块，再用 cipher.NewGCM(block) 创建 GCM 实例

	aesSecret, err := aes.NewCipher(s.key)
	if err != nil {
		return "", fmt.Errorf("failed to create aes secret:%w", err)
	}
	gcm, err := cipher.NewGCM(aesSecret)
	if err != nil {
		return "", fmt.Errorf("failed to create gcm:%w", err)
	}
	// TODO 2: 生成随机 Nonce（长度必须等于 gcm.NonceSize()，通常为 12 字节）
	// 提示：使用 io.ReadFull(rand.Reader, nonce)

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to create nonce:%w", err)
	}
	// TODO 3: 调用 gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	// 注意第一个参数传入 nonce 作为前缀，这样输出字节切片就是 [nonce | ciphertext+tag]

	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// TODO 4: 用 base64.StdEncoding.EncodeToString 编码后，拼接 "v1:" 前缀返回

	res := currentKeyVersion + ":" + base64.StdEncoding.EncodeToString(sealed)
	return res, nil
}

// Decrypt 解密 "v1:<base64(nonce + ciphertext)>" 格式的密文
func (s *CryptoService) Decrypt(encoded string) (string, error) {
	if s == nil {
		return "", errors.New("crypto service is not configured")
	}
	if encoded == "" {
		return "", nil
	}

	// TODO 5: 检查并剥离 "v1:" 前缀（使用 strings.CutPrefix），若格式不对返回错误

	b64, ok := strings.CutPrefix(encoded, currentKeyVersion+":")
	if !ok {
		return "", errors.New("invalid ciphertext format or unsupported key version")
	}
	// TODO 6: base64.StdEncoding.DecodeString 解码出原始字节 data

	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", fmt.Errorf("decode base64 ciphertext: %w", err)
	}
	// TODO 7: 创建 block 和 gcm，校验 len(data) >= gcm.NonceSize()
	aesSecret, err := aes.NewCipher(s.key)
	if err != nil {
		return "", fmt.Errorf("failed to create aes secret:%w", err)
	}
	gcm, err := cipher.NewGCM(aesSecret)
	if err != nil {
		return "", fmt.Errorf("failed to create gcm:%w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	// TODO 8: 切分 nonce := data[:nonceSize] 和 ciphertext := data[nonceSize:]
	// 调用 gcm.Open(nil, nonce, ciphertext, nil) 解密并校验完整性标签
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt ciphertext: %w", err)
	}
	return string(plaintext), nil
}
