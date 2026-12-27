package eastmoney

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"resty.dev/v3"

	"portfolio-management/internal/marketsource"
)

var (
	httpClient *resty.Client

	symbolMarket = map[string]int{
		"au9999": 118,
		"agtd":   118,
		"scm":    142,
		"cum":    113,
	}

	symbolUnit = map[string]string{
		"au9999": "克",
		"agtd":   "千克",
		"scm":    "桶",
		"cum":    "吨",
	}

	// US stock secid cache: ticker -> secid (e.g., "AAPL" -> "105.AAPL")
	usSecidCache sync.Map
)

type eastmoneyResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		F43Raw jsontext.Value `json:"f43"`
		F57    string         `json:"f57"`
		F58    string         `json:"f58"`
		F59    int            `json:"f59"`
		F60Raw jsontext.Value `json:"f60"`
	} `json:"data"`
}

// parseF43 extracts an int from the raw f43 JSON value.
// Returns (value, true) when f43 is a number; (0, false) when f43 is "-" or non-numeric.
func parseF43(raw jsontext.Value) (int, bool) {
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	return n, true
}

// scaleEastmoneyPrice converts integer f43 with decimal places f59 into a decimal without float overflow or divide-by-zero.
func scaleEastmoneyPrice(f43, f59 int) (decimal.Decimal, error) {
	if f59 < 0 || f59 > 12 {
		return decimal.Zero, fmt.Errorf("invalid eastmoney f59 precision: %d", f59)
	}
	return decimal.New(int64(f43), int32(-f59)), nil
}

// parseEastmoneyPrice prefers the latest trade price (f43) and falls back to the previous
// close (f60) when f43 is "-" or non-positive (e.g. holidays or pre-market).
func parseEastmoneyPrice(f43Raw, f60Raw jsontext.Value, f59 int) (decimal.Decimal, error) {
	if n, ok := parseF43(f43Raw); ok && n > 0 {
		price, err := scaleEastmoneyPrice(n, f59)
		if err != nil {
			return decimal.Zero, err
		}
		if price.IsPositive() {
			return price, nil
		}
	}
	if n, ok := parseF43(f60Raw); ok && n > 0 {
		price, err := scaleEastmoneyPrice(n, f59)
		if err != nil {
			return decimal.Zero, err
		}
		if price.IsPositive() {
			return price, nil
		}
	}
	return decimal.Zero, fmt.Errorf("no valid positive price in eastmoney f43/f60")
}

func Init() {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	// nid18用于反反爬
	nid18 := hex.EncodeToString(b)

	httpClient = resty.New().
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36").
		SetHeader("Accept", "application/json").
		SetCookie(&http.Cookie{ //nolint:gosec // Outgoing client request cookie, not a server Set-Cookie header
			Name:  "nid18",
			Value: nid18,
		}).
		SetTimeout(30 * time.Second).
		SetRetryCount(3).
		SetRetryWaitTime(1 * time.Second).
		SetRetryMaxWaitTime(5 * time.Second)
}

// Search API response for resolving US stock secid
type searchResponse struct {
	QuotationCodeTable struct {
		Data []struct {
			Code    string `json:"Code"`
			QuoteID string `json:"QuoteID"`
			JYS     string `json:"JYS"`
		} `json:"Data"`
	} `json:"QuotationCodeTable"`
}

// isUSQuoteID checks whether a QuoteID belongs to a US exchange.
// US exchange prefixes: 105=NASDAQ, 106=NYSE, 107=AMEX.
func isUSQuoteID(quoteID string) bool {
	prefix, _, _ := strings.Cut(quoteID, ".")
	return prefix == "105" || prefix == "106" || prefix == "107"
}

func matchUSQuoteID(quoteID, code, ticker string) bool {
	if quoteID == "" || !isUSQuoteID(quoteID) {
		return false
	}
	_, quoteCode, ok := strings.Cut(quoteID, ".")
	if ok && strings.EqualFold(quoteCode, ticker) {
		return true
	}
	return code != "" && strings.EqualFold(code, ticker)
}

