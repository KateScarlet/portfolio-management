package db

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var baseDir string

func BaseDir() string {
	if baseDir != "" {
		return baseDir
	}
	execPath, err := os.Executable()
	if err != nil {
		panic("failed to get executable path: " + err.Error())
	}
	return filepath.Dir(execPath)
}

// SetBaseDir overrides the base directory (for testing)
func SetBaseDir(dir string) {
	baseDir = dir
}

func ConfigDir() string {
	return filepath.Join(BaseDir(), "config")
}

func ConfigFile() string {
	return filepath.Join(BaseDir(), "config", "config.yaml")
}

type OIDCConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	Issuer       string `mapstructure:"issuer"`
	ClientID     string `mapstructure:"clientID"`
	ClientSecret string `mapstructure:"clientSecret"` //nolint:gosec // Config field, not exposed
	RedirectURL  string `mapstructure:"redirectURL"`
}

type WebAuthnConfig struct {
	Enabled   bool     `mapstructure:"enabled"`
	RPID      string   `mapstructure:"rpid"`
	RPOrigins []string `mapstructure:"rpOrigins"`
}

type Config struct {
	mu            sync.RWMutex
	JWTSecret     string `mapstructure:"jwtSecret"`     //nolint:gosec // Config field, not exposed
	EncryptionKey string `mapstructure:"encryptionKey"` //nolint:gosec // Config field, not exposed
	CookieSecure  bool   `mapstructure:"cookieSecure"`
	Database      struct {
		Type string `mapstructure:"type"`
		DSN  string `mapstructure:"dsn"`
	} `mapstructure:"database"`
	OIDC     OIDCConfig     `mapstructure:"oidc"`
	WebAuthn WebAuthnConfig `mapstructure:"webauthn"`
}

func (c *Config) IsCookieSecure() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.CookieSecure
}

func (c *Config) GetOIDC() OIDCConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.OIDC
}

func (c *Config) GetWebAuthn() WebAuthnConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := c.WebAuthn
	if out.RPOrigins != nil {
		out.RPOrigins = slices.Clone(out.RPOrigins)
	}
	return out
}

func (c *Config) snapshotLocked() configSnapshot {
	snap := configSnapshot{
		JWTSecret:     c.JWTSecret,
		EncryptionKey: c.EncryptionKey,
		CookieSecure:  c.CookieSecure,
		DatabaseType:  c.Database.Type,
		DatabaseDSN:   c.Database.DSN,
		OIDC:          c.OIDC,
		WebAuthn:      c.WebAuthn,
	}
	if snap.WebAuthn.RPOrigins != nil {
		snap.WebAuthn.RPOrigins = slices.Clone(snap.WebAuthn.RPOrigins)
	}
	return snap
}

func (c *Config) UpdateOIDC(fn func(*OIDCConfig)) (OIDCConfig, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap := c.snapshotLocked()
	fn(&snap.OIDC)
	if err := writeConfigSnapshot(snap); err != nil {
		return OIDCConfig{}, err
	}
	c.OIDC = snap.OIDC
	return c.OIDC, nil
}

func (c *Config) UpdateWebAuthn(fn func(*WebAuthnConfig)) (WebAuthnConfig, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap := c.snapshotLocked()
	fn(&snap.WebAuthn)
	if snap.WebAuthn.RPOrigins != nil {
		snap.WebAuthn.RPOrigins = slices.Clone(snap.WebAuthn.RPOrigins)
	}
	if err := writeConfigSnapshot(snap); err != nil {
		return WebAuthnConfig{}, err
	}
	c.WebAuthn = snap.WebAuthn
	out := c.WebAuthn
	if out.RPOrigins != nil {
		out.RPOrigins = slices.Clone(out.RPOrigins)
	}
	return out, nil
}

type configSnapshot struct {
	JWTSecret     string
	EncryptionKey string
	CookieSecure  bool
	DatabaseType  string
	DatabaseDSN   string
	OIDC          OIDCConfig
	WebAuthn      WebAuthnConfig
}

func LoadConfig() *Config {
	v := viper.GetViper()

	v.SetConfigFile(ConfigFile())
	v.SetConfigType("yaml")

	v.SetDefault("database.type", "postgres")
	v.SetDefault("database.dsn", "postgres://localhost:5432/portfolio?sslmode=disable")

	if err := v.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); !ok {
			if os.IsNotExist(err) {
				return &Config{}
			}
			panic("failed to read config: " + err.Error())
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		panic("failed to unmarshal config: " + err.Error())
	}

	needsSave := false
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = GenerateJWTSecret()
		needsSave = true
	}
	if cfg.EncryptionKey == "" {
		cfg.EncryptionKey = GenerateJWTSecret()
		needsSave = true
	}
	if needsSave {
		if err := SaveConfig(&cfg); err != nil {
			panic("failed to save config: " + err.Error())
		}
	}

	return &cfg
}

// GenerateJWTSecret generates a cryptographically random 32-byte hex-encoded secret.
func GenerateJWTSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("failed to generate JWT secret: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func Init(cfg *Config) (*gorm.DB, error) {
	if cfg == nil {
		cfg = &Config{}
	}

	dbType := cfg.Database.Type
	if dbType == "" {
		dbType = "postgres"
	}
	dsn := cfg.Database.DSN
	if dsn == "" {
		dsn = "postgres://localhost:5432/portfolio?sslmode=disable"
	}

	if dbType != "postgres" {
		return nil, fmt.Errorf("unsupported database type: %s (only postgres is supported)", dbType)
	}

	return initPostgres(dsn)
}

func initPostgres(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(30)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	if err := Migrate(db); err != nil {
		return nil, err
	}

	return db, nil
}

func IsSetupMode() bool {
	_, err := os.Stat(ConfigFile())
	return os.IsNotExist(err)
}

// SaveConfig writes the configuration to config file
func SaveConfig(cfg *Config) error {
	cfg.mu.RLock()
	snap := cfg.snapshotLocked()
	cfg.mu.RUnlock()
	return writeConfigSnapshot(snap)
}

func writeConfigSnapshot(snap configSnapshot) error {
	if err := os.MkdirAll(ConfigDir(), 0o750); err != nil {
		return err
	}

	v := viper.New()
	v.Set("jwtSecret", snap.JWTSecret)
	v.Set("encryptionKey", snap.EncryptionKey)
	v.Set("cookieSecure", snap.CookieSecure)
	v.Set("database.type", snap.DatabaseType)
	v.Set("database.dsn", snap.DatabaseDSN)
	v.Set("oidc.enabled", snap.OIDC.Enabled)
	v.Set("oidc.issuer", snap.OIDC.Issuer)
	v.Set("oidc.clientID", snap.OIDC.ClientID)
	v.Set("oidc.clientSecret", snap.OIDC.ClientSecret)
	v.Set("oidc.redirectURL", snap.OIDC.RedirectURL)
	v.Set("webauthn.enabled", snap.WebAuthn.Enabled)
	v.Set("webauthn.rpid", snap.WebAuthn.RPID)
	v.Set("webauthn.rpOrigins", snap.WebAuthn.RPOrigins)
	v.SetConfigFile(ConfigFile())
	v.SetConfigType("yaml")
	return v.WriteConfig()
}
