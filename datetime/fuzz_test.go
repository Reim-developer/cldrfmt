package datetime_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

// FuzzParse feeds hostile text to the parsers:
// parsing must return a time or an error, never
// panic, and the consumed length must stay within
// the input.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"2026-12-09 13:30", "Wed, 09 Dec 2026", "12/9/26",
		"2026-13-45 99:99:99", "-44", "261209", "Wed",
		"2026-12-09 13:30 EST", "2026-12-09 13:30 GMT+07:00",
		"١٢٣٤", "", " ", "abc", "2026-02-30", "24:00",
		"12:00 in the morning", "Q3 2026", "2461384",
	} {
		f.Add(s)
	}
	type fc struct {
		loc     string
		pattern string
	}
	var formatters []*datetime.Formatter
	for _, c := range []fc{
		{"en-US", "yyyy-MM-dd HH:mm:ss"},
		{"en-US", "EEEE, MMMM d, y h:mm:ss a zzzz"},
		{"en-US", "yyMMdd"},
		{"en-US", "h:mm B"},
		{"de-DE", "dd.MM.yyyy HH:mm:ss z"},
		{"ar-EG", "yyyy-MM-dd HH:mm ZZZZ"},
		{"fa-IR", "yyyy-MM-dd HH:mm z"},
		{"ja-JP", "y年M月d日 EEEE"},
		{"en-US", "yyyy-MM-dd HH:mm:ss.SSS XXX"},
		{"en-US", "Y-'W'ww-e"},
		{"th-TH", "yyyy-MM-dd HH:mm:ss"},
		{"ja-JP-u-ca-japanese", "GGGG y-MM-dd HH:mm:ss"},
		{"zh-TW-u-ca-roc", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-persian", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-islamic", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-islamic-civil", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-islamic-tbla", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-islamic-rgsa", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-islamic-umalqura", "yyyy-MM-dd HH:mm:ss"},
		{"he-IL-u-ca-hebrew", "yyyy-MMMM-dd HH:mm:ss"},
		{"zh-CN-u-ca-chinese", "yyyy-MMMM-dd HH:mm:ss"},
		{"en-US-u-ca-coptic", "yyyy-MM-dd HH:mm:ss"},
		{"am-ET-u-ca-ethiopic", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-indian", "yyyy-MM-dd HH:mm:ss"},
		{"en-US-u-ca-iso8601", "Y-'W'ww-e HH:mm:ss"},
		{"en-US-u-ca-chinese", "EEEE, MMMM d, y U"},
		{"ja-JP-u-ca-japanese", "EEEE, MMMM d, y U"},
	} {
		formatter, err := datetime.Compile(locale.MustParse(c.loc), c.pattern)
		if err != nil {
			f.Fatal(err)
		}
		formatters = append(formatters, formatter)
	}
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, formatter := range formatters {
			_, n, err := formatter.ParsePrefix(s, ny)
			if err == nil && (n < 0 || n > len(s)) {
				t.Fatalf("ParsePrefix(%q) consumed %d", s, n)
			}
			if _, err := formatter.Parse(s); err != nil {
				if _, ok := err.(*datetime.ParseError); !ok {
					t.Fatalf("Parse(%q) error type %T, want *ParseError", s, err)
				}
			}
		}
	})
}

// FuzzParseRoundTrip checks format -> parse -> format
// stability for invertible patterns.
func FuzzParseRoundTrip(f *testing.F) {
	for _, ms := range []int64{0, 1796823000000, -62135596800000, 951782400000, 4102444800000} {
		f.Add(ms)
	}
	type fc struct {
		loc     string
		pattern string
		zone    string
	}
	var cases []struct {
		f    *datetime.Formatter
		zone *time.Location
	}
	for _, c := range []fc{
		{"en-US", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"en-US", "yyyy-MM-dd HH:mm:ss.SSS", "America/New_York"},
		{"en-US", "EEEE, MMMM d, y h:mm:ss a", "UTC"},
		{"de-DE", "dd.MM.yyyy HH:mm:ss", "Europe/Paris"},
		{"en-US", "yyyy-MM-dd HH:mm:ss XXX", "Asia/Ho_Chi_Minh"},
		{"en-US", "yyyy-DDD HH:mm", "UTC"},
		{"ja-JP", "y年M月d日 HH:mm", "Asia/Tokyo"},
		{"th-TH", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"ja-JP-u-ca-japanese", "G yyyy-MM-dd HH:mm:ss", "UTC"},
		{"zh-TW-u-ca-roc", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"en-US-u-ca-persian", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"en-US-u-ca-islamic-civil", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"he-IL-u-ca-hebrew", "yyyy-MMMM-dd HH:mm:ss", "UTC"},
		{"zh-CN-u-ca-chinese", "yyyy-MMMM-dd HH:mm:ss", "UTC"},
		{"en-US-u-ca-coptic", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"am-ET-u-ca-ethiopic", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"en-US-u-ca-indian", "yyyy-MM-dd HH:mm:ss", "UTC"},
		{"en-US-u-ca-iso8601", "yyyy-MM-dd HH:mm:ss", "UTC"},
	} {
		formatter, err := datetime.Compile(locale.MustParse(c.loc), c.pattern)
		if err != nil {
			f.Fatal(err)
		}
		zone, err := time.LoadLocation(c.zone)
		if err != nil {
			f.Fatal(err)
		}
		cases = append(cases, struct {
			f    *datetime.Formatter
			zone *time.Location
		}{formatter, zone})
	}
	f.Fuzz(func(t *testing.T, ms int64) {
		if ms < -62135596800000 || ms > 253402300799999 {
			return
		}
		for _, c := range cases {
			tm := time.UnixMilli(ms).In(c.zone)
			formatted := c.f.Format(tm)
			parsed, n, err := c.f.ParsePrefix(formatted, c.zone)
			if err != nil {
				t.Fatalf("ParsePrefix(%q): %v", formatted, err)
			}
			if n != len(formatted) {
				t.Fatalf("ParsePrefix(%q) consumed %d of %d", formatted, n, len(formatted))
			}
			if again := c.f.Format(parsed); again != formatted {
				t.Fatalf("round trip %q -> %q", formatted, again)
			}
		}
	})
}