// resolveUSSecid queries the search API to get the correct secid for US stocks.
// Different US exchanges use different market IDs: 105=NASDAQ, 106=NYSE, 107=AMEX.
func resolveUSSecid(ticker string) (string, error) {
	if httpClient == nil {
		return "", fmt.Errorf("eastmoney client not initialized")
	}

	upperTicker := strings.ToUpper(strings.TrimSpace(ticker))

	// Check cache first
	if secid, ok := usSecidCache.Load(upperTicker); ok {
		return secid.(string), nil
	}

	var resp searchResponse
	r, err := httpClient.R().
		SetQueryParam("input", upperTicker).
		SetQueryParam("type", "14").
		SetQueryParam("token", "D43BF722C8E33BDC906FB84D85E326E8").
		SetQueryParam("count", "20").
		SetResult(&resp).
		Get("https://searchapi.eastmoney.com/api/suggest/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return "", fmt.Errorf("eastmoney search request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return "", fmt.Errorf("eastmoney search returned status %d", r.StatusCode())
	}

	// Find the exact matching US stock entry
	for _, item := range resp.QuotationCodeTable.Data {
		if matchUSQuoteID(item.QuoteID, item.Code, upperTicker) {
			secid := item.QuoteID
			usSecidCache.Store(upperTicker, secid)
			return secid, nil
		}
	}

	// Fallback to default 105 prefix if search has no exact match (not cached)
	return "105." + upperTicker, nil
}

type Client struct{}

func (c *Client) Name() string { return "东方财富" }

func (c *Client) SupportedMarkets() []string {
	return []string{"CN", "FUND", "COMMODITY_CN", "US", "HK"}
}

func (c *Client) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	switch market {
	case "FUND":
		return fetchFundQuote(symbol)
	case "CN":
		return fetchAShareQuote(symbol)
	case "US":
		return fetchUSStockQuote(symbol)
	case "HK":
		return fetchHKStockQuote(symbol)
	default:
		return fetchCommodityQuote(symbol)
	}
}

func (c *Client) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	return fetchExchangeRate(pair)
}

func fetchExchangeRate(pair string) (decimal.Decimal, error) {
	if httpClient == nil {
		return decimal.Zero, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	// Eastmoney forex secid format: 119.PAIR (e.g., 119.USDCNY)
	secid := "119." + pair

	var resp eastmoneyResponse
	r, err := httpClient.R().
		SetQueryParam("secid", secid).
		SetQueryParam("fields", "f43,f57,f58,f59").
		SetResult(&resp).
		Get("http://push2.eastmoney.com/api/qt/stock/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("eastmoney forex request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return decimal.Zero, fmt.Errorf("eastmoney forex returned status %d", r.StatusCode())
	}

	if resp.RC != 0 || resp.Data == nil {
		return decimal.Zero, fmt.Errorf("eastmoney no data for forex pair %s", pair)
	}

	f43, ok := parseF43(resp.Data.F43Raw)
	if !ok {
		return decimal.Zero, fmt.Errorf("non-numeric f43 for forex %s", pair)
	}
	price, err := scaleEastmoneyPrice(f43, resp.Data.F59)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid price precision for forex %s: %w", pair, err)
	}
	if !price.IsPositive() {
		return decimal.Zero, fmt.Errorf("non-positive exchange rate for %s", pair)
	}

	slog.Info("eastmoney forex rate fetched from API", "pair", pair, "rate", price)
	return price, nil
}

func IsFuturesSymbol(symbol string) bool {
	_, ok := symbolMarket[strings.ToLower(symbol)]
	return ok
}

