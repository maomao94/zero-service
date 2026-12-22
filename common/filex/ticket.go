package filex

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// TicketVersion 是文件下载票据格式版本。
	TicketVersion = "v1"
	ticketPurpose = "opengtw/file-download/ticket/v1"
)

var (
	// ErrTicketInvalid 表示票据格式错误、解密认证失败或内容损坏。
	ErrTicketInvalid = errors.New("文件下载票据无效")
	// ErrTicketExpired 表示票据已超过有效期。
	ErrTicketExpired = errors.New("文件下载票据已过期")
)

// TicketPayload 是下载临时票据中加密保护的内容。
type TicketPayload struct {
	Path      string `json:"path"`
	AppID     string `json:"appId,omitempty"`
	ExpiresAt int64  `json:"expiresAt"`
}

// deriveCipherKey 使用 HMAC-SHA256 从主密钥派生用途隔离的 32 字节密钥。
func deriveCipherKey(masterKey, purpose string) ([]byte, error) {
	mac := hmac.New(sha256.New, []byte(masterKey))
	_, _ = mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

// TicketSigner 使用 AES-256-GCM 加解密文件下载票据。
// 票据内容对客户端不可见，并同时具备完整性认证和有效期校验，不依赖 Redis 或数据库。
type TicketSigner struct {
	aead cipher.AEAD
}

// NewTicketSigner 根据主密钥派生 32 字节 AES-256 密钥并初始化 GCM。
// 主密钥为空时拒绝构造，避免使用空密钥签发可被伪造的票据。
func NewTicketSigner(secret string) (*TicketSigner, error) {
	if secret == "" {
		return nil, fmt.Errorf("file ticket secret is empty")
	}
	key, err := deriveCipherKey(secret, ticketPurpose)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &TicketSigner{aead: aead}, nil
}

// Issue 使用 AES-256-GCM 加密文件路径、应用和过期时间，生成 URL 安全的临时下载票据。
func (s *TicketSigner) Issue(path, appID string, expiresAt time.Time) (string, error) {
	if s == nil || s.aead == nil {
		return "", fmt.Errorf("file ticket signer is not initialized")
	}
	if path == "" {
		return "", fmt.Errorf("file ticket path is empty")
	}
	payload, err := json.Marshal(TicketPayload{
		Path:      path,
		AppID:     appID,
		ExpiresAt: expiresAt.Unix(),
	})
	if err != nil {
		return "", err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := s.aead.Seal(nil, nonce, payload, []byte(TicketVersion))
	return TicketVersion + "." +
		base64.RawURLEncoding.EncodeToString(nonce) + "." +
		base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Verify 校验票据格式、GCM 认证标签和过期时间，返回可信声明内容。
func (s *TicketSigner) Verify(token string, now time.Time) (*TicketPayload, error) {
	if s == nil || s.aead == nil {
		return nil, ErrTicketInvalid
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != TicketVersion || parts[1] == "" || parts[2] == "" {
		return nil, ErrTicketInvalid
	}
	nonce, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(nonce) != s.aead.NonceSize() {
		return nil, ErrTicketInvalid
	}
	sealed, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return nil, ErrTicketInvalid
	}
	plaintext, err := s.aead.Open(nil, nonce, sealed, []byte(TicketVersion))
	if err != nil {
		return nil, ErrTicketInvalid
	}
	var payload TicketPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil || payload.Path == "" || payload.ExpiresAt <= 0 {
		return nil, ErrTicketInvalid
	}
	if now.Unix() >= payload.ExpiresAt {
		return nil, ErrTicketExpired
	}
	return &payload, nil
}
