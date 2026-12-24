package accountsync

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Cipher encrypts and decrypts external API credentials using AES-256-GCM.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher creates a Cipher from a hex-encoded 32-byte key (or derives a 32-byte key via SHA-256).
func NewCipher(keyMaterial string) (*Cipher, error) {
	trimmed := strings.TrimSpace(keyMaterial)
	if trimmed == "" {
		return nil, errors.New("encryption key is empty")
	}

	var key []byte
	if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == 32 {
		key = decoded
	} else {
		sum := sha256.Sum256([]byte(trimmed))
		key = sum[:]
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// EncryptCredentials serializes and encrypts a credentials map.
func (c *Cipher) EncryptCredentials(creds Credentials) ([]byte, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("cipher is not initialized")
	}
	plaintext, err := json.Marshal(creds)
	if err != nil {
		return nil, fmt.Errorf("marshal credentials: %w", err)
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// DecryptCredentials decrypts and unmarshals a credentials map.
func (c *Cipher) DecryptCredentials(ciphertext []byte) (Credentials, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("cipher is not initialized")
	}
	nonceSize := c.aead.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}
	nonce, body := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := c.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt credentials: %w", err)
	}
	var creds Credentials
	if err := json.Unmarshal(plaintext, &creds); err != nil {
		return nil, fmt.Errorf("unmarshal credentials: %w", err)
	}
	if creds == nil {
		creds = Credentials{}
	}
	return creds, nil
}

// MaskCredentialHint returns a redacted identifier hint for UI display (never exposes secrets).
func MaskCredentialHint(creds Credentials, fields []CredentialFieldSpec) string {
	for _, f := range fields {
		if f.Secret {
			continue
		}
		if val := strings.TrimSpace(creds[f.Key]); val != "" {
			return maskString(val)
		}
	}
	if val := strings.TrimSpace(creds["apiKey"]); val != "" {
		return maskString(val)
	}
	return ""
}

func maskString(s string) string {
	runes := []rune(s)
	if len(runes) <= 4 {
		return "****"
	}
	if len(runes) <= 8 {
		return string(runes[:2]) + "****" + string(runes[len(runes)-2:])
	}
	return string(runes[:4]) + "****" + string(runes[len(runes)-4:])
}
