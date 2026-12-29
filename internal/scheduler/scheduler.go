package scheduler

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type SyncStatus struct {
	LastSyncAt  time.Time `json:"lastSyncAt"`
	LastSyncErr string    `json:"lastSyncErr,omitempty"`
	Syncing     bool      `json:"syncing"`
}

type PriceScheduler struct {
	db             *gorm.DB
	router         *marketsource.Router
	mu             sync.RWMutex
	states         map[string]*syncState
	snapshotStates map[string]*snapshotState
	nowFunc        func() time.Time
	notifier       *Notifier
	eventBus       *EventBus
	stopCh         chan struct{}
	stopped        bool
}

type syncState struct {
	interval        time.Duration
	lastSyncAt      time.Time
	lastSyncErr     string
	syncing         bool
	syncDone        chan struct{}
	timer           *time.Timer
	scheduleVersion uint64
	mu              sync.Mutex
}

func syncKey(userID, portfolioID uuid.UUID) string {
	return userID.String() + ":" + portfolioID.String()
}

type Option func(*PriceScheduler)

func WithNotifier(n *Notifier) Option {
	return func(s *PriceScheduler) {
		s.notifier = n
	}
}

func WithEventBus(eb *EventBus) Option {
	return func(s *PriceScheduler) {
		s.eventBus = eb
	}
}

func WithClock(fn func() time.Time) Option {
	return func(s *PriceScheduler) {
		if fn != nil {
			s.nowFunc = fn
		}
	}
}

