package thsfund

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

const (
	ProviderID        = "thsfund"
	envGatewayURL     = "THSFUND_GATEWAY_URL"
	envAPIBaseURL     = "THSFUND_API_BASE_URL"
	defaultGatewayURL = "https://trade.5ifund.com/openapi/gateway"
	defaultAPIBaseURL = "https://trade.5ifund.com"
	clientVersion     = "0.3.0"
	defaultDeviceName = "portfolio-management"

	scanCreatePath   = "/v2/credential/scan-login/session"
	scanPollPath     = "/v2/credential/scan-login/polling-status"
	scanExchangePath = "/v2/credential/scan-login/exchange"
	workTokenPath    = "/v2/token/work" //nolint:gosec // API endpoint path, not a credential

	walletHomePath  = "/openapi/v1/query_wallet_home"
	holdingListPath = "/openapi/holdposition/v2/ai/list"
	orderListPath   = "/openapi/order/v2/ai/orderlist"

	defaultScanSessionTTL         = 5 * time.Minute
	maxPendingScanSessions        = 256
	maxPendingScanSessionsPerUser = 8
	defaultTxLookback             = 180 * 24 * time.Hour
	txOverlapWindow               = 7 * 24 * time.Hour
	orderPageLimit                = 100
	maxOrderPages                 = 50
)

var shareCategories = []string{"01", "02", "03", "04", "05", "06", "07"}

var cstZone = time.FixedZone("CST", 8*3600)

// Compile-time check that Client satisfies ScanOAuthProvider (and OAuthProvider / Provider).
var _ accountsync.ScanOAuthProvider = (*Client)(nil)

type pendingScanSession struct {
	UserID       uuid.UUID
	SessionID    string
	PollToken    string
	CodeVerifier string
	DeviceInfo   string
	ExpiresAt    time.Time
}

// Client implements accountsync.ScanOAuthProvider for 同花顺爱基金 (aijijin_sdk v0.3.0 protocol).
type Client struct {
	HTTPClient *http.Client
	NowFunc    func() time.Time
	// gatewayURL and apiBaseURL are test-only overrides; user-supplied credentials cannot override API hosts.
	gatewayURL string
	apiBaseURL string

	mu           sync.Mutex
	scanSessions map[string]pendingScanSession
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
		HTTPClient:   newDefaultHTTPClient(),
		NowFunc:      time.Now,
		scanSessions: make(map[string]pendingScanSession),
	}
}

func (c *Client) ID() string {
	return ProviderID
}

func (c *Client) Meta() accountsync.ProviderMeta {
	return accountsync.ProviderMeta{
		ID:          ProviderID,
		DisplayName: "同花顺爱基金",
		Description: "通过同花顺爱基金官方扫码授权协议（PKCE）同步公募基金持仓、同花顺钱包余额及申购/赎回/分红流水（纯 Go 实现，自动轮换 Refresh Token）",
		CredentialFields: []accountsync.CredentialFieldSpec{
			{
				Key:          "deviceName",
				Label:        "设备名称",
				Required:     false,
				Secret:       false,
				Placeholder:  defaultDeviceName,
				DefaultValue: defaultDeviceName,
			},
			{
				Key:         "refreshToken",
				Label:       "Refresh Token",
				Required:    true,
				Secret:      true,
				Placeholder: "请使用下方扫码授权助手获取",
			},
			{
				Key:         "deviceInfo",
				Label:       "Device Info",
				Required:    true,
				Secret:      false,
				Placeholder: "扫码授权后自动填充",
			},
			{
				Key:         "deviceHash",
				Label:       "Device Hash",
				Required:    true,
				Secret:      false,
				Placeholder: "扫码授权后自动填充",
			},
		},
		SupportedSyncModes: []string{
			models.AccountSyncModeTransactions,
			models.AccountSyncModeSnapshot,
		},
		DefaultSyncMode: models.AccountSyncModeTransactions,
		SupportsOAuth:   true,
		OAuthFlow:       "scan",
	}
}

func (c *Client) now() time.Time {
	if c.NowFunc != nil {
		return c.NowFunc()
	}
	return time.Now()
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return newDefaultHTTPClient()
}

func (c *Client) resolvedGatewayURL() (string, error) {
	if u := strings.TrimRight(strings.TrimSpace(c.gatewayURL), "/"); u != "" {
		return u, nil
	}
	if u := strings.TrimRight(strings.TrimSpace(os.Getenv(envGatewayURL)), "/"); u != "" {
		if !strings.HasPrefix(u, "https://") {
			return "", fmt.Errorf("环境变量 %s 必须使用 https:// 协议", envGatewayURL)
		}
		return u, nil
	}
	if defaultGatewayURL != "" {
		return strings.TrimRight(defaultGatewayURL, "/"), nil
	}
	return "", fmt.Errorf("未配置同花顺爱基金网关地址，请设置环境变量 %s", envGatewayURL)
}

