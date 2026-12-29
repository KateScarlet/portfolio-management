package notifications

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestStateKey(t *testing.T) {
	u := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	p := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	want := "00000000-0000-0000-0000-000000000001:00000000-0000-0000-0000-000000000002"
	if got := StateKey(u, p); got != want {
		t.Fatalf("StateKey() = %q, want %q", got, want)
	}
}

func TestCurrencySymbol(t *testing.T) {
	cases := []struct {
		currency string
		want     string
	}{
		{"CNY", "¥"},
		{"", "¥"},
		{"JPY", "¥"},
		{"USD", "$"},
		{"HKD", "HK$"},
		{"EUR", "€"},
		{"GBP", "£"},
		{"SGD", "SGD "},
	}
	for _, tc := range cases {
		if got := CurrencySymbol(tc.currency); got != tc.want {
			t.Errorf("CurrencySymbol(%q) = %q, want %q", tc.currency, got, tc.want)
		}
	}
}

func TestIsFeatureEnabled(t *testing.T) {
	if !IsFeatureEnabled(nil, "alertPrice") {
		t.Fatal("expected nil settings to default to enabled")
	}
	if !IsFeatureEnabled(map[string]string{"alertPrice": "true"}, "alertPrice") {
		t.Fatal("expected explicit true to be enabled")
	}
	if IsFeatureEnabled(map[string]string{"alertPrice": "false"}, "alertPrice") {
		t.Fatal("expected explicit false to be disabled")
	}
}

func TestParseThreshold(t *testing.T) {
	// Default threshold when no keys match.
	if got := ParseThreshold(nil, "a", "b"); !got.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected default 5, got %s", got)
	}

	// First valid key wins in priority order; invalid numeric string is skipped.
	settings := map[string]string{
		"primary":  "not-a-number",
		"fallback": "3.5",
		"later":    "10",
	}
	if got := ParseThreshold(settings, "missing", "primary", "fallback", "later"); !got.Equal(decimal.RequireFromString("3.5")) {
		t.Fatalf("expected 3.5, got %s", got)
	}
}

