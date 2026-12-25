package schwab

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"maps"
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
	ProviderID         = "schwab"
	defaultBaseURL     = "https://api.schwabapi.com"
	defaultRedirectURI = "https://127.0.0.1:8182"

	defaultTxLookback   = 90 * 24 * time.Hour
	schwabMaxTxWindow   = 59 * 24 * time.Hour // Schwab caps single /transactions query to 60 days
	txOverlapWindow     = 7 * 24 * time.Hour
	accessTokenSkew     = 2 * time.Minute
	schwabDateRFC3339Ms = "2006-01-02T15:04:05.000Z"
)

// Client implements accountsync.OAuthProvider for Charles Schwab Individual Trader API.
type Client struct {
	HTTPClient *http.Client
	NowFunc    func() time.Time
	// baseURL is a test-only override; user-supplied credentials cannot override the API host.
	baseURL string
}

func newDefaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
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
		DisplayName: "Charles Schwab（嘉信理财）",
		Description: "通过嘉信 Trader API (OAuth 2.0) 同步美股/ETF 持仓、成本均价、现金余额及成交/分红流水（Refresh Token 固定 7 天有效，到期需重新授权）",
		CredentialFields: []accountsync.CredentialFieldSpec{
			{
				Key:         "appKey",
				Label:       "App Key (Client ID)",
				Required:    true,
				Secret:      false,
				Placeholder: "输入嘉信 Developer Portal 的 App Key",
			},
			{
				Key:         "appSecret",
				Label:       "App Secret",
				Required:    true,
				Secret:      true,
				Placeholder: "输入嘉信 Developer Portal 的 App Secret",
			},
			{
				Key:          "redirectUri",
				Label:        "Callback URL",
				Required:     true,
				Secret:       false,
				Placeholder:  defaultRedirectURI,
				DefaultValue: defaultRedirectURI,
			},
			{
				Key:         "refreshToken",
				Label:       "Refresh Token",
				Required:    true,
				Secret:      true,
				Placeholder: "通过下方 OAuth 授权助手获取（7 天有效）",
			},
			{
				Key:         "accountNumber",
				Label:       "账户号或尾号（可选）",
				Required:    false,
				Secret:      false,
				Placeholder: "多账户时填写完整账号或后 4 位，留空默认首个账户",
			},
		},
		SupportedSyncModes: []string{models.AccountSyncModeTransactions, models.AccountSyncModeSnapshot},
		DefaultSyncMode:    models.AccountSyncModeTransactions,
		SupportsOAuth:      true,
	}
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

func resolveRedirectURI(creds accountsync.Credentials) string {
	uri := strings.TrimSpace(creds["redirectUri"])
	if uri == "" {
		return defaultRedirectURI
	}
	return uri
}

func basicAuthHeader(appKey, appSecret string) string {
	raw := appKey + ":" + appSecret
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(raw))
}

// BuildAuthURL constructs the Schwab OAuth 2.0 browser authorization URL.
func (c *Client) BuildAuthURL(creds accountsync.Credentials) (string, error) {
	appKey := strings.TrimSpace(creds["appKey"])
	if appKey == "" {
		return "", fmt.Errorf("请先填写 App Key (Client ID)")
	}
	redirectURI := resolveRedirectURI(creds)
	params := url.Values{}
	params.Set("client_id", appKey)
	params.Set("redirect_uri", redirectURI)
	return fmt.Sprintf("%s/v1/oauth/authorize?%s", c.apiBaseURL(), params.Encode()), nil
}

