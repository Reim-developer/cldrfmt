package locale_test

import (
	"errors"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
)

func TestParseResolution(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"en-US", "en-US"},
		{"en", "en-US"},
		{"en-GB", "en-GB"},
		{"en_GB", "en-GB"},
		{"EN-gb", "en-GB"},
		{"en-AU", "en-GB"}, // language fallback, first sorted en locale is en-GB... see below
		{"de", "de-DE"},
		{"de-AT", "de-DE"},
		{"vi", "vi-VN"},
		{"zh", "zh-CN"},
		{"zh-TW", "zh-TW"},
		{"zh-Hant", "zh-TW"},
		{"zh-HK", "zh-TW"},
		{"zh-Hans-SG", "zh-CN"},
		{"pt", "pt-BR"},
		{"pt-PT", "pt-BR"},
		{"ar", "ar-EG"},
		{"th", "th-TH"},
		{"und", "en-US"},
		{"de-DE-1996", "de-DE"},
	}
	for _, c := range cases {
		loc, err := locale.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error %v", c.in, err)
			continue
		}
		if loc.Tag() != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, loc.Tag(), c.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	invalid := []string{"", "-", "en-", "-US", "e", "en US", "en--US", "123", "en-abcdefghi", "en_US!", "i-klingon"}
	for _, in := range invalid {
		if _, err := locale.Parse(in); !errors.Is(err, locale.ErrInvalidTag) {
			t.Errorf("Parse(%q): err = %v, want ErrInvalidTag", in, err)
		}
	}
	unsupported := []string{"xx", "xx-YY", "tlh", "root"}
	for _, in := range unsupported {
		if _, err := locale.Parse(in); !errors.Is(err, locale.ErrUnsupportedLocale) {
			t.Errorf("Parse(%q): err = %v, want ErrUnsupportedLocale", in, err)
		}
	}
}

func TestSupported(t *testing.T) {
	got := locale.Supported()
	if len(got) != 64 {
		t.Fatalf("Supported() returned %d locales, want 64", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Fatalf("Supported() not sorted: %v", got)
		}
	}
}

func TestLocaleAccessors(t *testing.T) {
	loc := locale.MustParse("zh-TW")
	if loc.Language() != "zh" || loc.Region() != "TW" || loc.String() != "zh-TW" || !loc.Valid() {
		t.Errorf("unexpected locale: %+v", loc)
	}
	var zero locale.Locale
	if zero.Valid() {
		t.Error("zero Locale reports Valid")
	}
}

func TestCalendarSelection(t *testing.T) {
	cases := []struct {
		tag, wantTag, wantCal string
	}{
		{"en-US", "en-US", "gregory"},
		{"th-TH", "th-TH", "buddhist"},
		{"fa-IR", "fa-IR", "persian"},
		{"am-ET", "am-ET", "gregory"},
		{"th-TH-u-ca-gregory", "th-TH-u-ca-gregory", "gregory"},
		{"en-US-u-ca-islamic-umalqura", "en-US-u-ca-islamic-umalqura", "islamic-umalqura"},
		{"en-u-ca-BUDDHIST", "en-US-u-ca-buddhist", "buddhist"},
		{"ja-JP-u-ca-japanese", "ja-JP-u-ca-japanese", "japanese"},
		{"en-US-u-nu-latn-ca-hebrew", "en-US-u-ca-hebrew", "hebrew"},
		{"de-DE-u-ca-iso8601", "de-DE-u-ca-iso8601", "iso8601"},
	}
	for _, c := range cases {
		loc, err := locale.Parse(c.tag)
		if err != nil {
			t.Errorf("locale.Parse(%q): %v", c.tag, err)
			continue
		}
		if loc.Tag() != c.wantTag {
			t.Errorf("locale.Parse(%q).Tag() = %q, want %q", c.tag, loc.Tag(), c.wantTag)
		}
		if loc.Calendar() != c.wantCal {
			t.Errorf("locale.Parse(%q).Calendar() = %q, want %q", c.tag, loc.Calendar(), c.wantCal)
		}
		if loc.CalendarData() == nil {
			t.Errorf("locale.Parse(%q).CalendarData() is nil", c.tag)
		}
		// Tag round-trips through Parse.
		loc2, err := locale.Parse(loc.Tag())
		if err != nil || loc2.Tag() != loc.Tag() || loc2.Calendar() != loc.Calendar() {
			t.Errorf("round trip of %q: %v %q %q", c.tag, err, loc2.Tag(), loc2.Calendar())
		}
	}
	for _, bad := range []string{"en-US-u-ca-dangi", "en-US-u-ca-ethiopic-amete-alem", "en-US-u-ca-foo"} {
		if _, err := locale.Parse(bad); !errors.Is(err, locale.ErrUnsupportedCalendar) {
			t.Errorf("locale.Parse(%q) error = %v, want locale.ErrUnsupportedCalendar", bad, err)
		}
	}
	if _, err := locale.Parse("en-US-u-ca"); !errors.Is(err, locale.ErrInvalidTag) {
		t.Errorf("locale.Parse(en-US-u-ca) error = %v, want locale.ErrInvalidTag", err)
	}
	iso := locale.MustParse("en-US-u-ca-iso8601")
	if iso.FirstDay() != 1 || iso.MinDays() != 4 {
		t.Errorf("iso8601 week params = %d/%d, want 1/4", iso.FirstDay(), iso.MinDays())
	}
	us := locale.MustParse("en-US")
	if us.FirstDay() != 0 || us.MinDays() != 1 {
		t.Errorf("en-US week params = %d/%d, want 0/1", us.FirstDay(), us.MinDays())
	}
}