func TestLoadSettingsAndIsEnabled(t *testing.T) {
	db := setupNotificationTestDB(t)
	userID := uuid.New()
	pid := uuid.New()

	if err := db.Create(&models.Setting{
		Key: "barkEnabled", Value: "true", UserID: userID, PortfolioID: pid,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Setting{
		Key: "tgEnabled", Value: "false", UserID: userID, PortfolioID: pid,
	}).Error; err != nil {
		t.Fatal(err)
	}

	all := LoadPortfolioSettings(db, pid)
	if len(all) != 2 || all["barkEnabled"] != "true" || all["tgEnabled"] != "false" {
		t.Fatalf("unexpected portfolio settings: %+v", all)
	}

	if got := LoadSetting(db, userID, pid, "barkEnabled"); got != "true" {
		t.Fatalf("expected true, got %q", got)
	}
	if got := LoadSetting(db, userID, pid, "missingKey"); got != "" {
		t.Fatalf("expected empty string for missing key, got %q", got)
	}

	if !IsEnabled(db, userID, pid, "barkEnabled") {
		t.Fatal("expected barkEnabled to be true")
	}
	if IsEnabled(db, userID, pid, "tgEnabled") {
		t.Fatal("expected tgEnabled to be false")
	}
	if IsEnabled(db, userID, pid, "unsetKey") {
		t.Fatal("expected unsetKey to be false")
	}
}

func TestShouldSendSummary(t *testing.T) {
	db := setupNotificationTestDB(t)
	userID := uuid.New()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	seed := func(enabled, interval string) uuid.UUID {
		pid := uuid.New()
		if enabled != "" {
			if err := db.Create(&models.Setting{Key: "summaryEnabled", Value: enabled, UserID: userID, PortfolioID: pid}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if interval != "" {
			if err := db.Create(&models.Setting{Key: "summaryInterval", Value: interval, UserID: userID, PortfolioID: pid}).Error; err != nil {
				t.Fatal(err)
			}
		}
		return pid
	}

	// Disabled feature returns false even with daily interval.
	pDisabled := seed("false", "daily")
	if ShouldSendSummary(db, userID, pDisabled, "summaryEnabled", "summaryInterval", time.Time{}, now) {
		t.Fatal("expected disabled summary to return false")
	}

	// Empty interval returns false.
	pEmpty := seed("true", "")
	if ShouldSendSummary(db, userID, pEmpty, "summaryEnabled", "summaryInterval", time.Time{}, now) {
		t.Fatal("expected empty interval to return false")
	}

	// Daily interval: first send (zero lastTime), < 24h, >= 24h.
	pDaily := seed("true", "daily")
	if !ShouldSendSummary(db, userID, pDaily, "summaryEnabled", "summaryInterval", time.Time{}, now) {
		t.Fatal("expected first daily summary to send")
	}
	if ShouldSendSummary(db, userID, pDaily, "summaryEnabled", "summaryInterval", now.Add(-23*time.Hour), now) {
		t.Fatal("expected daily summary within 24h to be skipped")
	}
	if !ShouldSendSummary(db, userID, pDaily, "summaryEnabled", "summaryInterval", now.Add(-24*time.Hour), now) {
		t.Fatal("expected daily summary at 24h boundary to send")
	}

	// Weekly interval: first send, < 7d, >= 7d.
	pWeekly := seed("true", "weekly")
	if !ShouldSendSummary(db, userID, pWeekly, "summaryEnabled", "summaryInterval", time.Time{}, now) {
		t.Fatal("expected first weekly summary to send")
	}
	if ShouldSendSummary(db, userID, pWeekly, "summaryEnabled", "summaryInterval", now.Add(-6*24*time.Hour), now) {
		t.Fatal("expected weekly summary within 7 days to be skipped")
	}
	if !ShouldSendSummary(db, userID, pWeekly, "summaryEnabled", "summaryInterval", now.Add(-7*24*time.Hour), now) {
		t.Fatal("expected weekly summary at 7-day boundary to send")
	}

	// Unknown interval returns false.
	pUnknown := seed("true", "monthly")
	if ShouldSendSummary(db, userID, pUnknown, "summaryEnabled", "summaryInterval", time.Time{}, now) {
		t.Fatal("expected unsupported interval to return false")
	}
}

func TestClientCache_HitRotateErrorDeleteAndConcurrency(t *testing.T) {
	cache := NewClientCache[string, string]()
	var builds atomic.Int32

	// Initial build and cache hit.
	v1, err := cache.GetOrCreate("k1", "cred-v1", func() (string, error) {
		builds.Add(1)
		return "client-1", nil
	})
	if err != nil || v1 != "client-1" || builds.Load() != 1 {
		t.Fatalf("unexpected initial build: v=%q err=%v builds=%d", v1, err, builds.Load())
	}

	v2, err := cache.GetOrCreate("k1", "cred-v1", func() (string, error) {
		builds.Add(1)
		return "should-not-build", nil
	})
	if err != nil || v2 != "client-1" || builds.Load() != 1 {
		t.Fatalf("expected cache hit: v=%q err=%v builds=%d", v2, err, builds.Load())
	}

	// Credential change triggers rebuild.
	v3, err := cache.GetOrCreate("k1", "cred-v2", func() (string, error) {
		builds.Add(1)
		return "client-2", nil
	})
	if err != nil || v3 != "client-2" || builds.Load() != 2 {
		t.Fatalf("expected rebuild on cred change: v=%q err=%v builds=%d", v3, err, builds.Load())
	}

	// Build error does not overwrite existing cached entry.
	if _, err := cache.GetOrCreate("k1", "cred-v3", func() (string, error) {
		return "", errors.New("boom")
	}); err == nil {
		t.Fatal("expected error from failing build")
	}
	vAfterErr, err := cache.GetOrCreate("k1", "cred-v2", func() (string, error) {
		builds.Add(1)
		return "rebuilt", nil
	})
	if err != nil || vAfterErr != "client-2" || builds.Load() != 2 {
		t.Fatalf("expected previous cached client to remain after failed build: v=%q err=%v builds=%d", vAfterErr, err, builds.Load())
	}

	// Delete evicts entry.
	cache.Delete("k1")
	v4, err := cache.GetOrCreate("k1", "cred-v2", func() (string, error) {
		builds.Add(1)
		return "client-3", nil
	})
	if err != nil || v4 != "client-3" || builds.Load() != 3 {
		t.Fatalf("expected rebuild after Delete: v=%q err=%v builds=%d", v4, err, builds.Load())
	}

	// Concurrent reads/writes are race-free.
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			_, _ = cache.GetOrCreate("k-concurrent", "c1", func() (string, error) { return "ok", nil })
			cache.Delete("k-concurrent")
		})
	}
	wg.Wait()
}

func TestClientCache_OnEvictAndDeleteIf(t *testing.T) {
	var mu sync.Mutex
	var evicted []string
	cache := NewClientCacheWithEvict[string, string](func(v string) {
		mu.Lock()
		evicted = append(evicted, v)
		mu.Unlock()
	})

	_, _ = cache.GetOrCreate("u1:p1", "c1", func() (string, error) { return "u1-p1-v1", nil })
	_, _ = cache.GetOrCreate("u1:p2", "c1", func() (string, error) { return "u1-p2-v1", nil })
	_, _ = cache.GetOrCreate("u2:p1", "c1", func() (string, error) { return "u2-p1-v1", nil })

	// Replace u1:p1 -> evicts u1-p1-v1
	_, _ = cache.GetOrCreate("u1:p1", "c2", func() (string, error) { return "u1-p1-v2", nil })
	// Delete u2:p1 -> evicts u2-p1-v1
	cache.Delete("u2:p1")
	// DeleteIf u1: -> evicts u1-p1-v2 and u1-p2-v1
	cache.DeleteIf(func(k string) bool { return strings.HasPrefix(k, "u1:") })

	slices.Sort(evicted)
	want := []string{"u1-p1-v1", "u1-p1-v2", "u1-p2-v1", "u2-p1-v1"}
	if !slices.Equal(evicted, want) {
		t.Fatalf("evicted = %v, want %v", evicted, want)
	}
}
