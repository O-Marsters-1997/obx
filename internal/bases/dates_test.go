package bases_test

import (
	"testing"
	"time"

	"github.com/O-Marsters-1997/obx/internal/bases"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func date(t *testing.T, text string) bases.Date {
	t.Helper()
	d := bases.ParseDate(text)
	if d == nil {
		t.Fatalf("ParseDate(%q) = nil", text)
	}
	return *d
}

func duration(t *testing.T, text string) bases.Duration {
	t.Helper()
	d := bases.ParseDuration(text)
	if d == nil {
		t.Fatalf("ParseDuration(%q) = nil", text)
	}
	return *d
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	minus7 := time.FixedZone("", -7*60*60)
	tests := []struct {
		input   string
		want    time.Time
		hasTime bool
	}{
		{"2025-12-31", time.Date(2025, 12, 31, 0, 0, 0, 0, time.Local), false},
		{"2025-12-31T23:59", time.Date(2025, 12, 31, 23, 59, 0, 0, time.Local), true},
		{"2025-12-31T23:59:59", time.Date(2025, 12, 31, 23, 59, 59, 0, time.Local), true},
		{"2025-12-31T23:59:59Z", time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), true},
		{"2025-12-31T23:59:59Z-07", time.Date(2025, 12, 31, 23, 59, 59, 0, minus7), true},
		{"2025-12-31T23:59:59-07:00", time.Date(2025, 12, 31, 23, 59, 59, 0, minus7), true},
		{"2025-12-31T23:59-0700", time.Date(2025, 12, 31, 23, 59, 0, 0, minus7), true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got := date(t, tt.input)
			if !got.Time.Equal(tt.want) || got.HasTime != tt.hasTime {
				t.Errorf("ParseDate(%q) = %v, %v, want %v, %v", tt.input, got.Time, got.HasTime, tt.want, tt.hasTime)
			}
		})
	}
	for _, input := range []string{"", "tomorrow", "2025-13-01", "2025-02-30", "2025-12-31T25:00", "31/12/2025"} {
		t.Run("rejects "+input, func(t *testing.T) {
			t.Parallel()
			if got := bases.ParseDate(input); got != nil {
				t.Errorf("ParseDate(%q) = %v, want nil", input, got)
			}
		})
	}
}

func TestDate(t *testing.T) {
	t.Parallel()

	t.Run("prints with and without a time", func(t *testing.T) {
		t.Parallel()
		d := date(t, "2025-12-31T23:59")
		if got := d.ToString(); got != "2025-12-31T23:59:00" {
			t.Errorf("ToString() = %q, want 2025-12-31T23:59:00", got)
		}
		if got := d.DateOnly().ToString(); got != "2025-12-31" {
			t.Errorf("DateOnly().ToString() = %q, want 2025-12-31", got)
		}
		if !d.IsTruthy() {
			t.Error("IsTruthy() = false, want true")
		}
	})
	t.Run("compares", func(t *testing.T) {
		t.Parallel()
		d := date(t, "2025-12-31")
		relative := bases.RelativeDate{Date: d}
		midnight := date(t, "2025-12-31T00:00")
		tests := []struct {
			name         string
			a, b         obsidian.Value
			equal, loose bool
		}{
			{"same day", d, date(t, "2025-12-31"), true, true},
			{"with a time", d, midnight, false, true},
			{"relative", d, relative, false, true},
			{"relative pair", relative, relative, true, true},
			{"relative and string", relative, str("2025-12-31"), false, true},
			{"string", d, str("2025-12-31"), false, true},
			{"string on the left", str("2025-12-31T00:00"), d, false, true},
			{"other text", d, str("soon"), false, false},
			{"number", d, num(1), false, false},
			{"link", d, bases.Link{String: str("2025-12-31")}, false, true},
			{"parsed pointer", d, bases.ParseDate("2025-12-31"), true, true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				if got := tt.a.Equals(tt.b); got != tt.equal {
					t.Errorf("Equals(%v) = %v, want %v", tt.b, got, tt.equal)
				}
				for _, pair := range [][2]obsidian.Value{{tt.a, tt.b}, {tt.b, tt.a}} {
					if got := pair[0].LooseEquals(pair[1]); got != tt.loose {
						t.Errorf("%v.LooseEquals(%v) = %v, want %v", pair[0], pair[1], got, tt.loose)
					}
				}
			})
		}
	})
	t.Run("describes itself relative to now", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			ago  time.Duration
			want string
		}{
			{0, "a few seconds ago"},
			{time.Minute, "a minute ago"},
			{10 * time.Minute, "10 minutes ago"},
			{time.Hour, "an hour ago"},
			{3 * time.Hour, "3 hours ago"},
			{24 * time.Hour, "a day ago"},
			{72 * time.Hour, "3 days ago"},
			{-72*time.Hour - time.Minute, "in 3 days"},
			{30 * 24 * time.Hour, "a month ago"},
			{90 * 24 * time.Hour, "3 months ago"},
			{400 * 24 * time.Hour, "a year ago"},
			{1100 * 24 * time.Hour, "3 years ago"},
		}
		for _, tt := range tests {
			t.Run(tt.want, func(t *testing.T) {
				t.Parallel()
				d := bases.Date{Time: time.Now().Add(-tt.ago), HasTime: true}
				if got := d.Relative(); got != tt.want {
					t.Errorf("Relative() after %v = %q, want %q", tt.ago, got, tt.want)
				}
				if got := (bases.RelativeDate{Date: d}).ToString(); got != tt.want {
					t.Errorf("RelativeDate.ToString() after %v = %q, want %q", tt.ago, got, tt.want)
				}
			})
		}
	})
}

