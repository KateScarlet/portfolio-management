package binance

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

const (
	ProviderID     = "binance"
	defaultBaseURL = "https://api.binance.com"

	defaultEquityTradeLookback = 365 * 24 * time.Hour
	equityHistoryChunkWindow   = 30 * 24 * time.Hour
	equityTradeOverlapWindow   = 5 * time.Minute
	corpActionOverlapWindow    = 24 * time.Hour
	maxHistoryPagesPerChunk    = 20
	maxCorpActionPages         = 10
)

var stablecoins = map[string]bool{
	"USDT":  true,
	"USDC":  true,
	"FDUSD": true,
	"BUSD":  true,
	"TUSD":  true,
	"DAI":   true,
	"USDP":  true,
	"USD":   true,
}

// Client implements accountsync.Provider for Binance read-only APIs
// (Spot, Funding wallet, US Stocks /sapi/v1/equity/*, Tokenized Stocks,
// US Equity trade history, and Corporate Action dividend records).
type Client struct {
	HTTPClient *http.Client
	NowFunc    func() time.Time
	// baseURL is a test-only override; user-supplied credentials cannot override the API host.
	baseURL string
}

func newDefaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func New() *Client {
	return &Client{
		HTTPClient: newDefaultHTTPClient(),
		NowFunc:    time.Now,
	}
}

func (c *Client) ID() string {
	return ProviderID
}

func (c *Client) Meta() accountsync.ProviderMeta {
	return accountsync.ProviderMeta{
		ID:          ProviderID,
		DisplayName: "Binance（币安）",
		Description: "通过只读 API 同步币安现货、资金账户、美股（EQ_*）、代币化美股（如 AAPLB）持仓估值，以及美股成交历史与公司行动分红流水（请仅勾选读取权限，勿开启交易或提现权限）",
		CredentialFields: []accountsync.CredentialFieldSpec{
			{
				Key:         "apiKey",
				Label:       "API Key",
				Required:    true,
				Secret:      false,
				Placeholder: "输入 Binance 只读 API Key",
			},
			{
				Key:         "apiSecret",
				Label:       "API Secret",
				Required:    true,
				Secret:      true,
				Placeholder: "输入 Binance API Secret",
			},
			{
				Key:          "scopes",
				Label:        "同步范围",
				Required:     false,
				Secret:       false,
				Placeholder:  "默认同步全部范围",
				DefaultValue: "all",
				Multiple:     true,
				Options: []accountsync.CredentialFieldOption{
					{Value: "spot", Label: "现货账户"},
					{Value: "funding", Label: "资金账户"},
					{Value: "us_stocks", Label: "美股 / 代币化美股"},
				},
			},
		},
		SupportedSyncModes: []string{models.AccountSyncModeTransactions, models.AccountSyncModeSnapshot},
		DefaultSyncMode:    models.AccountSyncModeTransactions,
	}
}

type syncScopes struct {
	spot     bool // Spot wallet crypto & stablecoins
	funding  bool // Funding wallet crypto & stablecoins
	usStocks bool // US/HK equities (EQ_*) & tokenized stocks (*B) across Spot + Funding wallets
}

func (s syncScopes) needSpotWallet() bool {
	return s.spot || s.usStocks
}

func (s syncScopes) needFundingWallet() bool {
	return s.funding || s.usStocks
}

func (s syncScopes) includeCrypto() bool {
	return s.spot || s.funding
}

func (s syncScopes) syncedMarkets() []string {
	if s.usStocks && s.includeCrypto() {
		return nil
	}
	if s.usStocks {
		return []string{"US", "HK"}
	}
	return []string{"CRYPTO"}
}

func parseSyncScopes(raw string) syncScopes {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "all" {
		return syncScopes{spot: true, funding: true, usStocks: true}
	}
	var out syncScopes
	for part := range strings.SplitSeq(s, ",") {
		switch strings.TrimSpace(part) {
		case "all":
			return syncScopes{spot: true, funding: true, usStocks: true}
		case "spot", "crypto":
			out.spot = true
		case "funding", "card":
			out.funding = true
		case "us_stocks", "stocks", "equity", "tokenized", "bstocks":
			out.usStocks = true
		}
	}
	if !out.spot && !out.funding && !out.usStocks {
		return syncScopes{spot: true, funding: true, usStocks: true}
	}
	return out
}

type syncCursor struct {
	EquityTradeLastMs       int64 `json:"equityTradeLastMs,omitempty"`
	EquityTradeEarliestMs   int64 `json:"equityTradeEarliestMs,omitempty"`
	EquityCorpActionLastMs  int64 `json:"equityCorpActionLastMs,omitempty"`
	BStocksCorpActionLastMs int64 `json:"bstocksCorpActionLastMs,omitempty"`
	// Legacy shared cursor kept only for backward-compatible reads.
	CorpActionLastMs int64 `json:"corpActionLastMs,omitempty"`
}

func parseSyncCursor(raw string) syncCursor {
	var cur syncCursor
	if strings.TrimSpace(raw) == "" {
		return cur
	}
	_ = json.Unmarshal([]byte(raw), &cur)
	if cur.EquityCorpActionLastMs == 0 && cur.CorpActionLastMs > 0 {
		cur.EquityCorpActionLastMs = cur.CorpActionLastMs
	}
	if cur.BStocksCorpActionLastMs == 0 && cur.CorpActionLastMs > 0 {
		cur.BStocksCorpActionLastMs = cur.CorpActionLastMs
	}
	cur.CorpActionLastMs = 0
	return cur
}

