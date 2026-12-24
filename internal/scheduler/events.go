package scheduler

import (
	"time"

	"portfolio-management/models"
)

const (
	EventSyncStarted        = "sync.started"
	EventSyncCompleted      = "sync.completed"
	EventSyncFailed         = "sync.failed"
	EventPriceUpdated       = "price.updated"
	EventSnapshotCreated    = "snapshot.created"
	EventSnapshotFailed     = "snapshot.failed"
	EventAccountSyncUpdated = "account.sync.updated"
)

type Event struct {
	Type        string    `json:"type"`
	PortfolioID string    `json:"portfolioId"`
	Data        any       `json:"data"`
	Timestamp   time.Time `json:"timestamp"`
}

type SyncStartedData struct{}

type SyncCompletedData struct {
	LastSyncAt  time.Time `json:"lastSyncAt"`
	SyncedCount int       `json:"syncedCount"`
	FailedCount int       `json:"failedCount"`
}

type SyncFailedData struct {
	Error string `json:"error"`
}

type HoldingUpdate struct {
	HoldingID string `json:"holdingId,omitempty"`
	Symbol    string `json:"symbol"`
	Market    string `json:"market,omitempty"`
	Currency  string `json:"currency,omitempty"`
	Price     string `json:"price"`
	Value     string `json:"value"`
}

type PriceUpdatedData struct {
	Holdings []HoldingUpdate `json:"holdings"`
}

type SnapshotCreatedData struct {
	Record    models.PortfolioRecord `json:"record"`
	NextRunAt *time.Time             `json:"nextRunAt,omitempty"`
}

type SnapshotFailedData struct {
	Error     string     `json:"error"`
	NextRunAt *time.Time `json:"nextRunAt,omitempty"`
}

type AccountSyncUpdatedData struct {
	AccountID    string     `json:"accountId"`
	Status       string     `json:"status"`
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitempty"`
	LastError    string     `json:"lastError,omitempty"`
	Created      int        `json:"created,omitempty"`
	Updated      int        `json:"updated,omitempty"`
	Cleared      int        `json:"cleared,omitempty"`
}
