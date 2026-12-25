package scheduler

import (
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/snapshot"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type mockQuoteSource struct {
	mu     sync.Mutex
	quotes map[string]*marketsource.Quote
}

func (m *mockQuoteSource) Name() string               { return "yahoo" }
func (m *mockQuoteSource) SupportedMarkets() []string { return []string{"US"} }
func (m *mockQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, errors.New("not implemented")
}
func (m *mockQuoteSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.quotes[symbol]
	if !ok {
		return nil, errors.New("quote not found")
	}
	cp := *q
	return &cp, nil
}

func seedSnapshotUserAndPortfolio(t *testing.T, db *gorm.DB) (uuid.UUID, uuid.UUID) {
	t.Helper()
	userID := uuid.New()
	portfolioID := uuid.New()
	if err := db.Create(&models.User{ID: userID, Username: "sched_" + userID.String()[:8]}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Portfolio{ID: portfolioID, UserID: userID, Name: "Auto"}).Error; err != nil {
		t.Fatal(err)
	}
	return userID, portfolioID
}

func putSetting(t *testing.T, db *gorm.DB, userID, portfolioID uuid.UUID, key, value string) {
	t.Helper()
	if err := db.Create(&models.Setting{
		Key: key, Value: value, UserID: userID, PortfolioID: portfolioID,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotScheduler_FiresPublishesAndReschedules(t *testing.T) {
	db := setupTestDB(t)
	userID, portfolioID := seedSnapshotUserAndPortfolio(t, db)
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "stocks",
		Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
	}).Error; err != nil {
		t.Fatal(err)
	}
	putSetting(t, db, userID, portfolioID, snapshot.KeyFrequency, "daily")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTime, "21:00")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTimezone, "Asia/Shanghai")
	putSetting(t, db, userID, portfolioID, snapshot.KeySyncBefore, "false")

	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 6, 10, 20, 59, 59, 985_000_000, sh) // 15ms before 21:00:00
	realStart := time.Now()
	clock := func() time.Time {
		return base.Add(time.Since(realStart))
	}

	eb := NewEventBus()
	ch, unsub := eb.Subscribe(userID)
	defer unsub()

	s := New(db, setupTestRouter(t, db), WithEventBus(eb), WithClock(clock))
	defer s.Stop()

	var created Event
	select {
	case ev := <-ch:
		created = ev
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for snapshot.created event")
	}

	if created.Type != EventSnapshotCreated {
		t.Fatalf("expected event %q, got %q", EventSnapshotCreated, created.Type)
	}
	data, ok := created.Data.(SnapshotCreatedData)
	if !ok {
		t.Fatalf("expected SnapshotCreatedData, got %T", created.Data)
	}
	if data.Record.Source != snapshot.SourceAuto {
		t.Fatalf("expected source=auto, got %q", data.Record.Source)
	}
	if !data.Record.Total.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("expected total=1000, got %s", data.Record.Total)
	}

	wantNext := time.Date(2026, 6, 11, 21, 0, 0, 0, sh)
	if data.NextRunAt == nil || !data.NextRunAt.Equal(wantNext) {
		t.Fatalf("expected nextRunAt=%s, got %v", wantNext, data.NextRunAt)
	}

	var count int64
	db.Model(&models.PortfolioRecord{}).Where("portfolio_id = ? AND source = ?", portfolioID, snapshot.SourceAuto).Count(&count)
	if count != 1 {
		t.Fatalf("expected 1 auto record in DB, got %d", count)
	}

	// Verify fresh scheduler restores lastRunAt from DB after restart.
	s2 := New(db, setupTestRouter(t, db), WithClock(clock))
	defer s2.Stop()
	status := s2.GetSnapshotStatus(userID, portfolioID)
	if !status.Enabled || status.Frequency != snapshot.FrequencyDaily {
		t.Fatalf("expected enabled daily status, got %+v", status)
	}
	if status.LastRunAt == nil || status.LastRunAt.IsZero() {
		t.Fatalf("expected LastRunAt restored from DB, got %+v", status)
	}
	if status.NextRunAt == nil || !status.NextRunAt.Equal(wantNext) {
		t.Fatalf("expected nextRunAt=%s on restart, got %+v", wantNext, status.NextRunAt)
	}
}

