package marketsource

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"uuid"

	"portfolio-management/models"

	"github.com/jellydator/ttlcache/v3"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type userConfigEntry struct {
	config map[string][]string
}

type Router struct {
	db              *gorm.DB
	sources         map[string]MarketSource
	defaults        map[string][]string
	quoteCache      *ttlcache.Cache[string, *Quote]
	nameCache       *ttlcache.Cache[string, string]
	rateCache       *ttlcache.Cache[string, decimal.Decimal]
	historyCache    *ttlcache.Cache[string, []HistoricalPoint]
	userCache       *ttlcache.Cache[string, *userConfigEntry]
	quoteFlight     singleflight.Group
	nameFlight      singleflight.Group
	rateFlight      singleflight.Group
	historyFlight   singleflight.Group
	cacheTTL        time.Duration
	historyCacheTTL time.Duration
}

func NewRouter(db *gorm.DB, sources map[string]MarketSource) *Router {
	r := &Router{
		db:      db,
		sources: sources,
		defaults: map[string][]string{
			"US":             {"eastmoney", "sina", "yahoo"},
			"HK":             {"eastmoney", "tencent", "sina", "yahoo"},
			"CRYPTO":         {"coingecko", "yahoo"},
			"COMMODITY_INTL": {"yahoo"},
			"CN":             {"eastmoney", "tencent", "sina", "yahoo"},
			"FUND":           {"eastmoney", "tencent"},
			"COMMODITY_CN":   {"eastmoney"},
			"EXCHANGE":       {"sina", "yahoo"},
		},
		cacheTTL:        5 * time.Minute,
		historyCacheTTL: 6 * time.Hour,
	}
	r.quoteCache = ttlcache.New(ttlcache.WithDisableTouchOnHit[string, *Quote]())
	r.nameCache = ttlcache.New(ttlcache.WithDisableTouchOnHit[string, string]())
	r.rateCache = ttlcache.New(ttlcache.WithDisableTouchOnHit[string, decimal.Decimal]())
	r.historyCache = ttlcache.New(ttlcache.WithDisableTouchOnHit[string, []HistoricalPoint]())
	r.userCache = ttlcache.New(ttlcache.WithDisableTouchOnHit[string, *userConfigEntry]())
	go r.quoteCache.Start()
	go r.nameCache.Start()
	go r.rateCache.Start()
	go r.historyCache.Start()
	go r.userCache.Start()
	return r
}

func (r *Router) FetchQuote(userID uuid.UUID, symbol, market string) (*Quote, error) {
	cacheKey := userID.String() + ":" + symbol + ":" + market
	if item := r.quoteCache.Get(cacheKey); item != nil {
		q := item.Value()
		slog.Debug("price fetched from cache", "source", "cache", "symbol", symbol, "market", market)
		return q, nil
	}

	val, err, _ := r.quoteFlight.Do(cacheKey, func() (any, error) {
		if item := r.quoteCache.Get(cacheKey); item != nil {
			return item.Value(), nil
		}

		sources := r.resolveSources(userID, market)
		slog.Info("fetching quote", "userId", userID, "symbol", symbol, "market", market, "sources", sources)

		var lastErr error
		for _, name := range sources {
			src, ok := r.sources[name]
			if !ok {
				continue
			}
			q, err := src.FetchQuote(symbol, market)
			if err != nil {
				slog.Warn("source fetch failed, trying next",
					"source", name, "symbol", symbol, "market", market, "error", err)
				lastErr = err
				continue
			}
			if q == nil || !q.Price.IsPositive() {
				err := fmt.Errorf("invalid non-positive price for %s", symbol)
				slog.Warn("source returned invalid quote, trying next",
					"source", name, "symbol", symbol, "market", market, "error", err)
				lastErr = err
				continue
			}
			slog.Info("price fetched", "source", name, "symbol", symbol, "market", market)
			r.quoteCache.Set(cacheKey, q, r.cacheTTL)
			return q, nil
		}

		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no source available for market %s", market)
	})
	if err != nil {
		return nil, err
	}
	return val.(*Quote), nil
}

type resolvedDisplayName struct {
	name  string
	quote *Quote
}