func TestParseDuration(t *testing.T) {
	t.Parallel()
	const hour = 3_600_000
	tests := []struct {
		input, text  string
		milliseconds float64
	}{
		{"P1Y2M3D", "P1Y2M3D", (365 + 60 + 3) * 24 * hour},
		{"P2W", "P14D", 14 * 24 * hour},
		{"PT1H30M", "PT1H30M", 1.5 * hour},
		{"PT90M", "PT1H30M", 1.5 * hour},
		{"PT0.5S", "PT0.5S", 500},
		{"P1DT2H", "P1DT2H", 26 * hour},
		{"-P1DT1S", "-P1DT1S", -24*hour - 1000},
		{"+P1D", "P1D", 24 * hour},
		{"PT0S", "PT0S", 0},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got := duration(t, tt.input)
			if got.ToString() != tt.text || got.GetMilliseconds() != tt.milliseconds {
				t.Errorf("ParseDuration(%q) = %q, %v ms, want %q, %v ms",
					tt.input, got.ToString(), got.GetMilliseconds(), tt.text, tt.milliseconds)
			}
			if got.IsTruthy() != (tt.milliseconds != 0) {
				t.Errorf("IsTruthy() = %v, want %v", got.IsTruthy(), tt.milliseconds != 0)
			}
		})
	}
	invalid := []string{"", "P", "PT", "P1DT", "1D", "1d", "PT1D", "P1.5Y", "P99999999999D", "PT99999999999H"}
	for _, input := range invalid {
		t.Run("rejects "+input, func(t *testing.T) {
			t.Parallel()
			if got := bases.ParseDuration(input); got != nil {
				t.Errorf("ParseDuration(%q) = %v, want nil", input, got.ToString())
			}
		})
	}
}

func TestDurationFromMilliseconds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		milliseconds float64
		want         string
	}{
		{"seconds", 90_000, "PT1M30S"},
		{"negative", -1000, "-PT1S"},
		{"zero", 0, "PT0S"},
		{"capped", 1e300, "PT2562047H47M16.854775807S"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := bases.DurationFromMilliseconds(tt.milliseconds).ToString(); got != tt.want {
				t.Errorf("DurationFromMilliseconds(%v) = %q, want %q", tt.milliseconds, got, tt.want)
			}
		})
	}
}

func FuzzParseDate(f *testing.F) {
	for _, seed := range []string{"2025-12-31", "2025-12-31T23:59:59Z-07", "nope"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if d := bases.ParseDate(input); d != nil && d.ToString() == "" {
			t.Errorf("ParseDate(%q).ToString() is empty", input)
		}
	})
}

func FuzzParseDuration(f *testing.F) {
	for _, seed := range []string{"P1Y2M3W4DT5H6M7.8S", "-PT0.1S", "P"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if d := bases.ParseDuration(input); d != nil && d.ToString() == "" {
			t.Errorf("ParseDuration(%q).ToString() is empty", input)
		}
	})
}

func TestDuration_AddToDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, date, duration string
		subtract             bool
		want                 string
	}{
		{"days", "2025-12-31", "P1D", false, "2026-01-01"},
		{"short month", "2025-01-31", "P1M", false, "2025-02-28"},
		{"leap day", "2024-02-29", "P1Y", false, "2025-02-28"},
		{"subtract", "2025-03-31", "P1M", true, "2025-02-28"},
		{"negative", "2025-01-01", "-P1D", false, "2024-12-31"},
		{"time turns a date into a datetime", "2025-01-01", "PT1H", false, "2025-01-01T01:00:00"},
		{"keeps the time", "2025-01-01T10:30", "P1W", false, "2025-01-08T10:30:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := duration(t, tt.duration).AddToDate(date(t, tt.date), tt.subtract)
			if got.ToString() != tt.want {
				t.Errorf("AddToDate(%s, %v) = %s, want %s", tt.date, tt.subtract, got.ToString(), tt.want)
			}
		})
	}
}

func TestDuration_Equals(t *testing.T) {
	t.Parallel()
	d := duration(t, "P1D")
	tests := []struct {
		name         string
		other        obsidian.Value
		equal, loose bool
	}{
		{"same", duration(t, "P1D"), true, true},
		{"same length in other units", duration(t, "PT24H"), false, true},
		{"string", str("PT24H"), false, true},
		{"other text", str("a day"), false, false},
		{"number", num(86_400_000), false, false},
		{"parsed pointer", bases.ParseDuration("P1D"), true, true},
		{"nil pointer", (*bases.Duration)(nil), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := d.Equals(tt.other); got != tt.equal {
				t.Errorf("Equals() = %v, want %v", got, tt.equal)
			}
			if got := d.LooseEquals(tt.other); got != tt.loose {
				t.Errorf("LooseEquals() = %v, want %v", got, tt.loose)
			}
		})
	}
}
