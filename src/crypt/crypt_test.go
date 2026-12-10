package crypt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	a, err := Seal(key, "ghp_secret")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Seal(key, "ghp_secret")
	if a == b {
		t.Error("two seals of the same value must differ (random nonce)")
	}
	if strings.Contains(a, "ghp_secret") {
		t.Error("ciphertext contains plaintext")
	}
	if got, err := Open(key, a); err != nil || got != "ghp_secret" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestOpenRejectsWrongKeyAndTampering(t *testing.T) {
	k1, k2 := make([]byte, 32), make([]byte, 32)
	k2[0] = 1
	sealed, _ := Seal(k1, "x")
	if _, err := Open(k2, sealed); err == nil {
		t.Error("wrong key accepted")
	}
	tampered := sealed[:len(sealed)-4] + "AAAA"
	if _, err := Open(k1, tampered); err == nil {
		t.Error("tampered value accepted")
	}
	for _, bad := range []string{"", "!!!", "AAAA"} {
		if _, err := Open(k1, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := Seal([]byte("short"), "x"); err == nil {
		t.Error("short key accepted")
	}
}

func TestLoadKey(t *testing.T) {
	t.Setenv(KeyEnv, "")
	path := filepath.Join(t.TempDir(), "sub", "devpal.key")
	if _, err := LoadKey(path, false); err != ErrNoKey {
		t.Errorf("want ErrNoKey, got %v", err)
	}
	k1, err := LoadKey(path, true)
	if err != nil || len(k1) != 32 {
		t.Fatalf("create: %v", err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v", fi.Mode().Perm())
	}
	k2, _ := LoadKey(path, false)
	if string(k1) != string(k2) {
		t.Error("key changed between loads")
	}
	t.Setenv(KeyEnv, "not-base64-32-bytes")
	if _, err := LoadKey(path, false); err == nil {
		t.Error("bad env key accepted")
	}
}
