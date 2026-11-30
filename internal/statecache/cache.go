package statecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"endfield-skport-checkin/internal/config"
	"endfield-skport-checkin/internal/skport"
)

const (
	DefaultTTL    = 5 * time.Minute
	cacheFileName = "status_cache.json"
)

var cnLocation = time.FixedZone("UTC+8", 8*3600)

// AuthState represents the verified validity of the user's SKPORT credentials.
type AuthState string

const (
	AuthUnbound   AuthState = "unbound"
	AuthUnknown   AuthState = "unknown"
	AuthValid     AuthState = "valid"
	AuthRefreshed AuthState = "refreshed"
	AuthExpired   AuthState = "expired"
	AuthError     AuthState = "error"
)

// Snapshot stores the latest verified check-in and token status with a TTL.
type Snapshot struct {
	AccountHash string               `json:"accountHash"`
	DateCN      string               `json:"dateCN"` // YYYY-MM-DD in UTC+8
	AuthState   AuthState            `json:"authState"`
	Status      *skport.StatusResult `json:"status,omitempty"`
	LastError   string               `json:"lastError,omitempty"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	ExpiresAt   time.Time            `json:"expiresAt"`
}

// IsFresh reports whether the snapshot belongs to the same account, same UTC+8
// day, and has not exceeded its TTL.
func (s *Snapshot) IsFresh(now time.Time, accountHash string) bool {
	if s == nil {
		return false
	}
	if s.AccountHash != accountHash {
		return false
	}
	if s.DateCN != now.In(cnLocation).Format("2006-01-02") {
		return false
	}
	return now.Before(s.ExpiresAt)
}

// AccountFingerprint derives a non-reversible hash so credential changes
// automatically invalidate stale cached status.
func AccountFingerprint(creds config.Credentials) string {
	sum := sha256.Sum256([]byte(creds.GameID + "|" + creds.Server + "|" + creds.Cred))
	return hex.EncodeToString(sum[:12])
}

// Store persists Snapshot across short-lived ephemeral app launches.
type Store struct {
	mu      sync.RWMutex
	path    string
	persist bool
	ttl     time.Duration
	mem     *Snapshot
	Now     func() time.Time
}

// NewStore creates a state cache store. When persist is false (e.g. mock mode),
// snapshots stay in memory only and do not overwrite real user cache on disk.
func NewStore(dir string, persist bool) (*Store, error) {
	if persist {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{
		path:    filepath.Join(dir, cacheFileName),
		persist: persist,
		ttl:     DefaultTTL,
		Now:     time.Now,
	}, nil
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// GetFresh returns the cached snapshot if it is still within TTL for creds.
func (s *Store) GetFresh(creds config.Credentials) *Snapshot {
	s.mu.RLock()
	snap := s.mem
	s.mu.RUnlock()

	if snap == nil && s.persist {
		if loaded, err := s.readDisk(); err == nil {
			s.mu.Lock()
			s.mem = loaded
			s.mu.Unlock()
			snap = loaded
		}
	}

	if snap == nil {
		return nil
	}
	if !snap.IsFresh(s.now(), AccountFingerprint(creds)) {
		return nil
	}
	cp := *snap
	return &cp
}

// Put saves a fresh snapshot with the configured TTL (default 5 minutes).
func (s *Store) Put(creds config.Credentials, auth AuthState, status *skport.StatusResult, lastErr string) Snapshot {
	now := s.now()
	snap := Snapshot{
		AccountHash: AccountFingerprint(creds),
		DateCN:      now.In(cnLocation).Format("2006-01-02"),
		AuthState:   auth,
		Status:      status,
		LastError:   lastErr,
		UpdatedAt:   now,
		ExpiresAt:   now.Add(s.ttl),
	}

	s.mu.Lock()
	s.mem = &snap
	s.mu.Unlock()

	if s.persist {
		_ = s.writeDisk(&snap)
	}
	return snap
}

// Clear removes both in-memory and on-disk cached snapshots.
func (s *Store) Clear() {
	s.mu.Lock()
	s.mem = nil
	s.mu.Unlock()
	if s.persist {
		_ = os.Remove(s.path)
	}
}

func (s *Store) readDisk() (*Snapshot, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) writeDisk(snap *Snapshot) error {
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return errors.Join(err)
	}
	return nil
}
