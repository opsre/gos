package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"sync"
)

const encryptedPrefix = "enc:v1:"

var (
	keyMu     sync.RWMutex
	activeKey []byte
)

// SetSecretKey 设置显式提供的密钥，空值清除密钥，不回退到共享口令。
func SetSecretKey(passphrase string) {
	keyMu.Lock()
	defer keyMu.Unlock()
	value := strings.TrimSpace(passphrase)
	if value == "" {
		activeKey = nil
		return
	}
	activeKey = deriveKey(value)
}

// EncryptString 封装当前模块的业务处理逻辑。
func EncryptString(value string) (string, error) {
	plain := strings.TrimSpace(value)
	if plain == "" {
		return "", nil
	}
	if strings.HasPrefix(plain, encryptedPrefix) {
		return plain, nil
	}
	block, err := newCipher()
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plain), nil)
	payload := append(nonce, ciphertext...)
	return encryptedPrefix + base64.StdEncoding.EncodeToString(payload), nil
}

// DecryptString 封装当前模块的业务处理逻辑。
func DecryptString(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	if !strings.HasPrefix(trimmed, encryptedPrefix) {
		return trimmed, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, encryptedPrefix))
	if err != nil {
		return "", fmt.Errorf("decode encrypted value: %w", err)
	}
	block, err := newCipher()
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("invalid encrypted payload")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt encrypted value: %w", err)
	}
	return string(plain), nil
}

// MaskString 封装当前模块的业务处理逻辑。
func MaskString(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return strings.Repeat("*", len(trimmed))
	}
	return trimmed[:2] + strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-2:]
}

// deriveKey 封装当前模块的业务处理逻辑。
func deriveKey(passphrase string) []byte {
	sum := sha256.Sum256([]byte(passphrase))
	key := make([]byte, len(sum))
	copy(key, sum[:])
	return key
}

func newCipher() (cipher.Block, error) {
	keyMu.RLock()
	defer keyMu.RUnlock()
	if len(activeKey) == 0 {
		return nil, fmt.Errorf("encryption key is not configured")
	}
	return aes.NewCipher(activeKey)
}