func (c *Client) resolvedAPIBaseURL() (string, error) {
	if u := strings.TrimRight(strings.TrimSpace(c.apiBaseURL), "/"); u != "" {
		return u, nil
	}
	if u := strings.TrimRight(strings.TrimSpace(os.Getenv(envAPIBaseURL)), "/"); u != "" {
		if !strings.HasPrefix(u, "https://") {
			return "", fmt.Errorf("环境变量 %s 必须使用 https:// 协议", envAPIBaseURL)
		}
		return u, nil
	}
	if defaultAPIBaseURL != "" {
		return strings.TrimRight(defaultAPIBaseURL, "/"), nil
	}
	return "", fmt.Errorf("未配置同花顺爱基金接口地址，请设置环境变量 %s", envAPIBaseURL)
}

// BuildAuthURL satisfies accountsync.OAuthProvider; scan-login providers should be
// driven via StartScanSession so the server-generated sessionId is returned to the caller.
func (c *Client) BuildAuthURL(_ accountsync.Credentials) (string, error) {
	return "", errors.New("同花顺爱基金使用扫码会话授权，请调用 StartScanSession 发起登录")
}

// StartScanSession creates a PKCE scan-login session on the official gateway and caches
// the verifier and poll token in memory scoped to userID until ExchangeScanSession completes
// or the session expires.
func (c *Client) StartScanSession(ctx context.Context, userID uuid.UUID, creds accountsync.Credentials) (string, string, error) {
	if userID == uuid.Nil() {
		return "", "", errors.New("缺少用户标识，无法发起扫码登录")
	}

	deviceInfo := strings.TrimSpace(creds["deviceInfo"])
	if deviceInfo == "" {
		deviceInfo = fmt.Sprintf(`{"device_type":"portfolio_management","uid":%q}`, uuid.New().String())
	}
	deviceName := strings.TrimSpace(creds["deviceName"])
	if deviceName == "" {
		deviceName = defaultDeviceName
	}

	verifier, challenge, err := generatePKCE()
	if err != nil {
		return "", "", fmt.Errorf("生成 PKCE 参数失败: %w", err)
	}

	reqBody := map[string]any{
		"deviceInfo":          deviceInfo,
		"deviceName":          deviceName,
		"clientVersion":       clientVersion,
		"codeChallenge":       challenge,
		"codeChallengeMethod": "S256",
	}
	data, err := c.postGatewayJSON(ctx, scanCreatePath, reqBody)
	if err != nil {
		return "", "", fmt.Errorf("创建同花顺扫码会话失败: %w", err)
	}

	sessionID := stringField(data, "sessionId")
	browserURL := stringField(data, "browserUrl")
	pollToken := stringField(data, "sdkPollToken")
	if sessionID == "" || browserURL == "" || pollToken == "" {
		return "", "", errors.New("同花顺扫码会话响应缺少必要字段（sessionId / browserUrl / sdkPollToken）")
	}

	ttl := defaultScanSessionTTL
	if expSec := intField(data, "expiresIn"); expSec > 0 {
		ttl = time.Duration(expSec) * time.Second
	}

	now := c.now()
	c.mu.Lock()
	if c.scanSessions == nil {
		c.scanSessions = make(map[string]pendingScanSession)
	}
	c.pruneExpiredSessionsLocked(now)
	existing, exists := c.scanSessions[sessionID]
	if exists && existing.UserID != userID {
		c.mu.Unlock()
		return "", "", errors.New("扫码会话 ID 冲突，请重新发起扫码登录")
	}

	if !exists {
		// Enforce per-user quota by evicting only this user's oldest session so
		// one user can never evict another user's pending login flow.
		userCount := 0
		var oldestUserKey string
		var oldestUserExp time.Time
		for k, s := range c.scanSessions {
			if s.UserID == userID {
				userCount++
				if oldestUserKey == "" || s.ExpiresAt.Before(oldestUserExp) {
					oldestUserKey = k
					oldestUserExp = s.ExpiresAt
				}
			}
		}
		if userCount >= maxPendingScanSessionsPerUser && oldestUserKey != "" {
			delete(c.scanSessions, oldestUserKey)
		}
		if len(c.scanSessions) >= maxPendingScanSessions {
			c.mu.Unlock()
			return "", "", errors.New("当前扫码登录会话已满，请稍后再试")
		}
	}

	c.scanSessions[sessionID] = pendingScanSession{
		UserID:       userID,
		SessionID:    sessionID,
		PollToken:    pollToken,
		CodeVerifier: verifier,
		DeviceInfo:   deviceInfo,
		ExpiresAt:    now.Add(ttl),
	}
	c.mu.Unlock()

	return browserURL, sessionID, nil
}

