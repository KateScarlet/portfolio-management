package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type SnapshotStatus struct {
	Enabled   bool   `json:"enabled"`
	Frequency string `json:"frequency"`
	NextRunAt string `json:"nextRunAt,omitempty"`
	LastRunAt string `json:"lastRunAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
	Running   bool   `json:"running"`
}

type MarketSourceConfig struct {
	Available   map[string][]string `json:"available"`
	Config      map[string][]string `json:"config"`
	SourceNames map[string]string   `json:"sourceNames"`
}

type SourceTestResult struct {
	Success  bool   `json:"success"`
	Name     string `json:"name,omitempty"`
	Price    string `json:"price,omitempty"`
	Currency string `json:"currency,omitempty"`
	Rate     string `json:"rate,omitempty"`
	Latency  int64  `json:"latency,omitempty"`
	Error    string `json:"error,omitempty"`
}

type TestSourcesResult struct {
	Results map[string]SourceTestResult `json:"results"`
}

type WebAuthnCredentialInfo struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	CreatedAt  json.RawMessage `json:"createdAt"`
	LastUsedAt json.RawMessage `json:"lastUsedAt"`
}

type OIDCConfig struct {
	Enabled         bool   `json:"enabled"`
	Issuer          string `json:"issuer"`
	ClientID        string `json:"clientID"`
	ClientSecret    string `json:"clientSecret"`
	HasClientSecret bool   `json:"hasClientSecret,omitempty"`
	RedirectURL     string `json:"redirectURL"`
}

type WebAuthnConfig struct {
	Enabled   bool     `json:"enabled"`
	RPID      string   `json:"rpid"`
	RPOrigins []string `json:"rpOrigins"`
}

func (c *Client) FetchSummaryAnalytics(ctx context.Context, rangeKey, currency, benchmark string) (PortfolioAnalytics, error) {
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
	path := "/api/summary/analytics"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var resp PortfolioAnalytics
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) FetchSnapshotStatus(ctx context.Context, portfolioID string) (SnapshotStatus, error) {
	var resp SnapshotStatus
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/snapshot/status", portfolioID), nil, &resp)
	return resp, err
}

func (c *Client) FetchRawPortfolioSettings(ctx context.Context, portfolioID string) (map[string]string, error) {
	var resp map[string]string
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/settings", portfolioID), nil, &resp)
	return resp, err
}

func (c *Client) FetchMarketSources(ctx context.Context) (MarketSourceConfig, error) {
	var resp MarketSourceConfig
	err := c.doJSON(ctx, http.MethodGet, "/api/settings/market-sources", nil, &resp)
	return resp, err
}

func (c *Client) UpdateMarketSources(ctx context.Context, config map[string][]string) error {
	return c.doJSON(ctx, http.MethodPut, "/api/settings/market-sources", config, nil)
}

func (c *Client) TestMarketSources(ctx context.Context, config map[string][]string) (TestSourcesResult, error) {
	var resp TestSourcesResult
	err := c.doJSON(ctx, http.MethodPost, "/api/settings/market-sources/test", config, &resp)
	return resp, err
}

func (c *Client) ListWebAuthnCredentials(ctx context.Context) ([]WebAuthnCredentialInfo, error) {
	var resp []WebAuthnCredentialInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/webauthn/credentials", nil, &resp)
	return resp, err
}

func (c *Client) WebAuthnRegisterStart(ctx context.Context, name string) (json.RawMessage, error) {
	var resp json.RawMessage
	err := c.doJSON(ctx, http.MethodPost, "/api/webauthn/register/start", map[string]string{"name": name}, &resp)
	return resp, err
}

func (c *Client) WebAuthnRegisterFinish(ctx context.Context, attestation json.RawMessage) error {
	return c.doJSON(ctx, http.MethodPost, "/api/webauthn/register/finish", attestation, nil)
}

func (c *Client) DeleteWebAuthnCredential(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/webauthn/credentials/%s", id), nil, nil)
}

func (c *Client) FetchOIDCConfig(ctx context.Context) (OIDCConfig, error) {
	var resp OIDCConfig
	err := c.doJSON(ctx, http.MethodGet, "/api/oidc/config", nil, &resp)
	return resp, err
}

func (c *Client) UpdateOIDCConfig(ctx context.Context, cfg OIDCConfig) (OIDCConfig, error) {
	var resp OIDCConfig
	err := c.doJSON(ctx, http.MethodPut, "/api/oidc/config", cfg, &resp)
	return resp, err
}

func (c *Client) FetchWebAuthnConfig(ctx context.Context) (WebAuthnConfig, error) {
	var resp WebAuthnConfig
	err := c.doJSON(ctx, http.MethodGet, "/api/oidc/webauthn-config", nil, &resp)
	return resp, err
}

func (c *Client) UpdateWebAuthnConfig(ctx context.Context, cfg WebAuthnConfig) (WebAuthnConfig, error) {
	var resp WebAuthnConfig
	err := c.doJSON(ctx, http.MethodPut, "/api/oidc/webauthn-config", cfg, &resp)
	return resp, err
}