func fetchCommodityQuote(symbol string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	querySymbol := marketsource.NormalizeForSource(symbol, "COMMODITY_CN", "eastmoney")
	lower := strings.ToLower(querySymbol)
	market, ok := symbolMarket[lower]
	if !ok {
		return nil, fmt.Errorf("unknown eastmoney symbol: %s", symbol)
	}

	var resp eastmoneyResponse
	r, err := httpClient.R().
		SetQueryParam("secid", fmt.Sprintf("%d.%s", market, lower)).
		SetQueryParam("fields", "f43,f57,f58,f59").
		SetResult(&resp).
		Get("http://push2.eastmoney.com/api/qt/stock/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney returned status %d", r.StatusCode())
	}

	if resp.RC != 0 || resp.Data == nil {
		return nil, fmt.Errorf("eastmoney no data for symbol %s", symbol)
	}

	f43, ok := parseF43(resp.Data.F43Raw)
	if !ok {
		return nil, fmt.Errorf("non-numeric f43 for commodity %s", symbol)
	}
	price, err := scaleEastmoneyPrice(f43, resp.Data.F59)
	if err != nil {
		return nil, fmt.Errorf("invalid price precision for commodity %s: %w", symbol, err)
	}
	if !price.IsPositive() {
		return nil, fmt.Errorf("non-positive price for commodity %s", symbol)
	}
	unit := symbolUnit[lower]

	slog.Info("eastmoney price fetched from API", "symbol", symbol, "price", price)
	return &marketsource.Quote{
		Symbol:           symbol,
		Name:             resp.Data.F58,
		Price:            price,
		OriginalPrice:    price,
		Currency:         "CNY",
		OriginalCurrency: "CNY",
		Unit:             unit,
	}, nil
}

func fetchAShareQuote(symbol string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	secid := marketsource.NormalizeForSource(symbol, "CN", "eastmoney")

	var resp eastmoneyResponse
	r, err := httpClient.R().
		SetQueryParam("secid", secid).
		SetQueryParam("fields", "f43,f57,f58,f59,f60").
		SetResult(&resp).
		Get("http://push2.eastmoney.com/api/qt/stock/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney A-share request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney A-share returned status %d", r.StatusCode())
	}

	if resp.RC != 0 || resp.Data == nil {
		return nil, fmt.Errorf("eastmoney no data for A-share %s", symbol)
	}

	price, err := parseEastmoneyPrice(resp.Data.F43Raw, resp.Data.F60Raw, resp.Data.F59)
	if err != nil {
		return nil, fmt.Errorf("invalid price for A-share %s: %w", symbol, err)
	}

	slog.Info("eastmoney A-share price fetched from API", "symbol", symbol, "price", price)
	return &marketsource.Quote{
		Symbol:           symbol,
		Name:             resp.Data.F58,
		Price:            price,
		OriginalPrice:    price,
		Currency:         "CNY",
		OriginalCurrency: "CNY",
	}, nil
}

func fetchUSStockQuote(symbol string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	ticker := strings.TrimSuffix(symbol, ".US")
	secid, err := resolveUSSecid(ticker)
	if err != nil {
		return nil, err
	}

	var resp eastmoneyResponse
	r, err := httpClient.R().
		SetQueryParam("secid", secid).
		SetQueryParam("fields", "f43,f57,f58,f59,f60").
		SetResult(&resp).
		Get("http://push2.eastmoney.com/api/qt/stock/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney US stock request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney US stock returned status %d", r.StatusCode())
	}

	if resp.RC != 0 || resp.Data == nil {
		return nil, fmt.Errorf("eastmoney no data for US stock %s", symbol)
	}

	price, err := parseEastmoneyPrice(resp.Data.F43Raw, resp.Data.F60Raw, resp.Data.F59)
	if err != nil {
		return nil, fmt.Errorf("invalid price for US stock %s: %w", symbol, err)
	}

	slog.Info("eastmoney US stock price fetched from API", "symbol", symbol, "price", price)
	return &marketsource.Quote{
		Symbol:           symbol,
		Name:             resp.Data.F58,
		Price:            price,
		OriginalPrice:    price,
		Currency:         "USD",
		OriginalCurrency: "USD",
	}, nil
}