func encodeSyncCursor(cur syncCursor) string {
	cur.CorpActionLastMs = 0
	if cur.EquityTradeLastMs == 0 && cur.EquityTradeEarliestMs == 0 && cur.EquityCorpActionLastMs == 0 && cur.BStocksCorpActionLastMs == 0 {
		return ""
	}
	b, err := json.Marshal(cur)
	if err != nil {
		return ""
	}
	return string(b)
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return newDefaultHTTPClient()
}

func (c *Client) now() time.Time {
	if c != nil && c.NowFunc != nil {
		return c.NowFunc()
	}
	return time.Now()
}

func (c *Client) apiBaseURL() string {
	if c != nil {
		if base := strings.TrimRight(strings.TrimSpace(c.baseURL), "/"); base != "" {
			return base
		}
	}
	return defaultBaseURL
}

type accountResponse struct {
	Balances []struct {
		Asset  string `json:"asset"`
		Free   string `json:"free"`
		Locked string `json:"locked"`
	} `json:"balances"`
}

type fundingAsset struct {
	Asset       string `json:"asset"`
	Free        string `json:"free"`
	Locked      string `json:"locked"`
	Freeze      string `json:"freeze"`
	Withdrawing string `json:"withdrawing"`
}

type userAsset struct {
	Asset       string `json:"asset"`
	Free        string `json:"free"`
	Locked      string `json:"locked"`
	Freeze      string `json:"freeze"`
	Withdrawing string `json:"withdrawing"`
	IPOable     string `json:"ipoable"`
}

type tickerPrice struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
}

type tokenizedAsset struct {
	AssetCode              string `json:"assetCode"`
	AssetName              string `json:"assetName"`
	UnderlyingEquitySymbol string `json:"underlyingEquitySymbol"`
	Multiplier             string `json:"multiplier"`
	MultiplierValid        *bool  `json:"multiplierValid"`
}

type equityQuote struct {
	Symbol   string `json:"symbol"`
	BidPrice string `json:"bidPrice"`
	AskPrice string `json:"askPrice"`
}

