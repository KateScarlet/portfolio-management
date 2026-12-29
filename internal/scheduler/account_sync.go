package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	DefaultAccountSyncTimeout = 3 * time.Minute
	syncCommitTimeout         = 30 * time.Second
	syncFailurePersistTimeout = 10 * time.Second
)

var errSyncAccountUnavailable = errors.New("sync account unavailable")

func detachContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return context.WithoutCancel(ctx)
}

type accountSyncEntry struct {
	mu              sync.Mutex
	interval        time.Duration
	syncing         bool
	timer           *time.Timer
	scheduleVersion uint64
}

// AccountSyncOption configures optional dependencies on AccountSyncScheduler.
type AccountSyncOption func(*AccountSyncScheduler)

// WithAccountSyncRouter attaches a market quote router used to enrich synced
// holdings whose broker API only returns raw tickers (e.g. Binance EQ_QQQM).
func WithAccountSyncRouter(router *marketsource.Router) AccountSyncOption {
	return func(s *AccountSyncScheduler) {
		s.router = router
	}
}

// AccountSyncScheduler manages periodic and on-demand synchronization for API-managed accounts.
type AccountSyncScheduler struct {
	db       *gorm.DB
	registry *accountsync.Registry
	cipher   *accountsync.Cipher
	eventBus *EventBus
	router   *marketsource.Router

	mu      sync.RWMutex
	entries map[uuid.UUID]*accountSyncEntry
	stopped bool
	stopCh  chan struct{}
}