// ExchangeCode is intentionally disabled for thsfund so callers cannot bypass
// scan-session user ownership checks.
func (c *Client) ExchangeCode(context.Context, accountsync.Credentials, string) (accountsync.Credentials, error) {
	return nil, errors.New("同花顺爱基金使用扫码会话授权，请调用 ExchangeScanSession 兑换凭证")
}

// ExchangeScanSession polls the user-owned scan-login session status and, once approved,
// exchanges the one-time authorizationCode + PKCE verifier for a long-lived Refresh Token & Device Hash.
func (c *Client) ExchangeScanSession(ctx context.Context, userID uuid.UUID, creds accountsync.Credentials, sessionID string) (accountsync.Credentials, error) {
	if userID == uuid.Nil() {
		return nil, errors.New("缺少用户标识，无法兑换扫码凭证")
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return nil, errors.New("缺少扫码会话 ID，请先点击「1. 打开扫码授权页」")
	}

	now := c.now()
	c.mu.Lock()
	c.pruneExpiredSessionsLocked(now)
	sess, ok := c.scanSessions[sid]
	c.mu.Unlock()
	if !ok || sess.UserID != userID {
		return nil, errors.New("扫码登录会话不存在或已过期，请重新点击「1. 打开扫码授权页」")
	}

	pollData, err := c.postGatewayJSON(ctx, scanPollPath, map[string]any{
		"sessionId":    sess.SessionID,
		"sdkPollToken": sess.PollToken,
	})
	if err != nil {
		return nil, fmt.Errorf("查询扫码状态失败: %w", err)
	}

	status := strings.ToUpper(stringField(pollData, "status"))
	switch status {
	case "CREATED", "":
		return nil, errors.New("尚未扫码，请在打开的页面中使用同花顺/爱基金 App 扫码并确认授权后再点击")
	case "SCANNED":
		return nil, errors.New("已扫码，请在手机端点击确认授权后再重试")
	case "APPROVED":
		// Proceed to exchange below.
	default:
		c.deleteScanSession(sid, userID)
		return nil, fmt.Errorf("扫码授权未通过（状态: %s），请重新发起扫码登录", status)
	}

	authCode := stringField(pollData, "authorizationCode")
	if authCode == "" {
		return nil, errors.New("同花顺返回已确认但缺少 authorizationCode，请重新发起扫码登录")
	}

	exData, err := c.postGatewayJSON(ctx, scanExchangePath, map[string]any{
		"authorizationCode": authCode,
		"codeVerifier":      sess.CodeVerifier,
	})
	if err != nil {
		return nil, fmt.Errorf("换取同花顺授权凭证失败: %w", err)
	}

	refreshToken := stringField(exData, "refreshToken")
	deviceHash := stringField(exData, "deviceHash")
	if refreshToken == "" || deviceHash == "" {
		return nil, errors.New("同花顺凭证交换响应缺少 refreshToken 或 deviceHash")
	}

	c.deleteScanSession(sid, userID)

	updated := make(accountsync.Credentials, len(creds)+4)
	maps.Copy(updated, creds)
	if strings.TrimSpace(updated["deviceName"]) == "" {
		updated["deviceName"] = defaultDeviceName
	}
	updated["refreshToken"] = refreshToken
	updated["deviceInfo"] = sess.DeviceInfo
	updated["deviceHash"] = deviceHash
	if ak := stringField(exData, "accessKey"); ak != "" {
		updated["accessKey"] = ak
	}
	return updated, nil
}

func (c *Client) pruneExpiredSessionsLocked(now time.Time) {
	for k, s := range c.scanSessions {
		if !s.ExpiresAt.After(now) {
			delete(c.scanSessions, k)
		}
	}
}

func (c *Client) deleteScanSession(sessionID string, userID uuid.UUID) {
	c.mu.Lock()
	if sess, ok := c.scanSessions[sessionID]; ok && sess.UserID == userID {
		delete(c.scanSessions, sessionID)
	}
	c.mu.Unlock()
}

