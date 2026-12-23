package snapshot

import (
	"testing"
	"time"
)

func TestValidateSetting(t *testing.T) {
	valid := []struct {
		key   string
		value string
	}{
		{KeyFrequency, "off"},
		{KeyFrequency, "daily"},
		{KeyFrequency, "weekly"},
		{KeyFrequency, "monthly"},
		{KeyTime, "00:00"},
		{KeyTime, "23:59"},
		{KeyTime, "21:00"},
		{KeyWeekday, "0"},
		{KeyWeekday, "6"},
		{KeyDayOfMonth, "1"},
		{KeyDayOfMonth, "31"},
		{KeyTimezone, "Asia/Shanghai"},
		{KeyTimezone, "America/New_York"},
		{KeyTimezone, "UTC"},
		{KeySyncBefore, "true"},
		{KeySyncBefore, "false"},
		{"unrelatedKey", "anything"},
	}
	for _, tc := range valid {
		if err := ValidateSetting(tc.key, tc.value); err != nil {
			t.Errorf("expected valid (%s=%q), got error: %v", tc.key, tc.value, err)
		}
	}

	invalid := []struct {
		key   string
		value string
	}{
		{KeyFrequency, "hourly"},
		{KeyFrequency, ""},
		{KeyTime, "9:00"},
		{KeyTime, "24:00"},
		{KeyTime, "12:60"},
		{KeyTime, "ab:cd"},
		{KeyWeekday, "-1"},
		{KeyWeekday, "7"},
		{KeyWeekday, "fri"},
		{KeyDayOfMonth, "0"},
		{KeyDayOfMonth, "32"},
		{KeyDayOfMonth, "abc"},
		{KeyTimezone, ""},
		{KeyTimezone, "Local"},
		{KeyTimezone, "Mars/Olympus"},
		{KeySyncBefore, "yes"},
		{KeySyncBefore, "1"},
	}
	for _, tc := range invalid {
		if err := ValidateSetting(tc.key, tc.value); err == nil {
			t.Errorf("expected error for invalid (%s=%q), got nil", tc.key, tc.value)
		}
	}
}

func TestParseConfig_DefaultsAndFallback(t *testing.T) {
	cfg := ParseConfig(map[string]string{
		KeyFrequency:  "invalid",
		KeyTime:       "25:99",
		KeyWeekday:    "9",
		KeyDayOfMonth: "0",
		KeyTimezone:   "Invalid/Zone",
		KeySyncBefore: "maybe",
	})
	want := DefaultConfig()
	if cfg != want {
		t.Fatalf("expected defaults %+v, got %+v", want, cfg)
	}

	parsed := ParseConfig(map[string]string{
		KeyFrequency:  "weekly",
		KeyTime:       "16:30",
		KeyWeekday:    "3",
		KeyDayOfMonth: "15",
		KeyTimezone:   "Asia/Hong_Kong",
		KeySyncBefore: "false",
	})
	if parsed.Frequency != FrequencyWeekly ||
		parsed.Time != "16:30" ||
		parsed.Weekday != time.Wednesday ||
		parsed.DayOfMonth != 15 ||
		parsed.Timezone != "Asia/Hong_Kong" ||
		parsed.SyncBefore {
		t.Fatalf("unexpected parsed config: %+v", parsed)
	}
}

func TestNextRun_Off(t *testing.T) {
	cfg := DefaultConfig()
	if next, ok := NextRun(cfg, time.Now()); ok || !next.IsZero() {
		t.Fatalf("expected disabled NextRun, got (%v, %v)", next, ok)
	}
}

func TestNextRun_Daily(t *testing.T) {
	sh, _ := time.LoadLocation("Asia/Shanghai")
	cfg := Config{Frequency: FrequencyDaily, Time: "21:00", Timezone: "Asia/Shanghai"}

	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before target time",
			now:  time.Date(2026, 6, 10, 20, 59, 0, 0, sh),
			want: time.Date(2026, 6, 10, 21, 0, 0, 0, sh),
		},
		{
			name: "exactly at target time",
			now:  time.Date(2026, 6, 10, 21, 0, 0, 0, sh),
			want: time.Date(2026, 6, 11, 21, 0, 0, 0, sh),
		},
		{
			name: "after target time",
			now:  time.Date(2026, 6, 10, 21, 0, 1, 0, sh),
			want: time.Date(2026, 6, 11, 21, 0, 0, 0, sh),
		},
		{
			name: "different input timezone converted",
			now:  time.Date(2026, 6, 10, 12, 30, 0, 0, time.UTC), // 20:30 CST
			want: time.Date(2026, 6, 10, 21, 0, 0, 0, sh),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NextRun(cfg, tc.now)
			if !ok {
				t.Fatal("expected ok=true")
			}
			if !got.Equal(tc.want) {
				t.Fatalf("want %s, got %s", tc.want, got)
			}
		})
	}
}

