package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"portfolio-management/internal/snapshot"
	"portfolio-management/models"
)

const (
	maxSnapshotTimerStep = 1 * time.Hour
	snapshotSyncWaitMax  = 30 * time.Second
)

// SnapshotStatus describes the current automatic snapshot schedule state for a portfolio.
type SnapshotStatus struct {
	Enabled   bool               `json:"enabled"`
	Frequency snapshot.Frequency `json:"frequency"`
	NextRunAt *time.Time         `json:"nextRunAt,omitempty"`
	LastRunAt *time.Time         `json:"lastRunAt,omitempty"`
	LastError string             `json:"lastError,omitempty"`
	Running   bool               `json:"running"`
}

type snapshotState struct {
	mu                sync.Mutex
	config            snapshot.Config
	nextRunAt         time.Time
	lastRunAt         time.Time
	lastError         string
	running           bool
	pendingReschedule bool
	timer             *time.Timer
	scheduleVersion   uint64
}

func (s *PriceScheduler) now() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

// UpdateSnapshotSchedule reloads and reschedules automatic snapshots for a portfolio.
func (s *PriceScheduler) UpdateSnapshotSchedule(userID, portfolioID uuid.UUID) {
	s.scheduleSnapshotPortfolio(userID, portfolioID)
}

func (s *PriceScheduler) scheduleSnapshotPortfolio(userID, portfolioID uuid.UUID) {
	cfg, _, err := snapshot.LoadPortfolioConfig(s.db, portfolioID)
	if err != nil {
		slog.Error("failed to load snapshot config", "userId", userID.String(), "portfolioId", portfolioID.String(), "error", err)
		return
	}
	if cfg.Frequency == snapshot.FrequencyOff {
		s.stopSnapshotSchedule(userID, portfolioID)
		return
	}

	now := s.now()
	nextRun, ok := snapshot.NextRun(cfg, now)
	if !ok {
		s.stopSnapshotSchedule(userID, portfolioID)
		return
	}

	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	state, exists := s.snapshotStates[key]
	if !exists {
		state = &snapshotState{}
		s.snapshotStates[key] = state
	}
	state.mu.Lock()
	if state.timer != nil {
		state.timer.Stop()
	}
	state.scheduleVersion++
	state.pendingReschedule = false
	version := state.scheduleVersion
	state.config = cfg
	state.nextRunAt = nextRun
	s.armSnapshotTimerLocked(userID, portfolioID, state, version, nextRun, now)
	state.mu.Unlock()
	s.mu.Unlock()

	slog.Info("scheduled auto snapshot",
		"userId", userID.String(),
		"portfolioId", portfolioID.String(),
		"frequency", cfg.Frequency,
		"nextRunAt", nextRun,
	)
}

// armSnapshotTimerLocked requires the caller to hold s.mu (read or write) and state.mu.
func (s *PriceScheduler) armSnapshotTimerLocked(
	userID, portfolioID uuid.UUID,
	state *snapshotState,
	version uint64,
	targetTime time.Time,
	now time.Time,
) {
	if state.timer != nil {
		state.timer.Stop()
	}
	delay := max(targetTime.Sub(now), 0)
	if delay > maxSnapshotTimerStep {
		state.timer = time.AfterFunc(maxSnapshotTimerStep, func() {
			s.mu.RLock()
			stopped := s.stopped
			state.mu.Lock()
			if !stopped && state.scheduleVersion == version {
				s.armSnapshotTimerLocked(userID, portfolioID, state, version, targetTime, s.now())
			}
			state.mu.Unlock()
			s.mu.RUnlock()
		})
		return
	}
	state.timer = time.AfterFunc(delay, func() {
		s.executeAndRescheduleSnapshot(userID, portfolioID, state, version, targetTime)
	})
}

func (s *PriceScheduler) stopSnapshotSchedule(userID, portfolioID uuid.UUID) {
	key := syncKey(userID, portfolioID)
	s.mu.Lock()
	state, exists := s.snapshotStates[key]
	if exists {
		state.mu.Lock()
		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		state.scheduleVersion++
		state.pendingReschedule = false
		state.nextRunAt = time.Time{}
		state.mu.Unlock()
		delete(s.snapshotStates, key)
	}
	s.mu.Unlock()

	if exists {
		slog.Info("stopped auto snapshot schedule", "userId", userID.String(), "portfolioId", portfolioID.String())
	}
}

func (s *PriceScheduler) syncBeforeSnapshot(userID, portfolioID uuid.UUID) {
	_, started := s.TriggerSyncForPortfolioSync(userID, portfolioID)
	if started {
		return
	}

	key := syncKey(userID, portfolioID)
	s.mu.RLock()
	stopCh := s.stopCh
	syncSt := s.states[key]
	var done chan struct{}
	if syncSt != nil {
		syncSt.mu.Lock()
		done = syncSt.syncDone
		syncSt.mu.Unlock()
	}
	s.mu.RUnlock()

	if done == nil {
		return
	}

	timer := time.NewTimer(snapshotSyncWaitMax)
	defer timer.Stop()
	select {
	case <-done:
	case <-stopCh:
	case <-timer.C:
		slog.Warn("timed out waiting for in-flight sync before snapshot", "userId", userID.String(), "portfolioId", portfolioID.String())
	}
}

