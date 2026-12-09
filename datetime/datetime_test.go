package datetime_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func mustCompile(t *testing.T, tag, pattern string) *datetime.Formatter {
	t.Helper()
	f, err := datetime.Compile(locale.MustParse(tag), pattern)
	if err != nil {
		t.Fatalf("Compile(%q, %q): %v", tag, pattern, err)
	}
	return f
}

func TestStandardStyles(t *testing.T) {
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	cases := []struct {
		tag   string
		style datetime.Style
		want  string
	}{
		{"en-US", datetime.Full, "Wednesday, December 9, 2026"},
		{"en-US", datetime.Short, "12/9/26"},
		{"en-GB", datetime.Full, "Wednesday, 9 December 2026"},
		{"vi-VN", datetime.Full, "Thứ Tư, 9 tháng 12, 2026"},
		{"de-DE", datetime.Medium, "09.12.2026"},
		{"ja-JP", datetime.Full, "2026年12月9日水曜日"},
	}
	for _, c := range cases {
		got, err := datetime.FormatDate(locale.MustParse(c.tag), c.style, tm)
		if err != nil {
			t.Errorf("FormatDate(%s): %v", c.tag, err)
			continue
		}
		if got != c.want {
			t.Errorf("FormatDate(%s, %d) = %q, want %q", c.tag, c.style, got, c.want)
		}
	}
}

func TestPatternFields(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		tag, pattern string
		tm           time.Time
		want         string
	}{
		{"en-US", "yyyy-MM-dd", time.Date(2026, 1, 5, 0, 0, 0, 0, utc), "2026-01-05"},
		{"en-US", "yy", time.Date(2026, 1, 5, 0, 0, 0, 0, utc), "26"},
		// The Gregorian calendar is hybrid: instants
		// before 1582-10-15 carry Julian fields, so the
		// proleptic 999-01-05 instant is 998-12-31.
		{"en-US", "y", time.Date(999, 1, 5, 0, 0, 0, 0, utc), "998"},
		{"en-US", "yyyy", time.Date(999, 1, 5, 0, 0, 0, 0, utc), "0998"},
		{"en-US", "G y", time.Date(0, 3, 15, 0, 0, 0, 0, utc), "BC 1"},
		{"en-US", "GGGG y", time.Date(-43, 3, 15, 0, 0, 0, 0, utc), "Before Christ 44"},
		{"en-US", "D", time.Date(2024, 12, 31, 0, 0, 0, 0, utc), "366"},
		{"en-US", "DDD", time.Date(2026, 1, 5, 0, 0, 0, 0, utc), "005"},
		{"en-US", "h a", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), "12 AM"},
		{"en-US", "h a", time.Date(2026, 1, 1, 12, 0, 0, 0, utc), "12 PM"},
		{"en-US", "K", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), "0"},
		{"en-US", "k", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), "24"},
		{"en-US", "HH:mm:ss.SSS", time.Date(2026, 1, 1, 1, 2, 3, 456000000, utc), "01:02:03.456"},
		{"en-US", "S", time.Date(2026, 1, 1, 0, 0, 0, 999000000, utc), "9"},
		{"en-US", "MMMM", time.Date(2026, 9, 1, 0, 0, 0, 0, utc), "September"},
		{"en-US", "LLLL", time.Date(2026, 9, 1, 0, 0, 0, 0, utc), "September"},
		{"ru-RU", "d MMMM", time.Date(2026, 9, 1, 0, 0, 0, 0, utc), "1 сентября"},
		{"ru-RU", "LLLL", time.Date(2026, 9, 1, 0, 0, 0, 0, utc), "сентябрь"},
		{"en-US", "EEEE", time.Date(2026, 12, 9, 0, 0, 0, 0, utc), "Wednesday"},
		{"en-US", "EEEEE", time.Date(2026, 12, 9, 0, 0, 0, 0, utc), "W"},
		{"en-US", "EEEEEE", time.Date(2026, 12, 9, 0, 0, 0, 0, utc), "We"},
		// Week year: ISO rules (de-DE) put 2021-01-01 in
		// week-year 2020; US rules (minDays=1) put it in 2021,
		// and 2019-12-29 already belongs to US week-year 2020.
		{"en-US", "Y", time.Date(2021, 1, 1, 0, 0, 0, 0, utc), "2021"},
		{"de-DE", "Y", time.Date(2021, 1, 1, 0, 0, 0, 0, utc), "2020"},
		{"en-US", "Y", time.Date(2019, 12, 29, 0, 0, 0, 0, utc), "2020"},
		// Local weekday: Sunday 2026-12-13 is day 1 in the US, day 7 in Germany.
		{"en-US", "e", time.Date(2026, 12, 13, 0, 0, 0, 0, utc), "1"},
		{"de-DE", "e", time.Date(2026, 12, 13, 0, 0, 0, 0, utc), "7"},
		{"en-US", "c", time.Date(2026, 12, 14, 0, 0, 0, 0, utc), "2"},
		// Quoted literals.
		{"en-US", "yyyy 'year'", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), "2026 year"},
		{"en-US", "h 'o''clock'", time.Date(2026, 1, 1, 5, 0, 0, 0, utc), "5 o'clock"},
		// Non-ASCII literals pass through.
		{"ja-JP", "y年M月d日", time.Date(2026, 12, 9, 0, 0, 0, 0, utc), "2026年12月9日"},
		// Flexible day periods.
		{"en-US", "B", time.Date(2026, 1, 15, 0, 0, 0, 0, utc), "in the morning"},
		{"en-US", "B", time.Date(2026, 1, 15, 12, 30, 0, 0, utc), "noon"},
		{"en-US", "B", time.Date(2026, 1, 15, 21, 0, 0, 0, utc), "at night"},
		{"zh-TW", "B", time.Date(2026, 1, 15, 0, 0, 0, 0, utc), "凌晨"},
		{"zh-TW", "B", time.Date(2026, 1, 15, 12, 0, 0, 0, utc), "中午"},
		{"vi-VN", "B", time.Date(2026, 1, 15, 21, 0, 0, 0, utc), "đêm"},
		// Locale digits.
		{"ar-EG", "d/M/y", time.Date(2026, 12, 9, 0, 0, 0, 0, utc), "٩/١٢/٢٠٢٦"},
	}
	for _, c := range cases {
		f := mustCompile(t, c.tag, c.pattern)
		if got := f.Format(c.tm); got != c.want {
			t.Errorf("%s %q @ %v = %q, want %q", c.tag, c.pattern, c.tm, got, c.want)
		}
	}
}

