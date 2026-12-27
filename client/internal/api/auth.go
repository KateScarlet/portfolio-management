package api

import (
	"context"
	"encoding/json"
	"net/http"
)

func (c *Client) FetchSetupStatus(ctx context.Context) (SetupStatusResponse, error) {
	var resp SetupStatusResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/setup/status", nil, &resp)
	return resp, err
}

func (c *Client) SubmitSetup(ctx context.Context, req SetupSubmitRequest) (SuccessResponse, error) {
	var resp SuccessResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/setup/complete", req, &resp)
	return resp, err
}

func (c *Client) Login(ctx context.Context, username, password string) (LoginResponse, error) {
	var resp LoginResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/auth/login", LoginRequest{
		Username: username,
		Password: password,
	}, &resp)
	return resp, err
}

func (c *Client) Logout(ctx context.Context) error {
	var resp SuccessResponse
	return c.doJSON(ctx, http.MethodPost, "/api/auth/logout", nil, &resp)
}

func (c *Client) FetchMe(ctx context.Context) (UserInfo, error) {
	var resp UserInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/auth/me", nil, &resp)
	return resp, err
}

func (c *Client) FetchOIDCStatus(ctx context.Context) (FeatureStatusResponse, error) {
	var resp FeatureStatusResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/auth/oidc/status", nil, &resp)
	return resp, err
}

func (c *Client) FetchWebAuthnStatus(ctx context.Context) (FeatureStatusResponse, error) {
	var resp FeatureStatusResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/webauthn/status", nil, &resp)
	return resp, err
}

func (c *Client) WebAuthnLoginStart(ctx context.Context) (json.RawMessage, error) {
	var resp json.RawMessage
	err := c.doJSON(ctx, http.MethodPost, "/api/webauthn/login/start", nil, &resp)
	return resp, err
}

func (c *Client) WebAuthnLoginFinish(ctx context.Context, assertion json.RawMessage) (LoginResponse, error) {
	var resp LoginResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/webauthn/login/finish", assertion, &resp)
	return resp, err
}

func (c *Client) ListPortfolios(ctx context.Context) ([]Portfolio, error) {
	var resp []Portfolio
	err := c.doJSON(ctx, http.MethodGet, "/api/portfolios", nil, &resp)
	return resp, err
}

func (c *Client) ListAccounts(ctx context.Context) ([]Account, error) {
	var resp []Account
	err := c.doJSON(ctx, http.MethodGet, "/api/accounts", nil, &resp)
	return resp, err
}
