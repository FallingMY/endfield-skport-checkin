package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	configFileName = "config.json"
	keyFileName    = ".vault.key"
	encPrefix      = "enc:v1:"
)

// SecretBackend abstracts OS credential storage (e.g. mygo.Secrets) so master
// key persistence is testable and platform-independent.
type SecretBackend interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
}

// Credentials holds the SKPORT authentication fields matching tool_skport.py.
type Credentials struct {
	Cred         string `json:"sk_oauth_cred_key"`
	Token        string `json:"sk_token_cache_key"`
	GameID       string `json:"game_id"`
	Server       string `json:"server"` // "2" (Asia) or "3" (Americas/Europe)
	RoleNickname string `json:"role_nickname,omitempty"`
}

// IsComplete reports whether all required credential fields are present.
func (c Credentials) IsComplete() bool {
	return strings.TrimSpace(c.Cred) != "" &&
		strings.TrimSpace(c.Token) != "" &&
		strings.TrimSpace(c.GameID) != "" &&
		(c.Server == "2" || c.Server == "3")
}

// Validate checks credential fields and returns a descriptive error if invalid.
func (c Credentials) Validate() error {
	if strings.TrimSpace(c.Cred) == "" || strings.TrimSpace(c.Token) == "" {
		return errors.New("SK_OAUTH_CRED_KEY 和 SK_TOKEN_CACHE_KEY 不能为空")
	}
	id := strings.TrimSpace(c.GameID)
	if id == "" {
		return errors.New("Game ID 不能为空")
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return errors.New("Game ID 必须是纯数字")
		}
	}
	if c.Server != "2" && c.Server != "3" {
		return errors.New("Server 只支持 2 (Asia) 或 3 (Americas/Europe)")
	}
	return nil
}

// AppConfig stores persisted user settings and SKPORT credentials.
type AppConfig struct {
	Credentials         Credentials `json:"credentials"`
	AutoCheckinDelaySec int         `json:"autoCheckinDelaySec"` // default 10
	SignedNotifyMode    string      `json:"signedNotifyMode"`    // "popup" | "native" | "silent"
	Language            string      `json:"language"`            // "system" | "zh_Hans" | "en_US"
	ProxyMode           string      `json:"proxyMode,omitempty"` // "system" | "manual" | "direct"
	ProxyURL            string      `json:"proxyUrl,omitempty"`  // e.g. "http://127.0.0.1:7897" or "socks5://127.0.0.1:10808"
}

// NormalizeProxyMode canonicalizes proxy mode values.
func NormalizeProxyMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "manual":
		return "manual"
	case "direct", "none", "off":
		return "direct"
	default:
		return "system"
	}
}

// NormalizeLanguage canonicalizes user language preference values.
func NormalizeLanguage(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case v == "" || v == "system" || v == "auto":
		return "system"
	case strings.HasPrefix(v, "en"):
		return "en_US"
	case strings.HasPrefix(v, "zh"):
		return "zh_Hans"
	default:
		return "system"
	}
}

// ResolveLanguage resolves a user preference ("system" | "zh_Hans" | "en_US")
// against the OS preferred language list into a concrete SKPORT/UI locale.
func ResolveLanguage(pref string, preferred []string) string {
	norm := NormalizeLanguage(pref)
	if norm == "zh_Hans" || norm == "en_US" {
		return norm
	}
	for _, tag := range preferred {
		t := strings.ToLower(strings.TrimSpace(tag))
		if strings.HasPrefix(t, "zh") {
			return "zh_Hans"
		}
		if strings.HasPrefix(t, "en") {
			return "en_US"
		}
	}
	return "en_US"
}

// DefaultConfig returns sensible defaults for first launch.
func DefaultConfig() AppConfig {
	return AppConfig{
		Credentials: Credentials{
			Server: "2",
		},
		AutoCheckinDelaySec: 10,
		SignedNotifyMode:    "popup",
		Language:            "system",
		ProxyMode:           "system",
	}
}

// Store manages reading and writing AppConfig to disk with AES-256-GCM
// encryption for sensitive credential fields (Cred and Token).
type Store struct {
	mu            sync.RWMutex
	dir           string
	path          string
	secretBackend SecretBackend
	masterKey     []byte
	keySource     string // "os-keychain" | "local-vault"
}

// NewStore creates a config store inside dir. Optional backend (e.g. mygo.Secrets)
// is used to protect the 32-byte AES-256 master key in the OS credential store.
func NewStore(dir string, backend SecretBackend) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}
	return &Store{
		dir:           dir,
		path:          filepath.Join(dir, configFileName),
		secretBackend: backend,
	}, nil
}

// Path returns the full path to config.json.
func (s *Store) Path() string {
	return s.path
}

// KeySource reports where the active encryption master key is stored.
func (s *Store) KeySource() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.keySource == "" {
		return "pending"
	}
	return s.keySource
}