func (s *PriceScheduler) executeAndRescheduleSnapshot(
	userID, portfolioID uuid.UUID,
	state *snapshotState,
	version uint64,
	targetTime time.Time,
) {
	if s.isStopped() {
		return
	}

	state.mu.Lock()
	if state.scheduleVersion != version {
		state.mu.Unlock()
		return
	}
	if state.running {
		state.pendingReschedule = true
		state.mu.Unlock()
		return
	}
	state.running = true
	state.pendingReschedule = false
	fallbackCfg := state.config
	state.mu.Unlock()

	cfg, displayCurrency, cfgErr := snapshot.LoadPortfolioConfig(s.db, portfolioID)
	if cfgErr != nil {
		slog.Error("failed to reload snapshot config before run", "userId", userID.String(), "portfolioId", portfolioID.String(), "error", cfgErr)
		cfg = fallbackCfg
		displayCurrency = "CNY"
	}

	if cfg.Frequency == snapshot.FrequencyOff {
		s.mu.RLock()
		stopped := s.stopped
		state.mu.Lock()
		state.running = false
		if state.scheduleVersion == version {
			state.nextRunAt = time.Time{}
		} else if !stopped && state.pendingReschedule {
			state.pendingReschedule = false
			if state.config.Frequency != snapshot.FrequencyOff {
				now := s.now()
				state.nextRunAt = now
				s.armSnapshotTimerLocked(userID, portfolioID, state, state.scheduleVersion, now, now)
			}
		}
		state.mu.Unlock()
		s.mu.RUnlock()
		return
	}

	if cfg.SyncBefore {
		s.syncBeforeSnapshot(userID, portfolioID)
		if s.isStopped() {
			state.mu.Lock()
			state.running = false
			state.mu.Unlock()
			return
		}
	}

	record, err := snapshot.Create(context.Background(), s.db, s.router, snapshot.CreateInput{
		UserID:          userID,
		PortfolioID:     portfolioID,
		DisplayCurrency: displayCurrency,
		Source:          snapshot.SourceAuto,
		Timestamp:       s.now(),
	})

	anchor := s.now()
	if targetTime.After(anchor) {
		anchor = targetTime
	}
	nextRun, hasNext := snapshot.NextRun(cfg, anchor)

	var nextPtr *time.Time
	s.mu.RLock()
	stopped := s.stopped
	state.mu.Lock()
	state.running = false
	switch {
	case err == nil:
		state.lastRunAt = record.Timestamp
		state.lastError = ""
	case errors.Is(err, snapshot.ErrEmptyPortfolio):
		state.lastError = ""
	default:
		state.lastError = err.Error()
	}

	switch {
	case !stopped && state.scheduleVersion == version && hasNext:
		state.nextRunAt = nextRun
		nr := nextRun
		nextPtr = &nr
		s.armSnapshotTimerLocked(userID, portfolioID, state, version, nextRun, s.now())
	case state.scheduleVersion == version && !hasNext:
		state.nextRunAt = time.Time{}
	case !stopped && state.scheduleVersion != version && state.pendingReschedule:
		state.pendingReschedule = false
		if state.config.Frequency != snapshot.FrequencyOff {
			now := s.now()
			state.nextRunAt = now
			nr := now
			nextPtr = &nr
			s.armSnapshotTimerLocked(userID, portfolioID, state, state.scheduleVersion, now, now)
		}
	}
	state.mu.Unlock()
	s.mu.RUnlock()

	switch {
	case err == nil:
		slog.Info("auto snapshot created",
			"userId", userID.String(),
			"portfolioId", portfolioID.String(),
			"recordId", record.ID.String(),
			"total", record.Total.String(),
		)
		s.publishEvent(userID, portfolioID, EventSnapshotCreated, SnapshotCreatedData{
			Record:    *record,
			NextRunAt: nextPtr,
		})
	case errors.Is(err, snapshot.ErrEmptyPortfolio):
		slog.Info("auto snapshot skipped for empty portfolio", "userId", userID.String(), "portfolioId", portfolioID.String())
	default:
		slog.Error("auto snapshot failed", "userId", userID.String(), "portfolioId", portfolioID.String(), "error", err)
		s.publishEvent(userID, portfolioID, EventSnapshotFailed, SnapshotFailedData{
			Error:     err.Error(),
			NextRunAt: nextPtr,
		})
	}
}

// GetSnapshotStatus returns the active auto-snapshot schedule status and latest auto snapshot timestamp.
func (s *PriceScheduler) GetSnapshotStatus(userID, portfolioID uuid.UUID) SnapshotStatus {
	key := syncKey(userID, portfolioID)

	s.mu.RLock()
	state := s.snapshotStates[key]
	var status SnapshotStatus
	if state != nil {
		state.mu.Lock()
		status.Enabled = state.config.Frequency != snapshot.FrequencyOff && state.config.Frequency != ""
		status.Frequency = state.config.Frequency
		if !state.nextRunAt.IsZero() {
			nr := state.nextRunAt
			status.NextRunAt = &nr
		}
		if !state.lastRunAt.IsZero() {
			lr := state.lastRunAt
			status.LastRunAt = &lr
		}
		status.LastError = state.lastError
		status.Running = state.running
		state.mu.Unlock()
	}
	s.mu.RUnlock()

	if state == nil {
		cfg, _, err := snapshot.LoadPortfolioConfig(s.db, portfolioID)
		if err == nil {
			status.Frequency = cfg.Frequency
			status.Enabled = cfg.Frequency != snapshot.FrequencyOff
		} else {
			status.Frequency = snapshot.FrequencyOff
		}
	}

	if status.LastRunAt == nil {
		var last models.PortfolioRecord
		if err := s.db.Where("portfolio_id = ? AND source = ?", portfolioID, snapshot.SourceAuto).
			Order("timestamp DESC").
			Limit(1).
			Find(&last).Error; err == nil && last.ID != uuid.Nil() {
			ts := last.Timestamp
			status.LastRunAt = &ts
		}
	}

	return status
}