func extractAuthCode(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", fmt.Errorf("请输入回调 URL 或授权码")
	}
	if strings.Contains(trimmed, "://") || strings.Contains(trimmed, "code=") {
		raw := trimmed
		if !strings.Contains(raw, "://") {
			raw = "https://localhost/?" + strings.TrimPrefix(raw, "?")
		}
		parsed, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("无法解析回调 URL: %w", err)
		}
		code := strings.TrimSpace(parsed.Query().Get("code"))
		if code == "" {
			return "", fmt.Errorf("回调 URL 中未找到 code 参数")
		}
		return code, nil
	}
	if unescaped, err := url.QueryUnescape(trimmed); err == nil && unescaped != "" {
		return unescaped, nil
	}
	return trimmed, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (c *Client) postToken(ctx context.Context, creds accountsync.Credentials, form url.Values) (*tokenResponse, error) {
	appKey := strings.TrimSpace(creds["appKey"])
	appSecret := strings.TrimSpace(creds["appSecret"])
	if appKey == "" || appSecret == "" {
		return nil, fmt.Errorf("嘉信 App Key 和 App Secret 不能为空")
	}

	endpoint := fmt.Sprintf("%s/v1/oauth/token", c.apiBaseURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build schwab token request: %w", err)
	}
	req.Header.Set("Authorization", basicAuthHeader(appKey, appSecret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("request schwab token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read schwab token response: %w", err)
	}

	var out tokenResponse
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode != http.StatusOK {
		if out.Error == "invalid_client" || out.Error == "invalid_grant" || resp.StatusCode == http.StatusUnauthorized {
			return nil, fmt.Errorf("嘉信 Refresh Token 已过期（7 天有效期）或授权失效，请在账户管理中重新完成 OAuth 授权 (%s)", strings.TrimSpace(out.Error+" "+out.ErrorDesc))
		}
		if out.Error != "" || out.ErrorDesc != "" {
			return nil, fmt.Errorf("嘉信 OAuth 错误 (%d): %s %s", resp.StatusCode, out.Error, out.ErrorDesc)
		}
		return nil, fmt.Errorf("嘉信 OAuth 接口返回状态码 %d", resp.StatusCode)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return nil, fmt.Errorf("嘉信 OAuth 响应缺少 access_token")
	}
	return &out, nil
}

// ExchangeCode exchanges a browser callback URL or authorization code for OAuth tokens.
func (c *Client) ExchangeCode(ctx context.Context, creds accountsync.Credentials, callbackURLOrCode string) (accountsync.Credentials, error) {
	code, err := extractAuthCode(callbackURLOrCode)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", resolveRedirectURI(creds))

	tok, err := c.postToken(ctx, creds, form)
	if err != nil {
		return nil, err
	}

	now := c.now().UTC()
	expiresIn := tok.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 1800
	}

	updated := accountsync.Credentials{}
	maps.Copy(updated, creds)
	updated["redirectUri"] = resolveRedirectURI(creds)
	updated["accessToken"] = tok.AccessToken
	updated["accessTokenExpiresAt"] = now.Add(time.Duration(expiresIn) * time.Second).Format(time.RFC3339)
	if strings.TrimSpace(tok.RefreshToken) != "" {
		updated["refreshToken"] = tok.RefreshToken
	}
	updated["refreshTokenIssuedAt"] = now.Format(time.RFC3339)
	return updated, nil
}

func (c *Client) ensureAccessToken(ctx context.Context, creds accountsync.Credentials) (string, accountsync.Credentials, bool, error) {
	now := c.now().UTC()
	if at := strings.TrimSpace(creds["accessToken"]); at != "" {
		if expStr := strings.TrimSpace(creds["accessTokenExpiresAt"]); expStr != "" {
			if exp, err := time.Parse(time.RFC3339, expStr); err == nil && exp.After(now.Add(accessTokenSkew)) {
				return at, creds, false, nil
			}
		}
	}

	rt := strings.TrimSpace(creds["refreshToken"])
	if rt == "" {
		return "", nil, false, fmt.Errorf("缺少嘉信 Refresh Token，请先完成 OAuth 授权")
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", rt)

	tok, err := c.postToken(ctx, creds, form)
	if err != nil {
		return "", nil, false, err
	}

	expiresIn := tok.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 1800
	}

	updated := accountsync.Credentials{}
	maps.Copy(updated, creds)
	updated["accessToken"] = tok.AccessToken
	updated["accessTokenExpiresAt"] = now.Add(time.Duration(expiresIn) * time.Second).Format(time.RFC3339)
	if strings.TrimSpace(tok.RefreshToken) != "" {
		updated["refreshToken"] = tok.RefreshToken
	}
	return tok.AccessToken, updated, true, nil
}

