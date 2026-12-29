package marketsource

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

type mockSource struct {
	name          string
	markets       []string
	quoteCalls    atomic.Int32
	exchangeCalls atomic.Int32
}

func (m *mockSource) Name() string               { return m.name }
func (m *mockSource) SupportedMarkets() []string { return m.markets }
func (m *mockSource) FetchQuote(symbol, market string) (*Quote, error) {
	m.quoteCalls.Add(1)
	return &Quote{Symbol: symbol, Price: decimal.NewFromInt(100), Currency: "USD"}, nil
}

func (m *mockSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	m.exchangeCalls.Add(1)
	return decimal.NewFromFloat(7.2), nil
}

func newTestRouter(t *testing.T, src *mockSource) *Router {
	t.Helper()
	r := NewRouter(nil, map[string]MarketSource{src.name: src})
	t.Cleanup(r.Close)
	return r
}

func TestFetchQuote_CachesResult(t *testing.T) {
	src := &mockSource{name: "eastmoney", markets: []string{"US"}}
	r := newTestRouter(t, src)

	q1, err := r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	q2, err := r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if src.quoteCalls.Load() != 1 {
		t.Errorf("expected source called once, got %d", src.quoteCalls.Load())
	}
	if !q1.Price.Equal(q2.Price) {
		t.Errorf("expected same quote, got %v vs %v", q1, q2)
	}
}

func TestExchangeRate_CachesResult(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)

	rate1, err := r.ExchangeRate(uuid.UUID{}, "USD/CNY")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	rate2, err := r.ExchangeRate(uuid.UUID{}, "USD/CNY")
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if src.exchangeCalls.Load() != 1 {
		t.Errorf("expected source called once, got %d", src.exchangeCalls.Load())
	}
	if !rate1.Equal(rate2) {
		t.Errorf("expected same rate, got %v vs %v", rate1, rate2)
	}
}

func TestFetchQuote_CacheExpires(t *testing.T) {
	src := &mockSource{name: "eastmoney", markets: []string{"US", "EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{"eastmoney": src, "sina": src})
	t.Cleanup(r.Close)
	r.cacheTTL = 5 * time.Millisecond

	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")
	time.Sleep(10 * time.Millisecond)
	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")

	if src.quoteCalls.Load() != 2 {
		t.Errorf("expected quote source called twice after expiry, got %d", src.quoteCalls.Load())
	}
	if src.exchangeCalls.Load() != 2 {
		t.Errorf("expected exchange source called twice after expiry, got %d", src.exchangeCalls.Load())
	}
}

func TestClearAllCaches(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"US", "EXCHANGE"}}
	r := newTestRouter(t, src)

	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	_, _ = r.ExchangeRate(uuid.UUID{}, "USD/CNY")
	r.ClearAllCaches()

	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	_, _ = r.ExchangeRate(uuid.UUID{}, "USD/CNY")

	if src.quoteCalls.Load() != 2 {
		t.Errorf("expected 2 quote calls after clear, got %d", src.quoteCalls.Load())
	}
	if src.exchangeCalls.Load() != 2 {
		t.Errorf("expected 2 exchange calls after clear, got %d", src.exchangeCalls.Load())
	}
}

func TestFetchQuote_DifferentKeysCachedSeparately(t *testing.T) {
	src := &mockSource{name: "eastmoney", markets: []string{"US"}}
	r := newTestRouter(t, src)

	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")
	_, _ = r.FetchQuote(uuid.UUID{}, "MSFT", "US")
	_, _ = r.FetchQuote(uuid.UUID{}, "AAPL", "US")

	if src.quoteCalls.Load() != 2 {
		t.Errorf("expected 2 calls for 2 distinct symbols, got %d", src.quoteCalls.Load())
	}
}

func TestFetchQuote_RejectsZeroPriceWithoutCaching(t *testing.T) {
	src := &zeroQuoteSource{name: "yahoo", markets: []string{"COMMODITY_INTL"}}
	r := NewRouter(nil, map[string]MarketSource{"yahoo": src})
	t.Cleanup(r.Close)

	for range 2 {
		quote, err := r.FetchQuote(uuid.UUID{}, "GC.INTL", "COMMODITY_INTL")
		if err == nil {
			t.Fatal("expected zero-priced gold quote to be rejected")
		}
		if quote != nil {
			t.Fatalf("expected no quote, got %#v", quote)
		}
	}

	if src.quoteCalls.Load() != 2 {
		t.Errorf("expected zero-priced quote not to be cached, got %d source calls", src.quoteCalls.Load())
	}
}