func TestNextRun_Weekly(t *testing.T) {
	cfg := Config{Frequency: FrequencyWeekly, Time: "18:00", Weekday: time.Friday, Timezone: "UTC"}

	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "future weekday in same week",
			now:  time.Date(2026, 6, 10, 10, 0, 0, 0, time.UTC), // Wednesday
			want: time.Date(2026, 6, 12, 18, 0, 0, 0, time.UTC), // Friday
		},
		{
			name: "same weekday before time",
			now:  time.Date(2026, 6, 12, 17, 59, 0, 0, time.UTC), // Friday
			want: time.Date(2026, 6, 12, 18, 0, 0, 0, time.UTC),
		},
		{
			name: "same weekday at time advances 7 days",
			now:  time.Date(2026, 6, 12, 18, 0, 0, 0, time.UTC), // Friday
			want: time.Date(2026, 6, 19, 18, 0, 0, 0, time.UTC),
		},
		{
			name: "past weekday wraps to next week",
			now:  time.Date(2026, 6, 13, 9, 0, 0, 0, time.UTC), // Saturday
			want: time.Date(2026, 6, 19, 18, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NextRun(cfg, tc.now)
			if !ok {
				t.Fatal("expected ok=true")
			}
			if !got.Equal(tc.want) {
				t.Fatalf("want %s, got %s", tc.want, got)
			}
		})
	}
}

func TestNextRun_MonthlyClampingAndRollover(t *testing.T) {
	cfg := Config{Frequency: FrequencyMonthly, Time: "20:00", DayOfMonth: 31, Timezone: "UTC"}

	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "non-leap February clamps to 28",
			now:  time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC),
			want: time.Date(2026, 2, 28, 20, 0, 0, 0, time.UTC),
		},
		{
			name: "after non-leap Feb 28 moves to March 31",
			now:  time.Date(2026, 2, 28, 20, 0, 0, 0, time.UTC),
			want: time.Date(2026, 3, 31, 20, 0, 0, 0, time.UTC),
		},
		{
			name: "leap February clamps to 29",
			now:  time.Date(2028, 2, 15, 0, 0, 0, 0, time.UTC),
			want: time.Date(2028, 2, 29, 20, 0, 0, 0, time.UTC),
		},
		{
			name: "April clamps to 30",
			now:  time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
			want: time.Date(2026, 4, 30, 20, 0, 0, 0, time.UTC),
		},
		{
			name: "December rollover to January",
			now:  time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC),
			want: time.Date(2027, 1, 31, 20, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NextRun(cfg, tc.now)
			if !ok {
				t.Fatal("expected ok=true")
			}
			if !got.Equal(tc.want) {
				t.Fatalf("want %s, got %s", tc.want, got)
			}
		})
	}
}

func TestNextRun_DSTTransitions(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Frequency: FrequencyDaily, Time: "16:30", Timezone: "America/New_York"}

	// Spring forward: 2026-03-08 clocks jump 02:00 EST -> 03:00 EDT
	beforeSpring := time.Date(2026, 3, 7, 17, 0, 0, 0, ny) // after 16:30 EST
	nextSpring, ok := NextRun(cfg, beforeSpring)
	if !ok {
		t.Fatal("expected ok=true")
	}
	wantSpring := time.Date(2026, 3, 8, 16, 30, 0, 0, ny)
	if !nextSpring.Equal(wantSpring) {
		t.Fatalf("spring-forward: want %s, got %s", wantSpring, nextSpring)
	}
	// Elapsed time should be 22h30m (not 23h30m) due to spring-forward
	if diff := nextSpring.Sub(beforeSpring); diff != 22*time.Hour+30*time.Minute {
		t.Fatalf("spring-forward duration: want 22h30m, got %s", diff)
	}

	// Fall back: 2026-11-01 clocks fall 02:00 EDT -> 01:00 EST
	beforeFall := time.Date(2026, 10, 31, 17, 0, 0, 0, ny) // after 16:30 EDT
	nextFall, ok := NextRun(cfg, beforeFall)
	if !ok {
		t.Fatal("expected ok=true")
	}
	wantFall := time.Date(2026, 11, 1, 16, 30, 0, 0, ny)
	if !nextFall.Equal(wantFall) {
		t.Fatalf("fall-back: want %s, got %s", wantFall, nextFall)
	}
	// Elapsed time should be 24h30m due to fall-back
	if diff := nextFall.Sub(beforeFall); diff != 24*time.Hour+30*time.Minute {
		t.Fatalf("fall-back duration: want 24h30m, got %s", diff)
	}
}
