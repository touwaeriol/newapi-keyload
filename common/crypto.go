package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// Site credentials are stored encrypted with AES-256-GCM. The key is SHA-256(CRYPTO_SECRET).
// Ciphertext format: "v1:" + base64(nonce || sealed).

const secretCipherPrefix = "v1:"

var ErrCryptoSecretMissing = errors.New("CRYPTO_SECRET is not set")

func secretCipher() (cipher.AEAD, error) {
	if AppConfig.CryptoSecret == "" {
		return nil, ErrCryptoSecretMissing
	}
	key := sha256.Sum256([]byte(AppConfig.CryptoSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// EncryptSecret encrypts plain text; an empty input stays empty.
func EncryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	aead, err := secretCipher()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(plain), nil)
	return secretCipherPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSecret reverses EncryptSecret.
func DecryptSecret(encrypted string) (string, error) {
	if encrypted == "" {
		return "", nil
	}
	if !strings.HasPrefix(encrypted, secretCipherPrefix) {
		return "", errors.New("unknown secret format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encrypted, secretCipherPrefix))
	if err != nil {
		return "", err
	}
	aead, err := secretCipher()
	if err != nil {
		return "", err
	}
	if len(raw) < aead.NonceSize() {
		return "", errors.New("secret ciphertext too short")
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], nil)
	if err != nil {
		return "", errors.New("failed to decrypt secret (wrong CRYPTO_SECRET?)")
	}
	return string(plain), nil
}

// MaskSecret keeps the first and last 4 characters of a secret, e.g. "sk-a****wxyz".
// Use it for anything shown in the UI or written to push/sync logs.
func MaskSecret(secret string) string {
	runes := []rune(secret)
	if len(runes) <= 8 {
		return strings.Repeat("*", len(runes))
	}
	return string(runes[:4]) + "****" + string(runes[len(runes)-4:])
}