func fetchHKStockQuote(symbol string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	secid := marketsource.NormalizeForSource(symbol, "HK", "eastmoney")

	var resp eastmoneyResponse
	r, err := httpClient.R().
		SetQueryParam("secid", secid).
		SetQueryParam("fields", "f43,f57,f58,f59,f60").
		SetResult(&resp).
		Get("http://push2.eastmoney.com/api/qt/stock/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney HK stock request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney HK stock returned status %d", r.StatusCode())
	}

	if resp.RC != 0 || resp.Data == nil {
		return nil, fmt.Errorf("eastmoney no data for HK stock %s", symbol)
	}

	price, err := parseEastmoneyPrice(resp.Data.F43Raw, resp.Data.F60Raw, resp.Data.F59)
	if err != nil {
		return nil, fmt.Errorf("invalid price for HK stock %s: %w", symbol, err)
	}

	slog.Info("eastmoney HK stock price fetched from API", "symbol", symbol, "price", price)
	return &marketsource.Quote{
		Symbol:           symbol,
		Name:             resp.Data.F58,
		Price:            price,
		OriginalPrice:    price,
		Currency:         "HKD",
		OriginalCurrency: "HKD",
	}, nil
}

type fundLSJZItem struct {
	FSRQ  string `json:"FSRQ"`  // 净值日期
	DWJZ  string `json:"DWJZ"`  // 单位净值
	LJJZ  string `json:"LJJZ"`  // 累计净值
	JZZZL string `json:"JZZZL"` // 日增长率
	SGZT  string `json:"SGZT"`  // 申购状态
	SHZT  string `json:"SHZT"`  // 赎回状态
}

type fundLSJZResponse struct {
	Data struct {
		LSJZList []fundLSJZItem `json:"LSJZList"`
	} `json:"Data"`
	ErrCode int    `json:"ErrCode"`
	ErrMsg  string `json:"ErrMsg"`
}

func fetchFundQuote(code string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized, call eastmoney.Init() first")
	}

	queryCode := marketsource.NormalizeForSource(code, "FUND", "eastmoney")

	r, err := httpClient.R().
		SetHeader("Referer", "https://fund.eastmoney.com/").
		SetQueryParam("fundCode", queryCode).
		SetQueryParam("pageIndex", "1").
		SetQueryParam("pageSize", "1").
		Get("https://api.fund.eastmoney.com/f10/lsjz")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney lsjz request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney lsjz returned status %d", r.StatusCode())
	}

	var resp fundLSJZResponse
	if err := json.Unmarshal(r.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("failed to parse lsjz response: %w", err)
	}
	if resp.ErrCode != 0 || len(resp.Data.LSJZList) == 0 {
		return nil, fmt.Errorf("eastmoney lsjz no data for %s: errCode=%d", code, resp.ErrCode)
	}

	item := resp.Data.LSJZList[0]
	price, err := decimal.NewFromString(item.DWJZ)
	if err != nil || !price.IsPositive() {
		return nil, fmt.Errorf("invalid NAV for fund %s: %q", code, item.DWJZ)
	}

	// Get fund name from FundValuationLast API
	name := fetchFundName(queryCode)

	slog.Info("eastmoney fund NAV fetched", "code", code, "price", price, "date", item.FSRQ)
	return &marketsource.Quote{
		Symbol:           code,
		Name:             name,
		Price:            price,
		OriginalPrice:    price,
		Currency:         "CNY",
		OriginalCurrency: "CNY",
	}, nil
}

type fundValuationItem struct {
	FCODE     string  `json:"FCODE"`
	SHORTNAME string  `json:"SHORTNAME"`
	NAV       float64 `json:"NAV"`
}

type fundValuationResponse struct {
	Data      []fundValuationItem `json:"data"`
	ErrorCode int                 `json:"errorCode"`
	Success   bool                `json:"success"`
}