func (c *Client) doBearerGET(ctx context.Context, accessToken, path string, query url.Values, creds accountsync.Credentials) ([]byte, error) {
	endpoint := fmt.Sprintf("%s%s", c.apiBaseURL(), path)
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build schwab request %s: %w", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("request schwab %s: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read schwab %s response: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("嘉信 API (%s) 返回状态码 %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

type accountNumberItem struct {
	AccountNumber string `json:"accountNumber"`
	HashValue     string `json:"hashValue"`
}

func (c *Client) resolveAccountHash(ctx context.Context, accessToken string, creds accountsync.Credentials) (accountNumberItem, error) {
	body, err := c.doBearerGET(ctx, accessToken, "/trader/v1/accounts/accountNumbers", nil, creds)
	if err != nil {
		return accountNumberItem{}, err
	}
	var items []accountNumberItem
	if err := json.Unmarshal(body, &items); err != nil {
		return accountNumberItem{}, fmt.Errorf("decode schwab accountNumbers: %w", err)
	}
	if len(items) == 0 {
		return accountNumberItem{}, fmt.Errorf("嘉信账号下未找到已授权的证券账户")
	}

	target := strings.TrimSpace(creds["accountNumber"])
	if target == "" {
		return items[0], nil
	}
	for _, it := range items {
		if it.AccountNumber == target || it.HashValue == target || strings.HasSuffix(it.AccountNumber, target) {
			return it, nil
		}
	}
	return accountNumberItem{}, fmt.Errorf("未找到匹配账号/尾号 %q 的嘉信账户", target)
}

type accountDetailResponse struct {
	SecuritiesAccount struct {
		AccountNumber   string `json:"accountNumber"`
		CurrentBalances struct {
			CashBalance float64 `json:"cashBalance"`
		} `json:"currentBalances"`
		Positions []struct {
			ShortQuantity float64 `json:"shortQuantity"`
			AveragePrice  float64 `json:"averagePrice"`
			LongQuantity  float64 `json:"longQuantity"`
			MarketValue   float64 `json:"marketValue"`
			Instrument    struct {
				AssetType   string `json:"assetType"`
				Symbol      string `json:"symbol"`
				Description string `json:"description"`
			} `json:"instrument"`
		} `json:"positions"`
	} `json:"securitiesAccount"`
}

type schwabTransaction struct {
	ActivityID    int64   `json:"activityId"`
	Time          string  `json:"time"`
	TradeDate     string  `json:"tradeDate"`
	Type          string  `json:"type"`
	Description   string  `json:"description"`
	NetAmount     float64 `json:"netAmount"`
	TransferItems []struct {
		Instrument struct {
			AssetType   string `json:"assetType"`
			Symbol      string `json:"symbol"`
			Description string `json:"description"`
		} `json:"instrument"`
		Amount         float64 `json:"amount"`
		Cost           float64 `json:"cost"`
		Price          float64 `json:"price"`
		FeeType        string  `json:"feeType"`
		PositionEffect string  `json:"positionEffect"`
	} `json:"transferItems"`
}

type syncCursor struct {
	TxLastMs int64 `json:"txLastMs,omitempty"`
}

func parseSyncCursor(raw string) syncCursor {
	var cur syncCursor
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cur)
	}
	return cur
}

func encodeSyncCursor(cur syncCursor) string {
	if cur.TxLastMs == 0 {
		return ""
	}
	b, err := json.Marshal(cur)
	if err != nil {
		return ""
	}
	return string(b)
}

func mapAssetType(assetType string) (assetID string, market string) {
	switch strings.ToUpper(strings.TrimSpace(assetType)) {
	case "FIXED_INCOME":
		return models.AssetBonds, "US"
	case "CASH_EQUIVALENT":
		return models.AssetCash, "US"
	default:
		return models.AssetStocks, "US"
	}
}

func normalizeSchwabSymbol(symbol, assetType string) string {
	s := strings.TrimSpace(symbol)
	if s == "" {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(assetType), "OPTION") || strings.Contains(s, " ") {
		return strings.ToUpper(s)
	}
	return marketsource.NormalizeSymbol(s, "US")
}

func parseSchwabTime(primary, fallback string, now time.Time) time.Time {
	for _, raw := range []string{primary, fallback} {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05+0000", "2006-01-02"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UTC()
			}
		}
	}
	return now.UTC()
}

func (c *Client) Validate(ctx context.Context, creds accountsync.Credentials) (accountsync.Credentials, error) {
	accessToken, updatedCreds, mutated, err := c.ensureAccessToken(ctx, creds)
	if err != nil {
		return nil, err
	}
	var rotated accountsync.Credentials
	if mutated {
		rotated = updatedCreds
	}
	_, err = c.resolveAccountHash(ctx, accessToken, updatedCreds)
	return rotated, err
}

func (c *Client) fetchTransactionsByType(
	ctx context.Context,
	accessToken, accountHash, txType string,
	start, end time.Time,
	creds accountsync.Credentials,
) ([]schwabTransaction, error) {
	var all []schwabTransaction
	for winStart := start; winStart.Before(end); winStart = winStart.Add(schwabMaxTxWindow) {
		winEnd := winStart.Add(schwabMaxTxWindow)
		if winEnd.After(end) {
			winEnd = end
		}
		q := url.Values{}
		q.Set("startDate", winStart.UTC().Format(schwabDateRFC3339Ms))
		q.Set("endDate", winEnd.UTC().Format(schwabDateRFC3339Ms))
		q.Set("types", txType)

		body, err := c.doBearerGET(ctx, accessToken, "/trader/v1/accounts/"+url.PathEscape(accountHash)+"/transactions", q, creds)
		if err != nil {
			return all, err
		}
		if len(bytes.TrimSpace(body)) == 0 {
			continue
		}
		var page []schwabTransaction
		if err := json.Unmarshal(body, &page); err != nil {
			return all, fmt.Errorf("decode schwab transactions (%s): %w", txType, err)
		}
		all = append(all, page...)
	}
	return all, nil
}