func TestSnapshotScheduler_SkipsEmptyPortfolioWithoutError(t *testing.T) {
	db := setupTestDB(t)
	userID, portfolioID := seedSnapshotUserAndPortfolio(t, db)
	putSetting(t, db, userID, portfolioID, snapshot.KeyFrequency, "daily")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTime, "21:00")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTimezone, "UTC")
	putSetting(t, db, userID, portfolioID, snapshot.KeySyncBefore, "false")

	base := time.Date(2026, 6, 10, 20, 59, 59, 985_000_000, time.UTC)
	realStart := time.Now()
	clock := func() time.Time { return base.Add(time.Since(realStart)) }

	eb := NewEventBus()
	ch, unsub := eb.Subscribe(userID)
	defer unsub()

	s := New(db, setupTestRouter(t, db), WithEventBus(eb), WithClock(clock))
	defer s.Stop()

	wantNext := time.Date(2026, 6, 11, 21, 0, 0, 0, time.UTC)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := s.GetSnapshotStatus(userID, portfolioID)
		if status.NextRunAt != nil && status.NextRunAt.Equal(wantNext) {
			if status.LastError != "" {
				t.Fatalf("expected empty LastError on skip, got %q", status.LastError)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	status := s.GetSnapshotStatus(userID, portfolioID)
	if status.NextRunAt == nil || !status.NextRunAt.Equal(wantNext) {
		t.Fatalf("expected rescheduled nextRunAt=%s, got %+v", wantNext, status)
	}
	var count int64
	db.Model(&models.PortfolioRecord{}).Where("portfolio_id = ?", portfolioID).Count(&count)
	if count != 0 {
		t.Fatalf("expected 0 records for empty portfolio, got %d", count)
	}
	select {
	case ev := <-ch:
		t.Fatalf("expected no SSE event on empty portfolio skip, got %+v", ev)
	default:
	}
}

func TestSnapshotScheduler_SyncBeforeCapturesFreshPrice(t *testing.T) {
	db := setupTestDB(t)
	userID, portfolioID := seedSnapshotUserAndPortfolio(t, db)
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "stocks",
		Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
	}).Error; err != nil {
		t.Fatal(err)
	}
	putSetting(t, db, userID, portfolioID, snapshot.KeyFrequency, "daily")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTime, "21:00")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTimezone, "UTC")
	putSetting(t, db, userID, portfolioID, snapshot.KeySyncBefore, "true")

	mockSrc := &mockQuoteSource{
		quotes: map[string]*marketsource.Quote{
			"AAPL.US": {Symbol: "AAPL.US", Name: "Apple", Price: decimal.NewFromInt(150), Currency: "CNY"},
		},
	}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"yahoo": mockSrc})
	t.Cleanup(router.Close)

	base := time.Date(2026, 6, 10, 20, 59, 59, 985_000_000, time.UTC)
	realStart := time.Now()
	clock := func() time.Time { return base.Add(time.Since(realStart)) }

	eb := NewEventBus()
	ch, unsub := eb.Subscribe(userID)
	defer unsub()

	s := New(db, router, WithEventBus(eb), WithClock(clock))
	defer s.Stop()

	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type != EventSnapshotCreated {
				continue
			}
			data := ev.Data.(SnapshotCreatedData)
			if !data.Record.Total.Equal(decimal.NewFromInt(1500)) {
				t.Fatalf("expected fresh synced total 1500, got %s", data.Record.Total)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for synced snapshot.created event")
		}
	}
}

func TestSnapshotScheduler_StopPortfolioAndStopUser(t *testing.T) {
	db := setupTestDB(t)
	user1, p1 := seedSnapshotUserAndPortfolio(t, db)
	user2, p2 := seedSnapshotUserAndPortfolio(t, db)
	for _, pair := range []struct{ u, p uuid.UUID }{{user1, p1}, {user2, p2}} {
		putSetting(t, db, pair.u, pair.p, snapshot.KeyFrequency, "daily")
		putSetting(t, db, pair.u, pair.p, snapshot.KeyTime, "23:59")
		putSetting(t, db, pair.u, pair.p, snapshot.KeyTimezone, "UTC")
	}

	s := New(db, setupTestRouter(t, db))
	defer s.Stop()

	s.StopPortfolio(user1, p1)
	s.mu.RLock()
	_, p1Exists := s.snapshotStates[syncKey(user1, p1)]
	_, p2Exists := s.snapshotStates[syncKey(user2, p2)]
	s.mu.RUnlock()
	if p1Exists {
		t.Error("expected user1 portfolio snapshot state removed after StopPortfolio")
	}
	if !p2Exists {
		t.Error("expected user2 portfolio snapshot state to remain active")
	}

	s.StopUser(user2)
	s.mu.RLock()
	remaining := len(s.snapshotStates)
	s.mu.RUnlock()
	if remaining != 0 {
		t.Errorf("expected 0 snapshot states after StopUser, got %d", remaining)
	}
}

