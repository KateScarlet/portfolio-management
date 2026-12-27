package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type PortfolioRecord struct {
	ID        string              `json:"id"`
	Timestamp json.RawMessage     `json:"timestamp"`
	Assets    map[AssetID]string  `json:"assets"`
	Total     string              `json:"total"`
	Principal string              `json:"principal"`
	Currency  string              `json:"currency,omitempty"`
	Source    string              `json:"source,omitempty"`
}

func (r PortfolioRecord) TimestampString() string {
	var s string
	if json.Unmarshal(r.Timestamp, &s) == nil && s != "" {
		return s
	}
	var n int64
	if json.Unmarshal(r.Timestamp, &n) == nil && n > 0 {
		return fmt.Sprintf("%d", n)
	}
	return string(r.Timestamp)
}

type AnalyticsSeriesPoint struct {
	Timestamp         string   `json:"timestamp"`
	Date              string   `json:"date"`
	Total             string   `json:"total"`
	Principal         string   `json:"principal"`
	Profit            string   `json:"profit"`
	NAV               float64  `json:"nav"`
	TWR               float64  `json:"twr"`
	Drawdown          float64  `json:"drawdown"`
	BenchmarkNAV      *float64 `json:"benchmarkNav,omitempty"`
	BenchmarkTWR      *float64 `json:"benchmarkTwr,omitempty"`
	BenchmarkDrawdown *float64 `json:"benchmarkDrawdown,omitempty"`
	IsLive            bool     `json:"isLive"`
}

type AnalyticsBenchmark struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Symbol           string   `json:"symbol"`
	Currency         string   `json:"currency"`
	Return           *float64 `json:"return"`
	AnnualizedReturn *float64 `json:"annualizedReturn"`
	ExcessReturn     *float64 `json:"excessReturn"`
	Alpha            *float64 `json:"alpha"`
	Beta             *float64 `json:"beta"`
	MaxDrawdown      *float64 `json:"maxDrawdown"`
	Error            string   `json:"error,omitempty"`
}

type AnalyticsMetrics struct {
	CurrentTotal          string   `json:"currentTotal"`
	CurrentPrincipal      string   `json:"currentPrincipal"`
	NetProfit             string   `json:"netProfit"`
	PeriodProfit          string   `json:"periodProfit"`
	SimpleReturn          *float64 `json:"simpleReturn"`
	TWR                   *float64 `json:"twr"`
	AnnualizedReturn      *float64 `json:"annualizedReturn"`
	XIRR                  *float64 `json:"xirr"`
	MaxDrawdown           *float64 `json:"maxDrawdown"`
	MaxDrawdownPeakDate   string   `json:"maxDrawdownPeakDate,omitempty"`
	MaxDrawdownTroughDate string   `json:"maxDrawdownTroughDate,omitempty"`
	CurrentDrawdown       *float64 `json:"currentDrawdown"`
	Volatility            *float64 `json:"volatility"`
	SharpeRatio           *float64 `json:"sharpeRatio"`
	SortinoRatio          *float64 `json:"sortinoRatio"`
	CalmarRatio           *float64 `json:"calmarRatio"`
	WinRate               *float64 `json:"winRate"`
}

type PortfolioAnalytics struct {
	Currency  string                 `json:"currency"`
	Range     string                 `json:"range"`
	Series    []AnalyticsSeriesPoint `json:"series"`
	Metrics   AnalyticsMetrics       `json:"metrics"`
	Benchmark *AnalyticsBenchmark    `json:"benchmark,omitempty"`
}

type PortfolioSummaryItem struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Total     string             `json:"total"`
	Principal string             `json:"principal"`
	Assets    map[AssetID]string `json:"assets"`
}

type PortfolioSummary struct {
	Total         string                 `json:"total"`
	Principal     string                 `json:"principal"`
	HoldingsTotal string                 `json:"holdingsTotal,omitempty"`
	Assets        map[AssetID]string     `json:"assets"`
	Portfolios    []PortfolioSummaryItem `json:"portfolios"`
	Tags          []TagSummaryItem       `json:"tags,omitempty"`
}

type HoldingWithAccount struct {
	Holding
	AccountName           string `json:"accountName"`
	AccountManagementType string `json:"accountManagementType,omitempty"`
}

type CreateAccountRequest struct {
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Broker         string `json:"broker,omitempty"`
	ManagementType string `json:"managementType,omitempty"`
}

type SnapshotCreatedPayload struct {
	Record PortfolioRecord `json:"record"`
}

func (c *Client) FetchRecords(ctx context.Context, portfolioID string, limit int) ([]PortfolioRecord, error) {
	path := fmt.Sprintf("/api/portfolios/%s/records", portfolioID)
	if limit > 0 {
		path += fmt.Sprintf("?limit=%d", limit)
	}
	var resp []PortfolioRecord
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) CreateRecord(ctx context.Context, portfolioID, currency string) (PortfolioRecord, error) {
	path := fmt.Sprintf("/api/portfolios/%s/records", portfolioID)
	if currency != "" {
		path += "?currency=" + url.QueryEscape(currency)
	}
	var resp PortfolioRecord
	err := c.doJSON(ctx, http.MethodPost, path, nil, &resp)
	return resp, err
}

func (c *Client) DeleteRecord(ctx context.Context, portfolioID, recordID string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/portfolios/%s/records/%s", portfolioID, recordID), nil, nil)
}

func (c *Client) FetchPortfolioAnalytics(ctx context.Context, portfolioID, rangeKey, currency, benchmark string) (PortfolioAnalytics, error) {
	q := url.Values{}
	if rangeKey != "" {
		q.Set("range", rangeKey)
	}
	if currency != "" {
		q.Set("currency", currency)
	}
	if benchmark != "" {
		q.Set("benchmark", benchmark)
	}
	path := fmt.Sprintf("/api/portfolios/%s/analytics", portfolioID)
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var resp PortfolioAnalytics
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) FetchSummary(ctx context.Context, currency string) (PortfolioSummary, error) {
	path := "/api/summary"
	if currency != "" {
		path += "?currency=" + url.QueryEscape(currency)
	}
	var resp PortfolioSummary
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) FetchAccountViewHoldings(ctx context.Context, currency, accountID string) ([]HoldingWithAccount, error) {
	q := url.Values{}
	if currency != "" {
		q.Set("currency", currency)
	}
	if accountID != "" {
		q.Set("account_id", accountID)
	}
	path := "/api/accounts/all-holdings"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var resp []HoldingWithAccount
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) CreateAccount(ctx context.Context, req CreateAccountRequest) (Account, error) {
	var resp Account
	err := c.doJSON(ctx, http.MethodPost, "/api/accounts", req, &resp)
	return resp, err
}

func (c *Client) DeleteAccount(ctx context.Context, accountID string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/accounts/%s", accountID), nil, nil)
}

func (c *Client) TriggerAccountSync(ctx context.Context, accountID string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/accounts/%s/sync", accountID), nil, nil)
}
