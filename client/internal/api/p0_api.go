package api

import (
	"context"
	"fmt"
	"net/http"
)

type CredentialFieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type CredentialFieldSpec struct {
	Key          string                  `json:"key"`
	Label        string                  `json:"label"`
	Required     bool                    `json:"required"`
	Secret       bool                    `json:"secret"`
	Placeholder  string                  `json:"placeholder,omitempty"`
	DefaultValue string                  `json:"defaultValue,omitempty"`
	Multiple     bool                    `json:"multiple,omitempty"`
	Options      []CredentialFieldOption `json:"options,omitempty"`
}

type AccountProvider struct {
	ID                 string                `json:"id"`
	DisplayName        string                `json:"displayName"`
	Description        string                `json:"description,omitempty"`
	CredentialFields   []CredentialFieldSpec `json:"credentialFields"`
	SupportedSyncModes []string              `json:"supportedSyncModes"`
	DefaultSyncMode    string                `json:"defaultSyncMode"`
	SupportsOAuth      bool                  `json:"supportsOAuth,omitempty"`
	OAuthFlow          string                `json:"oauthFlow,omitempty"` // "callback" | "scan"
}

type AccountSyncConfigPayload struct {
	Provider            string            `json:"provider,omitempty"`
	TargetPortfolioID   string            `json:"targetPortfolioId,omitempty"`
	Credentials         map[string]string `json:"credentials,omitempty"`
	SyncMode            string            `json:"syncMode,omitempty"`
	SyncIntervalMinutes int               `json:"syncIntervalMinutes,omitempty"`
	Enabled             *bool             `json:"enabled,omitempty"`
}

type CreateFullAccountRequest struct {
	Name           string                    `json:"name"`
	Description    string                    `json:"description,omitempty"`
	Broker         string                    `json:"broker,omitempty"`
	ManagementType string                    `json:"managementType,omitempty"` // "manual" | "api"
	SyncConfig     *AccountSyncConfigPayload `json:"syncConfig,omitempty"`
}

type ProviderTestResponse struct {
	Success     bool              `json:"success"`
	Message     string            `json:"message"`
	Credentials map[string]string `json:"credentials,omitempty"`
}

type ProviderOAuthURLResponse struct {
	AuthURL   string `json:"authUrl"`
	SessionID string `json:"sessionId,omitempty"`
	OAuthFlow string `json:"oauthFlow,omitempty"`
}

type ProviderOAuthExchangeResponse struct {
	Success     bool                `json:"success"`
	Message     string              `json:"message"`
	Credentials map[string]string   `json:"credentials,omitempty"`
	SyncConfig  *AccountSyncSummary `json:"syncConfig,omitempty"`
}

// Portfolio CRUD
func (c *Client) CreatePortfolio(ctx context.Context, name, description string) (Portfolio, error) {
	var resp Portfolio
	err := c.doJSON(ctx, http.MethodPost, "/api/portfolios", map[string]string{
		"name":        name,
		"description": description,
	}, &resp)
	return resp, err
}

func (c *Client) UpdatePortfolio(ctx context.Context, id, name, description string) (Portfolio, error) {
	var resp Portfolio
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/api/portfolios/%s", id), map[string]string{
		"name":        name,
		"description": description,
	}, &resp)
	return resp, err
}

func (c *Client) DeletePortfolio(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/portfolios/%s", id), nil, nil)
}

// Tag CRUD & Holding Tags & Portfolio Tag Targets
func (c *Client) CreateTag(ctx context.Context, name, groupName, color string) (Tag, error) {
	var resp Tag
	err := c.doJSON(ctx, http.MethodPost, "/api/tags", map[string]any{
		"name":      name,
		"groupName": groupName,
		"color":     color,
	}, &resp)
	return resp, err
}

func (c *Client) UpdateTag(ctx context.Context, id, name, groupName, color string) (Tag, error) {
	var resp Tag
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/api/tags/%s", id), map[string]any{
		"name":      name,
		"groupName": groupName,
		"color":     color,
	}, &resp)
	return resp, err
}

func (c *Client) DeleteTag(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/tags/%s", id), nil, nil)
}

func (c *Client) SetHoldingTags(ctx context.Context, portfolioID, holdingID string, tagIDs []string) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/api/portfolios/%s/holdings/%s/tags", portfolioID, holdingID), map[string]any{
		"tagIds": tagIDs,
	}, nil)
}

func (c *Client) SavePortfolioTagTargets(ctx context.Context, portfolioID string, targets []PortfolioTagTarget) ([]PortfolioTagTarget, error) {
	items := make([]map[string]any, 0, len(targets))
	for _, t := range targets {
		items = append(items, map[string]any{
			"tagId":     t.TagID,
			"targetPct": t.TargetPct,
		})
	}
	var resp []PortfolioTagTarget
	err := c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/api/portfolios/%s/tag-targets", portfolioID), map[string]any{
		"targets": items,
	}, &resp)
	return resp, err
}

// Lot Update
func (c *Client) UpdateLot(ctx context.Context, portfolioID, holdingID, lotID string, updates map[string]any) (Holding, error) {
	var resp Holding
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/api/portfolios/%s/holdings/%s/lots/%s", portfolioID, holdingID, lotID), updates, &resp)
	return resp, err
}

// Account Providers, Sync & OAuth
func (c *Client) FetchAccountProviders(ctx context.Context) ([]AccountProvider, error) {
	var resp []AccountProvider
	err := c.doJSON(ctx, http.MethodGet, "/api/account-providers", nil, &resp)
	return resp, err
}

func (c *Client) CreateFullAccount(ctx context.Context, req CreateFullAccountRequest) (Account, error) {
	var resp Account
	err := c.doJSON(ctx, http.MethodPost, "/api/accounts", req, &resp)
	return resp, err
}

func (c *Client) TestProviderCredentials(ctx context.Context, provider string, creds map[string]string) (ProviderTestResponse, error) {
	var resp ProviderTestResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/account-providers/test", map[string]any{
		"provider":    provider,
		"credentials": creds,
	}, &resp)
	return resp, err
}

func (c *Client) BuildProviderOAuthURL(ctx context.Context, provider, accountID string, creds map[string]string) (ProviderOAuthURLResponse, error) {
	var resp ProviderOAuthURLResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/account-providers/oauth/url", map[string]any{
		"provider":    provider,
		"accountId":   accountID,
		"credentials": creds,
	}, &resp)
	return resp, err
}

func (c *Client) ExchangeProviderOAuthCode(ctx context.Context, provider, accountID, callbackURL, sessionID string, creds map[string]string) (ProviderOAuthExchangeResponse, error) {
	var resp ProviderOAuthExchangeResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/account-providers/oauth/exchange", map[string]any{
		"provider":    provider,
		"accountId":   accountID,
		"callbackUrl": callbackURL,
		"sessionId":   sessionID,
		"credentials": creds,
	}, &resp)
	return resp, err
}

func (c *Client) ConvertAccountToManual(ctx context.Context, accountID string) (Account, error) {
	var resp Account
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/accounts/%s/convert-to-manual", accountID), nil, &resp)
	return resp, err
}
