package backup

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"portfolio-management/db"
	"portfolio-management/internal/testdb"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var backupTestSuite = testdb.NewSuite("backup", db.Migrate)

func TestMain(m *testing.M) {
	code := m.Run()
	backupTestSuite.Close()
	os.Exit(code)
}

func setupBackupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return backupTestSuite.DB(t)
}

func seedFullUserData(t *testing.T, gormDB *gorm.DB, username string) (uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	userID := uuid.New()
	pfID := uuid.New()
	accID := uuid.New()
	holdingID := uuid.New()
	lotID := uuid.New()
	txID := uuid.New()
	divID := uuid.New()

	if err := gormDB.Create(&models.User{ID: userID, Username: username, Role: "user"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Portfolio{ID: pfID, UserID: userID, Name: "主组合", IsDefault: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Account{ID: accID, UserID: userID, Name: "默认账户", IsDefault: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Holding{
		ID: holdingID, UserID: userID, PortfolioID: pfID, AccountID: accID,
		AssetId: "stocks", Symbol: "510300.SH", Name: "=沪深300ETF", Market: "CN", Currency: "CNY",
		Shares: decimal.NewFromInt(1000), Price: decimal.NewFromFloat(4.2), CostPrice: decimal.NewFromFloat(3.8),
		Value: decimal.NewFromInt(4200), Cost: decimal.NewFromInt(3700), TotalDividends: decimal.NewFromInt(100),
		Date: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.HoldingLot{
		ID: lotID, HoldingID: holdingID, Date: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(1000), CostPrice: decimal.NewFromFloat(3.8),
		Cost: decimal.NewFromInt(3800), ValueAdded: decimal.NewFromInt(3800), Fee: decimal.Zero, Source: "trade",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: userID, PortfolioID: pfID, Currency: "CNY", Amount: decimal.NewFromInt(5000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.FundTransaction{
		ID: txID, UserID: userID, PortfolioID: pfID, Type: "transfer_in",
		Amount: decimal.NewFromInt(8800), Currency: "CNY", Note: "+入金测试",
		HoldingID: &holdingID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Dividend{
		ID: divID, UserID: userID, PortfolioID: pfID, HoldingID: holdingID,
		Type: "cash", GrossAmount: decimal.NewFromInt(100), TaxAmount: decimal.Zero, NetAmount: decimal.NewFromInt(100),
		Currency: "CNY", PaymentDate: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		SharesAtPayment: decimal.NewFromInt(1000), FundTxID: txID, Note: "@分红备注",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.PortfolioRecord{
		ID: uuid.New(), UserID: userID, PortfolioID: pfID,
		Timestamp: time.Date(2026, 5, 1, 13, 0, 0, 0, time.UTC),
		Assets:    models.AssetMapColumn{"stocks": decimal.NewFromInt(4200)},
		Holdings: models.HoldingSnapshotColumn{{
			AssetId: "stocks", Symbol: "510300.SH", Name: "沪深300ETF", Currency: "CNY",
			Shares: decimal.NewFromInt(1000), Price: decimal.NewFromFloat(4.2), CostPrice: decimal.NewFromFloat(3.8),
			Value: decimal.NewFromInt(4200), Cost: decimal.NewFromInt(3700),
		}},
		Total: decimal.NewFromInt(9200), Principal: decimal.NewFromInt(8800), Currency: "CNY", Source: "auto",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Setting{
		Key: "displayCurrency", Value: "CNY", UserID: userID, PortfolioID: pfID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Setting{
		Key: "telegramBotToken", Value: "super-secret-token", UserID: userID, PortfolioID: pfID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Setting{
		Key: "marketSources", Value: `{"US":["yahoo"]}`, UserID: userID, PortfolioID: uuid.Nil(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	tagID := uuid.New()
	if err := gormDB.Create(&models.Tag{
		ID: tagID, UserID: userID, Name: "美股核心", GroupName: "=地区", Color: "#4F46E5", SortOrder: 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.HoldingTag{
		HoldingID: holdingID, TagID: tagID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.PortfolioTagTarget{
		PortfolioID: pfID, TagID: tagID, UserID: userID, TargetPct: decimal.NewFromInt(60),
	}).Error; err != nil {
		t.Fatal(err)
	}
	return userID, pfID, accID
}

func TestExportAndRestoreBackup_RoundTripSecretsAndIsolation(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)

	userA, _, _ := seedFullUserData(t, gormDB, "alice")
	userB := uuid.New()
	if err := gormDB.Create(&models.User{ID: userB, Username: "bob", Role: "user"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Portfolio{ID: uuid.New(), UserID: userB, Name: "主组合", IsDefault: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Account{ID: uuid.New(), UserID: userB, Name: "默认账户", IsDefault: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gormDB.Create(&models.Setting{Key: "marketSources", Value: `{"US":["sina"]}`, UserID: userB, PortfolioID: uuid.Nil()}).Error; err != nil {
		t.Fatal(err)
	}

	// Export without secrets
	backupNoSec, err := ExportUserBackup(ctx, gormDB, userA, "alice", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range backupNoSec.Data.Settings {
		if st.Key == "telegramBotToken" {
			t.Fatal("expected telegramBotToken excluded when includeSecrets=false")
		}
	}

	// JSON v2 round-trip marshal/unmarshal check
	raw, err := json.Marshal(backupNoSec)
	if err != nil {
		t.Fatalf("json.Marshal backup failed: %v", err)
	}
	var decoded BackupFile
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal backup failed: %v", err)
	}

	// Export with secrets
	backupWithSec, err := ExportUserBackup(ctx, gormDB, userA, "alice", true)
	if err != nil {
		t.Fatal(err)
	}
	foundSecret := false
	for _, st := range backupWithSec.Data.Settings {
		if st.Key == "telegramBotToken" && st.Value == "super-secret-token" {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatal("expected telegramBotToken included when includeSecrets=true")
	}

	// Restore into User B in merge mode -> must keep Bob's existing portfolio & marketSources, rename colliding portfolio
	mergeRes, err := RestoreUserBackup(ctx, gormDB, userB, &decoded, RestoreModeMerge, false)
	if err != nil {
		t.Fatalf("merge restore failed: %v", err)
	}
	if mergeRes.Counts.Holdings != 1 || mergeRes.Counts.Dividends != 1 || mergeRes.Counts.Records != 1 {
		t.Fatalf("unexpected merge counts: %+v", mergeRes.Counts)
	}

	var bobPortfolios []models.Portfolio
	gormDB.Where("user_id = ?", userB).Find(&bobPortfolios)
	if len(bobPortfolios) != 2 {
		t.Fatalf("expected Bob to have 2 portfolios after merge, got %d", len(bobPortfolios))
	}
	hasImportedSuffix := false
	for _, p := range bobPortfolios {
		if p.Name == "主组合（导入）" {
			hasImportedSuffix = true
		}
	}
	if !hasImportedSuffix {
		t.Fatalf("expected colliding portfolio renamed with （导入）, got %+v", bobPortfolios)
	}
	var bobMarket models.Setting
	gormDB.Where("user_id = ? AND portfolio_id = ? AND \"key\" = ?", userB, uuid.Nil(), "marketSources").First(&bobMarket)
	if bobMarket.Value != `{"US":["sina"]}` {
		t.Fatalf("expected Bob's existing user-level marketSources preserved on merge, got %q", bobMarket.Value)
	}

	// Second merge of the same backup should append numeric suffix （导入 2）
	if _, err := RestoreUserBackup(ctx, gormDB, userB, &decoded, RestoreModeMerge, false); err != nil {
		t.Fatalf("second merge restore failed: %v", err)
	}
	var bobPortfoliosAfterSecond []models.Portfolio
	gormDB.Where("user_id = ?", userB).Find(&bobPortfoliosAfterSecond)
	hasImportedSuffix2 := false
	for _, p := range bobPortfoliosAfterSecond {
		if p.Name == "主组合（导入 2）" {
			hasImportedSuffix2 = true
		}
	}
	if !hasImportedSuffix2 {
		t.Fatalf("expected second colliding portfolio renamed with （导入 2）, got %+v", bobPortfoliosAfterSecond)
	}

	// Recouped holding with negative net Cost and negative CostPrice must validate and restore cleanly
	negBackup := *backupWithSec
	negHoldings := append([]models.Holding(nil), backupWithSec.Data.Holdings...)
	negHoldings[0].Cost = decimal.NewFromInt(-500)
	negHoldings[0].CostPrice = decimal.NewFromFloat(-0.5)
	negBackup.Data.Holdings = negHoldings

	// Restore into User B in replace mode with secrets -> replaces all Bob data with remapped IDs; Alice untouched
	replaceRes, err := RestoreUserBackup(ctx, gormDB, userB, &negBackup, RestoreModeReplace, false)
	if err != nil {
		t.Fatalf("replace restore failed: %v", err)
	}
	if len(replaceRes.RestoredPortfolioIDs) != 1 {
		t.Fatalf("expected 1 restored portfolio ID, got %d", len(replaceRes.RestoredPortfolioIDs))
	}
	if replaceRes.RestoredPortfolioIDs[0] == backupWithSec.Data.Portfolios[0].ID {
		t.Fatal("expected restored portfolio UUID to be remapped")
	}

	var aliceHoldingCount, bobHoldingCount, bobLotCount, bobDivCount, bobRecordCount int64
	gormDB.Model(&models.Holding{}).Where("user_id = ?", userA).Count(&aliceHoldingCount)
	gormDB.Model(&models.Holding{}).Where("user_id = ?", userB).Count(&bobHoldingCount)
	gormDB.Model(&models.HoldingLot{}).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", userB).Count(&bobLotCount)
	gormDB.Model(&models.Dividend{}).Where("user_id = ?", userB).Count(&bobDivCount)
	gormDB.Model(&models.PortfolioRecord{}).Where("user_id = ?", userB).Count(&bobRecordCount)
	if aliceHoldingCount != 1 || bobHoldingCount != 1 || bobLotCount != 1 || bobDivCount != 1 || bobRecordCount != 1 {
		t.Fatalf("unexpected counts after replace: aliceH=%d bobH=%d bobL=%d bobD=%d bobR=%d",
			aliceHoldingCount, bobHoldingCount, bobLotCount, bobDivCount, bobRecordCount)
	}
	var bobHolding models.Holding
	if err := gormDB.Where("user_id = ?", userB).First(&bobHolding).Error; err != nil {
		t.Fatal(err)
	}
	if !bobHolding.Cost.Equal(decimal.NewFromInt(-500)) || !bobHolding.CostPrice.Equal(decimal.NewFromFloat(-0.5)) {
		t.Fatalf("expected negative Cost/CostPrice preserved, got cost=%s costPrice=%s", bobHolding.Cost, bobHolding.CostPrice)
	}
}

func TestValidateBackup_RejectsInvalidArchives(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	userID, _, _ := seedFullUserData(t, gormDB, "validator")

	valid, err := ExportUserBackup(ctx, gormDB, userID, "validator", false)
	if err != nil {
		t.Fatal(err)
	}

	badVersion := *valid
	badVersion.Metadata.FormatVersion = 99
	if _, _, err := ValidateBackup(&badVersion, RestoreModeReplace); err == nil {
		t.Error("expected error for unsupported formatVersion")
	}

	emptyPf := *valid
	emptyPf.Data.Portfolios = []models.Portfolio{}
	if _, _, err := ValidateBackup(&emptyPf, RestoreModeReplace); err == nil {
		t.Error("expected error for empty portfolios")
	}

	brokenFK := *valid
	lots := append([]models.HoldingLot(nil), valid.Data.HoldingLots...)
	lots[0].HoldingID = uuid.New()
	brokenFK.Data.HoldingLots = lots
	if _, _, err := ValidateBackup(&brokenFK, RestoreModeReplace); err == nil {
		t.Error("expected error for broken holdingLot holdingId FK")
	}
}

func TestValidateAndRestoreBackup_FallbackAccountHoldingCollision(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	userID, _, _ := seedFullUserData(t, gormDB, "fallback_validator")

	valid, err := ExportUserBackup(ctx, gormDB, userID, "fallback_validator", false)
	if err != nil {
		t.Fatal(err)
	}
	baseHolding := valid.Data.Holdings[0]

	// 1. Replace mode: holding on default account + holding with missing account (same symbol) -> ValidationError
	replaceCollision := *valid
	dupSymbol := baseHolding
	dupSymbol.ID = uuid.New()
	dupSymbol.AccountID = uuid.New()
	replaceCollision.Data.Holdings = append(append([]models.Holding(nil), valid.Data.Holdings...), dupSymbol)

	var ve *ValidationError
	if _, _, err := ValidateBackup(&replaceCollision, RestoreModeReplace); !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError for replace fallback symbol collision, got %v", err)
	}
	ve = nil
	if _, err := RestoreUserBackup(ctx, gormDB, userID, &replaceCollision, RestoreModeReplace, false); !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError from RestoreUserBackup in replace mode, got %v", err)
	}

	// 2. Replace mode: manual asset (empty symbol) on default account + missing account -> ValidationError
	manualCollision := *valid
	m1 := models.Holding{
		ID:             uuid.New(),
		PortfolioID:    baseHolding.PortfolioID,
		AccountID:      valid.Data.Accounts[0].ID,
		AssetId:        "cash",
		Symbol:         "",
		Name:           "定期存款",
		Currency:       "CNY",
		Shares:         decimal.Zero,
		Price:          decimal.Zero,
		Value:          decimal.NewFromInt(10000),
		TotalDividends: decimal.Zero,
	}
	m2 := m1
	m2.ID = uuid.New()
	m2.AccountID = uuid.Nil()
	manualCollision.Data.Holdings = append(append([]models.Holding(nil), valid.Data.Holdings...), m1, m2)

	ve = nil
	if _, _, err := ValidateBackup(&manualCollision, RestoreModeReplace); !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError for replace fallback manual asset collision, got %v", err)
	}

	// 3. Merge mode: two holdings with different missing account IDs (same symbol) -> ValidationError
	mergeTwoMissing := *valid
	h1 := baseHolding
	h1.AccountID = uuid.New()
	h2 := baseHolding
	h2.ID = uuid.New()
	h2.AccountID = uuid.Nil()
	mergeTwoMissing.Data.Holdings = []models.Holding{h1, h2}

	ve = nil
	if _, _, err := ValidateBackup(&mergeTwoMissing, RestoreModeMerge); !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError for merge two-missing-account collision, got %v", err)
	}

	// 4. Merge mode: backup account holding + missing account holding
	//    - Allowed when target user already has an existing account (mapped to different accounts)
	//    - Rejected with ValidationError (not DB 500) when target user has 0 existing accounts
	if _, warnings, err := ValidateBackup(&replaceCollision, RestoreModeMerge); err != nil {
		t.Fatalf("expected merge ValidateBackup to succeed when one account exists in backup, got %v", err)
	} else if len(warnings) == 0 {
		t.Error("expected missing-account warning in merge ValidateBackup")
	}
	if _, err := RestoreUserBackup(ctx, gormDB, userID, &replaceCollision, RestoreModeMerge, false); err != nil {
		t.Fatalf("expected merge RestoreUserBackup to succeed when user has existing default account, got %v", err)
	}

	emptyUserID := uuid.New()
	if err := gormDB.Create(&models.User{ID: emptyUserID, Username: "empty_merge_user", Role: "user"}).Error; err != nil {
		t.Fatal(err)
	}
	ve = nil
	if _, err := RestoreUserBackup(ctx, gormDB, emptyUserID, &replaceCollision, RestoreModeMerge, false); !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError for merge fallback collision when user has 0 accounts, got %v", err)
	}
}

func TestExportPortfolioCSV_AllKindsAndFormulaProtection(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	userID, pfID, _ := seedFullUserData(t, gormDB, "csvuser")

	for _, kind := range []string{CSVKindHoldings, CSVKindLots, CSVKindTransactions, CSVKindDividends, CSVKindRecords} {
		filename, data, err := ExportPortfolioCSV(ctx, gormDB, userID, pfID, kind)
		if err != nil {
			t.Fatalf("ExportPortfolioCSV(%s) failed: %v", kind, err)
		}
		if !strings.HasSuffix(filename, ".csv") {
			t.Errorf("expected .csv filename, got %q", filename)
		}
		if !bytes.HasPrefix(data, utf8BOM) {
			t.Errorf("expected UTF-8 BOM for kind %s", kind)
		}
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, utf8BOM))).ReadAll()
		if err != nil {
			t.Fatalf("parse exported CSV %s failed: %v", kind, err)
		}
		if len(rows) < 2 {
			t.Fatalf("expected header + data rows for %s, got %d", kind, len(rows))
		}
		if kind == CSVKindHoldings {
			if rows[1][2] != "'=沪深300ETF" {
				t.Errorf("expected formula neutralization prefix on name, got %q", rows[1][2])
			}
			if rows[0][13] != "标签" || rows[1][13] != "'=地区:美股核心" {
				t.Errorf("expected header 标签 and neutralized label '=地区:美股核心, got header=%q val=%q", rows[0][13], rows[1][13])
			}
		}
		if kind == CSVKindTransactions && rows[1][7] != "'+入金测试" {
			t.Errorf("expected formula neutralization prefix on note, got %q", rows[1][7])
		}
		if kind == CSVKindDividends && rows[1][11] != "'@分红备注" {
			t.Errorf("expected formula neutralization prefix on dividend note, got %q", rows[1][11])
		}
		if kind == CSVKindRecords {
			if len(rows[0]) != 12 || rows[0][9] != "加密货币" || rows[0][10] != "房地产/REITs" || rows[0][11] != "其他" {
				t.Errorf("unexpected records CSV header: %v", rows[0])
			}
		}
	}

	if _, _, err := ExportPortfolioCSV(ctx, gormDB, userID, pfID, "unknown"); err == nil {
		t.Error("expected error for unknown CSV kind")
	}
}

func TestImportHoldingsCSV_DryRunMergeAutoCreateAndAtomicRollback(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	userID, pfID, _ := seedFullUserData(t, gormDB, "importer")

	// Export existing holdings CSV and re-import to verify round-trip merge detection + new account auto creation.
	csvContent := strings.Join([]string{
		"资产大类,代码,名称,市场,账户,币种,份额,现价,成本单价,市值,净投入,手续费,建仓日期",
		"股票,510300.SH,沪深300ETF,CN,默认账户,CNY,500,4.5,4.2,,2100,5,2026-06-01",
		"bonds,TLT.US,长期美债,US,盈透证券,USD,10,90,85,,,2,2026-06-02",
		"加密货币,BTC.CC,Bitcoin,CRYPTO,默认账户,USD,0.1,90000,80000,,,0,2026-06-03",
		"real_estate,,自住房产,,默认账户,CNY,0,0,0,1000000,800000,0,2026-06-04",
		"其他,,私募基金,,默认账户,CNY,0,0,0,50000,50000,0,2026-06-05",
	}, "\n")

	// Dry-run with autoCreateAccounts=false should flag row 3 as error.
	previewNoCreate, err := ImportHoldingsCSV(ctx, gormDB, userID, pfID, csvContent, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if previewNoCreate.ErrorCount != 1 || previewNoCreate.MergeCount != 1 {
		t.Fatalf("expected 1 error and 1 merge, got %+v", previewNoCreate)
	}

	// Commit with bad row must return ValidationError and leave DB untouched.
	if _, err := ImportHoldingsCSV(ctx, gormDB, userID, pfID, csvContent, false, false); err == nil {
		t.Fatal("expected error committing invalid CSV")
	} else {
		if _, ok := errors.AsType[*ValidationError](err); !ok {
			t.Fatalf("expected ValidationError, got %T: %v", err, err)
		}
	}
	var countAfterFail int64
	gormDB.Model(&models.Holding{}).Where("portfolio_id = ?", pfID).Count(&countAfterFail)
	if countAfterFail != 1 {
		t.Fatalf("expected atomic rollback leaving 1 holding, got %d", countAfterFail)
	}

	// Commit with autoCreateAccounts=true should merge 510300.SH and create TLT.US + crypto/real_estate/other + 盈透证券 account.
	commitRes, err := ImportHoldingsCSV(ctx, gormDB, userID, pfID, csvContent, false, true)
	if err != nil {
		t.Fatalf("commit import failed: %v", err)
	}
	if commitRes.CreateCount != 4 || commitRes.MergeCount != 1 || len(commitRes.NewAccounts) != 1 || commitRes.NewAccounts[0] != "盈透证券" {
		t.Fatalf("unexpected commit result: %+v", commitRes)
	}
	for _, want := range []struct {
		query   string
		arg     string
		assetID string
	}{
		{"portfolio_id = ? AND symbol = ?", "BTC.CC", models.AssetCrypto},
		{"portfolio_id = ? AND name = ?", "自住房产", models.AssetRealEstate},
		{"portfolio_id = ? AND name = ?", "私募基金", models.AssetOther},
	} {
		var h models.Holding
		if err := gormDB.Where(want.query, pfID, want.arg).First(&h).Error; err != nil {
			t.Fatalf("expected imported holding %q: %v", want.arg, err)
		}
		if h.AssetId != want.assetID {
			t.Errorf("holding %q asset_id = %q, want %q", want.arg, h.AssetId, want.assetID)
		}
	}

	// Verify 510300.SH recalculated with 1500 shares and available funds untouched (5000 CNY).
	var etf models.Holding
	if err := gormDB.Where("portfolio_id = ? AND symbol = ?", pfID, "510300.SH").First(&etf).Error; err != nil {
		t.Fatal(err)
	}
	if !etf.Shares.Equal(decimal.NewFromInt(1500)) {
		t.Errorf("expected merged shares 1500, got %s", etf.Shares)
	}
	var fund models.AvailableFund
	if err := gormDB.Where("portfolio_id = ? AND currency = ?", pfID, "CNY").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(5000)) {
		t.Errorf("expected available funds unchanged at 5000, got %s", fund.Amount)
	}

	// Verify per-currency transfer_in principal transactions were recorded for imported net investment (cost + fee):
	// CNY: 2100 + 5 + 800000 + 50000 = 852105; USD: 10*85 + 2 + 0.1*80000 = 8852.
	var importTxs []models.FundTransaction
	if err := gormDB.Where("portfolio_id = ? AND type = ? AND note = ?", pfID, "transfer_in", "CSV 导入持仓补记本金").
		Order("currency ASC").Find(&importTxs).Error; err != nil {
		t.Fatal(err)
	}
	if len(importTxs) != 2 {
		t.Fatalf("expected 2 CSV principal transfer_in transactions (CNY, USD), got %d: %+v", len(importTxs), importTxs)
	}
	if importTxs[0].Currency != "CNY" || !importTxs[0].Amount.Equal(decimal.NewFromInt(852105)) {
		t.Errorf("expected CNY transfer_in 852105, got %s %s", importTxs[0].Currency, importTxs[0].Amount)
	}
	if importTxs[1].Currency != "USD" || !importTxs[1].Amount.Equal(decimal.NewFromInt(8852)) {
		t.Errorf("expected USD transfer_in 8852, got %s %s", importTxs[1].Currency, importTxs[1].Amount)
	}

	// Verify HoldingsCSVTemplate parses cleanly in dry-run.
	tplRes, err := ImportHoldingsCSV(ctx, gormDB, userID, pfID, string(HoldingsCSVTemplate()), true, true)
	if err != nil {
		t.Fatal(err)
	}
	if tplRes.ErrorCount != 0 || tplRes.TotalRows != 2 {
		t.Fatalf("expected valid 2-row template preview, got %+v", tplRes)
	}
}

func TestBackup_TagsReplaceMergeAndLegacyArchive(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	srcUser, _, _ := seedFullUserData(t, gormDB, "tag_src")
	dstUser := uuid.New()
	if err := gormDB.Create(&models.User{ID: dstUser, Username: "tag_dst", Role: "user"}).Error; err != nil {
		t.Fatal(err)
	}

	archive, err := ExportUserBackup(ctx, gormDB, srcUser, "tag_src", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Data.Tags) != 1 || len(archive.Data.HoldingTags) != 1 || len(archive.Data.PortfolioTagTargets) != 1 {
		t.Fatalf("expected 1 tag/link/target in archive, got %d/%d/%d", len(archive.Data.Tags), len(archive.Data.HoldingTags), len(archive.Data.PortfolioTagTargets))
	}

	// Replace restore remaps tag IDs cleanly into dstUser
	replaceRes, err := RestoreUserBackup(ctx, gormDB, dstUser, archive, RestoreModeReplace, false)
	if err != nil {
		t.Fatalf("replace restore failed: %v", err)
	}
	if replaceRes.Counts.Tags != 1 || replaceRes.Counts.HoldingTags != 1 || replaceRes.Counts.PortfolioTagTargets != 1 {
		t.Fatalf("unexpected tag counts: %+v", replaceRes.Counts)
	}

	// Merge restore reuses existing tag with same group+name (no duplicate tag row)
	if _, err := RestoreUserBackup(ctx, gormDB, dstUser, archive, RestoreModeMerge, false); err != nil {
		t.Fatalf("merge restore failed: %v", err)
	}
	var tagCount, htCount, ttCount int64
	gormDB.Model(&models.Tag{}).Where("user_id = ?", dstUser).Count(&tagCount)
	gormDB.Model(&models.HoldingTag{}).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", dstUser).Count(&htCount)
	gormDB.Model(&models.PortfolioTagTarget{}).Where("user_id = ?", dstUser).Count(&ttCount)
	if tagCount != 1 || htCount != 2 || ttCount != 2 {
		t.Fatalf("expected 1 reused tag, 2 holding_tags, 2 targets after merge; got %d/%d/%d", tagCount, htCount, ttCount)
	}

	// Legacy v1 archive without tag slices stays valid
	legacy := *archive
	legacy.Data.Tags = nil
	legacy.Data.HoldingTags = nil
	legacy.Data.PortfolioTagTargets = nil
	if _, _, err := ValidateBackup(&legacy, RestoreModeMerge); err != nil {
		t.Fatalf("expected legacy archive without tags to validate, got %v", err)
	}
}

func TestValidateBackup_SyncIntervalBounds(t *testing.T) {
	pfID := uuid.New()
	makeArchive := func(syncInterval string) *BackupFile {
		return &BackupFile{
			Metadata: Metadata{FormatVersion: FormatVersion, App: AppName},
			Data: BackupData{
				Portfolios: []models.Portfolio{
					{ID: pfID, Name: "Default", IsDefault: true},
				},
				Settings: []models.Setting{
					{Key: "syncInterval", Value: syncInterval, PortfolioID: pfID},
				},
			},
		}
	}

	for _, valid := range []string{"0", "30", "10080"} {
		if _, _, err := ValidateBackup(makeArchive(valid), RestoreModeReplace); err != nil {
			t.Errorf("expected syncInterval=%q to be valid, got %v", valid, err)
		}
	}

	for _, invalid := range []string{"", "abc", "-1", "10081", "200000000", " 30 "} {
		if _, _, err := ValidateBackup(makeArchive(invalid), RestoreModeReplace); err == nil {
			t.Errorf("expected syncInterval=%q to be rejected", invalid)
		}
	}
}

func TestRestoreUserBackup_ConcurrentReplaceSerialized(t *testing.T) {
	ctx := context.Background()
	gormDB := setupBackupTestDB(t)
	userID, _, _ := seedFullUserData(t, gormDB, "concurrent_replace")

	archive, err := ExportUserBackup(ctx, gormDB, userID, "concurrent_replace", false)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 4
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			<-start
			_, restoreErr := RestoreUserBackup(ctx, gormDB, userID, archive, RestoreModeReplace, false)
			errs <- restoreErr
		})
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent replace restore failed: %v", err)
		}
	}

	var pfCount, defaultPfCount, accCount, defaultAccCount, holdingCount, settingCount int64
	gormDB.Model(&models.Portfolio{}).Where("user_id = ?", userID).Count(&pfCount)
	gormDB.Model(&models.Portfolio{}).Where("user_id = ? AND is_default = true", userID).Count(&defaultPfCount)
	gormDB.Model(&models.Account{}).Where("user_id = ?", userID).Count(&accCount)
	gormDB.Model(&models.Account{}).Where("user_id = ? AND is_default = true", userID).Count(&defaultAccCount)
	gormDB.Model(&models.Holding{}).Where("user_id = ?", userID).Count(&holdingCount)
	gormDB.Model(&models.Setting{}).Where("user_id = ?", userID).Count(&settingCount)

	if pfCount != int64(len(archive.Data.Portfolios)) || defaultPfCount != 1 {
		t.Fatalf("unexpected portfolios after concurrent replace: total=%d default=%d want total=%d default=1",
			pfCount, defaultPfCount, len(archive.Data.Portfolios))
	}
	if accCount != int64(len(archive.Data.Accounts)) || defaultAccCount != 1 {
		t.Fatalf("unexpected accounts after concurrent replace: total=%d default=%d want total=%d default=1",
			accCount, defaultAccCount, len(archive.Data.Accounts))
	}
	if holdingCount != int64(len(archive.Data.Holdings)) {
		t.Fatalf("unexpected holdings after concurrent replace: got %d want %d", holdingCount, len(archive.Data.Holdings))
	}
	if settingCount != int64(len(archive.Data.Settings)) {
		t.Fatalf("unexpected settings after concurrent replace: got %d want %d", settingCount, len(archive.Data.Settings))
	}
}
