package backup

import (
	"time"
	"uuid"

	"portfolio-management/models"
)

const (
	FormatVersion  = 1
	AppName        = "portfolio-management"
	MaxBackupBytes = 10 << 20 // 10 MiB
	MaxCSVBytes    = 5 << 20  // 5 MiB

	CSVKindHoldings     = "holdings"
	CSVKindLots         = "lots"
	CSVKindTransactions = "transactions"
	CSVKindDividends    = "dividends"
	CSVKindRecords      = "records"
)

// RestoreMode determines how a user backup is applied.
type RestoreMode string

const (
	RestoreModeReplace RestoreMode = "replace"
	RestoreModeMerge   RestoreMode = "merge"
)

// ValidationError represents invalid user-supplied backup or CSV input (HTTP 400).
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Metadata describes a full user backup archive.
type Metadata struct {
	FormatVersion   int       `json:"formatVersion"`
	App             string    `json:"app"`
	ExportedAt      time.Time `json:"exportedAt"`
	Username        string    `json:"username"`
	IncludesSecrets bool      `json:"includesSecrets"`
}

// BackupCounts summarizes entity counts inside a backup archive.
type BackupCounts struct {
	Portfolios          int `json:"portfolios"`
	Accounts            int `json:"accounts"`
	Holdings            int `json:"holdings"`
	HoldingLots         int `json:"holdingLots"`
	Dividends           int `json:"dividends"`
	AvailableFunds      int `json:"availableFunds"`
	FundTransactions    int `json:"fundTransactions"`
	Records             int `json:"records"`
	Settings            int `json:"settings"`
	Tags                int `json:"tags,omitempty"`
	HoldingTags         int `json:"holdingTags,omitempty"`
	PortfolioTagTargets int `json:"portfolioTagTargets,omitempty"`
}

// BackupData stores all user-scoped records included in a full backup.
type BackupData struct {
	Portfolios          []models.Portfolio          `json:"portfolios"`
	Accounts            []models.Account            `json:"accounts"`
	Holdings            []models.Holding            `json:"holdings"`
	HoldingLots         []models.HoldingLot         `json:"holdingLots"`
	Dividends           []models.Dividend           `json:"dividends"`
	AvailableFunds      []models.AvailableFund      `json:"availableFunds"`
	FundTransactions    []models.FundTransaction    `json:"fundTransactions"`
	Records             []models.PortfolioRecord    `json:"records"`
	Settings            []models.Setting            `json:"settings"`
	Tags                []models.Tag                `json:"tags,omitempty"`
	HoldingTags         []models.HoldingTag         `json:"holdingTags,omitempty"`
	PortfolioTagTargets []models.PortfolioTagTarget `json:"portfolioTagTargets,omitempty"`
}

// BackupFile is the versioned JSON payload for full user backups.
type BackupFile struct {
	Metadata Metadata   `json:"metadata"`
	Data     BackupData `json:"data"`
}

// RestoreResult reports validation/preview details or committed restore outcome.
type RestoreResult struct {
	DryRun                bool         `json:"dryRun"`
	Mode                  RestoreMode  `json:"mode"`
	Metadata              Metadata     `json:"metadata"`
	Counts                BackupCounts `json:"counts"`
	Warnings              []string     `json:"warnings"`
	RestoredPortfolioIDs  []uuid.UUID  `json:"-"`
	RemovedSyncAccountIDs []uuid.UUID  `json:"-"`
}

// CSVImportRow describes one parsed row from a holdings CSV import.
type CSVImportRow struct {
	RowNumber   int    `json:"rowNumber"`
	Action      string `json:"action"` // "create" | "merge" | "error"
	AssetId     string `json:"assetId"`
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Market      string `json:"market"`
	AccountName string `json:"accountName"`
	Currency    string `json:"currency"`
	Shares      string `json:"shares"`
	Price       string `json:"price"`
	CostPrice   string `json:"costPrice"`
	Cost        string `json:"cost"`
	Value       string `json:"value"`
	Fee         string `json:"fee"`
	Date        string `json:"date"`
	Error       string `json:"error,omitempty"`
}

// CSVImportResult summarizes dry-run preview or commit result for holdings CSV import.
type CSVImportResult struct {
	DryRun      bool           `json:"dryRun"`
	TotalRows   int            `json:"totalRows"`
	ValidRows   int            `json:"validRows"`
	CreateCount int            `json:"createCount"`
	MergeCount  int            `json:"mergeCount"`
	ErrorCount  int            `json:"errorCount"`
	NewAccounts []string       `json:"newAccounts"`
	Rows        []CSVImportRow `json:"rows"`
}