// Ensure Router still satisfies its usage (compile-time check).
var _ interface {
	FetchQuote(userID uuid.UUID, symbol, market string) (*Quote, error)
	ExchangeRate(userID uuid.UUID, pair string) (decimal.Decimal, error)
	ClearAllCaches()
} = (*Router)(nil)

// --- EXCHANGE market category tests ---

func TestExchangeRate_UsesExchangeMarketCategory(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)

	rate, err := r.ExchangeRate(uuid.UUID{}, "USDCNY")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rate.Equal(decimal.NewFromFloat(7.2)) {
		t.Errorf("expected rate 7.2, got %v", rate)
	}
}

func TestExchangeRate_FallbackToNextSource(t *testing.T) {
	src1 := &failingSource{name: "sina", markets: []string{"EXCHANGE"}}
	src2 := &mockSource{name: "yahoo", markets: []string{"EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{
		"sina":  src1,
		"yahoo": src2,
	})
	t.Cleanup(r.Close)

	rate, err := r.ExchangeRate(uuid.UUID{}, "USDCNY")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rate.Equal(decimal.NewFromFloat(7.2)) {
		t.Errorf("expected rate 7.2 from fallback source, got %v", rate)
	}
	if src1.exchangeCalls.Load() != 1 {
		t.Errorf("expected first source called once, got %d", src1.exchangeCalls.Load())
	}
	if src2.exchangeCalls.Load() != 1 {
		t.Errorf("expected second source called once, got %d", src2.exchangeCalls.Load())
	}
}

func TestExchangeRate_SkipsNotSupported(t *testing.T) {
	src1 := &notSupportedSource{name: "eastmoney", markets: []string{"EXCHANGE"}}
	src2 := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{
		"eastmoney": src1,
		"sina":      src2,
	})
	t.Cleanup(r.Close)

	rate, err := r.ExchangeRate(uuid.UUID{}, "USDCNY")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rate.Equal(decimal.NewFromFloat(7.2)) {
		t.Errorf("expected rate 7.2 from second source, got %v", rate)
	}
}

func TestExchangeRate_AllSourcesFail(t *testing.T) {
	src1 := &failingSource{name: "eastmoney", markets: []string{"EXCHANGE"}}
	src2 := &failingSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{
		"eastmoney": src1,
		"sina":      src2,
	})
	t.Cleanup(r.Close)

	_, err := r.ExchangeRate(uuid.UUID{}, "USDCNY")
	if err == nil {
		t.Fatal("expected error when all sources fail")
	}
}

func TestExchangeRate_DifferentPairsCachedSeparately(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)

	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")
	_, _ = r.ExchangeRate(uuid.UUID{}, "EURCNY")
	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")

	if src.exchangeCalls.Load() != 2 {
		t.Errorf("expected 2 calls for 2 distinct pairs, got %d", src.exchangeCalls.Load())
	}
}

func TestExchangeRate_ClearCacheRefetches(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)

	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")
	r.ClearAllCaches()
	_, _ = r.ExchangeRate(uuid.UUID{}, "USDCNY")

	if src.exchangeCalls.Load() != 2 {
		t.Errorf("expected 2 calls after cache clear, got %d", src.exchangeCalls.Load())
	}
}

func TestAvailableSources_IncludesExchange(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"US", "CN", "EXCHANGE"}}
	r := newTestRouter(t, src)

	available := r.AvailableSources()
	if _, ok := available["EXCHANGE"]; !ok {
		t.Error("expected EXCHANGE in available sources")
	}
}

// --- Mock sources for testing ---

type failingSource struct {
	name          string
	markets       []string
	exchangeCalls atomic.Int32
}

type zeroQuoteSource struct {
	name       string
	markets    []string
	quoteCalls atomic.Int32
}

func (z *zeroQuoteSource) Name() string               { return z.name }
func (z *zeroQuoteSource) SupportedMarkets() []string { return z.markets }
func (z *zeroQuoteSource) FetchQuote(symbol, market string) (*Quote, error) {
	z.quoteCalls.Add(1)
	return &Quote{Symbol: symbol, Price: decimal.Zero}, nil
}
func (z *zeroQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, ErrNotSupported
}