// Validate checks credentials by exchanging refreshToken for a short-lived workToken
// and verifying a read-only call to query_wallet_home.
func (c *Client) Validate(ctx context.Context, creds accountsync.Credentials) (accountsync.Credentials, error) {
	if err := accountsync.ValidateRequiredCredentials(c.Meta(), creds); err != nil {
		return nil, err
	}

	workingCreds := cloneCreds(creds)
	workToken, rotated, err := c.fetchWorkToken(ctx, workingCreds)
	if err != nil {
		return nil, err
	}

	if _, err := c.doBusinessJSON(ctx, http.MethodGet, walletHomePath, nil, &workToken, workingCreds, &rotated); err != nil {
		if rotated {
			return workingCreds, err
		}
		return nil, err
	}

	if rotated {
		return workingCreds, nil
	}
	return nil, nil
}

type thsCursor struct {
	LastOrderDate string `json:"lastOrderDate,omitempty"`
}

// Sync fetches wallet cash, 7 categories of fund holdings, and (in transactions mode)
// confirmed buy/sell/dividend order history.
func (c *Client) Sync(ctx context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error) {
	if err := accountsync.ValidateRequiredCredentials(c.Meta(), creds); err != nil {
		return nil, err
	}
	if mode == "" {
		mode = models.AccountSyncModeTransactions
	}

	workingCreds := cloneCreds(creds)
	workToken, rotated, err := c.fetchWorkToken(ctx, workingCreds)
	if err != nil {
		return nil, err
	}

	payload := &accountsync.SyncPayload{
		NextCursor: cursor,
	}

	var positions []accountsync.SyncedPosition
	succeededSources := 0

	// 1. Wallet cash balance
	walletData, walletErr := c.doBusinessJSON(ctx, http.MethodGet, walletHomePath, nil, &workToken, workingCreds, &rotated)
	if walletErr != nil {
		payload.PartialSnapshot = true
		payload.Warnings = append(payload.Warnings, fmt.Sprintf("查询同花顺钱包余额失败: %v", walletErr))
	} else {
		succeededSources++
		walletTotal := extractWalletTotal(walletData)
		if walletTotal.IsPositive() {
			positions = append(positions, accountsync.SyncedPosition{
				AssetId:   models.AssetCash,
				Symbol:    "",
				Name:      "同花顺钱包",
				Market:    "",
				Currency:  "CNY",
				Shares:    walletTotal,
				Price:     decimal.NewFromInt(1),
				CostPrice: decimal.NewFromInt(1),
			})
		}
	}

	// 2. Fund holdings across all 7 shareCategory buckets
	bestByCode := make(map[string]map[string]any)
	for _, cat := range shareCategories {
		catData, catErr := c.doBusinessJSON(
			ctx,
			http.MethodPost,
			holdingListPath,
			map[string]any{"shareCategory": cat},
			&workToken,
			workingCreds,
			&rotated,
		)
		if catErr != nil {
			payload.PartialSnapshot = true
			payload.Warnings = append(payload.Warnings, fmt.Sprintf("查询基金持仓分类 %s 失败: %v", cat, catErr))
			continue
		}
		succeededSources++
		for _, item := range extractFundRecords(catData) {
			code := strings.TrimSpace(stringField(item, "fundCode"))
			if code == "" {
				continue
			}
			if prev, exists := bestByCode[code]; !exists || higherRecordPriority(item, prev) {
				bestByCode[code] = item
			}
		}
	}

	if succeededSources == 0 {
		if rotated {
			payload.UpdatedCredentials = workingCreds
		}
		return nil, errors.New("同花顺钱包与全部基金持仓接口均请求失败")
	}

	fundCodes := make([]string, 0, len(bestByCode))
	for code := range bestByCode {
		fundCodes = append(fundCodes, code)
	}
	sort.Strings(fundCodes)

	for _, code := range fundCodes {
		rec := bestByCode[code]
		if pos, ok := buildFundPosition(code, rec); ok {
			positions = append(positions, pos)
		}
	}

	sort.Slice(positions, func(i, j int) bool {
		if positions[i].AssetId != positions[j].AssetId {
			return positions[i].AssetId < positions[j].AssetId
		}
		if positions[i].Symbol != positions[j].Symbol {
			return positions[i].Symbol < positions[j].Symbol
		}
		return positions[i].Name < positions[j].Name
	})
	payload.Positions = positions

	// 3. Confirmed trade & dividend order history (transactions mode)
	if mode == models.AccountSyncModeTransactions {
		trades, divs, nextCur, txErr := c.fetchOrders(ctx, cursor, &workToken, workingCreds, &rotated)
		if txErr != nil {
			payload.Warnings = append(payload.Warnings, fmt.Sprintf("拉取同花顺交易流水失败（已保留持仓快照）: %v", txErr))
		} else {
			payload.Trades = trades
			payload.Dividends = divs
			payload.NextCursor = nextCur
		}
	}

	if rotated {
		payload.UpdatedCredentials = workingCreds
	}
	return payload, nil
}