type equityTradeRow struct {
	ExecutionID string `json:"executionId"`
	OrderID     string `json:"orderId"`
	Symbol      string `json:"symbol"`
	Quote       string `json:"quote"`
	Side        string `json:"side"`
	OrderType   string `json:"orderType"`
	Price       string `json:"price"`
	Qty         string `json:"qty"`
	Total       string `json:"total"`
	ExecutionAt int64  `json:"executionAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type equityTradeHistoryResponse struct {
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
	Rows  []equityTradeRow `json:"rows"`
}

type equityOrderRow struct {
	OrderID   string `json:"orderId"`
	FilledQty string `json:"filledQty"`
	Fee       string `json:"fee"`
}

type equityOrderHistoryResponse struct {
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
	Rows  []equityOrderRow `json:"rows"`
}

type corpActionItem struct {
	ID           int64  `json:"id"`
	UserID       int64  `json:"userId"`
	AssetCode    string `json:"assetCode"`
	EventType    string `json:"eventType"`
	Amount       string `json:"amount"`
	PayDate      string `json:"payDate,omitempty"`
	PaymentDate  string `json:"paymentDate,omitempty"`
	PayTime      int64  `json:"payTime,omitempty"`
	ExecuteTime  int64  `json:"executeTime,omitempty"`
	CreateTime   int64  `json:"createTime,omitempty"`
	DBModifyTime int64  `json:"dbModifyTime"`
}

func parseFlexibleDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if ms, err := strconv.ParseInt(raw, 10, 64); err == nil && ms > 0 {
		if ms < 1e11 {
			return time.Unix(ms, 0).UTC(), true
		}
		return time.UnixMilli(ms).UTC(), true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// resolveCorpActionPaymentDate prefers explicit dividend payment date fields when
// provided by Binance, falling back to executeTime/createTime and finally dbModifyTime
// (currently the only documented timestamp on /sapi/v1/{equity,bstocks}/corp-action/history).
func resolveCorpActionPaymentDate(item corpActionItem, fallback time.Time) time.Time {
	if t, ok := parseFlexibleDate(item.PaymentDate); ok {
		return t
	}
	if t, ok := parseFlexibleDate(item.PayDate); ok {
		return t
	}
	if item.PayTime > 0 {
		return time.UnixMilli(item.PayTime).UTC()
	}
	if item.ExecuteTime > 0 {
		return time.UnixMilli(item.ExecuteTime).UTC()
	}
	if item.CreateTime > 0 {
		return time.UnixMilli(item.CreateTime).UTC()
	}
	if item.DBModifyTime > 0 {
		return time.UnixMilli(item.DBModifyTime).UTC()
	}
	return fallback
}

type corpActionResponse struct {
	Items    []corpActionItem `json:"items"`
	NextTime int64            `json:"nextTime"`
	NextID   int64            `json:"nextId"`
}

type apiError struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func signQuery(query, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(query))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Client) doSignedRequest(ctx context.Context, method, path string, extra url.Values, creds accountsync.Credentials) ([]byte, error) {
	apiKey := strings.TrimSpace(creds["apiKey"])
	apiSecret := strings.TrimSpace(creds["apiSecret"])
	if apiKey == "" || apiSecret == "" {
		return nil, fmt.Errorf("binance API Key 和 API Secret 不能为空")
	}

	params := url.Values{}
	for k, vals := range extra {
		for _, v := range vals {
			params.Add(k, v)
		}
	}
	params.Set("timestamp", strconv.FormatInt(c.now().UnixMilli(), 10))
	params.Set("recvWindow", "10000")
	query := params.Encode()
	sig := signQuery(query, apiSecret)

	endpoint := fmt.Sprintf("%s%s?%s&signature=%s", c.apiBaseURL(), path, query, sig)
	req, err := http.NewRequestWithContext(ctx, method, endpoint, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build binance request %s: %w", path, err)
	}
	req.Header.Set("X-MBX-APIKEY", apiKey)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("request binance %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read binance %s response: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		var binErr apiError
		if json.Unmarshal(body, &binErr) == nil && binErr.Msg != "" {
			return body, fmt.Errorf("binance API 错误 (%d): %s", binErr.Code, binErr.Msg)
		}
		return body, fmt.Errorf("binance API 返回状态码 %d", resp.StatusCode)
	}
	return body, nil
}

func (c *Client) fetchAccount(ctx context.Context, creds accountsync.Credentials) (*accountResponse, error) {
	body, err := c.doSignedRequest(ctx, http.MethodGet, "/api/v3/account", nil, creds)
	if err != nil {
		return nil, err
	}
	var out accountResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode binance account: %w", err)
	}
	return &out, nil
}

// fetchFundingAssets queries Binance Funding Wallet (CARD), which is the default
// settlement wallet for minted tokenized stocks (e.g. AAPLB).
func (c *Client) fetchFundingAssets(ctx context.Context, creds accountsync.Credentials) ([]fundingAsset, error) {
	body, err := c.doSignedRequest(ctx, http.MethodPost, "/sapi/v1/asset/get-funding-asset", nil, creds)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	var out []fundingAsset
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode binance funding assets: %w", err)
	}
	return out, nil
}

// fetchUserAssets queries Binance Spot wallet balances including freeze/withdrawing/ipoable
// fields omitted by GET /api/v3/account.
func (c *Client) fetchUserAssets(ctx context.Context, creds accountsync.Credentials) ([]userAsset, error) {
	body, err := c.doSignedRequest(ctx, http.MethodPost, "/sapi/v3/asset/getUserAsset", nil, creds)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	var out []userAsset
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode binance user assets: %w", err)
	}
	return out, nil
}

// fetchTokenizedAssets queries /sapi/v1/equity/market/tokenized-assets (MARKET_DATA, X-MBX-APIKEY only).
func (c *Client) fetchTokenizedAssets(ctx context.Context, creds accountsync.Credentials) (map[string]tokenizedAsset, error) {
	endpoint := fmt.Sprintf("%s/sapi/v1/equity/market/tokenized-assets", c.apiBaseURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build tokenized assets request: %w", err)
	}
	if apiKey := strings.TrimSpace(creds["apiKey"]); apiKey != "" {
		req.Header.Set("X-MBX-APIKEY", apiKey)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("request binance tokenized assets: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read binance tokenized assets: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("binance 代币化股票列表返回状态码 %d", resp.StatusCode)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return map[string]tokenizedAsset{}, nil
	}

	var list []tokenizedAsset
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("decode binance tokenized assets: %w", err)
	}

	byCode := make(map[string]tokenizedAsset, len(list))
	for _, item := range list {
		code := strings.ToUpper(strings.TrimSpace(item.AssetCode))
		if code != "" && strings.TrimSpace(item.UnderlyingEquitySymbol) != "" {
			byCode[code] = item
		}
	}
	return byCode, nil
}

// fetchUSEquityQuote queries /sapi/v1/equity/market/quote?symbol=<TICKER> (MARKET_DATA, X-MBX-APIKEY only).
// Binance returns an empty response body when no quote is available.
func (c *Client) fetchUSEquityQuote(ctx context.Context, ticker string, creds accountsync.Credentials) (decimal.Decimal, error) {
	params := url.Values{}
	params.Set("symbol", strings.ToUpper(strings.TrimSpace(ticker)))
	endpoint := fmt.Sprintf("%s/sapi/v1/equity/market/quote?%s", c.apiBaseURL(), params.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return decimal.Zero, fmt.Errorf("build equity quote request: %w", err)
	}
	if apiKey := strings.TrimSpace(creds["apiKey"]); apiKey != "" {
		req.Header.Set("X-MBX-APIKEY", apiKey)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return decimal.Zero, fmt.Errorf("request equity quote %s: %w", ticker, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return decimal.Zero, fmt.Errorf("read equity quote %s: %w", ticker, err)
	}
	if resp.StatusCode != http.StatusOK {
		return decimal.Zero, fmt.Errorf("binance 美股行情接口返回状态码 %d", resp.StatusCode)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return decimal.Zero, nil
	}

	var q equityQuote
	if err := json.Unmarshal(body, &q); err != nil {
		return decimal.Zero, fmt.Errorf("decode equity quote %s: %w", ticker, err)
	}
	return midPriceFromBidAsk(q.BidPrice, q.AskPrice), nil
}

type orderFeeInfo struct {
	fee       decimal.Decimal
	filledQty decimal.Decimal
}

func (c *Client) fetchEquityOrderFees(ctx context.Context, startMs, endMs int64, creds accountsync.Credentials) map[string]orderFeeInfo {
	out := make(map[string]orderFeeInfo)
	const pageSize = 100
	for page := 1; page <= maxHistoryPagesPerChunk; page++ {
		params := url.Values{}
		params.Set("startTime", strconv.FormatInt(startMs, 10))
		params.Set("endTime", strconv.FormatInt(endMs, 10))
		params.Set("orderStatus", "FILLED,PARTIALLY_FILLED")
		params.Set("current", strconv.Itoa(page))
		params.Set("size", strconv.Itoa(pageSize))

		body, err := c.doSignedRequest(ctx, http.MethodGet, "/sapi/v1/equity/order/history", params, creds)
		if err != nil || len(bytes.TrimSpace(body)) == 0 {
			break
		}
		var resp equityOrderHistoryResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			break
		}
		for _, row := range resp.Rows {
			fee := parsePositiveDecimal(row.Fee)
			filledQty := parsePositiveDecimal(row.FilledQty)
			if row.OrderID != "" && fee.IsPositive() && filledQty.IsPositive() {
				out[row.OrderID] = orderFeeInfo{fee: fee, filledQty: filledQty}
			}
		}
		if len(resp.Rows) < pageSize || int64(page*pageSize) >= resp.Total {
			break
		}
	}
	return out
}

type timeRangeMs struct {
	start int64
	end   int64
}

// fetchEquityTrades queries GET /sapi/v1/equity/trade/history in 30-day windows
// and allocates order-level commission fees proportionally across fills.
// When an existing cursor has not yet scanned back to defaultEquityTradeLookback
// (e.g. legacy 90-day cursors), it automatically backfills the missing history once.
func (c *Client) fetchEquityTrades(ctx context.Context, sinceMs, earliestMs int64, creds accountsync.Credentials) ([]accountsync.SyncedTrade, int64, int64, error) {
	nowMs := c.now().UnixMilli()
	lookbackStartMs := max(nowMs-defaultEquityTradeLookback.Milliseconds(), 0)

	var ranges []timeRangeMs
	nextEarliestMs := earliestMs
	switch {
	case sinceMs <= 0 || earliestMs <= 0:
		// First sync or legacy cursor without earliest-scan marker: scan full lookback window.
		if lookbackStartMs < nowMs {
			ranges = append(ranges, timeRangeMs{start: lookbackStartMs, end: nowMs})
		}
		nextEarliestMs = lookbackStartMs
	default:
		incStart := max(sinceMs-equityTradeOverlapWindow.Milliseconds(), 0)
		if earliestMs > lookbackStartMs {
			backfillEnd := min(earliestMs, nowMs)
			if incStart < backfillEnd {
				// Backfill and incremental windows overlap; merge into one contiguous scan.
				ranges = append(ranges, timeRangeMs{start: lookbackStartMs, end: nowMs})
			} else {
				if lookbackStartMs < backfillEnd {
					ranges = append(ranges, timeRangeMs{start: lookbackStartMs, end: backfillEnd})
				}
				if incStart < nowMs {
					ranges = append(ranges, timeRangeMs{start: incStart, end: nowMs})
				}
			}
			nextEarliestMs = lookbackStartMs
		} else if incStart < nowMs {
			ranges = append(ranges, timeRangeMs{start: incStart, end: nowMs})
		}
	}

	if len(ranges) == 0 {
		return nil, sinceMs, earliestMs, nil
	}

	const pageSize = 100
	chunkMs := equityHistoryChunkWindow.Milliseconds()
	seenExec := make(map[string]bool)
	var trades []accountsync.SyncedTrade
	maxExecMs := sinceMs

	for _, r := range ranges {
		for winStart := r.start; winStart < r.end; winStart += chunkMs {
			winEnd := min(winStart+chunkMs, r.end)

			var windowRows []equityTradeRow
			for page := 1; page <= maxHistoryPagesPerChunk; page++ {
				params := url.Values{}
				params.Set("startTime", strconv.FormatInt(winStart, 10))
				params.Set("endTime", strconv.FormatInt(winEnd, 10))
				params.Set("current", strconv.Itoa(page))
				params.Set("size", strconv.Itoa(pageSize))

				body, err := c.doSignedRequest(ctx, http.MethodGet, "/sapi/v1/equity/trade/history", params, creds)
				if err != nil {
					return trades, maxExecMs, earliestMs, err
				}
				if len(bytes.TrimSpace(body)) == 0 {
					break
				}
				var resp equityTradeHistoryResponse
				if err := json.Unmarshal(body, &resp); err != nil {
					return trades, maxExecMs, earliestMs, fmt.Errorf("decode equity trade history: %w", err)
				}
				windowRows = append(windowRows, resp.Rows...)
				if len(resp.Rows) < pageSize || int64(page*pageSize) >= resp.Total {
					break
				}
			}

			if len(windowRows) == 0 {
				continue
			}

			// Best-effort fetch of order-level fees for this window (removed from trade rows by Binance).
			orderFees := c.fetchEquityOrderFees(ctx, winStart, winEnd, creds)

			for _, row := range windowRows {
				execID := strings.TrimSpace(row.ExecutionID)
				if execID == "" || seenExec[execID] {
					continue
				}
				seenExec[execID] = true

				ticker := strings.ToUpper(strings.TrimSpace(row.Symbol))
				qty := parsePositiveDecimal(row.Qty)
				price := parsePositiveDecimal(row.Price)
				if ticker == "" || !qty.IsPositive() || !price.IsPositive() {
					continue
				}

				var side string
				switch strings.ToUpper(strings.TrimSpace(row.Side)) {
				case "BUY":
					side = "buy"
				case "SELL":
					side = "sell"
				default:
					continue
				}

				fee := decimal.Zero
				if info, ok := orderFees[row.OrderID]; ok && info.filledQty.IsPositive() {
					fee = info.fee.Mul(qty).Div(info.filledQty)
				}

				execTime := c.now()
				if row.ExecutionAt > 0 {
					execTime = time.UnixMilli(row.ExecutionAt)
					if row.ExecutionAt > maxExecMs {
						maxExecMs = row.ExecutionAt
					}
				}

				trades = append(trades, accountsync.SyncedTrade{
					ExternalID: "binance:eq_trade:" + execID,
					AssetId:    models.AssetStocks,
					Symbol:     marketsource.NormalizeSymbol(ticker, "US"),
					Name:       ticker,
					Market:     "US",
					Currency:   "USD",
					Type:       side,
					Date:       execTime,
					Shares:     qty,
					Price:      price,
					Fee:        fee,
				})
			}
		}
	}

	sort.Slice(trades, func(i, j int) bool {
		if !trades[i].Date.Equal(trades[j].Date) {
			return trades[i].Date.Before(trades[j].Date)
		}
		return trades[i].ExternalID < trades[j].ExternalID
	})

	// Advance cursor to at least the end of the scanned window (nowMs) so subsequent
	// syncs without new fills do not re-scan months of empty 30-day windows.
	nextCursorMs := max(maxExecMs, nowMs)
	return trades, nextCursorMs, nextEarliestMs, nil
}

func (c *Client) fetchCorpActionPages(ctx context.Context, path string, cutoffMs int64, creds accountsync.Credentials) ([]corpActionItem, error) {
	var all []corpActionItem
	var lastTime int64
	var lastID int64

	for range maxCorpActionPages {
		params := url.Values{}
		params.Set("limit", "100")
		if lastTime > 0 && lastID > 0 {
			params.Set("lastTime", strconv.FormatInt(lastTime, 10))
			params.Set("lastId", strconv.FormatInt(lastID, 10))
		}

		body, err := c.doSignedRequest(ctx, http.MethodGet, path, params, creds)
		if err != nil {
			return all, err
		}
		if len(bytes.TrimSpace(body)) == 0 {
			break
		}
		var resp corpActionResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return all, fmt.Errorf("decode corp action history %s: %w", path, err)
		}

		reachedCutoff := false
		for _, item := range resp.Items {
			if cutoffMs > 0 && item.DBModifyTime > 0 && item.DBModifyTime < cutoffMs {
				reachedCutoff = true
				continue
			}
			all = append(all, item)
		}

		if reachedCutoff || resp.NextTime <= 0 || resp.NextID <= 0 || len(resp.Items) == 0 {
			break
		}
		lastTime = resp.NextTime
		lastID = resp.NextID
	}
	return all, nil
}

func resolveEquityAssetCode(assetCode string, tokenizedMap map[string]tokenizedAsset) (symbol, market, currency string, ok bool) {
	code := strings.ToUpper(strings.TrimSpace(assetCode))
	if code == "" {
		return "", "", "", false
	}
	if after, ok0 := strings.CutPrefix(code, "EQ_HK_"); ok0 {
		hkCode := after
		if hkCode == "" {
			return "", "", "", false
		}
		return marketsource.NormalizeSymbol(hkCode, "HK"), "HK", "HKD", true
	}
	if after, ok0 := strings.CutPrefix(code, "EQ_"); ok0 {
		ticker := after
		if ticker == "" {
			return "", "", "", false
		}
		return marketsource.NormalizeSymbol(ticker, "US"), "US", "USD", true
	}
	if tok, found := tokenizedMap[code]; found {
		underlying := strings.ToUpper(strings.TrimSpace(tok.UnderlyingEquitySymbol))
		if underlying != "" {
			return marketsource.NormalizeSymbol(underlying, "US"), "US", "USD", true
		}
	}
	return "", "", "", false
}

// fetchCorpActionEndpointDividends queries one corporate-action endpoint with its
// own cursor and namespaces ExternalID by endpoint key so equity and bstocks ID
// spaces never collide.
func (c *Client) fetchCorpActionEndpointDividends(
	ctx context.Context,
	epKey string,
	epPath string,
	sinceMs int64,
	tokenizedMap map[string]tokenizedAsset,
	creds accountsync.Credentials,
) ([]accountsync.SyncedDividend, int64, error) {
	if epKey == "bstocks" && tokenizedMap == nil {
		return nil, sinceMs, fmt.Errorf("tokenized assets catalog unavailable")
	}
	now := c.now()
	nowMs := now.UnixMilli()
	var cutoffMs int64
	if sinceMs > 0 {
		cutoffMs = max(sinceMs-corpActionOverlapWindow.Milliseconds(), 0)
	}

	items, err := c.fetchCorpActionPages(ctx, epPath, cutoffMs, creds)
	if err != nil {
		return nil, sinceMs, err
	}

	seenID := make(map[int64]bool, len(items))
	var dividends []accountsync.SyncedDividend
	maxModifyMs := sinceMs

	for _, item := range items {
		if item.ID <= 0 || seenID[item.ID] {
			continue
		}
		seenID[item.ID] = true

		if item.DBModifyTime > maxModifyMs {
			maxModifyMs = item.DBModifyTime
		}

		if !strings.EqualFold(strings.TrimSpace(item.EventType), "CASH_DIVIDEND") {
			continue
		}
		amount := parsePositiveDecimal(item.Amount)
		if !amount.IsPositive() {
			continue
		}
		symbol, market, currency, ok := resolveEquityAssetCode(item.AssetCode, tokenizedMap)
		if !ok {
			continue
		}

		payDate := resolveCorpActionPaymentDate(item, now)
		dividends = append(dividends, accountsync.SyncedDividend{
			ExternalID:  fmt.Sprintf("binance:corp_action:%s:%d", epKey, item.ID),
			Symbol:      symbol,
			Market:      market,
			PaymentDate: payDate,
			GrossAmount: amount,
			TaxAmount:   decimal.Zero,
			Currency:    currency,
			Type:        "cash",
			Note:        fmt.Sprintf("Binance 公司行动现金分红 (%s)", strings.TrimSpace(item.AssetCode)),
		})
	}

	nextCursorMs := max(maxModifyMs, nowMs)
	return dividends, nextCursorMs, nil
}

func midPriceFromBidAsk(bidStr, askStr string) decimal.Decimal {
	bid, _ := decimal.NewFromString(strings.TrimSpace(bidStr))
	ask, _ := decimal.NewFromString(strings.TrimSpace(askStr))
	switch {
	case bid.IsPositive() && ask.IsPositive():
		return bid.Add(ask).Div(decimal.NewFromInt(2))
	case bid.IsPositive():
		return bid
	case ask.IsPositive():
		return ask
	default:
		return decimal.Zero
	}
}

func (c *Client) fetchTickerPrices(ctx context.Context) (map[string]decimal.Decimal, error) {
	endpoint := fmt.Sprintf("%s/api/v3/ticker/price", c.apiBaseURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build ticker request: %w", err)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("request binance tickers: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read binance tickers: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("binance 行情接口返回状态码 %d", resp.StatusCode)
	}

	var tickers []tickerPrice
	if err := json.Unmarshal(body, &tickers); err != nil {
		return nil, fmt.Errorf("decode binance tickers: %w", err)
	}

	prices := make(map[string]decimal.Decimal, len(tickers))
	for _, t := range tickers {
		if d, err := decimal.NewFromString(t.Price); err == nil && d.IsPositive() {
			prices[t.Symbol] = d
		}
	}
	return prices, nil
}

func resolveUSDPrice(asset string, tickers map[string]decimal.Decimal) decimal.Decimal {
	upper := strings.ToUpper(asset)
	if stablecoins[upper] {
		return decimal.NewFromInt(1)
	}
	for _, quote := range []string{"USDT", "USDC", "FDUSD"} {
		if p, ok := tickers[upper+quote]; ok && p.IsPositive() {
			return p
		}
	}
	if btcPrice, ok := tickers[upper+"BTC"]; ok && btcPrice.IsPositive() {
		if btcUSDT, ok := tickers["BTCUSDT"]; ok && btcUSDT.IsPositive() {
			return btcPrice.Mul(btcUSDT)
		}
	}
	return decimal.Zero
}

func parsePositiveDecimal(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !d.IsPositive() {
		return decimal.Zero
	}
	return d
}

func (c *Client) Validate(ctx context.Context, creds accountsync.Credentials) (accountsync.Credentials, error) {
	_, err := c.fetchAccount(ctx, creds)
	return nil, err
}

type aggregatedPosition struct {
	pos            accountsync.SyncedPosition
	hasUnderlying  bool
	hasTokenized   bool
	underlyingName string
	tokenizedName  string
}

func (c *Client) Sync(ctx context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error) {
	scopes := parseSyncScopes(creds["scopes"])

	spotBalances := make(map[string]decimal.Decimal)
	fundingBalances := make(map[string]decimal.Decimal)
	partialSnapshot := false
	var warnings []string

	if scopes.needSpotWallet() {
		acc, err := c.fetchAccount(ctx, creds)
		if err != nil {
			return nil, err
		}
		for _, b := range acc.Balances {
			asset := strings.ToUpper(strings.TrimSpace(b.Asset))
			if asset == "" {
				continue
			}
			total := parsePositiveDecimal(b.Free).Add(parsePositiveDecimal(b.Locked))
			if total.IsPositive() {
				spotBalances[asset] = spotBalances[asset].Add(total)
			}
		}

		// Best-effort supplement from /sapi/v3/asset/getUserAsset to capture freeze,
		// withdrawing, and ipoable balances omitted by /api/v3/account.
		// Take max per asset rather than adding because both endpoints query Spot wallet.
		if userAssets, uaErr := c.fetchUserAssets(ctx, creds); uaErr == nil {
			uaTotals := make(map[string]decimal.Decimal, len(userAssets))
			for _, ua := range userAssets {
				asset := strings.ToUpper(strings.TrimSpace(ua.Asset))
				if asset == "" {
					continue
				}
				total := parsePositiveDecimal(ua.Free).
					Add(parsePositiveDecimal(ua.Locked)).
					Add(parsePositiveDecimal(ua.Freeze)).
					Add(parsePositiveDecimal(ua.Withdrawing)).
					Add(parsePositiveDecimal(ua.IPOable))
				if total.IsPositive() {
					uaTotals[asset] = uaTotals[asset].Add(total)
				}
			}
			for asset, uaTotal := range uaTotals {
				if uaTotal.GreaterThan(spotBalances[asset]) {
					spotBalances[asset] = uaTotal
				}
			}
		} else {
			slog.Debug("binance getUserAsset skipped", "error", uaErr)
		}
	}

	if scopes.needFundingWallet() {
		if fundingList, err := c.fetchFundingAssets(ctx, creds); err == nil {
			for _, f := range fundingList {
				asset := strings.ToUpper(strings.TrimSpace(f.Asset))
				if asset == "" {
					continue
				}
				total := parsePositiveDecimal(f.Free).
					Add(parsePositiveDecimal(f.Locked)).
					Add(parsePositiveDecimal(f.Freeze)).
					Add(parsePositiveDecimal(f.Withdrawing))
				if total.IsPositive() {
					fundingBalances[asset] = fundingBalances[asset].Add(total)
				}
			}
		} else {
			if !scopes.needSpotWallet() {
				return nil, err
			}
			partialSnapshot = true
			slog.Warn("binance funding wallet sync failed; skipping vanished-holding cleanup", "error", err)
			warnings = append(warnings, fmt.Sprintf("资金账户(Funding)拉取失败，已跳过缺失持仓清零: %v", err))
		}
	}

	// Always fetch the tokenized-asset catalog whenever spot/funding balances may be classified
	// into crypto or US stocks, so tokenized equities (e.g. AAPLB) never leak into .CC crypto
	// holdings when us_stocks is unchecked or the catalog request fails.
	var tokenizedMap map[string]tokenizedAsset
	if scopes.usStocks || scopes.includeCrypto() {
		if m, err := c.fetchTokenizedAssets(ctx, creds); err == nil {
			tokenizedMap = m
		} else {
			partialSnapshot = true
			slog.Warn("binance tokenized assets catalog failed; skipping crypto classification and vanished-holding cleanup", "error", err)
			warnings = append(warnings, fmt.Sprintf("代币化股票映射拉取失败，已跳过加密货币归类及缺失持仓清零: %v", err))
		}
	}

	var tickers map[string]decimal.Decimal
	if scopes.includeCrypto() || len(tokenizedMap) > 0 {
		if t, err := c.fetchTickerPrices(ctx); err == nil {
			tickers = t
		} else {
			tickers = map[string]decimal.Decimal{}
			partialSnapshot = true
			slog.Warn("binance spot ticker prices failed; skipping vanished-holding cleanup", "error", err)
			warnings = append(warnings, fmt.Sprintf("现货行情拉取失败，已跳过缺失持仓清零: %v", err))
		}
	}

	usQuoteCache := make(map[string]decimal.Decimal)
	getUSEquityPrice := func(ticker string) decimal.Decimal {
		key := strings.ToUpper(strings.TrimSpace(ticker))
		if p, ok := usQuoteCache[key]; ok {
			return p
		}
		p, err := c.fetchUSEquityQuote(ctx, key, creds)
		if err != nil {
			p = decimal.Zero
			slog.Warn("binance us equity quote failed", "symbol", key, "error", err)
			warnings = append(warnings, fmt.Sprintf("美股行情(%s)拉取失败: %v", key, err))
		}
		usQuoteCache[key] = p
		return p
	}

	allAssets := make(map[string]struct{}, len(spotBalances)+len(fundingBalances))
	for asset := range spotBalances {
		allAssets[asset] = struct{}{}
	}
	for asset := range fundingBalances {
		allAssets[asset] = struct{}{}
	}

	merged := make(map[string]*aggregatedPosition, len(allAssets))
	dustThreshold := decimal.NewFromFloat(0.01)

	addMerged := func(key string, pos accountsync.SyncedPosition, isUnderlying, isTokenized bool, underlyingName, tokenizedName string) {
		if existing, ok := merged[key]; ok {
			existing.pos.Shares = existing.pos.Shares.Add(pos.Shares)
			if !existing.pos.Price.IsPositive() && pos.Price.IsPositive() {
				existing.pos.Price = pos.Price
				existing.pos.CostPrice = pos.CostPrice
			}
			existing.hasUnderlying = existing.hasUnderlying || isUnderlying
			existing.hasTokenized = existing.hasTokenized || isTokenized
			if underlyingName != "" {
				existing.underlyingName = underlyingName
			}
			if tokenizedName != "" {
				existing.tokenizedName = tokenizedName
			}
			return
		}
		merged[key] = &aggregatedPosition{
			pos:            pos,
			hasUnderlying:  isUnderlying,
			hasTokenized:   isTokenized,
			underlyingName: underlyingName,
			tokenizedName:  tokenizedName,
		}
	}

	for asset := range allAssets {
		combinedTotal := spotBalances[asset].Add(fundingBalances[asset])

		// 1. Defensive handling for HK equities (EQ_HK_<CODE>) so they are never misclassified as US stocks.
		if strings.HasPrefix(asset, "EQ_HK_") {
			if !scopes.usStocks || !combinedTotal.IsPositive() {
				continue
			}
			hkCode := strings.TrimPrefix(asset, "EQ_HK_")
			if hkCode == "" {
				continue
			}
			normSym := marketsource.NormalizeSymbol(hkCode, "HK")
			addMerged("HK|"+normSym, accountsync.SyncedPosition{
				AssetId:   models.AssetStocks,
				Symbol:    normSym,
				Name:      hkCode,
				Market:    "HK",
				Currency:  "HKD",
				Shares:    combinedTotal,
				Price:     decimal.Zero,
				CostPrice: decimal.Zero,
			}, true, false, hkCode, "")
			continue
		}

		// 2. Underlying US stocks & ETFs in Binance wallet (EQ_<TICKER>, e.g. EQ_AAPL).
		if strings.HasPrefix(asset, "EQ_") {
			if !scopes.usStocks || !combinedTotal.IsPositive() {
				continue
			}
			ticker := strings.TrimPrefix(asset, "EQ_")
			if ticker == "" {
				continue
			}
			price := getUSEquityPrice(ticker)
			if price.IsPositive() && combinedTotal.Mul(price).LessThan(dustThreshold) {
				continue
			}
			normSym := marketsource.NormalizeSymbol(ticker, "US")
			addMerged("US|"+normSym, accountsync.SyncedPosition{
				AssetId:   models.AssetStocks,
				Symbol:    normSym,
				Name:      ticker,
				Market:    "US",
				Currency:  "USD",
				Shares:    combinedTotal,
				Price:     price,
				CostPrice: decimal.Zero,
			}, true, false, ticker, "")
			continue
		}

		// 3. Tokenized US stocks / bStocks (e.g. AAPLB -> AAPL.US).
		if tok, ok := tokenizedMap[asset]; ok {
			if !scopes.usStocks || !combinedTotal.IsPositive() {
				continue
			}
			underlying := strings.ToUpper(strings.TrimSpace(tok.UnderlyingEquitySymbol))
			shares := combinedTotal
			multiplier := decimal.NewFromInt(1)
			if tok.MultiplierValid == nil || *tok.MultiplierValid {
				if mult := parsePositiveDecimal(tok.Multiplier); mult.IsPositive() {
					multiplier = mult
					shares = combinedTotal.Mul(mult)
				}
			}
			price := getUSEquityPrice(underlying)
			if !price.IsPositive() {
				if tokenPrice := resolveUSDPrice(asset, tickers); tokenPrice.IsPositive() {
					price = tokenPrice.Div(multiplier)
				}
			}
			if price.IsPositive() && shares.Mul(price).LessThan(dustThreshold) {
				continue
			}
			normSym := marketsource.NormalizeSymbol(underlying, "US")
			displayName := strings.TrimSpace(tok.AssetName)
			if displayName == "" {
				displayName = asset
			}
			addMerged("US|"+normSym, accountsync.SyncedPosition{
				AssetId:   models.AssetStocks,
				Symbol:    normSym,
				Name:      displayName,
				Market:    "US",
				Currency:  "USD",
				Shares:    shares,
				Price:     price,
				CostPrice: decimal.Zero,
			}, false, true, underlying, displayName)
			continue
		}

		// 4. Spot & Funding crypto & stablecoins.
		// Skip crypto classification when tokenizedMap failed to load so tokenized stocks
		// (e.g. AAPLB) cannot be misclassified as ghost .CC holdings (partialSnapshot preserves existing holdings).
		if !scopes.includeCrypto() || tokenizedMap == nil {
			continue
		}
		total := decimal.Zero
		if scopes.spot {
			total = total.Add(spotBalances[asset])
		}
		if scopes.funding {
			total = total.Add(fundingBalances[asset])
		}
		if !total.IsPositive() {
			continue
		}
		price := resolveUSDPrice(asset, tickers)
		if price.IsPositive() && total.Mul(price).LessThan(dustThreshold) {
			continue
		}
		assetID := models.AssetCrypto
		if stablecoins[asset] {
			assetID = models.AssetCash
		}
		normSym := marketsource.NormalizeSymbol(asset, "CRYPTO")
		addMerged("CRYPTO|"+normSym, accountsync.SyncedPosition{
			AssetId:   assetID,
			Symbol:    normSym,
			Name:      asset,
			Market:    "CRYPTO",
			Currency:  "USD",
			Shares:    total,
			Price:     price,
			CostPrice: decimal.Zero,
		}, false, false, asset, "")
	}

	positions := make([]accountsync.SyncedPosition, 0, len(merged))
	for _, entry := range merged {
		if entry.hasUnderlying && entry.hasTokenized {
			base := entry.underlyingName
			if base == "" {
				base = entry.pos.Name
			}
			entry.pos.Name = base + "（含代币化）"
		} else if entry.hasTokenized && entry.tokenizedName != "" {
			entry.pos.Name = entry.tokenizedName
		}
		positions = append(positions, entry.pos)
	}

	sort.Slice(positions, func(i, j int) bool {
		if positions[i].Market != positions[j].Market {
			return positions[i].Market < positions[j].Market
		}
		return positions[i].Symbol < positions[j].Symbol
	})

	payload := &accountsync.SyncPayload{
		Positions:       positions,
		PartialSnapshot: partialSnapshot,
		SyncedMarkets:   scopes.syncedMarkets(),
	}

	// 5. In transactions mode, also sync US Equity trade fills & corporate action dividends.
	if mode == models.AccountSyncModeTransactions && scopes.usStocks {
		cur := parseSyncCursor(cursor)
		if trades, nextTradeMs, nextEarliestMs, err := c.fetchEquityTrades(ctx, cur.EquityTradeLastMs, cur.EquityTradeEarliestMs, creds); err == nil {
			payload.Trades = trades
			if nextTradeMs > cur.EquityTradeLastMs {
				cur.EquityTradeLastMs = nextTradeMs
			}
			if nextEarliestMs > 0 && (cur.EquityTradeEarliestMs == 0 || nextEarliestMs < cur.EquityTradeEarliestMs) {
				cur.EquityTradeEarliestMs = nextEarliestMs
			}
		} else {
			slog.Warn("binance us equity trade history sync failed", "error", err)
			warnings = append(warnings, fmt.Sprintf("美股成交历史拉取失败: %v", err))
		}

		var allDivs []accountsync.SyncedDividend
		if divs, nextMs, err := c.fetchCorpActionEndpointDividends(ctx, "equity", "/sapi/v1/equity/corp-action/history", cur.EquityCorpActionLastMs, tokenizedMap, creds); err == nil {
			allDivs = append(allDivs, divs...)
			if nextMs > cur.EquityCorpActionLastMs {
				cur.EquityCorpActionLastMs = nextMs
			}
		} else {
			slog.Warn("binance equity corp-action dividend sync failed", "error", err)
			warnings = append(warnings, fmt.Sprintf("美股公司行动分红拉取失败: %v", err))
		}
		if tokenizedMap == nil {
			slog.Warn("binance bstocks corp-action dividend sync skipped because tokenized assets catalog is unavailable")
			warnings = append(warnings, "代币化股票映射不可用，已跳过代币化美股分红同步并保留游标")
		} else if divs, nextMs, err := c.fetchCorpActionEndpointDividends(ctx, "bstocks", "/sapi/v1/bstocks/corp-action/history", cur.BStocksCorpActionLastMs, tokenizedMap, creds); err == nil {
			allDivs = append(allDivs, divs...)
			if nextMs > cur.BStocksCorpActionLastMs {
				cur.BStocksCorpActionLastMs = nextMs
			}
		} else {
			slog.Warn("binance bstocks corp-action dividend sync failed", "error", err)
			warnings = append(warnings, fmt.Sprintf("代币化美股公司行动分红拉取失败: %v", err))
		}
		sort.Slice(allDivs, func(i, j int) bool {
			if !allDivs[i].PaymentDate.Equal(allDivs[j].PaymentDate) {
				return allDivs[i].PaymentDate.Before(allDivs[j].PaymentDate)
			}
			return allDivs[i].ExternalID < allDivs[j].ExternalID
		})
		payload.Dividends = allDivs
		payload.NextCursor = encodeSyncCursor(cur)
	}

	payload.Warnings = warnings
	return payload, nil
}