func (f *failingSource) Name() string               { return f.name }
func (f *failingSource) SupportedMarkets() []string { return f.markets }
func (f *failingSource) FetchQuote(symbol, market string) (*Quote, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *failingSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	f.exchangeCalls.Add(1)
	return decimal.Zero, fmt.Errorf("source unavailable")
}

type notSupportedSource struct {
	name          string
	markets       []string
	exchangeCalls atomic.Int32
}

func (n *notSupportedSource) Name() string               { return n.name }
func (n *notSupportedSource) SupportedMarkets() []string { return n.markets }
func (n *notSupportedSource) FetchQuote(symbol, market string) (*Quote, error) {
	return nil, fmt.Errorf("not implemented")
}

func (n *notSupportedSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	n.exchangeCalls.Add(1)
	return decimal.Zero, ErrNotSupported
}

type zeroRateSource struct {
	name          string
	markets       []string
	exchangeCalls atomic.Int32
}

func (z *zeroRateSource) Name() string               { return z.name }
func (z *zeroRateSource) SupportedMarkets() []string { return z.markets }
func (z *zeroRateSource) FetchQuote(string, string) (*Quote, error) {
	return nil, ErrNotSupported
}
func (z *zeroRateSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	z.exchangeCalls.Add(1)
	return decimal.Zero, nil
}

func TestExchangeRate_RejectsNonPositiveWithoutCaching(t *testing.T) {
	src := &zeroRateSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{"sina": src})
	t.Cleanup(r.Close)

	for range 2 {
		rate, err := r.ExchangeRate(uuid.UUID{}, "USDCNY")
		if err == nil {
			t.Fatalf("expected error for zero exchange rate, got %s", rate)
		}
	}
	if src.exchangeCalls.Load() != 2 {
		t.Fatalf("expected non-positive rate not to be cached, got %d calls", src.exchangeCalls.Load())
	}
}

func TestRouter_PerUserCachesAndClearUserCaches(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"US", "EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{"sina": src})
	t.Cleanup(r.Close)
	userA := uuid.New()
	userB := uuid.New()

	_, _ = r.FetchQuote(userA, "AAPL", "US")
	_, _ = r.FetchQuote(userB, "AAPL", "US")
	_, _ = r.ExchangeRate(userA, "USDCNY")
	_, _ = r.ExchangeRate(userB, "USDCNY")

	if src.quoteCalls.Load() != 2 || src.exchangeCalls.Load() != 2 {
		t.Fatalf("expected per-user cache entries, got quotes=%d rates=%d", src.quoteCalls.Load(), src.exchangeCalls.Load())
	}

	r.ClearUserCaches(userA)
	_, _ = r.FetchQuote(userA, "AAPL", "US")
	_, _ = r.FetchQuote(userB, "AAPL", "US")
	_, _ = r.ExchangeRate(userA, "USDCNY")
	_, _ = r.ExchangeRate(userB, "USDCNY")

	if src.quoteCalls.Load() != 3 || src.exchangeCalls.Load() != 3 {
		t.Fatalf("expected only userA caches cleared, got quotes=%d rates=%d", src.quoteCalls.Load(), src.exchangeCalls.Load())
	}
}

func TestRouter_TestSourceAndExchangeRejectNonPositive(t *testing.T) {
	quoteSrc := &zeroQuoteSource{name: "yahoo", markets: []string{"US"}}
	rateSrc := &zeroRateSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{
		"yahoo": quoteSrc,
		"sina":  rateSrc,
	})
	t.Cleanup(r.Close)

	if _, err := r.TestSource("yahoo", "US", "AAPL.US"); err == nil {
		t.Fatal("expected TestSource to reject zero price")
	}
	if _, err := r.TestExchangeSource("sina", "USDCNY"); err == nil {
		t.Fatal("expected TestExchangeSource to reject zero rate")
	}
}

func TestRouter_GetUserConfigReturnsDefaultsAndCloseIsIdempotent(t *testing.T) {
	src := &mockSource{name: "eastmoney", markets: []string{"US"}}
	r := NewRouter(nil, map[string]MarketSource{"eastmoney": src})
	t.Cleanup(r.Close)

	cfg := r.GetUserConfig(uuid.New())
	if len(cfg) == 0 {
		t.Fatal("expected default market source config to be non-empty")
	}
	if len(cfg["US"]) == 0 {
		t.Fatalf("expected US default sources, got %+v", cfg)
	}

	r.Close()
	r.Close()
}