func NewAccountSyncScheduler(
	db *gorm.DB,
	registry *accountsync.Registry,
	cipher *accountsync.Cipher,
	eventBus *EventBus,
	opts ...AccountSyncOption,
) *AccountSyncScheduler {
	s := &AccountSyncScheduler{
		db:       db,
		registry: registry,
		cipher:   cipher,
		eventBus: eventBus,
		entries:  make(map[uuid.UUID]*accountSyncEntry),
		stopCh:   make(chan struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	s.Start()
	return s
}

func (s *AccountSyncScheduler) Start() {
	s.mu.Lock()
	if s.stopped {
		s.stopped = false
		s.stopCh = make(chan struct{})
	}
	s.mu.Unlock()

	if s.db == nil {
		return
	}

	// Recover any accounts left stuck in "syncing" state from a previous crash or restart.
	if res := s.db.Model(&models.AccountSyncConfig{}).
		Where("status = ?", models.AccountSyncStatusSyncing).
		Updates(map[string]any{
			"status":     models.AccountSyncStatusError,
			"last_error": "上次同步因服务重启中断，请重新同步",
		}); res.Error != nil {
		slog.Error("failed to recover stale syncing account configs", "error", res.Error)
	} else if res.RowsAffected > 0 {
		slog.Warn("recovered stale syncing account configs on startup", "count", res.RowsAffected)
	}

	var configs []models.AccountSyncConfig
	if err := s.db.Where("enabled = ? AND sync_interval_minutes > 0", true).Find(&configs).Error; err != nil {
		slog.Error("failed to load account sync configs", "error", err)
		return
	}
	for _, cfg := range configs {
		s.ScheduleAccount(cfg.AccountID)
	}
}

func (s *AccountSyncScheduler) Stop() {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	close(s.stopCh)
	for id, entry := range s.entries {
		entry.mu.Lock()
		if entry.timer != nil {
			entry.timer.Stop()
			entry.timer = nil
		}
		entry.scheduleVersion++
		entry.mu.Unlock()
		delete(s.entries, id)
	}
	s.mu.Unlock()
}

func (s *AccountSyncScheduler) Registry() *accountsync.Registry {
	return s.registry
}

func (s *AccountSyncScheduler) Cipher() *accountsync.Cipher {
	return s.cipher
}

func (s *AccountSyncScheduler) UnscheduleAccount(accountID uuid.UUID) {
	s.mu.Lock()
	entry, ok := s.entries[accountID]
	if ok {
		delete(s.entries, accountID)
	}
	s.mu.Unlock()

	if ok {
		entry.mu.Lock()
		if entry.timer != nil {
			entry.timer.Stop()
			entry.timer = nil
		}
		entry.scheduleVersion++
		entry.mu.Unlock()
	}
}

func (s *AccountSyncScheduler) ScheduleAccount(accountID uuid.UUID) {
	if s == nil || s.db == nil {
		return
	}

	s.mu.RLock()
	stopped := s.stopped
	s.mu.RUnlock()
	if stopped {
		return
	}

	var cfg models.AccountSyncConfig
	if err := s.db.First(&cfg, "account_id = ?", accountID).Error; err != nil {
		s.UnscheduleAccount(accountID)
		return
	}
	if !cfg.Enabled || cfg.SyncIntervalMinutes <= 0 {
		s.UnscheduleAccount(accountID)
		return
	}
	if cfg.SyncIntervalMinutes > models.MaxSyncIntervalMinutes {
		slog.Warn("account sync interval exceeds maximum; stopping schedule", "accountId", accountID, "syncIntervalMinutes", cfg.SyncIntervalMinutes, "max", models.MaxSyncIntervalMinutes)
		s.UnscheduleAccount(accountID)
		return
	}

	interval := time.Duration(cfg.SyncIntervalMinutes) * time.Minute

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	entry, ok := s.entries[accountID]
	if !ok {
		entry = &accountSyncEntry{}
		s.entries[accountID] = entry
	}
	s.mu.Unlock()

	entry.mu.Lock()
	entry.interval = interval
	if entry.timer != nil {
		entry.timer.Stop()
	}
	entry.scheduleVersion++
	ver := entry.scheduleVersion
	entry.timer = time.AfterFunc(interval, func() {
		s.runScheduled(accountID, ver)
	})
	entry.mu.Unlock()
}

func (s *AccountSyncScheduler) runScheduled(accountID uuid.UUID, version uint64) {
	s.mu.RLock()
	if s.stopped {
		s.mu.RUnlock()
		return
	}
	entry, ok := s.entries[accountID]
	s.mu.RUnlock()
	if !ok {
		return
	}

	entry.mu.Lock()
	if entry.scheduleVersion != version {
		entry.mu.Unlock()
		return
	}
	entry.mu.Unlock()

	var cfg models.AccountSyncConfig
	if err := s.db.First(&cfg, "account_id = ?", accountID).Error; err != nil {
		s.UnscheduleAccount(accountID)
		return
	}
	if !cfg.Enabled || cfg.SyncIntervalMinutes <= 0 {
		s.UnscheduleAccount(accountID)
		return
	}
	if cfg.SyncIntervalMinutes > models.MaxSyncIntervalMinutes {
		slog.Warn("account sync interval exceeds maximum; stopping schedule", "accountId", accountID, "syncIntervalMinutes", cfg.SyncIntervalMinutes, "max", models.MaxSyncIntervalMinutes)
		s.UnscheduleAccount(accountID)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), DefaultAccountSyncTimeout)
	defer cancel()
	if _, err := s.SyncNow(ctx, cfg.UserID, cfg.AccountID); err != nil {
		slog.Warn("scheduled account sync failed", "accountId", accountID, "error", err)
	}

	s.ScheduleAccount(accountID)
}

func (s *AccountSyncScheduler) SyncNow(ctx context.Context, userID, accountID uuid.UUID) (*accountsync.ReconcileResult, error) {
	if s == nil || s.db == nil || s.registry == nil || s.cipher == nil {
		return nil, errors.New("账户同步服务未初始化")
	}

	var cfg models.AccountSyncConfig
	if err := s.db.WithContext(ctx).Where("account_id = ? AND user_id = ?", accountID, userID).First(&cfg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("未找到该账户的 API 同步配置")
		}
		return nil, err
	}

	provider, ok := s.registry.Get(cfg.Provider)
	if !ok {
		return nil, fmt.Errorf("不支持的同步平台: %s", cfg.Provider)
	}

	s.mu.Lock()
	entry, exists := s.entries[accountID]
	if !exists {
		entry = &accountSyncEntry{}
		s.entries[accountID] = entry
	}
	s.mu.Unlock()

	entry.mu.Lock()
	if entry.syncing {
		entry.mu.Unlock()
		return nil, errors.New("该账户正在同步中，请稍后再试")
	}
	entry.syncing = true
	entry.mu.Unlock()

	defer func() {
		entry.mu.Lock()
		entry.syncing = false
		entry.mu.Unlock()
	}()

	syncingRes := s.db.WithContext(ctx).Model(&models.AccountSyncConfig{}).
		Where("account_id = ? AND user_id = ?", accountID, userID).
		Updates(map[string]any{
			"status":     models.AccountSyncStatusSyncing,
			"last_error": "",
		})
	if syncingRes.Error != nil {
		return nil, syncingRes.Error
	}
	if syncingRes.RowsAffected == 0 {
		return nil, fmt.Errorf("%w: 未找到该账户的 API 同步配置", errSyncAccountUnavailable)
	}
	s.publish(userID, cfg.TargetPortfolioID, AccountSyncUpdatedData{
		AccountID: accountID.String(),
		Status:    models.AccountSyncStatusSyncing,
	})

	creds, err := s.cipher.DecryptCredentials(cfg.EncryptedCredentials)
	if err != nil {
		return nil, s.recordFailure(ctx, userID, cfg, fmt.Errorf("解密凭证失败: %w", err))
	}

	payload, err := provider.Sync(ctx, cfg.SyncMode, creds, cfg.Cursor)
	if err != nil {
		return nil, s.recordFailure(ctx, userID, cfg, err)
	}
	nameCache := s.enrichPayloadMetadata(userID, payload)
	existingNameUpdates := s.resolveExistingRawHoldingNames(ctx, userID, accountID, nameCache)

	var encryptedCreds []byte
	var credHint string
	if payload != nil && len(payload.UpdatedCredentials) > 0 {
		enc, encErr := s.cipher.EncryptCredentials(payload.UpdatedCredentials)
		if encErr != nil {
			return nil, s.recordFailure(ctx, userID, cfg, fmt.Errorf("加密轮换凭证失败: %w", encErr))
		}
		encryptedCreds = enc
		credHint = accountsync.MaskCredentialHint(payload.UpdatedCredentials, provider.Meta().CredentialFields)
	}

	var res *accountsync.ReconcileResult
	var syncStatus string
	var lastErr string
	now := time.Now()

	commitCtx, cancelCommit := context.WithTimeout(detachContext(ctx), syncCommitTimeout)
	defer cancelCommit()
	err = s.db.WithContext(commitCtx).Transaction(func(tx *gorm.DB) error {
		var account models.Account
		if accErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", accountID, userID).
			First(&account).Error; accErr != nil {
			if errors.Is(accErr, gorm.ErrRecordNotFound) {
				return fmt.Errorf("%w: 账户已删除，已取消同步写入", errSyncAccountUnavailable)
			}
			return accErr
		}
		if !account.IsAPIManaged() {
			return fmt.Errorf("%w: 账户已转为手工管理，已取消同步写入", errSyncAccountUnavailable)
		}

		var latestCfg models.AccountSyncConfig
		if cfgErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("account_id = ? AND user_id = ?", accountID, userID).
			First(&latestCfg).Error; cfgErr != nil {
			if errors.Is(cfgErr, gorm.ErrRecordNotFound) {
				return fmt.Errorf("%w: 账户同步配置已移除，已取消同步写入", errSyncAccountUnavailable)
			}
			return cfgErr
		}
		cfg.TargetPortfolioID = latestCfg.TargetPortfolioID

		var recErr error
		res, recErr = accountsync.ReconcileTx(tx, cfg, payload)
		if recErr != nil {
			return recErr
		}

		if len(existingNameUpdates) > 0 {
			ids := make([]uuid.UUID, 0, len(existingNameUpdates))
			for id := range existingNameUpdates {
				ids = append(ids, id)
			}
			var dbHoldings []models.Holding
			if loadErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND account_id = ? AND id IN ?", userID, accountID, ids).
				Find(&dbHoldings).Error; loadErr != nil {
				return loadErr
			}
			for _, h := range dbHoldings {
				needName, _ := splitDisplayNameForEnrichment(h.Name, h.Symbol)
				if !needName {
					continue
				}
				newName := existingNameUpdates[h.ID]
				if newName == "" || newName == h.Name {
					continue
				}
				if updErr := tx.Model(&models.Holding{}).
					Where("id = ?", h.ID).
					Update("name", newName).Error; updErr != nil {
					return updErr
				}
				res.Updated++
			}
		}

		syncStatus = models.AccountSyncStatusSuccess
		lastErr = ""
		if len(res.Warnings) > 0 {
			syncStatus = models.AccountSyncStatusPartial
			lastErr = "部分同步失败: " + strings.Join(res.Warnings, "; ")
		}

		updates := map[string]any{
			"status":         syncStatus,
			"last_synced_at": now,
			"last_error":     lastErr,
		}
		if payload != nil && payload.NextCursor != "" {
			updates["cursor"] = payload.NextCursor
		}
		if len(encryptedCreds) > 0 {
			updates["encrypted_credentials"] = encryptedCreds
			if credHint != "" {
				updates["credentials_hint"] = credHint
			}
		}

		updRes := tx.Model(&models.AccountSyncConfig{}).
			Where("account_id = ? AND user_id = ?", accountID, userID).
			Updates(updates)
		if updRes.Error != nil {
			return fmt.Errorf("保存同步状态与凭证失败: %w", updRes.Error)
		}
		if updRes.RowsAffected == 0 {
			return fmt.Errorf("%w: 账户同步配置已移除，已取消同步写入", errSyncAccountUnavailable)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errSyncAccountUnavailable) {
			return nil, err
		}
		return nil, s.recordFailure(ctx, userID, cfg, err)
	}

	if len(res.Warnings) > 0 {
		slog.Warn("account sync completed with partial warnings", "accountId", accountID, "partial", res.Partial, "warnings", res.Warnings)
	}

	s.publish(userID, cfg.TargetPortfolioID, AccountSyncUpdatedData{
		AccountID:    accountID.String(),
		Status:       syncStatus,
		LastSyncedAt: &now,
		LastError:    lastErr,
		Created:      res.Created,
		Updated:      res.Updated,
		Cleared:      res.Cleared,
	})

	return res, nil
}

func (s *AccountSyncScheduler) recordFailure(ctx context.Context, userID uuid.UUID, cfg models.AccountSyncConfig, syncErr error) error {
	errMsg := syncErr.Error()
	persistCtx, cancel := context.WithTimeout(detachContext(ctx), syncFailurePersistTimeout)
	defer cancel()
	res := s.db.WithContext(persistCtx).Model(&models.AccountSyncConfig{}).
		Where("account_id = ? AND user_id = ?", cfg.AccountID, userID).
		Updates(map[string]any{
			"status":     models.AccountSyncStatusError,
			"last_error": errMsg,
		})
	if res.Error != nil {
		slog.Warn("failed to persist account sync failure status", "accountId", cfg.AccountID, "error", res.Error)
	}
	if res.Error == nil && res.RowsAffected == 0 {
		return syncErr
	}

	s.publish(userID, cfg.TargetPortfolioID, AccountSyncUpdatedData{
		AccountID:    cfg.AccountID.String(),
		Status:       models.AccountSyncStatusError,
		LastSyncedAt: cfg.LastSyncedAt,
		LastError:    errMsg,
	})
	return syncErr
}

func (s *AccountSyncScheduler) publish(userID, portfolioID uuid.UUID, data AccountSyncUpdatedData) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(userID, Event{
		Type:        EventAccountSyncUpdated,
		PortfolioID: portfolioID.String(),
		Data:        data,
		Timestamp:   time.Now(),
	})
}

