package snapshot

import (
	"fmt"
	"strconv"
	"time"
	_ "time/tzdata"
	"uuid"

	"portfolio-management/models"

	"gorm.io/gorm"
)

const (
	KeyFrequency  = "snapshotFrequency"
	KeyTime       = "snapshotTime"
	KeyWeekday    = "snapshotWeekday"
	KeyDayOfMonth = "snapshotDayOfMonth"
	KeyTimezone   = "snapshotTimezone"
	KeySyncBefore = "snapshotSyncBefore"
)

// Frequency defines how often automatic portfolio snapshots run.
type Frequency string

const (
	FrequencyOff     Frequency = "off"
	FrequencyDaily   Frequency = "daily"
	FrequencyWeekly  Frequency = "weekly"
	FrequencyMonthly Frequency = "monthly"
)

// Config holds the parsed auto-snapshot schedule settings for a portfolio.
type Config struct {
	Frequency  Frequency    `json:"frequency"`
	Time       string       `json:"time"`       // "HH:MM"
	Weekday    time.Weekday `json:"weekday"`    // 0 (Sun) - 6 (Sat)
	DayOfMonth int          `json:"dayOfMonth"` // 1 - 31 (clamped to month end)
	Timezone   string       `json:"timezone"`   // IANA timezone
	SyncBefore bool         `json:"syncBefore"`
}

// DefaultConfig returns the default disabled auto-snapshot configuration.
func DefaultConfig() Config {
	return Config{
		Frequency:  FrequencyOff,
		Time:       "21:00",
		Weekday:    time.Friday,
		DayOfMonth: 31,
		Timezone:   "Asia/Shanghai",
		SyncBefore: true,
	}
}

// IsSnapshotSettingKey reports whether key controls automatic snapshot scheduling.
func IsSnapshotSettingKey(key string) bool {
	switch key {
	case KeyFrequency, KeyTime, KeyWeekday, KeyDayOfMonth, KeyTimezone, KeySyncBefore:
		return true
	default:
		return false
	}
}

func parseTimeOfDay(value string) (int, int, error) {
	if len(value) != 5 || value[2] != ':' {
		return 0, 0, fmt.Errorf("snapshotTime 格式必须为 HH:MM")
	}
	hour, err := strconv.Atoi(value[:2])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, fmt.Errorf("snapshotTime 小时必须在 00 到 23 之间")
	}
	minute, err := strconv.Atoi(value[3:])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("snapshotTime 分钟必须在 00 到 59 之间")
	}
	return hour, minute, nil
}

// ValidateSetting validates a single snapshot setting key-value pair.
func ValidateSetting(key, value string) error {
	switch key {
	case KeyFrequency:
		switch Frequency(value) {
		case FrequencyOff, FrequencyDaily, FrequencyWeekly, FrequencyMonthly:
			return nil
		default:
			return fmt.Errorf("snapshotFrequency 必须为 off、daily、weekly 或 monthly")
		}
	case KeyTime:
		_, _, err := parseTimeOfDay(value)
		return err
	case KeyWeekday:
		day, err := strconv.Atoi(value)
		if err != nil || day < 0 || day > 6 {
			return fmt.Errorf("snapshotWeekday 必须在 0 到 6 之间")
		}
		return nil
	case KeyDayOfMonth:
		day, err := strconv.Atoi(value)
		if err != nil || day < 1 || day > 31 {
			return fmt.Errorf("snapshotDayOfMonth 必须在 1 到 31 之间")
		}
		return nil
	case KeyTimezone:
		if value == "" || value == "Local" {
			return fmt.Errorf("snapshotTimezone 必须为有效的 IANA 时区")
		}
		if _, err := time.LoadLocation(value); err != nil {
			return fmt.Errorf("snapshotTimezone 不是有效的 IANA 时区: %w", err)
		}
		return nil
	case KeySyncBefore:
		if value != "true" && value != "false" {
			return fmt.Errorf("snapshotSyncBefore 必须为 true 或 false")
		}
		return nil
	default:
		return nil
	}
}

