package tools

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

const testBotToken = "123456789:AAHtest_bot_token_for_unit_tests"

// minLenForLeakCheck is the shortest token for which scanning the ciphertext
// for the plaintext is meaningful. Shorter tokens (down to a single byte) can
// appear in the ciphertext purely by chance, which is not a leak.
const minLenForLeakCheck = 8

func mustNewCipher(t *testing.T, botToken string) *ShareTokenCipher {
	t.Helper()

	c, err := NewShareTokenCipher(botToken)
	if err != nil {
		t.Fatalf("NewShareTokenCipher(%q) returned unexpected error: %v", botToken, err)
	}
	if c == nil {
		t.Fatalf("NewShareTokenCipher(%q) returned nil cipher without error", botToken)
	}
	return c
}

// assertNoPlaintextLeak verifies that the ciphertext does not contain the
// plaintext. The decoded bytes are compared rather than the base64 text,
// because base64 is an encoding of random-looking bytes and may coincidentally
// spell out short plaintexts even when the ciphertext does not contain them.
func assertNoPlaintextLeak(t *testing.T, blob, token string) {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(
		strings.TrimPrefix(blob, shareTokenCipherPrefix),
	)
	if err != nil {
		t.Fatalf("failed to decode blob produced by Encrypt: %v", err)
	}

	ciphertext := raw[shareTokenCipherNonceSize:]
	if bytes.Contains(ciphertext, []byte(token)) {
		t.Fatalf("ciphertext of blob %q contains the plaintext token", blob)
	}
}

// blobFromBytes builds a syntactically valid blob wrapper around arbitrary raw
// bytes, bypassing Encrypt so malformed payloads can be exercised.
func blobFromBytes(raw []byte) string {
	return shareTokenCipherPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

func TestNewShareTokenCipher(t *testing.T) {
	tests := []struct {
		name     string
		botToken string
		wantErr  bool
	}{
		{name: "valid token", botToken: testBotToken},
		{name: "valid token with surrounding whitespace", botToken: "\t " + testBotToken + " \n"},
		{name: "empty token", botToken: "", wantErr: true},
		{name: "whitespace only token", botToken: " \t\r\n ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewShareTokenCipher(tt.botToken)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if c != nil {
					t.Fatalf("expected nil cipher alongside the error, got %v", c)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c == nil {
				t.Fatal("expected a non-nil cipher")
			}
			if c.aead == nil {
				t.Fatal("expected the AEAD to be initialised")
			}
		})
	}
}

func TestNewShareTokenCipherTrimsBotToken(t *testing.T) {
	trimmed := mustNewCipher(t, testBotToken)
	padded := mustNewCipher(t, " \t"+testBotToken+"\n")

	blob, err := trimmed.Encrypt("share-token-value")
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}

	got, err := padded.Decrypt(blob)
	if err != nil {
		t.Fatalf("Decrypt with whitespace-padded token returned unexpected error: %v", err)
	}
	if want := "share-token-value"; got != want {
		t.Fatalf("Decrypt returned %q, want %q", got, want)
	}
}

func TestShareTokenCipherRoundTrip(t *testing.T) {
	c := mustNewCipher(t, testBotToken)

	tests := []struct {
		name  string
		token string
	}{
		{name: "simple", token: "abc123"},
		{name: "single character", token: "x"},
		{name: "zrok share token", token: "zrok share public 1.2.3.4:443 --backend-mode proxy"},
		{name: "unicode", token: "token-\u2713-\u65e5\u672c\u8a9e-\U0001f511"},
		{name: "surrounding whitespace", token: "  padded token  "},
		{name: "newlines", token: "line1\nline2\r\nline3"},
		{name: "looks like a blob", token: shareTokenCipherPrefix + "AAAA"},
		{name: "long", token: strings.Repeat("abcdefghij", 1000)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blob, err := c.Encrypt(tt.token)
			if err != nil {
				t.Fatalf("Encrypt returned unexpected error: %v", err)
			}

			// Skipped for short tokens: e.g. "x" legitimately occurs in the
			// ciphertext by chance, so a match would not indicate a bug.
			if len(tt.token) >= minLenForLeakCheck {
				assertNoPlaintextLeak(t, blob, tt.token)
			}

			got, err := c.Decrypt(blob)
			if err != nil {
				t.Fatalf("Decrypt returned unexpected error: %v", err)
			}
			if got != tt.token {
				t.Fatalf("round trip mismatch: got %q, want %q", got, tt.token)
			}
		})
	}
}