func (c *Client) Sync(ctx context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error) {
	accessToken, updatedCreds, mutated, err := c.ensureAccessToken(ctx, creds)
	if err != nil {
		return nil, err
	}

	accInfo, err := c.resolveAccountHash(ctx, accessToken, updatedCreds)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("fields", "positions")
	body, err := c.doBearerGET(ctx, accessToken, "/trader/v1/accounts/"+url.PathEscape(accInfo.HashValue), q, updatedCreds)
	if err != nil {
		return nil, err
	}

	var detail accountDetailResponse
	if err := json.Unmarshal(body, &detail); err != nil {
		return nil, fmt.Errorf("decode schwab account detail: %w", err)
	}

	positions := make([]accountsync.SyncedPosition, 0, len(detail.SecuritiesAccount.Positions)+1)
	for _, p := range detail.SecuritiesAccount.Positions {
		netQty := decimal.NewFromFloat(p.LongQuantity).Sub(decimal.NewFromFloat(p.ShortQuantity))
		if !netQty.IsPositive() {
			continue
		}
		rawSym := strings.TrimSpace(p.Instrument.Symbol)
		if rawSym == "" {
			continue
		}
		assetID, market := mapAssetType(p.Instrument.AssetType)
		normSym := normalizeSchwabSymbol(rawSym, p.Instrument.AssetType)
		avgPrice := decimal.NewFromFloat(p.AveragePrice)
		mktVal := decimal.NewFromFloat(p.MarketValue)
		unitPrice := avgPrice
		if mktVal.IsPositive() {
			unitPrice = mktVal.Div(netQty)
		}
		name := strings.TrimSpace(p.Instrument.Description)
		if name == "" {
			name = strings.ToUpper(rawSym)
		}
		positions = append(positions, accountsync.SyncedPosition{
			AssetId:   assetID,
			Symbol:    normSym,
			Name:      name,
			Market:    market,
			Currency:  "USD",
			Shares:    netQty,
			Price:     unitPrice,
			CostPrice: avgPrice,
		})
	}

	cashBal := decimal.NewFromFloat(detail.SecuritiesAccount.CurrentBalances.CashBalance)
	if cashBal.IsPositive() {
		positions = append(positions, accountsync.SyncedPosition{
			AssetId:   models.AssetCash,
			Symbol:    "",
			Name:      "USD 现金",
			Market:    "",
			Currency:  "USD",
			Shares:    cashBal,
			Price:     decimal.NewFromInt(1),
			CostPrice: decimal.NewFromInt(1),
		})
	}

	sort.Slice(positions, func(i, j int) bool {
		if positions[i].AssetId != positions[j].AssetId {
			return positions[i].AssetId < positions[j].AssetId
		}
		return positions[i].Symbol < positions[j].Symbol
	})

	payload := &accountsync.SyncPayload{
		Positions: positions,
	}
	if mutated {
		payload.UpdatedCredentials = updatedCreds
	}

	if mode == models.AccountSyncModeTransactions {
		now := c.now().UTC()
		cur := parseSyncCursor(cursor)
		var start time.Time
		if cur.TxLastMs > 0 {
			start = time.UnixMilli(cur.TxLastMs).UTC().Add(-txOverlapWindow)
		} else {
			start = now.Add(-defaultTxLookback)
		}

		maxTxMs := cur.TxLastMs
		txFetchFailed := false
		seenTrade := make(map[int64]bool)
		if rawTrades, err := c.fetchTransactionsByType(ctx, accessToken, accInfo.HashValue, "TRADE", start, now, updatedCreds); err == nil {
			for _, tx := range rawTrades {
				if tx.ActivityID <= 0 || seenTrade[tx.ActivityID] {
					continue
				}
				seenTrade[tx.ActivityID] = true

				txTime := parseSchwabTime(tx.Time, tx.TradeDate, now)
				if ms := txTime.UnixMilli(); ms > maxTxMs {
					maxTxMs = ms
				}

				var sym, assetType, desc string
				var qty, price, fee decimal.Decimal
				for _, item := range tx.TransferItems {
					if item.FeeType != "" {
						fee = fee.Add(decimal.NewFromFloat(item.Cost).Abs())
						continue
					}
					if strings.EqualFold(item.Instrument.AssetType, "CURRENCY") || strings.TrimSpace(item.Instrument.Symbol) == "" {
						continue
					}
					if sym == "" && item.Amount != 0 {
						sym = item.Instrument.Symbol
						assetType = item.Instrument.AssetType
						desc = item.Instrument.Description
						qty = decimal.NewFromFloat(item.Amount)
						price = decimal.NewFromFloat(item.Price).Abs()
						if !price.IsPositive() && item.Cost != 0 {
							price = decimal.NewFromFloat(item.Cost).Abs().Div(qty.Abs())
						}
					}
				}
				if sym == "" || qty.IsZero() {
					continue
				}
				side := "buy"
				if qty.IsNegative() {
					side = "sell"
				}
				assetID, market := mapAssetType(assetType)
				name := strings.TrimSpace(desc)
				if name == "" {
					name = strings.ToUpper(sym)
				}
				payload.Trades = append(payload.Trades, accountsync.SyncedTrade{
					ExternalID: "schwab:tx:" + strconv.FormatInt(tx.ActivityID, 10),
					AssetId:    assetID,
					Symbol:     normalizeSchwabSymbol(sym, assetType),
					Name:       name,
					Market:     market,
					Currency:   "USD",
					Type:       side,
					Date:       txTime,
					Shares:     qty.Abs(),
					Price:      price,
					Fee:        fee,
				})
			}
		} else {
			txFetchFailed = true
			slog.Warn("schwab trade transactions sync failed", "error", err)
			payload.Warnings = append(payload.Warnings, fmt.Sprintf("嘉信交易历史拉取失败: %v", err))
		}

		seenDiv := make(map[int64]bool)
		if rawDivs, err := c.fetchTransactionsByType(ctx, accessToken, accInfo.HashValue, "DIVIDEND_OR_INTEREST", start, now, updatedCreds); err == nil {
			for _, tx := range rawDivs {
				if tx.ActivityID <= 0 || seenDiv[tx.ActivityID] {
					continue
				}
				seenDiv[tx.ActivityID] = true

				txTime := parseSchwabTime(tx.Time, tx.TradeDate, now)
				if ms := txTime.UnixMilli(); ms > maxTxMs {
					maxTxMs = ms
				}

				netAmt := decimal.NewFromFloat(tx.NetAmount)
				if !netAmt.IsPositive() {
					continue
				}
				var sym, assetType string
				for _, item := range tx.TransferItems {
					if !strings.EqualFold(item.Instrument.AssetType, "CURRENCY") && strings.TrimSpace(item.Instrument.Symbol) != "" {
						sym = item.Instrument.Symbol
						assetType = item.Instrument.AssetType
						break
					}
				}
				if sym == "" {
					continue
				}
				_, market := mapAssetType(assetType)
				note := strings.TrimSpace(tx.Description)
				if note == "" {
					note = "Charles Schwab 现金分红"
				}
				payload.Dividends = append(payload.Dividends, accountsync.SyncedDividend{
					ExternalID:  "schwab:div:" + strconv.FormatInt(tx.ActivityID, 10),
					Symbol:      normalizeSchwabSymbol(sym, assetType),
					Market:      market,
					PaymentDate: txTime,
					GrossAmount: netAmt,
					TaxAmount:   decimal.Zero,
					Currency:    "USD",
					Type:        "cash",
					Note:        note,
				})
			}
		} else {
			txFetchFailed = true
			slog.Warn("schwab dividend transactions sync failed", "error", err)
			payload.Warnings = append(payload.Warnings, fmt.Sprintf("嘉信分红历史拉取失败: %v", err))
		}

		sort.Slice(payload.Trades, func(i, j int) bool {
			if !payload.Trades[i].Date.Equal(payload.Trades[j].Date) {
				return payload.Trades[i].Date.Before(payload.Trades[j].Date)
			}
			return payload.Trades[i].ExternalID < payload.Trades[j].ExternalID
		})
		sort.Slice(payload.Dividends, func(i, j int) bool {
			if !payload.Dividends[i].PaymentDate.Equal(payload.Dividends[j].PaymentDate) {
				return payload.Dividends[i].PaymentDate.Before(payload.Dividends[j].PaymentDate)
			}
			return payload.Dividends[i].ExternalID < payload.Dividends[j].ExternalID
		})

		if !txFetchFailed {
			if nowMs := now.UnixMilli(); nowMs > maxTxMs {
				maxTxMs = nowMs
			}
			cur.TxLastMs = maxTxMs
		}
		payload.NextCursor = encodeSyncCursor(cur)
	}

	return payload, nil
}