// Load reads config.json and decrypts sensitive credential fields.
// Legacy plaintext credentials are accepted transparently and upgraded on next Save.
func (s *Store) Load() (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := DefaultConfig()
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return DefaultConfig(), fmt.Errorf("parse config: %w", err)
	}

	if strings.HasPrefix(cfg.Credentials.Cred, encPrefix) || strings.HasPrefix(cfg.Credentials.Token, encPrefix) {
		key, keyErr := s.ensureMasterKeyLocked()
		if keyErr != nil {
			return DefaultConfig(), fmt.Errorf("load master key: %w", keyErr)
		}
		if dec, err := decryptIfNeeded(key, cfg.Credentials.Cred); err != nil {
			return DefaultConfig(), fmt.Errorf("decrypt cred: %w", err)
		} else {
			cfg.Credentials.Cred = dec
		}
		if dec, err := decryptIfNeeded(key, cfg.Credentials.Token); err != nil {
			return DefaultConfig(), fmt.Errorf("decrypt token: %w", err)
		} else {
			cfg.Credentials.Token = dec
		}
	}

	if cfg.AutoCheckinDelaySec <= 0 {
		cfg.AutoCheckinDelaySec = 10
	}
	if cfg.SignedNotifyMode == "" {
		cfg.SignedNotifyMode = "popup"
	}
	cfg.Language = NormalizeLanguage(cfg.Language)
	cfg.ProxyMode = NormalizeProxyMode(cfg.ProxyMode)
	cfg.ProxyURL = strings.TrimSpace(cfg.ProxyURL)
	if cfg.Credentials.Server == "" {
		cfg.Credentials.Server = "2"
	}
	return cfg, nil
}

// Save encrypts Cred and Token using AES-256-GCM and writes config.json atomically.
func (s *Store) Save(cfg AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cfg.AutoCheckinDelaySec <= 0 {
		cfg.AutoCheckinDelaySec = 10
	}
	if cfg.SignedNotifyMode == "" {
		cfg.SignedNotifyMode = "popup"
	}
	cfg.Language = NormalizeLanguage(cfg.Language)
	cfg.ProxyMode = NormalizeProxyMode(cfg.ProxyMode)
	cfg.ProxyURL = strings.TrimSpace(cfg.ProxyURL)

	diskCfg := cfg
	if strings.TrimSpace(diskCfg.Credentials.Cred) != "" || strings.TrimSpace(diskCfg.Credentials.Token) != "" {
		key, err := s.ensureMasterKeyLocked()
		if err != nil {
			return fmt.Errorf("init encryption key: %w", err)
		}
		if enc, err := encryptValue(key, diskCfg.Credentials.Cred); err != nil {
			return fmt.Errorf("encrypt cred: %w", err)
		} else {
			diskCfg.Credentials.Cred = enc
		}
		if enc, err := encryptValue(key, diskCfg.Credentials.Token); err != nil {
			return fmt.Errorf("encrypt token: %w", err)
		} else {
			diskCfg.Credentials.Token = enc
		}
	}

	raw, err := json.MarshalIndent(diskCfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func (s *Store) ensureMasterKeyLocked() ([]byte, error) {
	if len(s.masterKey) == 32 {
		return s.masterKey, nil
	}

	const secretName = "credential-master-key-v1"
	// 1. Prefer OS native credential store (macOS Keychain / Windows Credential Manager).
	if s.secretBackend != nil {
		if existing, err := s.secretBackend.Get(secretName); err == nil && len(existing) == 32 {
			s.masterKey = existing
			s.keySource = "os-keychain"
			return s.masterKey, nil
		}
	}

	// 2. Fallback: check local 0600 vault key file (preserves existing data if Keychain wasn't used).
	keyPath := filepath.Join(s.dir, keyFileName)
	if raw, err := os.ReadFile(keyPath); err == nil {
		if decoded, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); decErr == nil && len(decoded) == 32 {
			s.masterKey = decoded
			s.keySource = "local-vault"
			return s.masterKey, nil
		}
	}

	// 3. Generate a fresh 256-bit random master key.
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("generate random key: %w", err)
	}

	if s.secretBackend != nil {
		if err := s.secretBackend.Set(secretName, key); err == nil {
			s.masterKey = key
			s.keySource = "os-keychain"
			slog.Info("created credential encryption master key in OS keychain")
			return s.masterKey, nil
		} else {
			slog.Warn("OS keychain unavailable, falling back to local 0600 vault key", "err", err)
		}
	}

	encoded := base64.StdEncoding.EncodeToString(key)
	if err := os.WriteFile(keyPath, []byte(encoded), 0o600); err != nil {
		return nil, fmt.Errorf("write local vault key: %w", err)
	}
	s.masterKey = key
	s.keySource = "local-vault"
	slog.Info("created credential encryption master key in local vault", "path", keyPath)
	return s.masterKey, nil
}

func encryptValue(key []byte, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if strings.HasPrefix(plaintext, encPrefix) {
		return plaintext, nil
	}
	block, err := aes.NewCipher(deriveKey(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptIfNeeded(key []byte, value string) (string, error) {
	if value == "" || !strings.HasPrefix(value, encPrefix) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, encPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(deriveKey(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func deriveKey(master []byte) []byte {
	sum := sha256.Sum256(master)
	return sum[:]
}