type barrierSource struct {
	name          string
	markets       []string
	quoteStarted  chan struct{}
	quoteOnce     sync.Once
	quoteRelease  <-chan struct{}
	rateStarted   chan struct{}
	rateOnce      sync.Once
	rateRelease   <-chan struct{}
	quoteCalls    atomic.Int32
	exchangeCalls atomic.Int32
}

func (s *barrierSource) Name() string               { return s.name }
func (s *barrierSource) SupportedMarkets() []string { return s.markets }
func (s *barrierSource) FetchQuote(symbol, market string) (*Quote, error) {
	s.quoteCalls.Add(1)
	s.quoteOnce.Do(func() { close(s.quoteStarted) })
	<-s.quoteRelease
	return &Quote{Symbol: symbol, Price: decimal.NewFromInt(123), Currency: "USD"}, nil
}
func (s *barrierSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	s.exchangeCalls.Add(1)
	s.rateOnce.Do(func() { close(s.rateStarted) })
	<-s.rateRelease
	return decimal.RequireFromString("7.25"), nil
}

func TestRouter_SingleflightDeduplicatesConcurrentRequests(t *testing.T) {
	quoteRelease := make(chan struct{})
	rateRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() {
		releaseOnce.Do(func() {
			close(quoteRelease)
			close(rateRelease)
		})
	}
	defer releaseAll()

	src := &barrierSource{
		name:         "eastmoney",
		markets:      []string{"US", "EXCHANGE"},
		quoteStarted: make(chan struct{}),
		quoteRelease: quoteRelease,
		rateStarted:  make(chan struct{}),
		rateRelease:  rateRelease,
	}
	r := NewRouter(nil, map[string]MarketSource{"eastmoney": src, "sina": src})
	t.Cleanup(r.Close)
	userID := uuid.New()

	const workers = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers * 2)
	for range workers {
		go func() {
			defer wg.Done()
			<-start
			q, err := r.FetchQuote(userID, "AAPL", "US")
			if err != nil || !q.Price.Equal(decimal.NewFromInt(123)) {
				t.Errorf("unexpected quote result: q=%v err=%v", q, err)
			}
		}()
		go func() {
			defer wg.Done()
			<-start
			rate, err := r.ExchangeRate(userID, "USDCNY")
			if err != nil || !rate.Equal(decimal.RequireFromString("7.25")) {
				t.Errorf("unexpected rate result: rate=%s err=%v", rate, err)
			}
		}()
	}
	close(start)
	<-src.quoteStarted
	<-src.rateStarted
	// Brief yield so sibling goroutines join the in-flight singleflight calls.
	time.Sleep(5 * time.Millisecond)
	releaseAll()
	wg.Wait()

	if got := src.quoteCalls.Load(); got != 1 {
		t.Fatalf("expected 1 upstream quote call under concurrent load, got %d", got)
	}
	if got := src.exchangeCalls.Load(); got != 1 {
		t.Fatalf("expected 1 upstream exchange rate call under concurrent load, got %d", got)
	}
}

type mockHistoricalSource struct {
	mockSource
	historyCalls atomic.Int32
	points       []HistoricalPoint
	err          error
}

func (m *mockHistoricalSource) FetchHistory(symbol, market string, start, end time.Time) ([]HistoricalPoint, error) {
	m.historyCalls.Add(1)
	if m.err != nil {
		return nil, m.err
	}
	return m.points, nil
}

