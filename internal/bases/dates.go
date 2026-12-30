package bases

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type (
	Date struct {
		Time    time.Time
		HasTime bool
	}
	RelativeDate struct{ Date }
	Duration     struct {
		years, months, days int
		clock               time.Duration
	}
)

const day = 24 * time.Hour

var zonedLayouts = []string{
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05Z07",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04Z07:00",
	"2006-01-02T15:04Z0700",
	"2006-01-02T15:04Z07",
	"2006-01-02T15:04",
}

func ParseDate(input string) *Date {
	if t, err := time.ParseInLocation(time.DateOnly, input, time.Local); err == nil {
		return &Date{Time: t}
	}
	offsetWithoutZ := strings.NewReplacer("Z+", "+", "Z-", "-").Replace(input)
	for _, layout := range zonedLayouts {
		if t, err := time.ParseInLocation(layout, offsetWithoutZ, time.Local); err == nil {
			return &Date{Time: t, HasTime: true}
		}
	}
	return nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func asDate(v obsidian.Value) (Date, bool) {
	switch v := plain(v).(type) {
	case Date:
		return v, true
	case RelativeDate:
		return v.Date, true
	}
	return Date{}, false
}

func (d Date) ToString() string {
	if d.HasTime {
		return d.Time.Format("2006-01-02T15:04:05")
	}
	return d.Time.Format(time.DateOnly)
}

func (d Date) IsTruthy() bool { return true }

func (d Date) DateOnly() Date { return Date{Time: dateOnly(d.Time)} }

func (d Date) Relative() string {
	elapsed := time.Since(d.Time)
	span := elapsed.Abs()
	days := span.Hours() / 24
	var text string
	switch {
	case span < 45*time.Second:
		text = "a few seconds"
	case span < 90*time.Second:
		text = "a minute"
	case span < 45*time.Minute:
		text = fmt.Sprintf("%.0f minutes", span.Minutes())
	case span < 90*time.Minute:
		text = "an hour"
	case span < 22*time.Hour:
		text = fmt.Sprintf("%.0f hours", span.Hours())
	case span < 36*time.Hour:
		text = "a day"
	case days < 26:
		text = fmt.Sprintf("%.0f days", days)
	case days < 46:
		text = "a month"
	case days < 320:
		text = fmt.Sprintf("%.0f months", days/30.44)
	case days < 548:
		text = "a year"
	default:
		text = fmt.Sprintf("%.0f years", days/365.25)
	}
	if elapsed < 0 {
		return "in " + text
	}
	return text + " ago"
}

func (d Date) Equals(other obsidian.Value) bool {
	o, ok := plain(other).(Date)
	return ok && d.sameAs(o)
}

func (d Date) LooseEquals(other obsidian.Value) bool { return LooseEquals(d, other) }

func (d Date) sameInstant(other obsidian.Value) bool {
	if o, ok := asDate(other); ok {
		return d.Time.Equal(o.Time)
	}
	parsed := ParseDate(other.ToString())
	return parsed != nil && d.Time.Equal(parsed.Time)
}

func (d Date) sameAs(o Date) bool { return d.HasTime == o.HasTime && d.Time.Equal(o.Time) }

func (r RelativeDate) ToString() string { return r.Relative() }

func (r RelativeDate) Equals(other obsidian.Value) bool {
	o, ok := plain(other).(RelativeDate)
	return ok && r.sameAs(o.Date)
}

var durationPattern = regexp.MustCompile(`^([-+])?P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?` +
	`(?:T(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

func ParseDuration(input string) *Duration {
	m := durationPattern.FindStringSubmatch(input)
	if m == nil || strings.HasSuffix(input, "T") || strings.Join(m[2:], "") == "" {
		return nil
	}
	var calendar [4]int
	for i, text := range m[2:6] {
		if text == "" {
			continue
		}
		n, err := strconv.ParseInt(text, 10, 32)
		if err != nil {
			return nil
		}
		calendar[i] = int(n)
	}
	var clock float64
	for i, unit := range []time.Duration{time.Hour, time.Minute, time.Second} {
		if text := m[6+i]; text != "" {
			n, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return nil
			}
			clock += n * float64(unit)
		}
	}
	days := 7*calendar[2] + calendar[3]
	if clock >= math.MaxInt64 || days > math.MaxInt32 {
		return nil
	}
	sign := 1
	if m[1] == "-" {
		sign = -1
	}
	return &Duration{
		years:  sign * calendar[0],
		months: sign * calendar[1],
		days:   sign * days,
		clock:  time.Duration(sign) * time.Duration(math.Round(clock)),
	}
}

func DurationFromMilliseconds(milliseconds float64) Duration {
	nanos := milliseconds * float64(time.Millisecond)
	switch {
	case math.IsNaN(nanos):
		return Duration{}
	case nanos >= math.MaxInt64:
		return Duration{clock: math.MaxInt64}
	case nanos <= -math.MaxInt64:
		return Duration{clock: -math.MaxInt64}
	}
	return Duration{clock: time.Duration(nanos)}
}

func (d Duration) GetMilliseconds() float64 {
	days := 365*d.years + 30*d.months + d.days
	return float64(days)*float64(day/time.Millisecond) + float64(d.clock)/float64(time.Millisecond)
}

func (d Duration) AddToDate(value Date, subtract bool) Date {
	sign := 1
	if subtract {
		sign = -1
	}
	y, m, dayOfMonth := value.Time.Date()
	hour, minute, second := value.Time.Clock()
	first := time.Date(y+sign*d.years, m+time.Month(sign*d.months), 1,
		hour, minute, second, value.Time.Nanosecond(), value.Time.Location())
	lastOfMonth := first.AddDate(0, 1, -1).Day()
	moved := first.AddDate(0, 0, min(dayOfMonth, lastOfMonth)-1+sign*d.days).Add(time.Duration(sign) * d.clock)
	return Date{Time: moved, HasTime: value.HasTime || d.clock != 0}
}

func (d Duration) ToString() string {
	if d == (Duration{}) {
		return "PT0S"
	}
	sign := 1
	var b strings.Builder
	if d.years < 0 || d.months < 0 || d.days < 0 || d.clock < 0 {
		sign = -1
		b.WriteString("-")
	}
	b.WriteString("P")
	part := func(n int, unit string) {
		if n != 0 {
			b.WriteString(strconv.Itoa(n) + unit)
		}
	}
	part(sign*d.years, "Y")
	part(sign*d.months, "M")
	part(sign*d.days, "D")
	if clock := d.clock.Abs(); clock != 0 {
		b.WriteString("T")
		part(int(clock/time.Hour), "H")
		part(int(clock%time.Hour/time.Minute), "M")
		if s := clock % time.Minute; s != 0 {
			b.WriteString(strconv.FormatFloat(s.Seconds(), 'f', -1, 64) + "S")
		}
	}
	return b.String()
}

func (d Duration) IsTruthy() bool { return d.GetMilliseconds() != 0 }

func (d Duration) Equals(other obsidian.Value) bool { return plain(other) == d }

func (d Duration) LooseEquals(other obsidian.Value) bool { return LooseEquals(d, other) }

func (d Duration) sameLength(other obsidian.Value) bool {
	o, ok := other.(Duration)
	if !ok {
		parsed := ParseDuration(other.ToString())
		if parsed == nil {
			return false
		}
		o = *parsed
	}
	return d.GetMilliseconds() == o.GetMilliseconds()
}
