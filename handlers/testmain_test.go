package handlers

import (
	"os"
	"testing"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/testdb"
	"portfolio-management/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	emptyTestRouter *marketsource.Router
	testDBSuite     = testdb.NewSuite("handlers", func(db *gorm.DB) error {
		if err := db.AutoMigrate(
			&models.Portfolio{}, &models.Account{}, &models.AccountSyncConfig{}, &models.Holding{}, &models.HoldingLot{},
			&models.Setting{}, &models.PortfolioRecord{}, &models.AvailableFund{},
			&models.FundTransaction{}, &models.User{}, &models.WebAuthnCredential{},
			&models.WebAuthnSession{}, &models.Dividend{},
			&models.Tag{}, &models.HoldingTag{}, &models.PortfolioTagTarget{},
		); err != nil {
			return err
		}
		for _, stmt := range []string{
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_available_funds_unique ON available_funds(user_id, portfolio_id, currency)",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_user_group_name ON tags(user_id, LOWER(group_name), LOWER(name))",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_holdings_portfolio_symbol_account ON holdings(portfolio_id, symbol, account_id) WHERE symbol != ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_holdings_portfolio_name_asset_account ON holdings(portfolio_id, name, asset_id, account_id) WHERE symbol = ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_holding_lots_holding_external_id ON holding_lots(holding_id, external_id) WHERE external_id != ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_dividend_events_holding_external_id ON dividend_events(holding_id, external_id) WHERE external_id != ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_users_sso ON users(sso_provider, sso_id) WHERE sso_provider != ''",
		} {
			if err := db.Exec(stmt).Error; err != nil {
				return err
			}
		}
		return nil
	})
)

func TestMain(m *testing.M) {
	passwordHashCost = bcrypt.MinCost
	emptyTestRouter = marketsource.NewRouter(nil, map[string]marketsource.MarketSource{})
	code := m.Run()
	emptyTestRouter.Close()
	testDBSuite.Close()
	os.Exit(code)
}

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testDBSuite.DB(t)
	if err := db.Create(&models.Portfolio{
		ID:        testPortfolioID,
		UserID:    testUserID,
		Name:      "默认组合",
		IsDefault: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}
