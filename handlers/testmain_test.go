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
			&models.Portfolio{}, &models.Account{}, &models.Holding{}, &models.HoldingLot{},
			&models.Setting{}, &models.PortfolioRecord{}, &models.AvailableFund{},
			&models.FundTransaction{}, &models.User{}, &models.WebAuthnCredential{},
			&models.WebAuthnSession{}, &models.Dividend{},
			&models.Tag{}, &models.HoldingTag{}, &models.PortfolioTagTarget{},
		); err != nil {
			return err
		}
		if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_available_funds_unique ON available_funds(user_id, portfolio_id, currency)").Error; err != nil {
			return err
		}
		if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_user_group_name ON tags(user_id, LOWER(group_name), LOWER(name))").Error; err != nil {
			return err
		}
		return db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_holdings_portfolio_symbol_account ON holdings(portfolio_id, symbol, account_id) WHERE symbol != ''").Error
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