func TestExtendedFields(t *testing.T) {
	utc := time.UTC
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, utc) // Wednesday
	cases := []struct {
		tag, pattern string
		tm           time.Time
		want         string
	}{
		{"en-US", "Q", tm, "4"},
		{"en-US", "QQ", tm, "04"},
		{"en-US", "q", tm, "4"},
		{"en-US", "F", tm, "2"},
		{"en-US", "A", tm, "54245000"},
		{"en-US", "g", tm, "2461384"},
		{"en-US", "w", tm, "50"},
		{"de-DE", "w", tm, "50"},
		{"en-US", "W", tm, "2"},
		{"en-US", "u", time.Date(0, 3, 15, 0, 0, 0, 0, utc), "0"},
		{"en-US", "u", time.Date(-43, 3, 15, 0, 0, 0, 0, utc), "-43"},
		{"en-US", "r", tm, "2026"},
		{"en-US", "b", time.Date(2026, 1, 15, 12, 30, 0, 0, utc), "noon"},
	}
	for _, c := range cases {
		f := mustCompile(t, c.tag, c.pattern)
		if got := f.Format(c.tm); got != c.want {
			t.Errorf("%s %q @ %v = %q, want %q", c.tag, c.pattern, c.tm, got, c.want)
		}
	}
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	zoneCases := []struct{ pattern, want string }{
		{"O", "GMT-8"},
		{"OOOO", "GMT-08:00"},
		{"v", "PT"},
		{"vvvv", "Pacific Time"},
		{"V", "uslax"},
		{"VV", "America/Los_Angeles"},
		{"VVV", "Los Angeles"},
		{"VVVV", "Los Angeles Time"},
		{"VVVVV", "null"},
	}
	for _, c := range zoneCases {
		f := mustCompile(t, "en-US", c.pattern)
		if got := f.Format(time.Date(2026, 1, 15, 12, 0, 0, 0, la)); got != c.want {
			t.Errorf("%q = %q, want %q", c.pattern, got, c.want)
		}
	}
}

