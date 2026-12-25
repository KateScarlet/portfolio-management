package db

import (
	"fmt"

	"portfolio-management/models"

	"gorm.io/gorm"
)

type migration struct {
	version int
	name    string
	up      func(tx *gorm.DB) error
}

var schemaMigrations = []migration{
	{
		version: 1,
		name:    "001_initial_schema",
		up: func(tx *gorm.DB) error {
			return tx.AutoMigrate(
				&models.Portfolio{},
				&models.Holding{},
				&models.HoldingLot{},
				&models.PortfolioRecord{},
				&models.Setting{},
				&models.User{},
				&models.WebAuthnCredential{},
				&models.WebAuthnSession{},
				&models.AvailableFund{},
				&models.FundTransaction{},
				&models.Account{},
				&models.Dividend{},
			)
		},
	},
	{
		version: 2,
		name:    "002_indexes",
		up: func(tx *gorm.DB) error {
			stmts := []string{
				"CREATE UNIQUE INDEX IF NOT EXISTS idx_holdings_portfolio_symbol_account ON holdings(portfolio_id, symbol, account_id) WHERE symbol != ''",
				"CREATE UNIQUE INDEX IF NOT EXISTS idx_holdings_portfolio_name_asset_account ON holdings(portfolio_id, name, asset_id, account_id) WHERE symbol = ''",
				"CREATE INDEX IF NOT EXISTS idx_settings_user_id ON settings(user_id)",
				"CREATE INDEX IF NOT EXISTS idx_settings_portfolio_id ON settings(portfolio_id)",
				"CREATE UNIQUE INDEX IF NOT EXISTS idx_users_sso ON users(sso_provider, sso_id) WHERE sso_provider != ''",
				"CREATE INDEX IF NOT EXISTS idx_records_portfolio_ts ON portfolio_records(portfolio_id, timestamp DESC)",
				// Use GORM's actual snake_case table names for WebAuthn models.
				"CREATE INDEX IF NOT EXISTS idx_webauthn_sessions_expires ON web_authn_sessions(expires_at)",
				"CREATE INDEX IF NOT EXISTS idx_webauthn_creds_cred_id ON web_authn_credentials(credential_id)",
				"CREATE INDEX IF NOT EXISTS idx_holdings_portfolio_asset ON holdings(portfolio_id, asset_id)",
				"CREATE UNIQUE INDEX IF NOT EXISTS idx_available_funds_unique ON available_funds(user_id, portfolio_id, currency)",
				"CREATE INDEX IF NOT EXISTS idx_fund_transactions_portfolio_ts ON fund_transactions(portfolio_id, created_at DESC)",
				"CREATE INDEX IF NOT EXISTS idx_dividend_events_holding_date ON dividend_events(holding_id, payment_date DESC)",
				"CREATE INDEX IF NOT EXISTS idx_holdings_account_id ON holdings(account_id)",
			}
			for _, stmt := range stmts {
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("create index (%s): %w", stmt, err)
				}
			}
			return nil
		},
	},
	{
		version: 3,
		name:    "003_foreign_keys",
		up: func(tx *gorm.DB) error {
			// Use NOT VALID so existing databases with legacy rows never fail startup,
			// while all new writes and cascading deletes are enforced immediately.
			// Deliberately omit holdings.account_id because unassigned holdings use zero UUID.
			type fkSpec struct {
				name     string
				table    string
				column   string
				refTable string
				refCol   string
			}
			fks := []fkSpec{
				{"fk_portfolios_user", "portfolios", "user_id", "users", "id"},
				{"fk_accounts_user", "accounts", "user_id", "users", "id"},
				{"fk_holdings_user", "holdings", "user_id", "users", "id"},
				{"fk_holdings_portfolio", "holdings", "portfolio_id", "portfolios", "id"},
				{"fk_holding_lots_holding", "holding_lots", "holding_id", "holdings", "id"},
				{"fk_portfolio_records_portfolio", "portfolio_records", "portfolio_id", "portfolios", "id"},
				{"fk_available_funds_portfolio", "available_funds", "portfolio_id", "portfolios", "id"},
				{"fk_fund_transactions_portfolio", "fund_transactions", "portfolio_id", "portfolios", "id"},
				{"fk_webauthn_credentials_user", "web_authn_credentials", "user_id", "users", "id"},
				{"fk_dividend_events_holding", "dividend_events", "holding_id", "holdings", "id"},
			}
			for _, fk := range fks {
				stmt := fmt.Sprintf(`DO $$ BEGIN
					IF NOT EXISTS (
						SELECT 1 FROM pg_constraint
						WHERE conname = '%s' AND conrelid = '%s'::regclass
					) THEN
						ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE CASCADE NOT VALID;
					END IF;
				END $$;`, fk.name, fk.table, fk.table, fk.name, fk.column, fk.refTable, fk.refCol)
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("add foreign key %s: %w", fk.name, err)
				}
			}
			return nil
		},
	},
	{
		version: 4,
		name:    "004_record_source",
		up: func(tx *gorm.DB) error {
			if err := tx.Exec(`ALTER TABLE portfolio_records ADD COLUMN IF NOT EXISTS source VARCHAR(20) NOT NULL DEFAULT 'manual'`).Error; err != nil {
				return fmt.Errorf("add portfolio_records.source: %w", err)
			}
			return nil
		},
	},
	{
		version: 5,
		name:    "005_account_management_mode",
		up: func(tx *gorm.DB) error {
			stmts := []string{
				`ALTER TABLE accounts ADD COLUMN IF NOT EXISTS management_type VARCHAR(20) NOT NULL DEFAULT 'manual'`,
				`ALTER TABLE holding_lots ADD COLUMN IF NOT EXISTS external_id VARCHAR(128) NOT NULL DEFAULT ''`,
				`ALTER TABLE dividend_events ADD COLUMN IF NOT EXISTS external_id VARCHAR(128) NOT NULL DEFAULT ''`,
			}
			for _, stmt := range stmts {
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("exec (%s): %w", stmt, err)
				}
			}
			if err := tx.AutoMigrate(&models.AccountSyncConfig{}); err != nil {
				return fmt.Errorf("automigrate account_sync_configs: %w", err)
			}
			indexStmts := []string{
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_holding_lots_holding_external_id ON holding_lots(holding_id, external_id) WHERE external_id != ''`,
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_dividend_events_holding_external_id ON dividend_events(holding_id, external_id) WHERE external_id != ''`,
			}
			for _, stmt := range indexStmts {
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("create index (%s): %w", stmt, err)
				}
			}
			type fkSpec struct {
				name     string
				table    string
				column   string
				refTable string
				refCol   string
				onDelete string
			}
			fks := []fkSpec{
				{"fk_account_sync_configs_account", "account_sync_configs", "account_id", "accounts", "id", "CASCADE"},
				{"fk_account_sync_configs_user", "account_sync_configs", "user_id", "users", "id", "CASCADE"},
				{"fk_account_sync_configs_portfolio", "account_sync_configs", "target_portfolio_id", "portfolios", "id", "RESTRICT"},
			}
			for _, fk := range fks {
				stmt := fmt.Sprintf(`DO $$ BEGIN
					IF NOT EXISTS (
						SELECT 1 FROM pg_constraint
						WHERE conname = '%s' AND conrelid = '%s'::regclass
					) THEN
						ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE %s NOT VALID;
					END IF;
				END $$;`, fk.name, fk.table, fk.table, fk.name, fk.column, fk.refTable, fk.refCol, fk.onDelete)
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("add foreign key %s: %w", fk.name, err)
				}
			}
			return nil
		},
	},
	{
		version: 6,
		name:    "restrict_account_sync_config_portfolio_delete",
		up: func(tx *gorm.DB) error {
			stmt := `DO $$ BEGIN
				IF EXISTS (
					SELECT 1 FROM pg_constraint
					WHERE conname = 'fk_account_sync_configs_portfolio' AND conrelid = 'account_sync_configs'::regclass
				) THEN
					ALTER TABLE account_sync_configs DROP CONSTRAINT fk_account_sync_configs_portfolio;
				END IF;
				ALTER TABLE account_sync_configs
					ADD CONSTRAINT fk_account_sync_configs_portfolio
					FOREIGN KEY (target_portfolio_id) REFERENCES portfolios(id) ON DELETE RESTRICT NOT VALID;
			END $$;`
			if err := tx.Exec(stmt).Error; err != nil {
				return fmt.Errorf("update fk_account_sync_configs_portfolio: %w", err)
			}
			return nil
		},
	},
	{
		version: 7,
		name:    "007_tags_and_targets",
		up: func(tx *gorm.DB) error {
			if err := tx.AutoMigrate(
				&models.Tag{},
				&models.HoldingTag{},
				&models.PortfolioTagTarget{},
			); err != nil {
				return fmt.Errorf("automigrate tag tables: %w", err)
			}
			indexStmts := []string{
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_user_group_name ON tags(user_id, LOWER(group_name), LOWER(name))`,
				`CREATE INDEX IF NOT EXISTS idx_holding_tags_tag_id ON holding_tags(tag_id)`,
				`CREATE INDEX IF NOT EXISTS idx_portfolio_tag_targets_user_portfolio ON portfolio_tag_targets(user_id, portfolio_id)`,
			}
			for _, stmt := range indexStmts {
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("create tag index (%s): %w", stmt, err)
				}
			}
			type fkSpec struct {
				name     string
				table    string
				column   string
				refTable string
				refCol   string
			}
			fks := []fkSpec{
				{"fk_tags_user", "tags", "user_id", "users", "id"},
				{"fk_holding_tags_holding", "holding_tags", "holding_id", "holdings", "id"},
				{"fk_holding_tags_tag", "holding_tags", "tag_id", "tags", "id"},
				{"fk_portfolio_tag_targets_portfolio", "portfolio_tag_targets", "portfolio_id", "portfolios", "id"},
				{"fk_portfolio_tag_targets_tag", "portfolio_tag_targets", "tag_id", "tags", "id"},
				{"fk_portfolio_tag_targets_user", "portfolio_tag_targets", "user_id", "users", "id"},
			}
			for _, fk := range fks {
				stmt := fmt.Sprintf(`DO $$ BEGIN
					IF NOT EXISTS (
						SELECT 1 FROM pg_constraint
						WHERE conname = '%s' AND conrelid = '%s'::regclass
					) THEN
						ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE CASCADE NOT VALID;
					END IF;
				END $$;`, fk.name, fk.table, fk.table, fk.name, fk.column, fk.refTable, fk.refCol)
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("add foreign key %s: %w", fk.name, err)
				}
			}
			return nil
		},
	},
	{
		version: 8,
		name:    "008_migrate_crypto_asset_class",
		up: func(tx *gorm.DB) error {
			return tx.Exec(
				"UPDATE holdings SET asset_id = ? WHERE market = 'CRYPTO' AND asset_id = ?",
				models.AssetCrypto,
				models.AssetStocks,
			).Error
		},
	},
	{
		version: 9,
		name:    "009_holding_hidden",
		up: func(tx *gorm.DB) error {
			if err := tx.Exec(`ALTER TABLE holdings ADD COLUMN IF NOT EXISTS hidden BOOLEAN NOT NULL DEFAULT FALSE`).Error; err != nil {
				return fmt.Errorf("add holdings.hidden: %w", err)
			}
			return nil
		},
	},
}

// Migrate applies all pending versioned schema migrations transactionally.
func Migrate(gormDB *gorm.DB) error {
	if err := gormDB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`).Error; err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	var applied []int
	if err := gormDB.Raw("SELECT version FROM schema_migrations").Scan(&applied).Error; err != nil {
		return fmt.Errorf("read applied migrations: %w", err)
	}
	appliedSet := make(map[int]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}

	for _, m := range schemaMigrations {
		if appliedSet[m.version] {
			continue
		}
		if err := gormDB.Transaction(func(tx *gorm.DB) error {
			if err := m.up(tx); err != nil {
				return fmt.Errorf("migration %d (%s): %w", m.version, m.name, err)
			}
			if err := tx.Exec("INSERT INTO schema_migrations (version, name) VALUES (?, ?)", m.version, m.name).Error; err != nil {
				return fmt.Errorf("record migration %d (%s): %w", m.version, m.name, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
