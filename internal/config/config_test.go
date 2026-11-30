package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

type memSecretBackend struct {
	data map[string][]byte
}

func (m *memSecretBackend) Get(key string) ([]byte, error) {
	v, ok := m.data[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return v, nil
}

func (m *memSecretBackend) Set(key string, value []byte) error {
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	cp := append([]byte(nil), value...)
	m.data[key] = cp
	return nil
}

func TestEncryptedConfigRoundTripAndMigration(t *testing.T) {
	dir := t.TempDir()
	backend := &memSecretBackend{}

	store, err := NewStore(dir, backend)
	if err != nil {
		t.Fatalf("NewStore err: %v", err)
	}

	orig := DefaultConfig()
	orig.Credentials = Credentials{
		Cred:         "secret-cred-value-123456",
		Token:        "secret-token-value-abcdef",
		GameID:       "1000000001",
		Server:       "2",
		RoleNickname: "Endministrator",
	}

	if err := store.Save(orig); err != nil {
		t.Fatalf("Save err: %v", err)
	}
	if store.KeySource() != "os-keychain" {
		t.Fatalf("expected os-keychain key source, got %q", store.KeySource())
	}

	// Ensure on-disk JSON does NOT contain plaintext secrets.
	diskBytes, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatalf("ReadFile err: %v", err)
	}
	diskText := string(diskBytes)
	if strings.Contains(diskText, "secret-cred-value-123456") || strings.Contains(diskText, "secret-token-value-abcdef") {
		t.Fatalf("plaintext secrets leaked to disk: %s", diskText)
	}
	if !strings.Contains(diskText, encPrefix) {
		t.Fatalf("expected enc:v1 prefix on disk, got: %s", diskText)
	}

	// Fresh store with same backend must decrypt back cleanly.
	reloadedStore, _ := NewStore(dir, backend)
	got, err := reloadedStore.Load()
	if err != nil {
		t.Fatalf("Load err: %v", err)
	}
	if got.Credentials != orig.Credentials {
		t.Fatalf("decrypted credentials mismatch: got %+v, want %+v", got.Credentials, orig.Credentials)
	}

	// Verify legacy plaintext migration works without error.
	legacyDir := t.TempDir()
	legacyStore, _ := NewStore(legacyDir, nil)
	legacyJSON := `{"credentials":{"sk_oauth_cred_key":"plain-cred","sk_token_cache_key":"plain-token","game_id":"123","server":"2"}}`
	if err := os.WriteFile(legacyStore.Path(), []byte(legacyJSON), 0o600); err != nil {
		t.Fatalf("write legacy err: %v", err)
	}
	legacyLoaded, err := legacyStore.Load()
	if err != nil {
		t.Fatalf("legacy Load err: %v", err)
	}
	if legacyLoaded.Credentials.Cred != "plain-cred" || legacyLoaded.Credentials.Token != "plain-token" {
		t.Fatalf("unexpected legacy credentials: %+v", legacyLoaded.Credentials)
	}
}

func TestResolveLanguage(t *testing.T) {
	if got := ResolveLanguage("system", []string{"zh-Hans-CN", "en-US"}); got != "zh_Hans" {
		t.Fatalf("expected zh_Hans, got %s", got)
	}
	if got := ResolveLanguage("system", []string{"en-GB", "zh-Hans"}); got != "en_US" {
		t.Fatalf("expected en_US, got %s", got)
	}
	if got := ResolveLanguage("en_US", []string{"zh-Hans-CN"}); got != "en_US" {
		t.Fatalf("explicit en_US should override system, got %s", got)
	}
	if got := ResolveLanguage("zh_Hans", []string{"en-US"}); got != "zh_Hans" {
		t.Fatalf("explicit zh_Hans should override system, got %s", got)
	}
	if got := ResolveLanguage("system", []string{"ja-JP"}); got != "en_US" {
		t.Fatalf("fallback for unsupported locale should be en_US, got %s", got)
	}
}