func (c *Client) fetchWorkToken(ctx context.Context, creds accountsync.Credentials) (string, bool, error) {
	body := map[string]any{
		"refreshToken": creds["refreshToken"],
		"version":      clientVersion,
		"deviceInfo":   creds["deviceInfo"],
		"deviceHash":   creds["deviceHash"],
	}
	data, err := c.postGatewayJSON(ctx, workTokenPath, body)
	if err != nil {
		return "", false, fmt.Errorf("刷新同花顺工作令牌失败（如长期未同步，请重新扫码授权）: %w", err)
	}
	workToken := stringField(data, "workToken")
	if workToken == "" {
		return "", false, errors.New("同花顺工作令牌响应缺少 workToken")
	}
	rotated := false
	if newRT := stringField(data, "newRefreshToken"); newRT != "" && newRT != creds["refreshToken"] {
		creds["refreshToken"] = newRT
		rotated = true
	}
	return workToken, rotated, nil
}

func (c *Client) postGatewayJSON(ctx context.Context, path string, payload map[string]any) (map[string]any, error) {
	gatewayBase, err := c.resolvedGatewayURL()
	if err != nil {
		return nil, err
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	endpoint := gatewayBase + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var raw map[string]any
	if len(bytes.TrimSpace(respBytes)) > 0 {
		if err := json.Unmarshal(respBytes, &raw); err != nil {
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
			}
			return nil, fmt.Errorf("解析网关响应 JSON 失败: %w", err)
		}
	}

	outerCode := intField(raw, "code")
	outerMsg := stringField(raw, "message")
	if outerMsg == "" {
		outerMsg = stringField(raw, "msg")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (raw != nil && hasKey(raw, "code") && outerCode != 0) {
		if outerMsg != "" {
			return nil, fmt.Errorf("%s (code=%d, http=%d)", outerMsg, outerCode, resp.StatusCode)
		}
		return nil, fmt.Errorf("网关请求失败 (code=%d, http=%d)", outerCode, resp.StatusCode)
	}

	data, ok := raw["data"].(map[string]any)
	if !ok {
		return nil, errors.New("网关响应缺少 data 对象")
	}

	// Only unwrap a nested gateway envelope when data itself carries a gateway "code" field.
	if hasKey(data, "code") {
		innerCode := intField(data, "code")
		innerMsg := stringField(data, "message")
		if innerMsg == "" {
			innerMsg = stringField(data, "msg")
		}
		if innerCode != 0 {
			if innerMsg != "" {
				return nil, fmt.Errorf("%s (code=%d, http=%d)", innerMsg, innerCode, resp.StatusCode)
			}
			return nil, fmt.Errorf("网关请求失败 (code=%d, http=%d)", innerCode, resp.StatusCode)
		}
		if innerData, ok := data["data"].(map[string]any); ok {
			return innerData, nil
		}
		if hasKey(data, "data") {
			return nil, errors.New("网关响应缺少 data 对象")
		}
	}
	return data, nil
}

func (c *Client) doBusinessJSON(
	ctx context.Context,
	method string,
	path string,
	payload map[string]any,
	workToken *string,
	creds accountsync.Credentials,
	rotated *bool,
) (map[string]any, error) {
	apiBase, err := c.resolvedAPIBaseURL()
	if err != nil {
		return nil, err
	}
	for attempt := range 2 {
		var bodyReader io.Reader
		if payload != nil {
			b, err := json.Marshal(payload)
			if err != nil {
				return nil, err
			}
			bodyReader = bytes.NewReader(b)
		}
		endpoint := apiBase + path
		req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+*workToken)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.httpClient().Do(req)
		if err != nil {
			return nil, err
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}

		// Work token expires every 5 minutes; refresh once on HTTP 401 and replay.
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			newWT, didRotate, refreshErr := c.fetchWorkToken(ctx, creds)
			if refreshErr != nil {
				return nil, refreshErr
			}
			*workToken = newWT
			if didRotate {
				*rotated = true
			}
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("业务接口 %s 返回 HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}

		var env map[string]any
		if err := json.Unmarshal(respBytes, &env); err != nil {
			return nil, fmt.Errorf("解析业务接口 %s 响应失败: %w", path, err)
		}
		if !isBusinessSuccess(env) {
			return nil, fmt.Errorf("业务接口 %s 返回错误: %s", path, extractBusinessError(env))
		}
		data, _ := env["data"].(map[string]any)
		return data, nil
	}
	return nil, fmt.Errorf("业务接口 %s 重试后仍认证失败", path)
}

func (c *Client) fetchOrders(
	ctx context.Context,
	cursor string,
	workToken *string,
	creds accountsync.Credentials,
	rotated *bool,
) ([]accountsync.SyncedTrade, []accountsync.SyncedDividend, string, error) {
	nowCST := c.now().In(cstZone)
	startTime := nowCST.Add(-defaultTxLookback)

	if strings.TrimSpace(cursor) != "" {
		var cur thsCursor
		if err := json.Unmarshal([]byte(cursor), &cur); err == nil && cur.LastOrderDate != "" {
			if parsed, err := time.ParseInLocation("20060102", cur.LastOrderDate, cstZone); err == nil {
				startTime = parsed.Add(-txOverlapWindow)
			}
		}
	}

	startDate := startTime.Format("20060102")
	endDate := nowCST.Format("20060102")

	var (
		trades               []accountsync.SyncedTrade
		dividends            []accountsync.SyncedDividend
		seenTradeExtIDs      = make(map[string]struct{})
		seenDividendExtIDs   = make(map[string]struct{})
		lastAcceptTime       string
		lastAppSheetSerialNo string
	)

	for page := 1; page <= maxOrderPages; page++ {
		reqBody := map[string]any{
			"offset":          page,
			"limit":           orderPageLimit,
			"startDate":       startDate,
			"endDate":         endDate,
			"opBusinessCode":  "all",
			"opProductType":   "all",
			"queryProcessing": false,
		}
		if page > 1 {
			if lastAcceptTime == "" || lastAppSheetSerialNo == "" {
				break
			}
			reqBody["lastAcceptTime"] = lastAcceptTime
			reqBody["lastAppSheetSerialNo"] = lastAppSheetSerialNo
		}

		data, err := c.doBusinessJSON(ctx, http.MethodPost, orderListPath, reqBody, workToken, creds, rotated)
		if err != nil {
			return nil, nil, cursor, err
		}

		items := sliceOfMaps(data, "data")
		if len(items) == 0 {
			break
		}

		for _, item := range items {
			lastAcceptTime = stringField(item, "acceptTime")
			lastAppSheetSerialNo = stringField(item, "appSheetSerialNo")

			confirmFlag := intField(item, "confirmFlag")
			if confirmFlag != 2 && confirmFlag != 3 {
				continue
			}

			serialNo := strings.TrimSpace(stringField(item, "appSheetSerialNo"))
			fundCode := strings.TrimSpace(stringField(item, "fundCode"))
			if serialNo == "" || fundCode == "" {
				continue
			}

			fundName := strings.TrimSpace(stringField(item, "fundName"))
			if fundName == "" {
				fundName = fundCode
			}
			symbol := marketsource.NormalizeSymbol(fundCode, "FUND")
			assetID := classifyFundAssetID(fundName)
			txDate := parseOrderDate(item, nowCST)

			firstType := strings.ToLower(strings.TrimSpace(stringField(item, "firstBusinessType")))
			subType := strings.ToLower(strings.TrimSpace(stringField(item, "subBusinessType")))
			vol := decimalField(item, "ndConfirmedvol")
			amt := decimalField(item, "ndConfirmedamount")
			fee := decimalField(item, "fee")
			if fee.IsNegative() {
				fee = fee.Abs()
			}

			switch firstType {
			case "buy", "aip":
				if subType == "refund" || subType == "fund_sold" {
					continue
				}
				if !vol.IsPositive() {
					continue
				}
				extID := "thsfund:order:" + serialNo
				if _, dup := seenTradeExtIDs[extID]; dup {
					continue
				}
				seenTradeExtIDs[extID] = struct{}{}
				price := decimal.Zero
				if amt.IsPositive() {
					price = amt.Div(vol)
				}
				trades = append(trades, accountsync.SyncedTrade{
					ExternalID: extID,
					AssetId:    assetID,
					Symbol:     symbol,
					Name:       fundName,
					Market:     "FUND",
					Currency:   "CNY",
					Type:       "buy",
					Date:       txDate,
					Shares:     vol,
					Price:      price,
					Fee:        fee,
				})

			case "sell":
				if !vol.IsPositive() {
					continue
				}
				extID := "thsfund:order:" + serialNo
				if _, dup := seenTradeExtIDs[extID]; dup {
					continue
				}
				seenTradeExtIDs[extID] = struct{}{}
				price := decimal.Zero
				if amt.IsPositive() {
					price = amt.Div(vol)
				}
				trades = append(trades, accountsync.SyncedTrade{
					ExternalID: extID,
					AssetId:    assetID,
					Symbol:     symbol,
					Name:       fundName,
					Market:     "FUND",
					Currency:   "CNY",
					Type:       "sell",
					Date:       txDate,
					Shares:     vol,
					Price:      price,
					Fee:        fee,
				})

			case "dividend":
				switch subType {
				case "cash_dividend":
					if !amt.IsPositive() {
						continue
					}
					extID := "thsfund:div:" + serialNo
					if _, dup := seenDividendExtIDs[extID]; dup {
						continue
					}
					seenDividendExtIDs[extID] = struct{}{}
					dividends = append(dividends, accountsync.SyncedDividend{
						ExternalID:  extID,
						Symbol:      symbol,
						Market:      "FUND",
						PaymentDate: txDate,
						GrossAmount: amt,
						TaxAmount:   decimal.Zero,
						Currency:    "CNY",
						Type:        "cash",
						Note:        "同花顺爱基金现金分红",
					})
				case "dividend_reinvestment":
					if !vol.IsPositive() {
						continue
					}
					price := decimal.Zero
					if amt.IsPositive() {
						price = amt.Div(vol)
					}
					tradeExtID := "thsfund:reinvest:" + serialNo
					if _, dup := seenTradeExtIDs[tradeExtID]; !dup {
						seenTradeExtIDs[tradeExtID] = struct{}{}
						trades = append(trades, accountsync.SyncedTrade{
							ExternalID: tradeExtID,
							AssetId:    assetID,
							Symbol:     symbol,
							Name:       fundName,
							Market:     "FUND",
							Currency:   "CNY",
							Type:       "buy",
							Source:     "dividend_reinvest",
							Date:       txDate,
							Shares:     vol,
							Price:      price,
							Fee:        decimal.Zero,
						})
					}
					if amt.IsPositive() {
						divExtID := "thsfund:div:reinvest:" + serialNo
						if _, dup := seenDividendExtIDs[divExtID]; !dup {
							seenDividendExtIDs[divExtID] = struct{}{}
							dividends = append(dividends, accountsync.SyncedDividend{
								ExternalID:        divExtID,
								Symbol:            symbol,
								Market:            "FUND",
								PaymentDate:       txDate,
								GrossAmount:       amt,
								TaxAmount:         decimal.Zero,
								Currency:          "CNY",
								Type:              "reinvest",
								ReinvestmentPrice: price,
								ReinvestedShares:  vol,
								Note:              "同花顺爱基金红利再投资",
							})
						}
					}
				}
			}
		}

		if len(items) < orderPageLimit {
			break
		}
	}

	nextCursorBytes, _ := json.Marshal(thsCursor{LastOrderDate: endDate})
	return trades, dividends, string(nextCursorBytes), nil
}

func generatePKCE() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func cloneCreds(in accountsync.Credentials) accountsync.Credentials {
	out := make(accountsync.Credentials, len(in))
	maps.Copy(out, in)
	return out
}

func isBusinessSuccess(env map[string]any) bool {
	if env == nil {
		return false
	}
	if sc, ok := env["status_code"]; ok && sc != nil {
		s := strings.TrimSpace(fmt.Sprint(sc))
		if s != "" && s != "0" && s != "0000" {
			return false
		}
	}
	if errObj, ok := env["error"].(map[string]any); ok && errObj != nil {
		if idVal, hasID := errObj["id"]; hasID && idVal != nil {
			s := strings.TrimSpace(fmt.Sprint(idVal))
			if s != "" && s != "0" {
				return false
			}
		}
	}
	return true
}

func extractBusinessError(env map[string]any) string {
	if env == nil {
		return "空响应"
	}
	if errObj, ok := env["error"].(map[string]any); ok && errObj != nil {
		if msg := stringField(errObj, "message"); msg != "" {
			return msg
		}
		if msg := stringField(errObj, "msg"); msg != "" {
			return msg
		}
	}
	if msg := stringField(env, "status_msg"); msg != "" {
		return msg
	}
	if msg := stringField(env, "message"); msg != "" {
		return msg
	}
	if sc := stringField(env, "status_code"); sc != "" {
		return "status_code=" + sc
	}
	return "未知业务错误"
}

func extractWalletTotal(data map[string]any) decimal.Decimal {
	total := decimal.Zero
	for _, acc := range sliceOfMaps(data, "bankAccountShareList") {
		amt := decimalField(acc, "totalShare")
		if amt.IsPositive() {
			total = total.Add(amt)
		}
	}
	return total
}

func extractFundRecords(data map[string]any) []map[string]any {
	// Upstream gateway omits the second "i" in the JSON field name.
	records := sliceOfMaps(data, "fundPositonCombinedList")
	if len(records) == 0 {
		records = sliceOfMaps(data, "fundPositionCombinedList")
	}
	return records
}

func recordCombinedScore(rec map[string]any) int {
	switch strings.ToLower(strings.TrimSpace(stringField(rec, "combineFlag"))) {
	case "1", "y", "true":
		return 1
	default:
		return 0
	}
}

func higherRecordPriority(candidate, current map[string]any) bool {
	cScore := recordCombinedScore(candidate)
	curScore := recordCombinedScore(current)
	if cScore != curScore {
		return cScore > curScore
	}
	return decimalField(candidate, "totalAmount").GreaterThan(decimalField(current, "totalAmount"))
}

func buildFundPosition(code string, rec map[string]any) (accountsync.SyncedPosition, bool) {
	totalAmount := decimalField(rec, "totalAmount")
	holdVol := decimalField(rec, "holdVol")
	holdIncome := decimalField(rec, "holdIncome")

	if !holdVol.IsPositive() && !totalAmount.IsPositive() {
		return accountsync.SyncedPosition{}, false
	}

	name := strings.TrimSpace(stringField(rec, "fundName"))
	if name == "" {
		name = code
	}

	if !holdVol.IsPositive() {
		// Pending subscription with confirmed amount not yet converted to shares.
		// Keep Symbol and Market empty so PriceScheduler does not multiply the CNY
		// amount by the fund's market NAV before shares are confirmed.
		return accountsync.SyncedPosition{
			AssetId:   classifyFundAssetID(name),
			Symbol:    "",
			Name:      name + "（在途申购）",
			Market:    "",
			Currency:  "CNY",
			Shares:    totalAmount,
			Price:     decimal.NewFromInt(1),
			CostPrice: decimal.NewFromInt(1),
		}, true
	}

	shares := holdVol
	var price, costPrice decimal.Decimal
	if totalAmount.IsPositive() {
		price = totalAmount.Div(holdVol)
		costTotal := totalAmount.Sub(holdIncome)
		if costTotal.IsPositive() {
			costPrice = costTotal.Div(holdVol)
		} else {
			costPrice = price
		}
	}

	return accountsync.SyncedPosition{
		AssetId:   classifyFundAssetID(name),
		Symbol:    marketsource.NormalizeSymbol(code, "FUND"),
		Name:      name,
		Market:    "FUND",
		Currency:  "CNY",
		Shares:    shares,
		Price:     price,
		CostPrice: costPrice,
	}, true
}

func classifyFundAssetID(fundName string) string {
	name := strings.TrimSpace(fundName)
	upper := strings.ToUpper(name)
	if strings.Contains(name, "货币") && !strings.Contains(name, "债") {
		return models.AssetCash
	}
	for _, kw := range []string{"黄金", "白银", "原油", "商品", "豆粕", "有色金属"} {
		if strings.Contains(name, kw) {
			return models.AssetCommodities
		}
	}
	for _, kw := range []string{"债", "存单", "国开", "政金"} {
		if strings.Contains(name, kw) {
			return models.AssetBonds
		}
	}
	if strings.Contains(upper, "REIT") || strings.Contains(name, "不动产") {
		return models.AssetRealEstate
	}
	isNonCashFund := strings.Contains(name, "现金流") ||
		strings.Contains(name, "股票") ||
		strings.Contains(name, "混合") ||
		strings.Contains(name, "指数") ||
		strings.Contains(upper, "ETF") ||
		strings.Contains(name, "联接")
	if !isNonCashFund {
		for _, kw := range []string{"余额宝", "活期宝", "天天宝", "薪金宝", "增利宝", "添利宝", "现金宝", "现金管理", "现金增利", "现金添益", "现金管家", "现金收益", "现金快线", "理财"} {
			if strings.Contains(name, kw) {
				return models.AssetCash
			}
		}
	}
	return models.AssetStocks
}

func parseOrderDate(item map[string]any, fallback time.Time) time.Time {
	for _, key := range []string{"confirmDate", "acceptTime", "applyDate"} {
		raw := strings.TrimSpace(stringField(item, key))
		if raw == "" {
			continue
		}
		for _, layout := range []string{
			"20060102",
			"2006-01-02 15:04:05",
			"2006-01-02",
			time.RFC3339,
		} {
			if t, err := time.ParseInLocation(layout, raw, cstZone); err == nil {
				return t
			}
		}
	}
	return fallback
}

func hasKey(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	_, ok := m[key]
	return ok
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func intField(m map[string]any, key string) int {
	s := stringField(m, key)
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return 0
}

func decimalField(m map[string]any, key string) decimal.Decimal {
	s := stringField(m, key)
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func sliceOfMaps(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}