func TestZoneFields(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	ktm, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		pattern string
		tm      time.Time
		want    string
	}{
		{"z", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "PST"},
		{"z", time.Date(2026, 7, 15, 12, 0, 0, 0, la), "PDT"},
		{"zzzz", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "Pacific Standard Time"},
		{"zzzz", time.Date(2026, 7, 15, 12, 0, 0, 0, la), "Pacific Daylight Time"},
		{"z", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "UTC"},
		{"zzzz", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "Coordinated Universal Time"},
		{"Z", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "-0800"},
		{"ZZZZ", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "GMT-08:00"},
		{"ZZZZ", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "GMT+00:00"},
		{"ZZZZZ", time.Date(2026, 1, 15, 12, 0, 0, 0, ktm), "+05:45"},
		{"ZZZZZ", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "Z"},
		{"X", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "Z"},
		{"X", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "-08"},
		{"X", time.Date(2026, 1, 15, 12, 0, 0, 0, ktm), "+0545"},
		{"XX", time.Date(2026, 1, 15, 12, 0, 0, 0, la), "-0800"},
		{"XXX", time.Date(2026, 1, 15, 12, 0, 0, 0, ktm), "+05:45"},
		{"x", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "+00"},
		{"xxx", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "+00:00"},
	}
	for _, c := range cases {
		f := mustCompile(t, "en-US", c.pattern)
		if got := f.Format(c.tm); got != c.want {
			t.Errorf("%q @ %v = %q, want %q", c.pattern, c.tm, got, c.want)
		}
	}
}

func TestPatternErrors(t *testing.T) {
	loc := locale.MustParse("en-US")
	bad := []string{
		"yyyy 'unterminated",
		"'",
		"yyyy-MM-dd'T'HH:mm:ss.SSSXXX'extra",
	}
	for _, p := range bad {
		_, err := datetime.Compile(loc, p)
		if !errors.Is(err, datetime.ErrInvalidPattern) {
			t.Errorf("Compile(%q): err = %v, want ErrInvalidPattern", p, err)
		}
		var pe *datetime.PatternError
		if !errors.As(err, &pe) {
			t.Errorf("Compile(%q): err type %T, want *PatternError", p, err)
		}
	}
	if _, err := datetime.Compile(locale.Locale{}, "yyyy"); err == nil {
		t.Error("Compile with zero Locale: want error")
	}
	if _, err := datetime.FormatDate(loc, datetime.Style(9), time.Now()); err == nil {
		t.Error("FormatDate with invalid style: want error")
	}
	if _, err := datetime.FormatDate(locale.Locale{}, datetime.Full, time.Now()); err == nil {
		t.Error("FormatDate with zero Locale: want error")
	}
}

func TestHostilePatterns(t *testing.T) {
	loc := locale.MustParse("en-US")
	tm := time.Date(2026, 6, 15, 12, 30, 45, 123456789, time.UTC)
	patterns := []string{
		"", "'", "''", "'''", "''''", "y", "yyyyyyyyyyyyyyyyyyyy",
		"SSSSSSSSSSSSSSSSSSSS", "MMMMMMMMMM", "zzzzzzzz",
		"'yyyy'", "yyyy''MM", "\x00yyyy", "yyyy\xffMM",
		"EEEEEEEEEEEEEEEEEEEE", "XXXXXXXXXXXXXXXXXXXX",
	}
	for _, p := range patterns {
		f, err := datetime.Compile(loc, p)
		if err != nil {
			continue // errors are acceptable; panics are not
		}
		_ = f.Format(tm) // must not panic
	}
	// Extreme times must not panic.
	f := mustCompile(t, "en-US", "G yyyy-MM-dd HH:mm:ss.SSS zzzz")
	for _, tm := range []time.Time{
		time.Date(-10000, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(10000, 12, 31, 23, 59, 59, 999999999, time.UTC),
		{},
	} {
		_ = f.Format(tm)
	}
}

func FuzzCompilePattern(f *testing.F) {
	seeds := []string{
		"yyyy-MM-dd", "EEEE, MMMM d, y", "h:mm:ss a zzzz",
		"'quoted'", "''", "yyyy 'year' MM", "GGGG yyyy",
		"HH:mm:ss.SSSXXX", "e c Y D", "''''", "'", "QQQ",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	loc := locale.MustParse("en-US")
	tm := time.Date(2026, 6, 15, 12, 30, 45, 123456789, time.UTC)
	f.Fuzz(func(t *testing.T, pattern string) {
		fm, err := datetime.Compile(loc, pattern)
		if err != nil {
			return
		}
		_ = fm.Format(tm)
	})
}
