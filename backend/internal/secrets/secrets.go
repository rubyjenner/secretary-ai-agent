// Package secrets encrypts LINE channel secrets and access tokens before they are
// stored in the database (AES-256-GCM). The key comes from SECRET_KEY.
//
// Stored format: "v1:" + base64(nonce || ciphertext). If SECRET_KEY is lost, the
// stored values cannot be recovered (re-enter the LINE credentials) so back the key up.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const prefix = "v1:"

var aead cipher.AEAD

// ParseKey accepts exactly 32 random bytes written as 64 hex characters or as base64.
func ParseKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("SECRET_KEY is empty")
	}
	if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	return nil, errors.New("SECRET_KEY must be 32 random bytes written as 64 hex characters or as base64")
}

// Init must be called once at startup with the 32-byte key.
func Init(key []byte) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	aead = g
	return nil
}

func IsEncrypted(s string) bool { return strings.HasPrefix(s, prefix) }

func Encrypt(plain string) (string, error) {
	if aead == nil {
		return "", errors.New("secrets: not initialised")
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(plain), nil) // nonce || ciphertext
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func Decrypt(stored string) (string, error) {
	if aead == nil {
		return "", errors.New("secrets: not initialised")
	}
	if !IsEncrypted(stored) {
		return "", errors.New("secrets: value is not encrypted")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, prefix))
	if err != nil {
		return "", fmt.Errorf("secrets: bad encoding: %w", err)
	}
	n := aead.NonceSize()
	if len(raw) < n+aead.Overhead() {
		return "", errors.New("secrets: value too short")
	}
	plain, err := aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("secrets: cannot decrypt (wrong SECRET_KEY or corrupted value)")
	}
	return string(plain), nil
}