func New(db *gorm.DB, router *marketsource.Router, opts ...Option) *PriceScheduler {
	s := &PriceScheduler{
		db:             db,
		router:         router,
		states:         make(map[string]*syncState),
		snapshotStates: make(map[string]*snapshotState),
		nowFunc:        time.Now,
		stopCh:         make(chan struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	s.Start()
	return s
}

func (s *PriceScheduler) Start() {
	s.mu.Lock()
	if s.stopped {
		s.stopped = false
		s.stopCh = make(chan struct{})
	}
	s.mu.Unlock()

	slog.Info("scheduler starting")
	s.loadAndScheduleAll()
}

func (s *PriceScheduler) Stop() {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	close(s.stopCh)
	for key, state := range s.states {
		state.mu.Lock()
		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		state.scheduleVersion++
		state.mu.Unlock()
		delete(s.states, key)
	}
	for key, st := range s.snapshotStates {
		st.mu.Lock()
		if st.timer != nil {
			st.timer.Stop()
			st.timer = nil
		}
		st.scheduleVersion++
		st.mu.Unlock()
		delete(s.snapshotStates, key)
	}
	s.mu.Unlock()
	slog.Info("scheduler stopped")
}

func (s *PriceScheduler) loadAndScheduleAll() {
	var portfolios []models.Portfolio
	if err := s.db.Find(&portfolios).Error; err != nil {
		slog.Error("failed to query portfolios", "error", err)
		return
	}

	for _, p := range portfolios {
		s.schedulePortfolio(p.UserID, p.ID)
		s.scheduleSnapshotPortfolio(p.UserID, p.ID)
	}
}

func (s *PriceScheduler) schedulePortfolio(userID, portfolioID uuid.UUID) {
	var setting models.Setting
	if err := s.db.Where(`"key" = ? AND portfolio_id = ?`, "syncInterval", portfolioID).First(&setting).Error; err != nil {
		return
	}

	interval, err := strconv.Atoi(setting.Value)
	if err != nil || interval <= 0 {
		s.stopSchedule(userID, portfolioID)
		return
	}
	if interval > models.MaxSyncIntervalMinutes {
		slog.Warn("portfolio syncInterval exceeds maximum; stopping schedule", "userId", userID, "portfolioId", portfolioID, "syncInterval", interval, "max", models.MaxSyncIntervalMinutes)
		s.stopSchedule(userID, portfolioID)
		return
	}

	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	state, exists := s.states[key]
	if !exists {
		state = &syncState{
			interval: time.Duration(interval) * time.Minute,
		}
		s.states[key] = state
	}

	state.mu.Lock()
	state.interval = time.Duration(interval) * time.Minute
	if state.timer != nil {
		state.timer.Stop()
	}

	state.scheduleVersion++
	version := state.scheduleVersion

	var delay time.Duration
	if state.lastSyncAt.IsZero() {
		delay = 0
	} else {
		elapsed := max(s.now().Sub(state.lastSyncAt), 0)
		if elapsed >= state.interval {
			delay = 0
		} else {
			delay = state.interval - elapsed
		}
	}

	state.timer = time.AfterFunc(delay, func() {
		s.syncAndReschedule(userID, portfolioID, state, version)
	})
	state.mu.Unlock()
	s.mu.Unlock()

	slog.Info("scheduled portfolio sync", "userId", userID.String(), "portfolioId", portfolioID.String(), "delay", delay)
}

func (s *PriceScheduler) stopSchedule(userID, portfolioID uuid.UUID) {
	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	state, exists := s.states[key]
	if exists {
		state.mu.Lock()
		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		state.scheduleVersion++
		state.mu.Unlock()
		delete(s.states, key)
	}
	s.mu.Unlock()

	if exists {
		slog.Info("stopped portfolio sync", "userId", userID.String(), "portfolioId", portfolioID.String())
	}
}

// StopPortfolio stops scheduled syncs and cleans up state for a deleted portfolio.
func (s *PriceScheduler) StopPortfolio(userID, portfolioID uuid.UUID) {
	s.stopSchedule(userID, portfolioID)
	s.stopSnapshotSchedule(userID, portfolioID)
	if n := s.getNotifier(); n != nil {
		n.CleanupPortfolio(userID, portfolioID)
	}
}

// StopUser stops all scheduled syncs and cleans up state for a deleted user.
func (s *PriceScheduler) StopUser(userID uuid.UUID) {
	prefix := userID.String() + ":"
	stoppedCount := 0
	s.mu.Lock()
	for key, state := range s.states {
		if len(key) < len(prefix) || key[:len(prefix)] != prefix {
			continue
		}
		state.mu.Lock()
		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		state.scheduleVersion++
		state.mu.Unlock()
		delete(s.states, key)
		stoppedCount++
	}
	for key, st := range s.snapshotStates {
		if len(key) < len(prefix) || key[:len(prefix)] != prefix {
			continue
		}
		st.mu.Lock()
		if st.timer != nil {
			st.timer.Stop()
			st.timer = nil
		}
		st.scheduleVersion++
		st.nextRunAt = time.Time{}
		st.mu.Unlock()
		delete(s.snapshotStates, key)
	}
	n := s.notifier
	s.mu.Unlock()

	if n != nil {
		n.CleanupUser(userID)
	}
	if stoppedCount > 0 {
		slog.Info("stopped user portfolio syncs", "userId", userID.String(), "count", stoppedCount)
	}
}

func (s *PriceScheduler) syncAndReschedule(userID, portfolioID uuid.UUID, state *syncState, version uint64) {
	if s.isStopped() {
		return
	}

	s.syncPortfolio(userID, portfolioID, state)

	s.mu.RLock()
	stopped := s.stopped
	state.mu.Lock()
	if !stopped && state.scheduleVersion == version && state.timer != nil {
		state.timer = time.AfterFunc(state.interval, func() {
			s.syncAndReschedule(userID, portfolioID, state, version)
		})
	}
	state.mu.Unlock()
	s.mu.RUnlock()
}

func (s *PriceScheduler) isStopped() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stopped
}

// PriceKey uniquely identifies a quoted instrument across markets.
type PriceKey struct {
	Symbol string
	Market string
}

type syncResult struct {
	key      PriceKey
	holdings []*models.Holding
	result   *marketsource.Quote
	err      error
}

type holdingPriceUpdate struct {
	holding *models.Holding
	price   decimal.Decimal
	name    string
}

const (
	maxConcurrentFetch = 5
	fetchRateLimit     = 50 * time.Millisecond
)

func (s *PriceScheduler) syncPortfolio(userID, portfolioID uuid.UUID, state *syncState) {
	state.mu.Lock()
	if state.syncing {
		state.mu.Unlock()
		return
	}
	state.syncing = true
	state.syncDone = make(chan struct{})
	state.mu.Unlock()

	s.runSyncPortfolio(userID, portfolioID, state)
}

func (s *PriceScheduler) runSyncPortfolio(userID, portfolioID uuid.UUID, state *syncState) {
	s.publishEvent(userID, portfolioID, EventSyncStarted, SyncStartedData{})

	defer func() {
		state.mu.Lock()
		state.syncing = false
		if state.syncDone != nil {
			close(state.syncDone)
			state.syncDone = nil
		}
		state.mu.Unlock()
	}()

	slog.Info("starting price sync", "userId", userID.String(), "portfolioId", portfolioID.String())

	var holdings []models.Holding
	if err := s.db.Where("portfolio_id = ? AND symbol != '' AND hidden = ?", portfolioID, false).Find(&holdings).Error; err != nil {
		state.mu.Lock()
		state.lastSyncErr = err.Error()
		state.mu.Unlock()
		slog.Error("failed to query holdings", "userId", userID.String(), "portfolioId", portfolioID.String(), "error", err)
		s.publishEvent(userID, portfolioID, EventSyncFailed, SyncFailedData{Error: err.Error()})
		return
	}

	if len(holdings) == 0 {
		slog.Info("no holdings with symbols to sync", "userId", userID.String(), "portfolioId", portfolioID.String())
		state.mu.Lock()
		state.lastSyncAt = s.now()
		state.lastSyncErr = ""
		lastSyncAt := state.lastSyncAt
		state.mu.Unlock()
		s.publishEvent(userID, portfolioID, EventSyncCompleted, SyncCompletedData{
			LastSyncAt:  lastSyncAt,
			SyncedCount: 0,
			FailedCount: 0,
		})
		return
	}

	synced := 0
	failed := 0
	syncedPrices := make(map[PriceKey]decimal.Decimal)
	holdingUpdates := make([]HoldingUpdate, 0, len(holdings))

	// Deduplicate quote fetches by (symbol, market) across accounts in the same portfolio.
	grouped := make(map[PriceKey][]*models.Holding, len(holdings))
	uniqueKeys := make([]PriceKey, 0, len(holdings))
	for i := range holdings {
		k := PriceKey{Symbol: holdings[i].Symbol, Market: holdings[i].Market}
		if _, exists := grouped[k]; !exists {
			uniqueKeys = append(uniqueKeys, k)
		}
		grouped[k] = append(grouped[k], &holdings[i])
	}

	sem := make(chan struct{}, maxConcurrentFetch)
	results := make(chan syncResult, len(uniqueKeys))

	var wg sync.WaitGroup
	for i, k := range uniqueKeys {
		wg.Add(1)
		sem <- struct{}{}
		go func(key PriceKey, hs []*models.Holding) {
			defer func() {
				<-sem
				wg.Done()
			}()
			result, err := s.router.FetchQuote(userID, key.Symbol, key.Market)
			results <- syncResult{key: key, holdings: hs, result: result, err: err}
		}(k, grouped[k])
		if i < len(uniqueKeys)-1 {
			time.Sleep(fetchRateLimit)
		}
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	pendingUpdates := make([]holdingPriceUpdate, 0, len(holdings))
	for r := range results {
		if r.err != nil {
			slog.Error("failed to fetch price", "userId", userID.String(), "portfolioId", portfolioID.String(), "symbol", r.key.Symbol, "market", r.key.Market, "affectedHoldings", len(r.holdings), "error", r.err)
			failed += len(r.holdings)
			continue
		}
		resolvedName := ""
		lookedUpName := false
		for _, h := range r.holdings {
			u := holdingPriceUpdate{
				holding: h,
				price:   r.result.Price,
			}
			mkt := strings.ToUpper(strings.TrimSpace(h.Market))
			if mkt != "" && mkt != "CRYPTO" {
				if needName, suffix := splitDisplayNameForEnrichment(h.Name, h.Symbol); needName {
					if !lookedUpName {
						lookedUpName = true
						if qName := strings.TrimSpace(r.result.Name); qName != "" && !marketsource.IsRawSymbolName(qName, r.key.Symbol) {
							resolvedName = qName
						} else {
							resolvedName, _ = s.router.ResolveDisplayName(userID, r.key.Symbol, r.key.Market)
						}
					}
					if resolvedName != "" {
						u.name = resolvedName + suffix
					}
				}
			}
			pendingUpdates = append(pendingUpdates, u)
		}
	}

	if len(pendingUpdates) > 0 {
		if err := s.batchUpdateHoldingPrices(portfolioID, pendingUpdates); err != nil {
			slog.Error("failed to batch update holdings", "userId", userID.String(), "portfolioId", portfolioID.String(), "count", len(pendingUpdates), "error", err)
			failed += len(pendingUpdates)
		} else {
			for _, u := range pendingUpdates {
				synced++
				syncedPrices[PriceKey{Symbol: u.holding.Symbol, Market: u.holding.Market}] = u.price
				holdingUpdates = append(holdingUpdates, HoldingUpdate{
					HoldingID: u.holding.ID.String(),
					Symbol:    u.holding.Symbol,
					Market:    u.holding.Market,
					Currency:  u.holding.Currency,
					Price:     u.price.String(),
					Value:     u.holding.Shares.Mul(u.price).String(),
				})
				slog.Debug("synced holding", "userId", userID.String(), "portfolioId", portfolioID.String(), "name", u.holding.Name, "symbol", u.holding.Symbol, "price", u.price)
			}
		}
	}

	state.mu.Lock()
	state.lastSyncAt = s.now()
	if failed > 0 {
		state.lastSyncErr = fmt.Sprintf("%d/%d failed", failed, synced+failed)
	} else {
		state.lastSyncErr = ""
	}
	lastSyncAt := state.lastSyncAt
	lastSyncErr := state.lastSyncErr
	state.mu.Unlock()

	slog.Info("sync completed", "userId", userID.String(), "portfolioId", portfolioID.String(), "synced", synced, "failed", failed)

	if lastSyncErr != "" {
		s.publishEvent(userID, portfolioID, EventSyncFailed, SyncFailedData{Error: lastSyncErr})
	} else {
		s.publishEvent(userID, portfolioID, EventSyncCompleted, SyncCompletedData{
			LastSyncAt:  lastSyncAt,
			SyncedCount: synced,
			FailedCount: failed,
		})
	}

	if len(holdingUpdates) > 0 {
		s.publishEvent(userID, portfolioID, EventPriceUpdated, PriceUpdatedData{Holdings: holdingUpdates})
	}

	if n := s.getNotifier(); n != nil {
		go func() {
			var notifyHoldings []models.Holding
			if err := s.db.Where("portfolio_id = ? AND hidden = ?", portfolioID, false).Find(&notifyHoldings).Error; err != nil {
				slog.Error("failed to re-query holdings for notification", "portfolioId", portfolioID, "error", err)
				return
			}
			n.NotifyAfterSync(userID, portfolioID, notifyHoldings, syncedPrices)
		}()
	}
}

func (s *PriceScheduler) TriggerSyncForPortfolio(userID, portfolioID uuid.UUID) bool {
	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return false
	}
	state, exists := s.states[key]
	if !exists {
		state = &syncState{}
		s.states[key] = state
	}
	state.mu.Lock()
	if state.syncing {
		state.mu.Unlock()
		s.mu.Unlock()
		return false
	}
	state.syncing = true
	state.syncDone = make(chan struct{})
	state.mu.Unlock()
	s.mu.Unlock()

	s.router.ClearUserCaches(userID)
	go s.runSyncPortfolio(userID, portfolioID, state)
	return true
}

func (s *PriceScheduler) TriggerSyncForPortfolioSync(userID, portfolioID uuid.UUID) (SyncStatus, bool) {
	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return SyncStatus{}, false
	}
	state, exists := s.states[key]
	if !exists {
		state = &syncState{}
		s.states[key] = state
	}
	state.mu.Lock()
	if state.syncing {
		status := SyncStatus{
			LastSyncAt:  state.lastSyncAt,
			LastSyncErr: state.lastSyncErr,
			Syncing:     true,
		}
		state.mu.Unlock()
		s.mu.Unlock()
		return status, false
	}
	state.syncing = true
	state.syncDone = make(chan struct{})
	state.mu.Unlock()
	s.mu.Unlock()

	s.router.ClearUserCaches(userID)
	s.runSyncPortfolio(userID, portfolioID, state)

	state.mu.Lock()
	defer state.mu.Unlock()
	return SyncStatus{
		LastSyncAt:  state.lastSyncAt,
		LastSyncErr: state.lastSyncErr,
		Syncing:     false,
	}, true
}