// ResolveDisplayName returns a human-readable asset name (never a bare ticker) by
// consulting FetchQuote first and falling back across the market's remaining sources
// whenever the winning quote echoes the raw symbol (e.g. Sina returning "QQQM").
func (r *Router) ResolveDisplayName(userID uuid.UUID, symbol, market string) (string, *Quote) {
	symbol = strings.TrimSpace(symbol)
	market = strings.ToUpper(strings.TrimSpace(market))
	if symbol == "" || market == "" || market == "CRYPTO" {
		return "", nil
	}

	q, err := r.FetchQuote(userID, symbol, market)
	if err == nil && q != nil && !IsRawSymbolName(q.Name, symbol) {
		return strings.TrimSpace(q.Name), q
	}

	cacheKey := userID.String() + ":" + symbol + ":" + market
	if item := r.nameCache.Get(cacheKey); item != nil {
		return item.Value(), q
	}

	val, _, _ := r.nameFlight.Do(cacheKey, func() (any, error) {
		if item := r.nameCache.Get(cacheKey); item != nil {
			return resolvedDisplayName{name: item.Value(), quote: q}, nil
		}

		seen := make(map[string]bool)
		candidates := make([]string, 0, len(r.sources))
		appendCandidate := func(name string) {
			if name == "" || seen[name] {
				return
			}
			if _, ok := r.sources[name]; !ok {
				return
			}
			seen[name] = true
			candidates = append(candidates, name)
		}
		for _, name := range r.resolveSources(userID, market) {
			appendCandidate(name)
		}
		for _, name := range r.defaults[market] {
			appendCandidate(name)
		}
		var extras []string
		for name, src := range r.sources {
			if seen[name] {
				continue
			}
			if slices.Contains(src.SupportedMarkets(), market) {
				extras = append(extras, name)
			}
		}
		slices.Sort(extras)
		for _, name := range extras {
			appendCandidate(name)
		}

		bestQuote := q
		for _, name := range candidates {
			src := r.sources[name]
			q2, fetchErr := src.FetchQuote(symbol, market)
			if fetchErr != nil || q2 == nil {
				continue
			}
			if bestQuote == nil && q2.Price.IsPositive() {
				bestQuote = q2
			}
			candName := strings.TrimSpace(q2.Name)
			if candName == "" || IsRawSymbolName(candName, symbol) {
				continue
			}
			r.nameCache.Set(cacheKey, candName, r.historyCacheTTL)
			if bestQuote != nil && IsRawSymbolName(bestQuote.Name, symbol) {
				qCopy := *bestQuote
				qCopy.Name = candName
				r.quoteCache.Set(cacheKey, &qCopy, r.cacheTTL)
				return resolvedDisplayName{name: candName, quote: &qCopy}, nil
			}
			return resolvedDisplayName{name: candName, quote: q2}, nil
		}
		return resolvedDisplayName{name: "", quote: bestQuote}, nil
	})
	res := val.(resolvedDisplayName)
	return res.name, res.quote
}

func (r *Router) ExchangeRate(userID uuid.UUID, pair string) (decimal.Decimal, error) {
	cacheKey := userID.String() + ":" + pair
	if item := r.rateCache.Get(cacheKey); item != nil {
		slog.Debug("exchange rate fetched from cache", "source", "cache", "pair", pair)
		return item.Value(), nil
	}

	val, err, _ := r.rateFlight.Do(cacheKey, func() (any, error) {
		if item := r.rateCache.Get(cacheKey); item != nil {
			return item.Value(), nil
		}

		sources := r.resolveSources(userID, "EXCHANGE")

		var lastErr error
		for _, name := range sources {
			src, ok := r.sources[name]
			if !ok {
				continue
			}
			rate, err := src.FetchExchangeRate(pair)
			if err != nil {
				if errors.Is(err, ErrNotSupported) {
					continue
				}
				slog.Warn("exchange rate fetch failed, trying next",
					"source", name, "pair", pair, "error", err)
				lastErr = err
				continue
			}
			if !rate.IsPositive() {
				err := fmt.Errorf("invalid non-positive exchange rate for %s", pair)
				slog.Warn("source returned invalid exchange rate, trying next",
					"source", name, "pair", pair, "error", err)
				lastErr = err
				continue
			}
			slog.Info("exchange rate fetched", "source", name, "pair", pair)
			r.rateCache.Set(cacheKey, rate, r.cacheTTL)
			return rate, nil
		}

		if lastErr != nil {
			return decimal.Zero, lastErr
		}
		return decimal.Zero, fmt.Errorf("no source available for exchange rate %s", pair)
	})
	if err != nil {
		return decimal.Zero, err
	}
	return val.(decimal.Decimal), nil
}

