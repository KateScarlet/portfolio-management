package handlers

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"strings"
	"testing"
	"uuid"

	"portfolio-management/internal/backup"
	"portfolio-management/internal/scheduler"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestBackupHandlers_ExportAndRestore(t *testing.T) {
	db := setupHoldingsTestDB(t)
	s := scheduler.New(db, testRouter())
	defer s.Stop()

	var defaultAcc models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAcc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAcc.ID,
		AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(150), Value: decimal.NewFromInt(1500), Cost: decimal.NewFromInt(1200),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Setting{
		Key: "snapshotFrequency", Value: "daily", UserID: testUserID, PortfolioID: testPortfolioID,
	}).Error; err != nil {
		t.Fatal(err)
	}

	expCtx := newUserCtx("GET", "/api/backup/export?includeSecrets=false", nil)
	ExportBackup(db)(context.Background(), expCtx)
	if expCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 export, got %d: %s", expCtx.Response.StatusCode(), expCtx.Response.Body())
	}
	if cd := string(expCtx.Response.Header.Peek("Content-Disposition")); !strings.Contains(cd, "portfolio-backup-") {
		t.Fatalf("expected attachment Content-Disposition, got %q", cd)
	}

	var archive backup.BackupFile
	if err := json.Unmarshal(expCtx.Response.Body(), &archive); err != nil {
		t.Fatal(err)
	}

	// Dry-run restore
	dryBody := map[string]any{
		"mode":   "replace",
		"dryRun": true,
		"backup": archive,
	}
	dryCtx := newResourceCtx("POST", "/api/backup/restore", dryBody)
	RestoreBackup(db, testRouter(), s)(context.Background(), dryCtx)
	if dryCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 dry-run restore, got %d: %s", dryCtx.Response.StatusCode(), dryCtx.Response.Body())
	}

	// Commit replace restore -> reschedules daily snapshot for new portfolio ID
	commitBody := map[string]any{
		"mode":   "replace",
		"dryRun": false,
		"backup": archive,
	}
	commitCtx := newResourceCtx("POST", "/api/backup/restore", commitBody)
	RestoreBackup(db, testRouter(), s)(context.Background(), commitCtx)
	if commitCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 replace restore, got %d: %s", commitCtx.Response.StatusCode(), commitCtx.Response.Body())
	}

	var restoredPf models.Portfolio
	if err := db.Where("user_id = ?", testUserID).First(&restoredPf).Error; err != nil {
		t.Fatal(err)
	}
	status := s.GetSnapshotStatus(testUserID, restoredPf.ID)
	if !status.Enabled {
		t.Fatalf("expected snapshot schedule re-armed for restored portfolio %s, got %+v", restoredPf.ID, status)
	}
}

func TestCSVHandlers_ExportTemplateAndImport(t *testing.T) {
	db := setupHoldingsTestDB(t)

	// Template download
	tplCtx := newUserCtx("GET", "/api/portfolios/"+testPortfolioID.String()+"/import/holdings/template", nil)
	DownloadHoldingsCSVTemplate(db)(context.Background(), tplCtx)
	if tplCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 template download, got %d", tplCtx.Response.StatusCode())
	}
	if !bytes.HasPrefix(tplCtx.Response.Body(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM on template CSV")
	}

	// Invalid CSV commit -> 400 with result preview
	badImportCtx := newResourceCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/import/holdings/csv", map[string]any{
		"csv":    "资产大类,代码,名称\ninvalid_type,ABC,测试",
		"dryRun": false,
	})
	ImportHoldingsCSV(db)(context.Background(), badImportCtx)
	if badImportCtx.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 for invalid CSV commit, got %d: %s", badImportCtx.Response.StatusCode(), badImportCtx.Response.Body())
	}
	if !strings.Contains(string(badImportCtx.Response.Body()), `"result"`) {
		t.Fatalf("expected structured result in 400 body, got %s", badImportCtx.Response.Body())
	}

	// Valid CSV commit
	goodCSV := string(tplCtx.Response.Body())
	goodImportCtx := newResourceCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/import/holdings/csv", map[string]any{
		"csv":    goodCSV,
		"dryRun": false,
	})
	ImportHoldingsCSV(db)(context.Background(), goodImportCtx)
	if goodImportCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for valid CSV commit, got %d: %s", goodImportCtx.Response.StatusCode(), goodImportCtx.Response.Body())
	}

	// Export holdings CSV
	expCtx := newUserCtx("GET", "/api/portfolios/"+testPortfolioID.String()+"/export/csv?type=holdings", nil)
	ExportPortfolioCSV(db)(context.Background(), expCtx)
	if expCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 CSV export, got %d: %s", expCtx.Response.StatusCode(), expCtx.Response.Body())
	}
	if !strings.Contains(string(expCtx.Response.Body()), "510300.SH") {
		t.Fatalf("expected exported CSV to contain 510300.SH, got %s", expCtx.Response.Body())
	}
}
