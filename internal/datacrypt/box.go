package datacrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

const keyLen = 32

type Box struct {
	gcm       cipher.AEAD
	keyID     string
	generated bool
}

func New(raw string, allowGenerate bool) (*Box, error) {
	key, generated, err := loadKey(raw, allowGenerate)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("datacrypt: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("datacrypt: gcm: %w", err)
	}
	sum := sha256.Sum256(key)
	return &Box{
		gcm:       gcm,
		keyID:     hex.EncodeToString(sum[:8]),
		generated: generated,
	}, nil
}

func (b *Box) KeyID() string {
	if b == nil {
		return ""
	}
	return b.keyID
}

func (b *Box) Generated() bool {
	return b != nil && b.generated
}

func (b *Box) Encrypt(plain string) ([]byte, error) {
	if b == nil || b.gcm == nil {
		return nil, fmt.Errorf("datacrypt: unavailable")
	}
	if plain == "" {
		return nil, nil
	}
	nonce := make([]byte, b.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("datacrypt: nonce: %w", err)
	}
	return b.gcm.Seal(nonce, nonce, []byte(plain), nil), nil
}

func (b *Box) Decrypt(blob []byte) (string, error) {
	if b == nil || b.gcm == nil {
		return "", fmt.Errorf("datacrypt: unavailable")
	}
	if len(blob) == 0 {
		return "", nil
	}
	nonceSize := b.gcm.NonceSize()
	if len(blob) < nonceSize {
		return "", fmt.Errorf("datacrypt: ciphertext too short")
	}
	plain, err := b.gcm.Open(nil, blob[:nonceSize], blob[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("datacrypt: decrypt: %w", err)
	}
	return string(plain), nil
}

func Last4(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= 4 {
		return trimmed
	}
	return trimmed[len(trimmed)-4:]
}

func loadKey(raw string, allowGenerate bool) ([]byte, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		key, err := decodeKey(raw)
		if err != nil {
			return nil, false, err
		}
		return key, false, nil
	}
	if !allowGenerate {
		return nil, false, fmt.Errorf("datacrypt: key is required")
	}
	key := make([]byte, keyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, false, fmt.Errorf("datacrypt: generate: %w", err)
	}
	return key, true, nil
}

func decodeKey(raw string) ([]byte, error) {
	if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == keyLen {
		return decoded, nil
	}
	if len(raw) == keyLen {
		return []byte(raw), nil
	}
	return nil, fmt.Errorf("datacrypt: key must be 32 bytes or 64 hex characters")
}