func TestRouter_FetchHistory_CachesFallsBackAndClears(t *testing.T) {
	nonHist := &mockSource{name: "sina", markets: []string{"US"}}
	failing := &mockHistoricalSource{
		name: "eastmoney", markets: []string{"US"},
		err: fmt.Errorf("eastmoney history down"),
	}
	working := &mockHistoricalSource{
		name: "yahoo", markets: []string{"US"},
		points: []HistoricalPoint{
			{Date: "2026-01-01", Close: decimal.NewFromInt(100)},
			{Date: "2026-01-02", Close: decimal.NewFromInt(102)},
		},
	}

	r := NewRouter(nil, map[string]MarketSource{
		"sina":      nonHist,
		"eastmoney": failing,
		"yahoo":     working,
	})
	t.Cleanup(r.Close)

	userID := uuid.New()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	pts1, err := r.FetchHistory(userID, "^GSPC", "US", start, end)
	if err != nil {
		t.Fatalf("expected fallback history fetch to succeed, got %v", err)
	}
	if len(pts1) != 2 || !pts1[1].Close.Equal(decimal.NewFromInt(102)) {
		t.Fatalf("unexpected points: %+v", pts1)
	}

	// Mutating returned slice must not mutate cached copy.
	pts1[0].Close = decimal.NewFromInt(999)

	pts2, err := r.FetchHistory(userID, "^GSPC", "US", start, end)
	if err != nil {
		t.Fatalf("expected cached fetch to succeed, got %v", err)
	}
	if !pts2[0].Close.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected cached slice to be isolated, got %s", pts2[0].Close)
	}
	if failing.historyCalls.Load() != 1 || working.historyCalls.Load() != 1 {
		t.Fatalf("expected single upstream call per source with caching, got failing=%d working=%d",
			failing.historyCalls.Load(), working.historyCalls.Load())
	}

	r.ClearAllCaches()
	if _, err := r.FetchHistory(userID, "^GSPC", "US", start, end); err != nil {
		t.Fatalf("expected fetch after ClearAllCaches to succeed, got %v", err)
	}
	if working.historyCalls.Load() != 2 {
		t.Fatalf("expected working source to be called again after cache clear, got %d", working.historyCalls.Load())
	}
}

type namedQuoteSource struct {
	name    string
	markets []string
	quote   *Quote
	err     error
	calls   atomic.Int32
}

func (s *namedQuoteSource) Name() string               { return s.name }
func (s *namedQuoteSource) SupportedMarkets() []string { return s.markets }
func (s *namedQuoteSource) FetchQuote(symbol, market string) (*Quote, error) {
	s.calls.Add(1)
	if s.err != nil {
		return nil, s.err
	}
	if s.quote == nil {
		return nil, fmt.Errorf("no quote")
	}
	cp := *s.quote
	return &cp, nil
}
func (s *namedQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, ErrNotSupported
}

func TestRouter_ResolveDisplayName(t *testing.T) {
	t.Run("falls back from eastmoney error and sina raw ticker to yahoo descriptive name", func(t *testing.T) {
		eastmoneySrc := &namedQuoteSource{
			name:    "eastmoney",
			markets: []string{"US"},
			err:     fmt.Errorf("eastmoney unavailable"),
		}
		sinaSrc := &namedQuoteSource{
			name:    "sina",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}
		yahooSrc := &namedQuoteSource{
			name:    "yahoo",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "Invesco NASDAQ 100 ETF",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}

		r := NewRouter(nil, map[string]MarketSource{
			"eastmoney": eastmoneySrc,
			"sina":      sinaSrc,
			"yahoo":     yahooSrc,
		})
		t.Cleanup(r.Close)

		userID := uuid.New()
		name, q := r.ResolveDisplayName(userID, "QQQM.US", "US")
		if name != "Invesco NASDAQ 100 ETF" {
			t.Fatalf("expected descriptive fallback name, got %q", name)
		}
		if q == nil || !q.Price.Equal(decimal.RequireFromString("280.38")) || q.Name != "Invesco NASDAQ 100 ETF" {
			t.Fatalf("unexpected resolved quote: %+v", q)
		}

		// Subsequent FetchQuote should serve the cloned quote with the enriched name from cache.
		cachedQ, err := r.FetchQuote(userID, "QQQM.US", "US")
		if err != nil || cachedQ.Name != "Invesco NASDAQ 100 ETF" {
			t.Fatalf("expected cached quote name enriched, got q=%+v err=%v", cachedQ, err)
		}

		// Calling ResolveDisplayName again uses cached enriched quote without hitting yahoo again.
		yahooBefore := yahooSrc.calls.Load()
		name2, _ := r.ResolveDisplayName(userID, "QQQM.US", "US")
		if name2 != "Invesco NASDAQ 100 ETF" || yahooSrc.calls.Load() != yahooBefore {
			t.Fatalf("expected cached display name hit, got name=%q calls %d->%d", name2, yahooBefore, yahooSrc.calls.Load())
		}
	})

	t.Run("skips secondary sources when primary returns descriptive name", func(t *testing.T) {
		eastmoneySrc := &namedQuoteSource{
			name:    "eastmoney",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "纳斯达克100指数ETF-Invesco",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}
		yahooSrc := &namedQuoteSource{
			name:    "yahoo",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "Invesco NASDAQ 100 ETF",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}

		r := NewRouter(nil, map[string]MarketSource{
			"eastmoney": eastmoneySrc,
			"yahoo":     yahooSrc,
		})
		t.Cleanup(r.Close)

		name, _ := r.ResolveDisplayName(uuid.New(), "QQQM.US", "US")
		if name != "纳斯达克100指数ETF-Invesco" {
			t.Fatalf("expected primary descriptive name, got %q", name)
		}
		if yahooSrc.calls.Load() != 0 {
			t.Fatalf("expected secondary source untouched, got %d calls", yahooSrc.calls.Load())
		}
	})

	t.Run("falls back from sina-first raw ticker to yahoo", func(t *testing.T) {
		sinaSrc := &namedQuoteSource{
			name:    "sina",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}
		yahooSrc := &namedQuoteSource{
			name:    "yahoo",
			markets: []string{"US"},
			quote: &Quote{
				Symbol:   "QQQM.US",
				Name:     "Invesco NASDAQ 100 ETF",
				Price:    decimal.RequireFromString("280.38"),
				Currency: "USD",
			},
		}

		r := NewRouter(nil, map[string]MarketSource{
			"sina":  sinaSrc,
			"yahoo": yahooSrc,
		})
		t.Cleanup(r.Close)

		name, _ := r.ResolveDisplayName(uuid.New(), "QQQM.US", "US")
		if name != "Invesco NASDAQ 100 ETF" {
			t.Fatalf("expected yahoo fallback name when sina returns raw ticker, got %q", name)
		}
	})
}