const tokenizedDisplaySuffix = "（含代币化）" //nolint:gosec // UI display suffix, not a credential

func splitDisplayNameForEnrichment(name, symbol string) (needsEnrich bool, suffix string) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return true, ""
	}
	if baseName, hasSuffix := strings.CutSuffix(trimmedName, tokenizedDisplaySuffix); hasSuffix {
		trimmedName = strings.TrimSpace(baseName)
		suffix = tokenizedDisplaySuffix
		if trimmedName == "" {
			return true, suffix
		}
	}
	if marketsource.IsRawSymbolName(trimmedName, symbol) {
		return true, suffix
	}
	return false, ""
}

// enrichPayloadMetadata resolves human-readable asset names (and missing live prices,
// e.g. HK equities on Binance) via the market quote router whenever a broker API only
// supplies raw ticker symbols like "QQQM". Returns a per-sync cache of resolved names
// keyed by "MARKET|NORMALIZED_SYMBOL" for reuse when backfilling existing DB holdings.
func (s *AccountSyncScheduler) enrichPayloadMetadata(userID uuid.UUID, payload *accountsync.SyncPayload) map[string]string {
	nameCache := make(map[string]string)
	if s == nil || s.router == nil || payload == nil {
		return nameCache
	}

	type quoteCacheEntry struct {
		quote *marketsource.Quote
	}
	fetchedQuotes := make(map[string]quoteCacheEntry)
	lookupQuote := func(symbol, market string) *marketsource.Quote {
		sym := strings.TrimSpace(symbol)
		mkt := strings.ToUpper(strings.TrimSpace(market))
		if sym == "" || mkt == "" || mkt == "CRYPTO" {
			return nil
		}
		normSym := marketsource.NormalizeSymbol(sym, mkt)
		key := mkt + "|" + normSym
		if cached, ok := fetchedQuotes[key]; ok {
			return cached.quote
		}
		q, err := s.router.FetchQuote(userID, normSym, mkt)
		if err != nil {
			slog.Debug("account sync metadata lookup skipped", "symbol", normSym, "market", mkt, "error", err)
			fetchedQuotes[key] = quoteCacheEntry{}
			return nil
		}
		fetchedQuotes[key] = quoteCacheEntry{quote: q}
		return q
	}
	lookupNameAndQuote := func(symbol, market string) (string, *marketsource.Quote) {
		sym := strings.TrimSpace(symbol)
		mkt := strings.ToUpper(strings.TrimSpace(market))
		if sym == "" || mkt == "" || mkt == "CRYPTO" {
			return "", nil
		}
		normSym := marketsource.NormalizeSymbol(sym, mkt)
		key := mkt + "|" + normSym
		if cachedName, ok := nameCache[key]; ok {
			return cachedName, fetchedQuotes[key].quote
		}
		resolvedName, q := s.router.ResolveDisplayName(userID, normSym, mkt)
		nameCache[key] = resolvedName
		if q != nil {
			fetchedQuotes[key] = quoteCacheEntry{quote: q}
		}
		return resolvedName, q
	}

	for i := range payload.Positions {
		pos := &payload.Positions[i]
		needName, suffix := splitDisplayNameForEnrichment(pos.Name, pos.Symbol)
		needPrice := !pos.Price.IsPositive()
		if !needName && !needPrice {
			continue
		}
		if needName {
			resolvedName, q := lookupNameAndQuote(pos.Symbol, pos.Market)
			if resolvedName != "" {
				pos.Name = resolvedName + suffix
			}
			if needPrice {
				if q != nil && q.Price.IsPositive() {
					pos.Price = q.Price
				} else if fallback := lookupQuote(pos.Symbol, pos.Market); fallback != nil && fallback.Price.IsPositive() {
					pos.Price = fallback.Price
				}
			}
			continue
		}
		if q := lookupQuote(pos.Symbol, pos.Market); q != nil && q.Price.IsPositive() {
			pos.Price = q.Price
		}
	}

	for i := range payload.Trades {
		tr := &payload.Trades[i]
		needName, suffix := splitDisplayNameForEnrichment(tr.Name, tr.Symbol)
		if !needName {
			continue
		}
		resolvedName, _ := lookupNameAndQuote(tr.Symbol, tr.Market)
		if resolvedName != "" {
			tr.Name = resolvedName + suffix
		}
	}
	return nameCache
}

