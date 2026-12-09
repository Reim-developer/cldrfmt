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
	if len(got) != 20 {
		t.Fatalf("Supported() returned %d locales, want 20", len(got))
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
