package api

import "encoding/json"

// UserInfo matches backend /api/auth/me and /api/auth/login responses.
type UserInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"` // "admin" | "user"
}

type SetupStatusResponse struct {
	Configured bool `json:"configured"`
}

type SetupSubmitRequest struct {
	DatabaseType     string `json:"databaseType"`
	DatabaseHost     string `json:"databaseHost"`
	DatabasePort     string `json:"databasePort"`
	DatabaseName     string `json:"databaseName"`
	DatabaseUsername string `json:"databaseUsername"`
	DatabasePassword string `json:"databasePassword"`
	DatabaseSSLMode  string `json:"databaseSslMode"`
	Username         string `json:"username"`
	Password         string `json:"password"`
}

type SuccessResponse struct {
	Success bool `json:"success"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	User UserInfo `json:"user"`
}

type FeatureStatusResponse struct {
	Enabled bool `json:"enabled"`
}

type Portfolio struct {
	ID          string `json:"id"`
	UserID      string `json:"userId"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	IsDefault   bool   `json:"isDefault"`
	CreatedAt   string `json:"createdAt"`
}

type AccountSyncSummary struct {
	Provider            string            `json:"provider"`
	TargetPortfolioID   string            `json:"targetPortfolioId"`
	CredentialsHint     string            `json:"credentialsHint,omitempty"`
	SyncMode            string            `json:"syncMode"`
	SyncIntervalMinutes int               `json:"syncIntervalMinutes"`
	Enabled             bool              `json:"enabled"`
	Status              string            `json:"status"`
	LastSyncedAt        string            `json:"lastSyncedAt,omitempty"`
	LastError           string            `json:"lastError,omitempty"`
	OptionValues        map[string]string `json:"optionValues,omitempty"`
}

type Account struct {
	ID             string              `json:"id"`
	UserID         string              `json:"userId"`
	Name           string              `json:"name"`
	Description    string              `json:"description,omitempty"`
	Broker         string              `json:"broker,omitempty"`
	ManagementType string              `json:"managementType,omitempty"`
	SyncConfig     *AccountSyncSummary `json:"syncConfig,omitempty"`
	IsDefault      bool                `json:"isDefault"`
	CreatedAt      string              `json:"createdAt"`
}

// SSEEvent matches handlers/sse.go and web/src/types/events.ts.
type SSEEvent struct {
	Type        string          `json:"type"`
	PortfolioID string          `json:"portfolioId"`
	Data        json.RawMessage `json:"data"`
	Timestamp   string          `json:"timestamp"`
}