// UpdateSchedule reschedules sync for a portfolio (called when settings change)
func (s *PriceScheduler) UpdateSchedule(userID, portfolioID uuid.UUID) {
	s.schedulePortfolio(userID, portfolioID)
}

func (s *PriceScheduler) SetNotifier(n *Notifier) {
	s.mu.Lock()
	s.notifier = n
	s.mu.Unlock()
}

func (s *PriceScheduler) getNotifier() *Notifier {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.notifier
}

func (s *PriceScheduler) SetEventBus(eb *EventBus) {
	s.mu.Lock()
	s.eventBus = eb
	s.mu.Unlock()
}

func (s *PriceScheduler) getEventBus() *EventBus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.eventBus
}

func (s *PriceScheduler) publishEvent(userID, portfolioID uuid.UUID, eventType string, data any) {
	eb := s.getEventBus()
	if eb == nil {
		return
	}
	eb.Publish(userID, Event{
		Type:        eventType,
		PortfolioID: portfolioID.String(),
		Data:        data,
		Timestamp:   s.now(),
	})
}

func (s *PriceScheduler) batchUpdateHoldingPrices(portfolioID uuid.UUID, updates []holdingPriceUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("UPDATE holdings AS h SET price = v.price, value = h.shares * v.price, name = CASE WHEN v.name <> '' THEN v.name ELSE h.name END FROM (VALUES ")
	args := make([]any, 0, len(updates)*3+1)
	for i, u := range updates {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(CAST(? AS uuid), CAST(? AS numeric), CAST(? AS text))")
		// Pass UUID as string so GORM's Exec/VALUES placeholder expansion
		// does not treat uuid.UUID ([16]byte) as a 16-element array.
		args = append(args, u.holding.ID.String(), u.price, u.name)
	}
	b.WriteString(") AS v(id, price, name) WHERE h.id = v.id AND h.portfolio_id = ?")
	args = append(args, portfolioID)
	return s.db.Exec(b.String(), args...).Error
}