func fetchFundName(queryCode string) string {
	r, err := httpClient.R().
		SetQueryParam("FCODES", queryCode).
		SetQueryParam("FIELDS", "FCODE,SHORTNAME").
		Get("https://fundcomapi.eastmoney.com/mm/newCore/FundValuationLast")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		slog.Debug("eastmoney: failed to fetch fund name", "code", queryCode, "error", err)
		return queryCode
	}
	if r.IsStatusFailure() {
		slog.Debug("eastmoney: fund name returned error status", "code", queryCode, "status", r.StatusCode())
		return queryCode
	}
	var resp fundValuationResponse
	if err := json.Unmarshal(r.Bytes(), &resp); err != nil {
		slog.Debug("eastmoney: failed to parse fund name response", "code", queryCode, "error", err)
		return queryCode
	}
	if !resp.Success || len(resp.Data) == 0 || resp.Data[0].SHORTNAME == "" {
		slog.Debug("eastmoney: fund name not found in response", "code", queryCode)
		return queryCode
	}
	return resp.Data[0].SHORTNAME
}

type eastmoneyKlineResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		Klines []string `json:"klines"`
	} `json:"data"`
}

func resolveHistorySecid(symbol, market string) (string, error) {
	upper := strings.ToUpper(strings.TrimSpace(symbol))
	mkt := strings.ToUpper(strings.TrimSpace(market))
	switch upper {
	case "000300.SH", "000300.SS":
		return "1.000300", nil
	case "000300":
		if mkt == "" || mkt == "CN" {
			return "1.000300", nil
		}
	case "000510.SH", "000510.SS":
		return "1.000510", nil
	case "000510":
		if mkt == "" || mkt == "CN" {
			return "1.000510", nil
		}
	case "^GSPC", "SPX":
		return "100.SPX", nil
	case "^NDX", "NDX":
		return "100.NDX", nil
	case "^HSI", "HSI":
		return "100.HSI", nil
	}
	return "", fmt.Errorf("eastmoney history not supported for symbol %s (%s)", symbol, market)
}

func parseKlineLines(klines []string) ([]marketsource.HistoricalPoint, error) {
	byDate := make(map[string]decimal.Decimal, len(klines))
	for _, line := range klines {
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		dateStr := strings.TrimSpace(parts[0])
		if _, err := time.Parse("2006-01-02", dateStr); err != nil {
			continue
		}
		closeVal, err := decimal.NewFromString(strings.TrimSpace(parts[2]))
		if err != nil || !closeVal.IsPositive() {
			continue
		}
		byDate[dateStr] = closeVal
	}
	if len(byDate) == 0 {
		return nil, fmt.Errorf("eastmoney kline contained no valid historical points")
	}

	points := make([]marketsource.HistoricalPoint, 0, len(byDate))
	for date, closeVal := range byDate {
		points = append(points, marketsource.HistoricalPoint{Date: date, Close: closeVal})
	}
	slices.SortFunc(points, func(a, b marketsource.HistoricalPoint) int {
		return strings.Compare(a.Date, b.Date)
	})
	return points, nil
}

// FetchHistory retrieves daily close prices for supported benchmark index symbols.
func (c *Client) FetchHistory(symbol, market string, start, end time.Time) ([]marketsource.HistoricalPoint, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("eastmoney client not initialized")
	}
	secid, err := resolveHistorySecid(symbol, market)
	if err != nil {
		return nil, err
	}

	var resp eastmoneyKlineResponse
	r, err := httpClient.R().
		SetQueryParam("secid", secid).
		SetQueryParam("fields1", "f1,f2,f3,f4,f5,f6").
		SetQueryParam("fields2", "f51,f52,f53,f54,f55,f56").
		SetQueryParam("klt", "101").
		SetQueryParam("fqt", "1").
		SetQueryParam("beg", start.UTC().Format("20060102")).
		SetQueryParam("end", end.UTC().Format("20060102")).
		SetResult(&resp).
		Get("https://push2his.eastmoney.com/api/qt/stock/kline/get")
	if r != nil {
		defer marketsource.CloseBody(r.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("eastmoney kline request failed: %w", err)
	}
	if r.IsStatusFailure() {
		return nil, fmt.Errorf("eastmoney kline returned status %d", r.StatusCode())
	}
	if resp.Data == nil {
		return nil, fmt.Errorf("eastmoney kline returned empty data for %s", secid)
	}
	return parseKlineLines(resp.Data.Klines)
}