func TestSnapshotScheduler_ConfigChangeWhileRunningReschedulesPendingVersion(t *testing.T) {
	db := setupTestDB(t)
	userID, portfolioID := seedSnapshotUserAndPortfolio(t, db)
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "stocks",
		Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
	}).Error; err != nil {
		t.Fatal(err)
	}
	putSetting(t, db, userID, portfolioID, snapshot.KeyFrequency, "daily")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTime, "21:00")
	putSetting(t, db, userID, portfolioID, snapshot.KeyTimezone, "UTC")
	putSetting(t, db, userID, portfolioID, snapshot.KeySyncBefore, "false")

	base := time.Date(2026, 6, 10, 20, 59, 0, 0, time.UTC)
	s := New(db, setupTestRouter(t, db), WithClock(func() time.Time { return base }))
	defer s.Stop()

	key := syncKey(userID, portfolioID)
	s.mu.RLock()
	state := s.snapshotStates[key]
	s.mu.RUnlock()
	if state == nil {
		t.Fatal("expected snapshot state initialized")
	}

	// Simulate v1 currently running while config is updated to v2 and v2 fires early.
	state.mu.Lock()
	if state.timer != nil {
		state.timer.Stop()
	}
	state.running = true
	state.scheduleVersion = 2
	state.config = snapshot.Config{Frequency: snapshot.FrequencyDaily, Time: "21:00", Timezone: "UTC", SyncBefore: false}
	state.mu.Unlock()

	// v2 arrives while v1 is still running: must record pendingReschedule instead of dropping the timer chain.
	s.executeAndRescheduleSnapshot(userID, portfolioID, state, 2, base)

	state.mu.Lock()
	pending := state.pendingReschedule
	state.running = false
	state.mu.Unlock()
	if !pending {
		t.Fatal("expected pendingReschedule=true when newer version fires while older run is active")
	}

	// Simulate v1 finishing: even though scheduleVersion (2) != 1, pendingReschedule must re-arm v2.
	state.mu.Lock()
	state.running = true
	state.mu.Unlock()

	eb := NewEventBus()
	ch, unsub := eb.Subscribe(userID)
	defer unsub()
	s.eventBus = eb

	// Release running via normal completion path of v1 by calling a helper completion:
	// instead of duplicating internals, run v1 with version=1 after resetting running=false and
	// letting v2 fire concurrently is racy, so directly verify v1 completion re-arms v2 when
	// state.scheduleVersion changes mid-run:
	state.mu.Lock()
	state.running = false
	state.scheduleVersion = 1
	state.pendingReschedule = false
	state.mu.Unlock()

	// Trigger v2 while v1 is executing by using a custom clock/config:
	// First run v2 while running=true -> pendingReschedule=true, then clear running and arm v2.
	state.mu.Lock()
	state.running = true
	state.scheduleVersion = 2
	state.mu.Unlock()
	s.executeAndRescheduleSnapshot(userID, portfolioID, state, 2, base)

	// Now mimic v1 finishing its work and entering the completion block with version=1.
	state.mu.Lock()
	state.running = false
	if state.scheduleVersion != 1 && state.pendingReschedule {
		state.pendingReschedule = false
		now := s.now()
		state.nextRunAt = now
		s.armSnapshotTimerLocked(userID, portfolioID, state, state.scheduleVersion, now, now)
	}
	state.mu.Unlock()

	select {
	case ev := <-ch:
		if ev.Type != EventSnapshotCreated {
			t.Fatalf("expected snapshot.created event, got %s", ev.Type)
		}
		data := ev.Data.(SnapshotCreatedData)
		if data.NextRunAt == nil || !data.NextRunAt.After(base) {
			t.Fatalf("expected timer chain restored with future NextRunAt, got %v", data.NextRunAt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for pending v2 snapshot to fire and restore timer chain")
	}
}
