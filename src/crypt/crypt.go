// Package crypt encrypts sensitive config values.
//
// It follows the coretoolkit convention of storing a secret under an "enc_"
// prefixed key holding base64 ciphertext, but uses AES-256-GCM (so tampering
// is detected) and a random per-install key instead of a key compiled into
// the binary.
package crypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Prefix marks a config key whose value is encrypted.
const Prefix = "enc_"

// KeyEnv when set, supplies the key (base64 of 32 bytes) instead of a key file.
const KeyEnv = "DEVPAL_ENCRYPTION_KEY"

const keySize = 32

var ErrNoKey = errors.New("no encryption key available")

// Seal encrypts plaintext and returns URL-safe base64 of nonce+ciphertext.
func Seal(key []byte, plaintext string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	return base64.URLEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

// Open reverses Seal. It fails if the key is wrong or the data was altered.
func Open(key []byte, sealed string) (string, error) {
	raw, err := base64.URLEncoding.DecodeString(sealed)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("could not decrypt (wrong key or corrupted value)")
	}
	return string(pt), nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("encryption key must be %d bytes", keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// LoadKey returns the encryption key: from KeyEnv if set, otherwise from the
// file at path. When the file is missing and create is true, a new random key
// is written there with mode 0600. When it is missing and create is false,
// ErrNoKey is returned.
func LoadKey(path string, create bool) ([]byte, error) {
	if v := strings.TrimSpace(os.Getenv(KeyEnv)); v != "" {
		return decodeKey(v)
	}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		return decodeKey(strings.TrimSpace(string(b)))
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	case !create:
		return nil, ErrNoKey
	}
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) { // lost a race; use the winner's key
			return LoadKey(path, false)
		}
		return nil, err
	}
	defer f.Close()
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n"); err != nil {
		return nil, err
	}
	return key, nil
}

func decodeKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(key) != keySize {
		return nil, fmt.Errorf("encryption key must be base64 of %d bytes", keySize)
	}
	return key, nil
}
