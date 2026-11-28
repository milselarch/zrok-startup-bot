package tools

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	// shareTokenCipherPrefix tags the scheme/version so old blobs stay
	// distinguishable if the format ever changes.
	shareTokenCipherPrefix    = "zst1."
	shareTokenCipherKeyInfo   = "zrok-startup-bot/share-token-encryption/v1"
	shareTokenCipherNonceSize = 12
)

// ShareTokenCipher encrypts share tokens so they can travel over Telegram and
// be turned back into usable tokens by this binary's CLI. The key is derived
// from the Telegram bot token, so only someone holding that token (i.e. this
// host's config) can decrypt a blob.
type ShareTokenCipher struct {
	aead cipher.AEAD
}

func NewShareTokenCipher(shareEncryptionKey string) (*ShareTokenCipher, error) {
	shareEncryptionKey = strings.TrimSpace(shareEncryptionKey)
	if shareEncryptionKey == "" {
		return nil, errors.New(
			"share encryption key is empty; cannot derive a cipher",
		)
	}

	// HMAC-SHA256 used as a KDF: keyed with the bot token to derive the AES key.
	mac := hmac.New(sha256.New, []byte(shareEncryptionKey))
	mac.Write([]byte(shareTokenCipherKeyInfo))
	key := mac.Sum(nil)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm cipher: %w", err)
	}
	return &ShareTokenCipher{aead: aead}, nil
}

// Encrypt returns a self-describing, URL-safe blob for the given share token.
func (c *ShareTokenCipher) Encrypt(shareToken string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("share token cipher is not initialised")
	}
	if shareToken == "" {
		return "", errors.New("cannot encrypt an empty share token")
	}

	nonce := make([]byte, shareTokenCipherNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}

	sealed := c.aead.Seal(nonce, nonce, []byte(shareToken), []byte(shareTokenCipherKeyInfo))
	return shareTokenCipherPrefix +
		base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt.
func (c *ShareTokenCipher) Decrypt(blob string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("share token cipher is not initialised")
	}

	encoded, found := strings.CutPrefix(strings.TrimSpace(blob), shareTokenCipherPrefix)
	if !found {
		return "", fmt.Errorf(
			"not an encrypted share token (expected %q prefix)", shareTokenCipherPrefix,
		)
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode encrypted share token: %w", err)
	}
	if len(raw) < shareTokenCipherNonceSize+c.aead.Overhead() {
		return "", errors.New("encrypted share token is too short")
	}

	nonce := raw[:shareTokenCipherNonceSize]
	ciphertext := raw[shareTokenCipherNonceSize:]
	plaintext, err := c.aead.Open(
		nil, nonce, ciphertext, []byte(shareTokenCipherKeyInfo),
	)
	if err != nil {
		// Deliberately vague: no oracle for guessing the bot token.
		return "", errors.New(
			"unable to decrypt share token " +
				"(wrong telegram bot token / encryption key or " +
				"corrupted value)",
		)
	}
	return string(plaintext), nil
}