// resolveExistingRawHoldingNames finds non-crypto holdings on the account that still carry
// raw ticker names (including holdings absent from the current payload) and resolves
// descriptive display names outside the DB commit transaction.
func (s *AccountSyncScheduler) resolveExistingRawHoldingNames(
	ctx context.Context,
	userID uuid.UUID,
	accountID uuid.UUID,
	nameCache map[string]string,
) map[uuid.UUID]string {
	if s == nil || s.router == nil || s.db == nil {
		return nil
	}
	var holdings []models.Holding
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND account_id = ? AND symbol != ''", userID, accountID).
		Find(&holdings).Error; err != nil {
		slog.Debug("account sync existing holding name lookup skipped", "accountId", accountID, "error", err)
		return nil
	}
	if nameCache == nil {
		nameCache = make(map[string]string)
	}
	var updates map[uuid.UUID]string
	for _, h := range holdings {
		mkt := strings.ToUpper(strings.TrimSpace(h.Market))
		if mkt == "" || mkt == "CRYPTO" {
			continue
		}
		needName, suffix := splitDisplayNameForEnrichment(h.Name, h.Symbol)
		if !needName {
			continue
		}
		normSym := marketsource.NormalizeSymbol(h.Symbol, mkt)
		key := mkt + "|" + normSym
		resolved, cached := nameCache[key]
		if !cached {
			resolved, _ = s.router.ResolveDisplayName(userID, normSym, mkt)
			nameCache[key] = resolved
		}
		if resolved == "" {
			continue
		}
		if updates == nil {
			updates = make(map[uuid.UUID]string)
		}
		updates[h.ID] = resolved + suffix
	}
	return updates
}
