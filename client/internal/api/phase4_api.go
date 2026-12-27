package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type CSVImportResult struct {
	DryRun      bool     `json:"dryRun"`
	TotalRows   int      `json:"totalRows"`
	ValidRows   int      `json:"validRows"`
	CreateCount int      `json:"createCount"`
	MergeCount  int      `json:"mergeCount"`
	ErrorCount  int      `json:"errorCount"`
	NewAccounts []string `json:"newAccounts"`
}

type RestoreResult struct {
	DryRun   bool     `json:"dryRun"`
	Mode     string   `json:"mode"`
	Warnings []string `json:"warnings"`
}

type NotifyTestResponse struct {
	Success bool   `json:"success"`
	BotName string `json:"botName,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (c *Client) UpdatePortfolioSettings(ctx context.Context, portfolioID string, settings map[string]string) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/api/portfolios/%s/settings", portfolioID), settings, nil)
}

func (c *Client) ListUsers(ctx context.Context) ([]UserInfo, error) {
	var resp []UserInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/users", nil, &resp)
	return resp, err
}

func (c *Client) CreateUser(ctx context.Context, username, password, role string) (UserInfo, error) {
	var resp UserInfo
	err := c.doJSON(ctx, http.MethodPost, "/api/users", map[string]string{
		"username": username,
		"password": password,
		"role":     role,
	}, &resp)
	return resp, err
}

func (c *Client) DeleteUser(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/users/%s", id), nil, nil)
}

func (c *Client) TestTelegramConnection(ctx context.Context, botToken, chatID string) (NotifyTestResponse, error) {
	var resp NotifyTestResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/telegram/test", map[string]string{
		"botToken": botToken,
		"chatID":   chatID,
		"type":     "connection",
	}, &resp)
	return resp, err
}

func (c *Client) TestBarkConnection(ctx context.Context, deviceKey, serverURL string) (NotifyTestResponse, error) {
	var resp NotifyTestResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/bark/test", map[string]string{
		"deviceKey": deviceKey,
		"serverURL": serverURL,
		"type":      "connection",
	}, &resp)
	return resp, err
}

func (c *Client) ImportHoldingsCSV(ctx context.Context, portfolioID, csvContent string, dryRun, autoCreateAccounts bool) (CSVImportResult, error) {
	var resp CSVImportResult
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/import/holdings/csv", portfolioID), map[string]any{
		"csv":                csvContent,
		"dryRun":             dryRun,
		"autoCreateAccounts": autoCreateAccounts,
	}, &resp)
	return resp, err
}

func (c *Client) RestoreBackup(ctx context.Context, mode string, dryRun bool, backupJSON json.RawMessage) (RestoreResult, error) {
	var resp RestoreResult
	err := c.doJSON(ctx, http.MethodPost, "/api/backup/restore", map[string]any{
		"mode":   mode,
		"dryRun": dryRun,
		"backup": backupJSON,
	}, &resp)
	return resp, err
}

func (c *Client) DownloadRaw(ctx context.Context, path string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, "", err
	}
	preparePlatformRequest(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(resp.Status)
		var errPayload struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errPayload) == nil && errPayload.Error != "" {
			msg = errPayload.Error
		}
		return nil, "", &APIError{StatusCode: resp.StatusCode, Message: msg}
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

func (c *Client) ExportBackupRaw(ctx context.Context, includeSecrets bool) ([]byte, error) {
	path := "/api/backup/export"
	if includeSecrets {
		path += "?includeSecrets=true"
	}
	raw, _, err := c.DownloadRaw(ctx, path)
	return raw, err
}

func (c *Client) ExportPortfolioCSVRaw(ctx context.Context, portfolioID, csvType string) ([]byte, error) {
	path := fmt.Sprintf("/api/portfolios/%s/export/csv?type=%s", portfolioID, url.QueryEscape(csvType))
	raw, _, err := c.DownloadRaw(ctx, path)
	return raw, err
}

func (c *Client) DownloadHoldingsCSVTemplateRaw(ctx context.Context, portfolioID string) ([]byte, error) {
	raw, _, err := c.DownloadRaw(ctx, fmt.Sprintf("/api/portfolios/%s/import/holdings/template", portfolioID))
	return raw, err
}