func TestShareTokenCipherRoundTripAcrossInstances(t *testing.T) {
	encryptor := mustNewCipher(t, testBotToken)
	decryptor := mustNewCipher(t, testBotToken)

	blob, err := encryptor.Encrypt("cross-instance-token")
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}

	got, err := decryptor.Decrypt(blob)
	if err != nil {
		t.Fatalf("Decrypt on a second cipher instance returned unexpected error: %v", err)
	}
	if want := "cross-instance-token"; got != want {
		t.Fatalf("Decrypt returned %q, want %q", got, want)
	}
}

func TestShareTokenCipherEncryptOutputFormat(t *testing.T) {
	c := mustNewCipher(t, testBotToken)
	token := "format-check-token"

	blob, err := c.Encrypt(token)
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}

	if !strings.HasPrefix(blob, shareTokenCipherPrefix) {
		t.Fatalf("blob %q does not start with %q", blob, shareTokenCipherPrefix)
	}

	payload := strings.TrimPrefix(blob, shareTokenCipherPrefix)
	if strings.ContainsAny(payload, "=+/") {
		t.Fatalf("payload %q is not raw URL-safe base64 (padding or standard alphabet found)", payload)
	}

	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("payload %q is not valid raw URL-safe base64: %v", payload, err)
	}

	wantLen := shareTokenCipherNonceSize + len(token) + c.aead.Overhead()
	if len(raw) != wantLen {
		t.Fatalf("decoded blob length = %d, want %d (nonce + plaintext + overhead)", len(raw), wantLen)
	}
}

func TestShareTokenCipherEncryptIsRandomised(t *testing.T) {
	c := mustNewCipher(t, testBotToken)
	token := "same-token-every-time"

	seen := make(map[string]struct{})
	const attempts = 20

	for i := 0; i < attempts; i++ {
		blob, err := c.Encrypt(token)
		if err != nil {
			t.Fatalf("Encrypt returned unexpected error on attempt %d: %v", i, err)
		}

		if _, dup := seen[blob]; dup {
			t.Fatalf("Encrypt produced a duplicate blob on attempt %d; nonce is not random", i)
		}
		seen[blob] = struct{}{}

		got, err := c.Decrypt(blob)
		if err != nil {
			t.Fatalf("Decrypt returned unexpected error on attempt %d: %v", i, err)
		}
		if got != token {
			t.Fatalf("round trip mismatch on attempt %d: got %q, want %q", i, got, token)
		}
	}
}

func TestShareTokenCipherEncryptEmptyToken(t *testing.T) {
	c := mustNewCipher(t, testBotToken)

	blob, err := c.Encrypt("")
	if err == nil {
		t.Fatalf("expected an error for an empty token, got blob %q", blob)
	}
	if blob != "" {
		t.Fatalf("expected an empty blob alongside the error, got %q", blob)
	}
}

func TestShareTokenCipherDecryptTrimsSurroundingWhitespace(t *testing.T) {
	c := mustNewCipher(t, testBotToken)

	blob, err := c.Encrypt("trimmed-blob-token")
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}

	got, err := c.Decrypt("\n\t  " + blob + "  \r\n")
	if err != nil {
		t.Fatalf("Decrypt returned unexpected error for a padded blob: %v", err)
	}
	if want := "trimmed-blob-token"; got != want {
		t.Fatalf("Decrypt returned %q, want %q", got, want)
	}
}