// FetchHistory retrieves daily close prices with caching, singleflight deduplication, and source fallback.
func (r *Router) FetchHistory(userID uuid.UUID, symbol, market string, start, end time.Time) ([]HistoricalPoint, error) {
	cacheKey := fmt.Sprintf("%s:%s:%s:%s", symbol, market, start.UTC().Format("2006-01-02"), end.UTC().Format("2006-01-02"))
	if item := r.historyCache.Get(cacheKey); item != nil {
		return slices.Clone(item.Value()), nil
	}

	val, err, _ := r.historyFlight.Do(cacheKey, func() (any, error) {
		if item := r.historyCache.Get(cacheKey); item != nil {
			return item.Value(), nil
		}

		candidates := slices.Clone(r.resolveSources(userID, market))
		for _, fallback := range []string{"eastmoney", "yahoo"} {
			if !slices.Contains(candidates, fallback) {
				candidates = append(candidates, fallback)
			}
		}

		var lastErr error
		for _, name := range candidates {
			src, ok := r.sources[name]
			if !ok {
				continue
			}
			hs, ok := src.(HistoricalSource)
			if !ok {
				continue
			}
			points, err := hs.FetchHistory(symbol, market, start, end)
			if err != nil {
				slog.Warn("historical fetch failed, trying next",
					"source", name, "symbol", symbol, "market", market, "error", err)
				lastErr = err
				continue
			}
			if len(points) == 0 {
				continue
			}
			cloned := slices.Clone(points)
			r.historyCache.Set(cacheKey, cloned, r.historyCacheTTL)
			return cloned, nil
		}

		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no historical source available for %s (%s)", symbol, market)
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(val.([]HistoricalPoint)), nil
}

func (r *Router) ClearAllCaches() {
	r.quoteCache.DeleteAll()
	r.nameCache.DeleteAll()
	r.rateCache.DeleteAll()
	r.historyCache.DeleteAll()
	r.userCache.DeleteAll()
}

// Close stops background expiration goroutines for all router caches.
func (r *Router) Close() {
	r.quoteCache.Stop()
	r.nameCache.Stop()
	r.rateCache.Stop()
	r.historyCache.Stop()
	r.userCache.Stop()
}

// ClearUserCaches clears cached quotes, exchange rates, and source config for a single user.
func (r *Router) ClearUserCaches(userID uuid.UUID) {
	prefix := userID.String() + ":"
	r.userCache.Delete(userID.String())
	for _, k := range r.quoteCache.Keys() {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			r.quoteCache.Delete(k)
		}
	}
	for _, k := range r.nameCache.Keys() {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			r.nameCache.Delete(k)
		}
	}
	for _, k := range r.rateCache.Keys() {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			r.rateCache.Delete(k)
		}
	}
}

// TestSource tests a specific source directly, bypassing fallback chain and cache.
func (r *Router) TestSource(source, market, symbol string) (*Quote, error) {
	src, ok := r.sources[source]
	if !ok {
		return nil, fmt.Errorf("source %s not found", source)
	}
	q, err := src.FetchQuote(symbol, market)
	if err != nil {
		return nil, err
	}
	if q == nil || !q.Price.IsPositive() {
		return nil, fmt.Errorf("invalid non-positive price for %s", symbol)
	}
	return q, nil
}

// TestExchangeSource tests a specific source's exchange rate directly.
func (r *Router) TestExchangeSource(source, pair string) (decimal.Decimal, error) {
	src, ok := r.sources[source]
	if !ok {
		return decimal.Zero, fmt.Errorf("source %s not found", source)
	}
	rate, err := src.FetchExchangeRate(pair)
	if err != nil {
		return decimal.Zero, err
	}
	if !rate.IsPositive() {
		return decimal.Zero, fmt.Errorf("invalid non-positive exchange rate for %s", pair)
	}
	return rate, nil
}

func (r *Router) SourceNames() map[string]string {
	result := make(map[string]string, len(r.sources))
	for name, src := range r.sources {
		result[name] = src.Name()
	}
	return result
}

func (r *Router) AvailableSources() map[string][]string {
	result := make(map[string][]string)
	for name, src := range r.sources {
		for _, m := range src.SupportedMarkets() {
			result[m] = append(result[m], name)
		}
	}
	return result
}