// ParseConfig builds a Config from raw portfolio settings, falling back field-by-field to defaults.
func ParseConfig(settings map[string]string) Config {
	cfg := DefaultConfig()
	if settings == nil {
		return cfg
	}

	if v, ok := settings[KeyFrequency]; ok && ValidateSetting(KeyFrequency, v) == nil {
		cfg.Frequency = Frequency(v)
	}
	if v, ok := settings[KeyTime]; ok && ValidateSetting(KeyTime, v) == nil {
		cfg.Time = v
	}
	if v, ok := settings[KeyWeekday]; ok && ValidateSetting(KeyWeekday, v) == nil {
		if day, err := strconv.Atoi(v); err == nil {
			cfg.Weekday = time.Weekday(day)
		}
	}
	if v, ok := settings[KeyDayOfMonth]; ok && ValidateSetting(KeyDayOfMonth, v) == nil {
		if day, err := strconv.Atoi(v); err == nil {
			cfg.DayOfMonth = day
		}
	}
	if v, ok := settings[KeyTimezone]; ok && ValidateSetting(KeyTimezone, v) == nil {
		cfg.Timezone = v
	}
	if v, ok := settings[KeySyncBefore]; ok && ValidateSetting(KeySyncBefore, v) == nil {
		cfg.SyncBefore = v == "true"
	}

	return cfg
}

// LoadPortfolioConfig reads a portfolio's auto-snapshot configuration and display currency from settings.
func LoadPortfolioConfig(db *gorm.DB, portfolioID uuid.UUID) (Config, string, error) {
	var rows []models.Setting
	if err := db.Where("portfolio_id = ?", portfolioID).Find(&rows).Error; err != nil {
		return DefaultConfig(), "CNY", err
	}
	settings := make(map[string]string, len(rows))
	for _, r := range rows {
		settings[r.Key] = r.Value
	}
	currency := settings["displayCurrency"]
	if currency == "" {
		currency = "CNY"
	}
	return ParseConfig(settings), currency, nil
}

func loadLocation(tz string) *time.Location {
	if tz != "" && tz != "Local" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.UTC
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// NextRun calculates the next scheduled execution time strictly after now in cfg.Timezone.
// Returns (zero, false) when scheduling is disabled.
func NextRun(cfg Config, now time.Time) (time.Time, bool) {
	if cfg.Frequency == FrequencyOff || cfg.Frequency == "" {
		return time.Time{}, false
	}

	loc := loadLocation(cfg.Timezone)
	hour, minute, err := parseTimeOfDay(cfg.Time)
	if err != nil {
		hour, minute = 21, 0
	}

	localNow := now.In(loc)
	year, month, day := localNow.Date()

	switch cfg.Frequency {
	case FrequencyDaily:
		candidate := time.Date(year, month, day, hour, minute, 0, 0, loc)
		for !candidate.After(localNow) {
			day++
			candidate = time.Date(year, month, day, hour, minute, 0, 0, loc)
		}
		return candidate, true

	case FrequencyWeekly:
		targetWeekday := cfg.Weekday
		if targetWeekday < time.Sunday || targetWeekday > time.Saturday {
			targetWeekday = time.Friday
		}
		daysAhead := (int(targetWeekday) - int(localNow.Weekday()) + 7) % 7
		candidate := time.Date(year, month, day+daysAhead, hour, minute, 0, 0, loc)
		if !candidate.After(localNow) {
			candidate = time.Date(year, month, day+daysAhead+7, hour, minute, 0, 0, loc)
		}
		return candidate, true

	case FrequencyMonthly:
		targetDay := cfg.DayOfMonth
		if targetDay < 1 || targetDay > 31 {
			targetDay = 31
		}
		dom := min(targetDay, daysInMonth(year, month))
		candidate := time.Date(year, month, dom, hour, minute, 0, 0, loc)
		if !candidate.After(localNow) {
			nextMonth := month + 1
			nextYear := year
			if nextMonth > time.December {
				nextMonth = time.January
				nextYear++
			}
			dom = min(targetDay, daysInMonth(nextYear, nextMonth))
			candidate = time.Date(nextYear, nextMonth, dom, hour, minute, 0, 0, loc)
		}
		return candidate, true

	default:
		return time.Time{}, false
	}
}
