package plural_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func TestSelectCardinal(t *testing.T) {
	cases := []struct {
		tag, value string
		want       plural.Category
	}{
		{"en-US", "1", plural.One},
		{"en-US", "1.0", plural.Other},
		{"en-US", "2", plural.Other},
		{"ru-RU", "1", plural.One},
		{"ru-RU", "21", plural.One},
		{"ru-RU", "11", plural.Many},
		{"ru-RU", "3", plural.Few},
		{"ru-RU", "1.5", plural.Other},
		{"ar-EG", "0", plural.Zero},
		{"ar-EG", "2", plural.Two},
		{"ar-EG", "5", plural.Few},
		{"ar-EG", "23", plural.Many},
		{"ar-EG", "100", plural.Other},
		{"fr-FR", "0", plural.One},
		{"fr-FR", "1.5", plural.One},
		{"fr-FR", "1000000", plural.Many},
		{"fr-FR", "2c6", plural.Many},
		{"fr-FR", "2c3", plural.Other},
		{"ja-JP", "1", plural.Other},
		{"pl-PL", "5", plural.Many},
		{"pl-PL", "22", plural.Few},
		{"uk-UA", "31", plural.One},
		{"hi-IN", "0", plural.One},
		{"hi-IN", "0.5", plural.One},
		{"hi-IN", "2", plural.Other},
		{"es-ES", "1.00", plural.One},
		{"it-IT", "1.0", plural.Other},
	}
	for _, c := range cases {
		got, err := plural.Select(locale.MustParse(c.tag), plural.Cardinal, c.value)
		if err != nil {
			t.Errorf("Select(%s, %q): %v", c.tag, c.value, err)
			continue
		}
		if got != c.want {
			t.Errorf("Select(%s, %q) = %v, want %v", c.tag, c.value, got, c.want)
		}
	}
}

func TestSelectOrdinal(t *testing.T) {
	cases := []struct {
		tag, value string
		want       plural.Category
	}{
		{"en-US", "1", plural.One},
		{"en-US", "2", plural.Two},
		{"en-US", "3", plural.Few},
		{"en-US", "4", plural.Other},
		{"en-US", "11", plural.Other},
		{"en-US", "23", plural.Few},
		{"it-IT", "11", plural.Many},
		{"it-IT", "8", plural.Many},
		{"it-IT", "1", plural.Other},
	}
	for _, c := range cases {
		got, err := plural.Select(locale.MustParse(c.tag), plural.Ordinal, c.value)
		if err != nil {
			t.Errorf("Select(%s, ordinal, %q): %v", c.tag, c.value, err)
			continue
		}
		if got != c.want {
			t.Errorf("Select(%s, ordinal, %q) = %v, want %v", c.tag, c.value, got, c.want)
		}
	}
}

func TestSelectVisibleFractionDigits(t *testing.T) {
	// "1.50" and "1.5" differ in v, w, f, and t; locales
	// whose rules inspect v must distinguish them.
	en := locale.MustParse("en-US")
	for _, v := range []string{"1.5", "1.50", "1.500"} {
		got, err := plural.Select(en, plural.Cardinal, v)
		if err != nil || got != plural.Other {
			t.Errorf("Select(en-US, %q) = %v, %v; want other", v, got, err)
		}
	}
	// es one is "n = 1": trailing zeros keep n = 1.
	es := locale.MustParse("es-ES")
	got, err := plural.Select(es, plural.Cardinal, "1.000")
	if err != nil || got != plural.One {
		t.Errorf("Select(es-ES, \"1.000\") = %v, %v; want one", got, err)
	}
	// it one is "i = 1 and v = 0": trailing zeros break it.
	it := locale.MustParse("it-IT")
	got, err = plural.Select(it, plural.Cardinal, "1.000")
	if err != nil || got != plural.Other {
		t.Errorf("Select(it-IT, \"1.000\") = %v, %v; want other", got, err)
	}
}

func TestSelectForms(t *testing.T) {
	ru := locale.MustParse("ru-RU")
	cases := map[string]plural.Category{
		"21":      plural.One,
		"+21":     plural.One,
		"-21":     plural.One,   // operands use the absolute value
		"2.1e1":   plural.One,   // scientific expands to 21
		"2100e-2": plural.Other, // expands to 21.00: v=2 defeats "v = 0"
		"21e0":    plural.One,
		"1.5c3":   plural.Many, // compact expands to 1500
		"0.5c3":   plural.Many, // compact expands to 500
	}
	for v, want := range cases {
		got, err := plural.Select(ru, plural.Cardinal, v)
		if err != nil {
			t.Errorf("Select(ru-RU, %q): %v", v, err)
			continue
		}
		if got != want {
			t.Errorf("Select(ru-RU, %q) = %v, want %v", v, got, want)
		}
	}
}

func TestSelectFloat(t *testing.T) {
	ru := locale.MustParse("ru-RU")
	cases := []struct {
		f    float64
		want plural.Category
	}{
		{21, plural.One},
		{1.5, plural.Other},
		{1e15, plural.Other}, // ICU i-operand truncation
		{1e-7, plural.Many},  // ICU decimals() yields v=0
		{math.NaN(), plural.Other},
		{math.Inf(1), plural.Other},
		{math.Inf(-1), plural.Other},
	}
	for _, c := range cases {
		got, err := plural.SelectFloat(ru, plural.Cardinal, c.f)
		if err != nil {
			t.Errorf("SelectFloat(ru-RU, %v): %v", c.f, err)
			continue
		}
		if got != c.want {
			t.Errorf("SelectFloat(ru-RU, %v) = %v, want %v", c.f, got, c.want)
		}
	}
}

func TestSelectErrors(t *testing.T) {
	en := locale.MustParse("en-US")
	for _, v := range []string{"", "abc", "1.2.3", "1c", "c6", "1e", "--1", "1,000", "NaN", "Inf", "1c-3", ".", "1.5x"} {
		if _, err := plural.Select(en, plural.Cardinal, v); err == nil {
			t.Errorf("Select(en-US, %q): want error, got nil", v)
		}
	}
	var zero locale.Locale
	if _, err := plural.Select(zero, plural.Cardinal, "1"); err == nil {
		t.Errorf("Select(zero locale): want error, got nil")
	}
	if _, err := plural.Select(en, plural.Type(7), "1"); err == nil {
		t.Errorf("Select(invalid type): want error, got nil")
	}
}

func TestCategoryString(t *testing.T) {
	want := []string{"zero", "one", "two", "few", "many", "other"}
	for i, w := range want {
		if got := plural.Category(i).String(); got != w {
			t.Errorf("Category(%d).String() = %q, want %q", i, got, w)
		}
	}
}

func FuzzSelect(f *testing.F) {
	seeds := []string{"1", "1.50", "0", "1c6", "1.2005c3", "2.1e1", "-3", "abc", "", "1.2.3", "99999999999999999999999999", "0.0000001"}
	for _, s := range seeds {
		f.Add(s)
	}
	loc := locale.MustParse("ru-RU")
	f.Fuzz(func(t *testing.T, s string) {
		// Malformed input must return an error, never panic.
		_, _ = plural.Select(loc, plural.Cardinal, s)
		_, _ = plural.Select(loc, plural.Ordinal, s)
	})
}

func BenchmarkSelect(b *testing.B) {
	loc := locale.MustParse("ru-RU")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = plural.Select(loc, plural.Cardinal, "21.5")
	}
}

func BenchmarkSelectFloat(b *testing.B) {
	loc := locale.MustParse("ru-RU")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = plural.SelectFloat(loc, plural.Cardinal, 21.5)
	}
}
