package scheduler

import (
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		dsn = "postgres://localhost:5432/portfolio_test?sslmode=disable"
	}
	adminDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	adminSQLDB, err := adminDB.DB()
	if err != nil {
		t.Fatal(err)
	}

	schema := "test_sched_" + uuid.New().String()
	if err := adminDB.Exec(fmt.Sprintf(`CREATE SCHEMA %q`, schema)).Error; err != nil {
		adminSQLDB.Close() //nolint:errcheck // best effort after setup failure
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after setup failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after setup failure
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{})
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after setup failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after setup failure
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after setup failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after setup failure
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB.Close()                                               //nolint:errcheck // test cleanup
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // test cleanup
		adminSQLDB.Close()                                          //nolint:errcheck // test cleanup
	})

	if err := db.AutoMigrate(
		&models.Portfolio{},
		&models.Holding{},
		&models.Setting{},
		&models.User{},
		&models.PortfolioRecord{},
		&models.AvailableFund{},
		&models.FundTransaction{},
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func setupTestRouter(db *gorm.DB) *marketsource.Router {
	return marketsource.NewRouter(db, map[string]marketsource.MarketSource{})
}

func TestSyncStatus(t *testing.T) {
	status := SyncStatus{
		LastSyncAt: time.Now(),
	}
	if status.Syncing {
		t.Error("expected Syncing to be false")
	}
	if status.LastSyncAt.IsZero() {
		t.Error("expected LastSyncAt to be set")
	}
}

func TestPriceScheduler_New(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()
	if !s.stopped {
		t.Error("expected scheduler to be stopped after Stop")
	}
}

func TestPriceScheduler_StopIdempotent(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()
	s.Stop()
	if !s.stopped {
		t.Error("expected scheduler to be stopped after double Stop")
	}
}

func TestPriceScheduler_TriggerSyncForPortfolio(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	if !s.TriggerSyncForPortfolio(uuid.MustParse("00000000-0000-0000-0000-000000000001"), uuid.MustParse("00000000-0000-0000-0000-000000000010")) {
		t.Error("expected first trigger to succeed")
	}
}

func TestPriceScheduler_ConcurrentTriggerSync_NoDuplicateStates(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	const goroutines = 100
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			s.TriggerSyncForPortfolio(uuid.MustParse("00000000-0000-0000-0000-000000000099"), uuid.MustParse("00000000-0000-0000-0000-000000000099"))
		}()
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	_, exists := s.states[syncKey(uuid.MustParse("00000000-0000-0000-0000-000000000099"), uuid.MustParse("00000000-0000-0000-0000-000000000099"))]
	s.mu.RUnlock()

	if count != 1 {
		t.Errorf("expected exactly 1 state entry, got %d (race condition!)", count)
	}
	if !exists {
		t.Error("expected state entry to exist")
	}
}

func TestPriceScheduler_ConcurrentTriggerSyncForPortfolioSync_NoDuplicateStates(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			s.TriggerSyncForPortfolioSync(uuid.MustParse("00000000-0000-0000-0000-000000000088"), uuid.MustParse("00000000-0000-0000-0000-000000000088"))
		}()
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	s.mu.RUnlock()

	if count != 1 {
		t.Errorf("expected exactly 1 state entry, got %d (race condition!)", count)
	}
}

func TestPriceScheduler_ConcurrentDifferentPortfolios(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			id := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", idx%26+1))
			s.TriggerSyncForPortfolio(id, id)
		}(i)
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	s.mu.RUnlock()

	if count > 26 {
		t.Errorf("expected at most 26 unique entries, got %d", count)
	}
}

func TestPriceScheduler_SetNotifier(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	n := NewNotifier(db, setupTestRouter(db))
	s.SetNotifier(n)
	if s.notifier != n {
		t.Error("expected notifier to be set")
	}
}

func TestPriceScheduler_TriggerSyncForPortfolioSync_ReturnsFalseWhenBusy(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	userID := uuid.New()
	portfolioID := uuid.New()
	key := syncKey(userID, portfolioID)

	s.mu.Lock()
	s.states[key] = &syncState{syncing: true}
	s.mu.Unlock()

	status, ok := s.TriggerSyncForPortfolioSync(userID, portfolioID)
	if ok {
		t.Fatal("expected ok=false when portfolio is already syncing")
	}
	if !status.Syncing {
		t.Fatal("expected Syncing=true in returned status")
	}
}

func TestPriceScheduler_StopPortfolioAndStopUser(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(db))
	s.Stop()

	userA := uuid.New()
	userB := uuid.New()
	p1 := uuid.New()
	p2 := uuid.New()
	p3 := uuid.New()

	s.mu.Lock()
	s.states[syncKey(userA, p1)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.states[syncKey(userA, p2)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.states[syncKey(userB, p3)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.mu.Unlock()

	s.StopPortfolio(userA, p1)
	s.mu.RLock()
	_, p1Exists := s.states[syncKey(userA, p1)]
	_, p2Exists := s.states[syncKey(userA, p2)]
	s.mu.RUnlock()
	if p1Exists || !p2Exists {
		t.Fatalf("expected only p1 removed, p1=%v p2=%v", p1Exists, p2Exists)
	}

	s.StopUser(userA)
	s.mu.RLock()
	_, p2After := s.states[syncKey(userA, p2)]
	_, p3After := s.states[syncKey(userB, p3)]
	s.mu.RUnlock()
	if p2After || !p3After {
		t.Fatalf("expected userA states removed and userB kept, p2=%v p3=%v", p2After, p3After)
	}
	s.StopUser(userB)
}