func TestRouterCaches_DisableTouchOnHit(t *testing.T) {
	src := &mockSource{name: "eastmoney", markets: []string{"US", "EXCHANGE"}}
	r := NewRouter(nil, map[string]MarketSource{"eastmoney": src, "sina": src})
	t.Cleanup(r.Close)
	r.cacheTTL = 40 * time.Millisecond

	if _, err := r.FetchQuote(uuid.UUID{}, "AAPL", "US"); err != nil {
		t.Fatalf("initial quote fetch: %v", err)
	}
	if _, err := r.ExchangeRate(uuid.UUID{}, "USDCNY"); err != nil {
		t.Fatalf("initial rate fetch: %v", err)
	}
	r.nameCache.Set("name-key", "Apple", 40*time.Millisecond)
	r.historyCache.Set("hist-key", []HistoricalPoint{{Close: decimal.NewFromInt(1)}}, 40*time.Millisecond)
	r.userCache.Set("user-key", &userConfigEntry{}, 40*time.Millisecond)

	// Hit all caches repeatedly over ~60ms (> 40ms TTL). With touch-on-hit enabled,
	// each hit would extend expiration by another 40ms and keep all entries alive.
	for range 4 {
		time.Sleep(15 * time.Millisecond)
		if _, err := r.FetchQuote(uuid.UUID{}, "AAPL", "US"); err != nil {
			t.Fatalf("quote fetch: %v", err)
		}
		if _, err := r.ExchangeRate(uuid.UUID{}, "USDCNY"); err != nil {
			t.Fatalf("rate fetch: %v", err)
		}
		_ = r.nameCache.Get("name-key")
		_ = r.historyCache.Get("hist-key")
		_ = r.userCache.Get("user-key")
	}

	if got := src.quoteCalls.Load(); got < 2 {
		t.Errorf("expected quote cache to expire despite repeated hits, got %d source calls", got)
	}
	if got := src.exchangeCalls.Load(); got < 2 {
		t.Errorf("expected exchange rate cache to expire despite repeated hits, got %d source calls", got)
	}
	if r.nameCache.Get("name-key") != nil {
		t.Errorf("expected nameCache entry to expire despite repeated hits")
	}
	if r.historyCache.Get("hist-key") != nil {
		t.Errorf("expected historyCache entry to expire despite repeated hits")
	}
	if r.userCache.Get("user-key") != nil {
		t.Errorf("expected userCache entry to expire despite repeated hits")
	}
}
