package statecache

import (
	"testing"
	"time"

	"endfield-skport-checkin/internal/config"
	"endfield-skport-checkin/internal/skport"
)

func TestStateCacheTTLAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 30, 15, 0, 0, 0, cnLocation)

	store, err := NewStore(dir, true)
	if err != nil {
		t.Fatalf("NewStore err: %v", err)
	}
	store.Now = func() time.Time { return now }

	creds := config.Credentials{Cred: "c1", Token: "t1", GameID: "1001", Server: "2"}
	status := &skport.StatusResult{
		SignedToday: true,
		TodayReward: &skport.RewardItem{ID: "r1", Name: "折金票", Count: 3000},
		TodayRewards: []skport.RewardItem{
			{ID: "r1", Name: "折金票", Count: 3000},
			{ID: "r2", Name: "嵌晶玉", Count: 100},
		},
		Source: "real",
	}
	store.Put(creds, AuthValid, status, "")

	// Fresh read from a brand new store instance (simulating ephemeral restart).
	reloaded, err := NewStore(dir, true)
	if err != nil {
		t.Fatalf("NewStore reload err: %v", err)
	}
	reloaded.Now = func() time.Time { return now.Add(4*time.Minute + 59*time.Second) }

	got := reloaded.GetFresh(creds)
	if got == nil || got.Status == nil || !got.Status.SignedToday || got.AuthState != AuthValid || len(got.Status.TodayRewards) != 2 {
		t.Fatalf("expected fresh cached snapshot with 2 rewards within 5m, got %+v", got)
	}

	// Expired after 5 minutes.
	reloaded.Now = func() time.Time { return now.Add(5*time.Minute + time.Second) }
	if expired := reloaded.GetFresh(creds); expired != nil {
		t.Fatalf("expected nil after 5m TTL expiry, got %+v", expired)
	}

	// Account change invalidates cache immediately even within TTL.
	reloaded.Now = func() time.Time { return now.Add(1 * time.Minute) }
	otherCreds := config.Credentials{Cred: "c2", Token: "t2", GameID: "1001", Server: "2"}
	if gotOther := reloaded.GetFresh(otherCreds); gotOther != nil {
		t.Fatalf("expected nil for changed credentials, got %+v", gotOther)
	}

	// Crossing UTC+8 midnight invalidates cache even within 5m.
	late := time.Date(2026, 11, 30, 23, 58, 0, 0, cnLocation)
	store.Now = func() time.Time { return late }
	store.Put(creds, AuthValid, status, "")

	nextDayStore, _ := NewStore(dir, true)
	nextDayStore.Now = func() time.Time { return late.Add(3 * time.Minute) } // 00:01 next day
	if crossed := nextDayStore.GetFresh(creds); crossed != nil {
		t.Fatalf("expected nil after crossing UTC+8 midnight, got %+v", crossed)
	}
}
