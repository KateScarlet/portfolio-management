package testdb

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Suite manages a lazily initialized, isolated PostgreSQL schema shared across
// tests in a package. Each DB(t) call truncates all tables for fast isolation
// without recreating schemas or re-running AutoMigrate per test.
type Suite struct {
	prefix     string
	initSchema func(*gorm.DB) error

	once        sync.Once
	initErr     error
	adminDB     *gorm.DB
	db          *gorm.DB
	schema      string
	truncateSQL string
}

// NewSuite creates a new lazy PostgreSQL test suite using the given schema prefix
// and one-time schema initialization callback.
func NewSuite(prefix string, initSchema func(*gorm.DB) error) *Suite {
	return &Suite{
		prefix:     prefix,
		initSchema: initSchema,
	}
}

// ResolveDSN returns the PostgreSQL DSN for tests from TEST_DB_DSN, local config, or the default localhost database.
func ResolveDSN() string {
	return resolveDSN()
}

func resolveDSN() string {
	if dsn := strings.TrimSpace(os.Getenv("TEST_DB_DSN")); dsn != "" {
		return dsn
	}
	if dsn := dsnFromConfig(); dsn != "" {
		return dsn
	}
	return "postgres://localhost:5432/portfolio_test?sslmode=disable"
}

func dsnFromConfig() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		for _, rel := range []string{
			filepath.Join("config", "config.yaml"),
			filepath.Join("tmp", "config", "config.yaml"),
		} {
			cfgPath := filepath.Join(dir, rel)
			if info, err := os.Stat(cfgPath); err == nil && !info.IsDir() {
				v := viper.New()
				v.SetConfigFile(cfgPath)
				v.SetConfigType("yaml")
				if err := v.ReadInConfig(); err != nil {
					continue
				}
				rawDSN := strings.TrimSpace(v.GetString("database.dsn"))
				if rawDSN == "" {
					continue
				}
				u, err := url.Parse(rawDSN)
				if err != nil || u.Scheme == "" || u.Host == "" {
					continue
				}
				u.Path = "/portfolio_test"
				u.RawPath = ""
				return u.String()
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func (s *Suite) init() {
	dsn := resolveDSN()

	logLevel := logger.Silent
	if os.Getenv("TEST_DB_LOG") == "1" {
		logLevel = logger.Warn
	}
	gormCfg := &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	}

	adminDB, err := gorm.Open(postgres.Open(dsn), gormCfg)
	if err != nil {
		s.initErr = err
		return
	}
	adminSQLDB, err := adminDB.DB()
	if err != nil {
		s.initErr = err
		return
	}
	adminSQLDB.SetMaxOpenConns(2)

	schema := "test_" + s.prefix + "_" + uuid.New().String()
	if err := adminDB.Exec(fmt.Sprintf(`CREATE SCHEMA %q`, schema)).Error; err != nil {
		adminSQLDB.Close() //nolint:errcheck // best effort after init failure
		s.initErr = err
		return
	}

	testURL, err := url.Parse(dsn)
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after init failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after init failure
		s.initErr = err
		return
	}
	query := testURL.Query()
	query.Set("search_path", schema)
	testURL.RawQuery = query.Encode()

	db, err := gorm.Open(postgres.Open(testURL.String()), gormCfg)
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after init failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after init failure
		s.initErr = err
		return
	}
	sqlDB, err := db.DB()
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort after init failure
		adminSQLDB.Close()                                          //nolint:errcheck // best effort after init failure
		s.initErr = err
		return
	}
	sqlDB.SetMaxOpenConns(32)
	sqlDB.SetMaxIdleConns(8)

	s.adminDB = adminDB
	s.db = db
	s.schema = schema

	if s.initSchema != nil {
		if err := s.initSchema(db); err != nil {
			s.initErr = err
			return
		}
	}

	var tables []string
	if err := db.Raw(
		`SELECT tablename FROM pg_tables WHERE schemaname = ? AND tablename != 'schema_migrations' ORDER BY tablename`,
		schema,
	).Scan(&tables).Error; err != nil {
		s.initErr = err
		return
	}
	if len(tables) > 0 {
		quoted := make([]string, len(tables))
		for i, tbl := range tables {
			quoted[i] = fmt.Sprintf(`%q`, tbl)
		}
		s.truncateSQL = "TRUNCATE TABLE " + strings.Join(quoted, ", ") + " RESTART IDENTITY CASCADE"
	}
}

// DB initializes the package schema on first use, truncates all tables, and returns
// the shared pooled *gorm.DB handle.
func (s *Suite) DB(t *testing.T) *gorm.DB {
	t.Helper()
	s.once.Do(s.init)
	if s.initErr != nil {
		t.Fatal(s.initErr)
	}
	if s.truncateSQL != "" {
		if err := s.db.Exec(s.truncateSQL).Error; err != nil {
			t.Fatal(err)
		}
	}
	return s.db
}

// Close drops the temporary schema and closes underlying database pools.
// It is a safe no-op if DB was never called.
func (s *Suite) Close() {
	if s.schema == "" {
		return
	}
	if s.db != nil {
		if sqlDB, err := s.db.DB(); err == nil {
			sqlDB.Close() //nolint:errcheck // test cleanup
		}
	}
	if s.adminDB != nil {
		s.adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, s.schema)) //nolint:errcheck // test cleanup
		if adminSQLDB, err := s.adminDB.DB(); err == nil {
			adminSQLDB.Close() //nolint:errcheck // test cleanup
		}
	}
	s.schema = ""
}
