package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

// shareEncryptionKeyBytes is the raw entropy behind a generated
// share_token_encryption_key (256 bits, base64url encoded to 43 characters).
const shareEncryptionKeyBytes = 32

// GenerateShareEncryptionKey returns a fresh random key suitable for
// share_token_encryption_key. It is deliberately independent of
// telegram_bot_secret, so hosts that must not hold the bot token can still
// encrypt/decrypt share tokens.
func GenerateShareEncryptionKey() (string, error) {
	key := make([]byte, shareEncryptionKeyBytes)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("generate share encryption key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(key), nil
}