func (r *Router) GetUserConfig(userID uuid.UUID) map[string][]string {
	result := make(map[string][]string, len(r.defaults))
	for k, v := range r.defaults {
		cp := make([]string, len(v))
		copy(cp, v)
		result[k] = cp
	}
	if userID != (uuid.UUID{}) {
		if cfg := r.loadUserConfig(userID); cfg != nil {
			for k, v := range cfg {
				if len(v) > 0 {
					cp := make([]string, len(v))
					copy(cp, v)
					result[k] = cp
				}
			}
		}
	}
	return result
}

func (r *Router) UpdateUserConfig(userID uuid.UUID, config map[string][]string) error {
	if err := r.validateConfig(config); err != nil {
		return err
	}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	setting := models.Setting{
		Key:         "marketSources",
		Value:       string(data),
		UserID:      userID,
		PortfolioID: uuid.UUID{},
	}

	// Try to find existing record first
	var existing models.Setting
	result := r.db.Where(`"key" = ? AND user_id = ? AND portfolio_id = ?`, "marketSources", userID, uuid.UUID{}).First(&existing)
	if result.Error == nil {
		result = r.db.Model(&models.Setting{}).
			Where(`"key" = ? AND user_id = ? AND portfolio_id = ?`, "marketSources", userID, uuid.UUID{}).
			Update("value", string(data))
	} else if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		result = r.db.Create(&setting)
	}
	if result.Error != nil {
		return result.Error
	}
	slog.Info("market source config saved", "userId", userID, "config", string(data))
	r.ClearUserCaches(userID)
	return nil
}

func (r *Router) resolveSources(userID uuid.UUID, market string) []string {
	if market == "" {
		slog.Debug("resolveSources: no market, using all sources")
		return r.allSourceNames()
	}
	if userID != (uuid.UUID{}) {
		if cfg := r.loadUserConfig(userID); cfg != nil {
			if sources, ok := cfg[market]; ok && len(sources) > 0 {
				slog.Info("resolveSources: using user config", "userId", userID, "market", market, "sources", sources)
				return sources
			}
		}
	}
	if sources, ok := r.defaults[market]; ok {
		slog.Info("resolveSources: using defaults", "market", market, "sources", sources)
		return sources
	}
	slog.Info("resolveSources: using all sources", "market", market)
	return r.allSourceNames()
}

func (r *Router) allSourceNames() []string {
	names := make([]string, 0, len(r.sources))
	for name := range r.sources {
		names = append(names, name)
	}
	return names
}

func (r *Router) loadUserConfig(userID uuid.UUID) map[string][]string {
	userKey := userID.String()
	if item := r.userCache.Get(userKey); item != nil {
		return item.Value().config
	}

	if r.db == nil {
		return nil
	}

	var value string
	err := r.db.Table("settings").
		Where(`"key" = ? AND user_id = ? AND portfolio_id = ?`, "marketSources", userID, uuid.UUID{}).
		Pluck("value", &value).Error
	if err != nil {
		slog.Error("failed to load user config from db", "userId", userID, "error", err)
		r.userCache.Set(userKey, &userConfigEntry{config: nil}, time.Minute)
		return nil
	}
	if value == "" {
		slog.Debug("no user config found in db", "userId", userID)
		r.userCache.Set(userKey, &userConfigEntry{config: nil}, time.Minute)
		return nil
	}

	var cfg map[string][]string
	if err := json.Unmarshal([]byte(value), &cfg); err != nil {
		slog.Error("failed to unmarshal user config", "userId", userID, "error", err)
		r.userCache.Set(userKey, &userConfigEntry{config: nil}, time.Minute)
		return nil
	}
	slog.Debug("loaded user config", "userId", userID, "config", cfg)
	r.userCache.Set(userKey, &userConfigEntry{config: cfg}, time.Minute)
	return cfg
}

func (r *Router) validateConfig(config map[string][]string) error {
	available := r.AvailableSources()
	for market, sources := range config {
		validSources, ok := available[market]
		if !ok {
			return fmt.Errorf("unknown market: %s", market)
		}
		validSet := make(map[string]bool, len(validSources))
		for _, s := range validSources {
			validSet[s] = true
		}
		for _, s := range sources {
			if !validSet[s] {
				return fmt.Errorf("source %s not available for market %s", s, market)
			}
		}
	}
	return nil
}