func TestShareTokenCipherDecryptRejectsMalformedBlobs(t *testing.T) {
	c := mustNewCipher(t, testBotToken)

	validBlob, err := c.Encrypt("valid-token")
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}
	validRaw, err := base64.RawURLEncoding.DecodeString(
		strings.TrimPrefix(validBlob, shareTokenCipherPrefix),
	)
	if err != nil {
		t.Fatalf("failed to decode a blob produced by Encrypt: %v", err)
	}

	tampered := make([]byte, len(validRaw))
	copy(tampered, validRaw)
	tampered[len(tampered)-1] ^= 0xff

	flippedNonce := make([]byte, len(validRaw))
	copy(flippedNonce, validRaw)
	flippedNonce[0] ^= 0xff

	tests := []struct {
		name    string
		blob    string
		wantErr string
	}{
		{name: "empty string", blob: "", wantErr: fmt.Sprintf("expected %q prefix", shareTokenCipherPrefix)},
		{name: "whitespace only", blob: "   \n\t ", wantErr: fmt.Sprintf("expected %q prefix", shareTokenCipherPrefix)},
		{name: "no prefix", blob: "plain-text-token", wantErr: fmt.Sprintf("expected %q prefix", shareTokenCipherPrefix)},
		{name: "wrong prefix", blob: "zst0.AAAA", wantErr: fmt.Sprintf("expected %q prefix", shareTokenCipherPrefix)},
		{name: "invalid base64", blob: shareTokenCipherPrefix + "not*base64!", wantErr: "decode encrypted share token"},
		{name: "prefix only", blob: shareTokenCipherPrefix, wantErr: "too short"},
		{name: "short payload", blob: blobFromBytes(make([]byte, shareTokenCipherNonceSize)), wantErr: "too short"},
		{
			name:    "wrong length but authentic-looking",
			blob:    blobFromBytes(make([]byte, shareTokenCipherNonceSize+c.aead.Overhead()-1)),
			wantErr: "too short",
		},
		{
			name:    "zeroed nonce and ciphertext",
			blob:    blobFromBytes(make([]byte, shareTokenCipherNonceSize+c.aead.Overhead())),
			wantErr: "unable to decrypt share token",
		},
		{name: "tampered ciphertext", blob: blobFromBytes(tampered), wantErr: "unable to decrypt share token"},
		{name: "tampered nonce", blob: blobFromBytes(flippedNonce), wantErr: "unable to decrypt share token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.Decrypt(tt.blob)
			if err == nil {
				t.Fatalf("expected an error, got plaintext %q", got)
			}
			if got != "" {
				t.Fatalf("expected an empty plaintext alongside the error, got %q", got)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestShareTokenCipherDecryptWithWrongBotToken(t *testing.T) {
	encryptor := mustNewCipher(t, testBotToken)
	decryptor := mustNewCipher(t, "987654321:AAHsome_other_bot_token")

	blob, err := encryptor.Encrypt("secret-share-token")
	if err != nil {
		t.Fatalf("Encrypt returned unexpected error: %v", err)
	}

	got, err := decryptor.Decrypt(blob)
	if err == nil {
		t.Fatalf("expected an error when decrypting with a different bot token, got %q", got)
	}
	if got != "" {
		t.Fatalf("expected an empty plaintext alongside the error, got %q", got)
	}
}

func TestShareTokenCipherNotInitialised(t *testing.T) {
	var nilCipher *ShareTokenCipher

	t.Run("nil cipher encrypt", func(t *testing.T) {
		if _, err := nilCipher.Encrypt("token"); err == nil {
			t.Fatal("expected an error from Encrypt on a nil cipher")
		}
	})
	t.Run("nil cipher decrypt", func(t *testing.T) {
		if _, err := nilCipher.Decrypt(shareTokenCipherPrefix + "AAAA"); err == nil {
			t.Fatal("expected an error from Decrypt on a nil cipher")
		}
	})
	t.Run("zero value cipher encrypt", func(t *testing.T) {
		if _, err := (&ShareTokenCipher{}).Encrypt("token"); err == nil {
			t.Fatal("expected an error from Encrypt on a zero-value cipher")
		}
	})
	t.Run("zero value cipher decrypt", func(t *testing.T) {
		if _, err := (&ShareTokenCipher{}).Decrypt(shareTokenCipherPrefix + "AAAA"); err == nil {
			t.Fatal("expected an error from Decrypt on a zero-value cipher")
		}
	})
}

func FuzzShareTokenCipherRoundTrip(f *testing.F) {
	f.Add(testBotToken, "abc123")
	f.Add(testBotToken, "")
	f.Add("  "+testBotToken+" \n", "token with spaces")
	f.Add(testBotToken, shareTokenCipherPrefix+"AAAA")
	f.Add(testBotToken, "\x00\x01\x02binary")

	f.Fuzz(func(t *testing.T, botToken, token string) {
		c, err := NewShareTokenCipher(botToken)
		if err != nil {
			// Only blank tokens are expected to be rejected.
			if strings.TrimSpace(botToken) != "" {
				t.Fatalf("NewShareTokenCipher(%q) returned unexpected error: %v", botToken, err)
			}
			return
		}

		blob, err := c.Encrypt(token)
		if token == "" {
			if err == nil {
				t.Fatalf("expected an error when encrypting an empty token, got blob %q", blob)
			}
			return
		}
		if err != nil {
			t.Fatalf("Encrypt returned unexpected error: %v", err)
		}

		got, err := c.Decrypt(blob)
		if err != nil {
			t.Fatalf("Decrypt returned unexpected error for blob %q: %v", blob, err)
		}
		if got != token {
			t.Fatalf("round trip mismatch: got %q, want %q", got, token)
		}

		// Arbitrary input must never panic and must never yield a plaintext.
		if plaintext, err := c.Decrypt(blob[1:]); err == nil && plaintext != "" {
			t.Fatalf("Decrypt accepted a truncated blob and returned %q", plaintext)
		}
	})
}
