package relativetime_test

import (
	"errors"
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func mustNew(t *testing.T, tag string, style relativetime.Style) *relativetime.Formatter {
	t.Helper()
	f, err := relativetime.New(locale.MustParse(tag), style)
	if err != nil {
		t.Fatalf("New(%s, %v): %v", tag, style, err)
	}
	return f
}

func check(t *testing.T, got string, err error, want string) {
	t.Helper()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAutoForms(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	cases := []struct {
		q    float64
		unit relativetime.Unit
		want string
	}{
		{-1, relativetime.Day, "yesterday"},
		{0, relativetime.Day, "today"},
		{1, relativetime.Day, "tomorrow"},
		{-1, relativetime.Year, "last year"},
		{0, relativetime.Year, "this year"},
		{1, relativetime.Year, "next year"},
		{-1, relativetime.Week, "last week"},
		{0, relativetime.Second, "now"},
		{0, relativetime.Hour, "this hour"},
		{-1, relativetime.Hour, "1 hour ago"},
		{1, relativetime.Hour, "in 1 hour"},
		{-1, relativetime.Second, "1 second ago"},
		{2, relativetime.Day, "in 2 days"},
		{-2, relativetime.Day, "2 days ago"},
		{1.5, relativetime.Day, "in 1.5 days"},
		{-0.5, relativetime.Day, "0.5 days ago"},
		{0.5, relativetime.Day, "in 0.5 days"},
	}
	for _, c := range cases {
		got, err := en.Format(c.q, c.unit)
		check(t, got, err, c.want)
	}
}

func TestAutoRoundingBoundary(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	cases := []struct {
		q    float64
		want string
	}{
		{0.0001, "today"},
		{0.0049, "today"},
		{0.005, "in 0.005 days"},
		{0.01, "in 0.01 days"},
		{0.995, "tomorrow"},
		{0.9949, "in 0.995 days"},
		{0.9999, "tomorrow"},
		{1.001, "tomorrow"},
		{1.005, "tomorrow"},
		{1.0051, "in 1.005 days"},
		{-0.995, "yesterday"},
		{-0.0049, "today"},
		{1.9999, "in 2 days"},
	}
	for _, c := range cases {
		got, err := en.Format(c.q, relativetime.Day)
		check(t, got, err, c.want)
	}
	got, err := en.Format(0.001, relativetime.Second)
	check(t, got, err, "now")
	got, err = en.Format(0.999, relativetime.Hour)
	check(t, got, err, "in 0.999 hours")
}

func TestNumericForms(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	cases := []struct {
		q    float64
		want string
	}{
		{1, "in 1 day"},
		{-1, "1 day ago"},
		{0, "in 0 days"},
		{math.Copysign(0, -1), "0 days ago"},
		{2, "in 2 days"},
		{1000, "in 1,000 days"},
		{1000000, "in 1,000,000 days"},
		{1.5, "in 1.5 days"},
		{0.9999, "in 1 day"},
		{1.0004, "in 1 day"},
		{1.001, "in 1.001 days"},
		{0.0001, "in 0 days"},
		{-0.0001, "0 days ago"},
		{999.9999, "in 1,000 days"},
		{1234567.891, "in 1,234,567.891 days"},
		{1e21, "in 1,000,000,000,000,000,000,000 days"},
	}
	for _, c := range cases {
		got, err := en.FormatNumeric(c.q, relativetime.Day)
		check(t, got, err, c.want)
	}
}

func TestQuantityRounding(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	cases := []struct {
		q    float64
		want string
	}{
		{0.0025, "in 0.002 days"},
		{0.0015, "in 0.002 days"},
		{0.0625, "in 0.062 days"},
		{0.1875, "in 0.188 days"},
		{1.2345, "in 1.234 days"},
		{1.2355, "in 1.236 days"},
		{1.23456, "in 1.235 days"},
		{2.675, "in 2.675 days"},
		{0.30000000000000004, "in 0.3 days"},
		{1234567890123456789.0, "in 1,234,567,890,123,456,800 days"},
		{5e-324, "in 0 days"},
	}
	for _, c := range cases {
		got, err := en.FormatNumeric(c.q, relativetime.Day)
		check(t, got, err, c.want)
	}
}

func TestDirectionalForms(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	got, err := en.FormatDirectional(1, relativetime.Next, relativetime.Day)
	check(t, got, err, "in 1 day")
	got, err = en.FormatDirectional(1, relativetime.Last, relativetime.Day)
	check(t, got, err, "1 day ago")
	got, err = en.FormatDirectional(-1, relativetime.Next, relativetime.Day)
	check(t, got, err, "in -1 day")
	got, err = en.FormatDirectional(-1, relativetime.Last, relativetime.Day)
	check(t, got, err, "-1 day ago")
	got, err = en.FormatDirectional(math.Copysign(0, -1), relativetime.Next, relativetime.Day)
	check(t, got, err, "in -0 days")
	got, err = en.FormatDirectional(0.9999, relativetime.Next, relativetime.Day)
	check(t, got, err, "in 1 day")
	for _, dir := range []relativetime.Direction{
		relativetime.Last2, relativetime.This, relativetime.Next2, relativetime.Plain,
	} {
		_, err := en.FormatDirectional(1, dir, relativetime.Day)
		if !errors.Is(err, relativetime.ErrInvalidDirection) {
			t.Errorf("FormatDirectional(dir=%v): err=%v, want ErrInvalidDirection", dir, err)
		}
	}
}

func TestStyles(t *testing.T) {
	short := mustNew(t, "en-US", relativetime.Short)
	got, err := short.FormatNumeric(2, relativetime.Year)
	check(t, got, err, "in 2 yr.")
	got, err = short.FormatNumeric(2, relativetime.Quarter)
	check(t, got, err, "in 2 qtrs.")
	got, err = short.Format(0, relativetime.Hour)
	check(t, got, err, "this hour")
	narrow := mustNew(t, "en-US", relativetime.Narrow)
	got, err = narrow.FormatNumeric(2, relativetime.Day)
	check(t, got, err, "in 2d")
	got, err = narrow.FormatNumeric(-2, relativetime.Minute)
	check(t, got, err, "2m ago")
	got, err = narrow.Format(-1, relativetime.Day)
	check(t, got, err, "yesterday")
	gb := mustNew(t, "en-GB", relativetime.Short)
	got, err = gb.FormatNumeric(2, relativetime.Year)
	check(t, got, err, "in 2 yr")
}

func TestPluralCategories(t *testing.T) {
	ru := mustNew(t, "ru-RU", relativetime.Long)
	ruCases := []struct {
		q    float64
		want string
	}{
		{1, "через 1 день"},
		{2, "через 2 дня"},
		{5, "через 5 дней"},
		{21, "через 21 день"},
		{11, "через 11 дней"},
		{1.5, "через 1,5 дня"},
		{0, "через 0 дней"},
		{1e15, "через 1\u00a0000\u00a0000\u00a0000\u00a0000\u00a0000 дней"},
		{999999999999999872.0, "через 999\u00a0999\u00a0999\u00a0999\u00a0999\u00a0900 дня"},
	}
	for _, c := range ruCases {
		got, err := ru.FormatNumeric(c.q, relativetime.Day)
		check(t, got, err, c.want)
	}
	ar := mustNew(t, "ar-EG", relativetime.Long)
	arCases := []struct {
		q    float64
		want string
	}{
		{0, "خلال ٠ يوم"},
		{1, "خلال يوم واحد"},
		{2, "خلال يومين"},
		{3, "خلال ٣ أيام"},
		{11, "خلال ١١ يومًا"},
		{100, "خلال ١٠٠ يوم"},
		{1.5, "خلال ١٫٥ يوم"},
		{1000, "خلال ١٬٠٠٠ يوم"},
		{1e18, "خلال ١٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠ يوم"},
	}
	for _, c := range arCases {
		got, err := ar.FormatNumeric(c.q, relativetime.Day)
		check(t, got, err, c.want)
	}
	fr := mustNew(t, "fr-FR", relativetime.Long)
	got, err := fr.FormatNumeric(1.5, relativetime.Day)
	check(t, got, err, "dans 1,5 jour")
	got, err = fr.FormatNumeric(0, relativetime.Day)
	check(t, got, err, "dans 0 jour")
	pt := mustNew(t, "pt-BR", relativetime.Long)
	got, err = pt.FormatNumeric(1e21, relativetime.Day)
	check(t, got, err, "em 1.000.000.000.000.000.000.000 dia")
}

func TestLocaleQuantityFormats(t *testing.T) {
	hi := mustNew(t, "hi-IN", relativetime.Long)
	got, err := hi.FormatNumeric(100000, relativetime.Day)
	check(t, got, err, "1,00,000 दिन में")
	got, err = hi.FormatNumeric(1234567.891, relativetime.Day)
	check(t, got, err, "12,34,567.891 दिन में")
	es := mustNew(t, "es-ES", relativetime.Long)
	got, err = es.FormatNumeric(1000, relativetime.Day)
	check(t, got, err, "dentro de 1.000 días")
	de := mustNew(t, "de-DE", relativetime.Long)
	got, err = de.FormatNumeric(1.5, relativetime.Day)
	check(t, got, err, "in 1,5 Tagen")
	got, err = de.Format(-1, relativetime.Day)
	check(t, got, err, "gestern")
	vi := mustNew(t, "vi-VN", relativetime.Long)
	got, err = vi.Format(1, relativetime.Day)
	check(t, got, err, "ngày mai")
	got, err = vi.FormatNumeric(-3, relativetime.Hour)
	check(t, got, err, "3 giờ trước")
}

func TestNonFinite(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	got, err := en.Format(math.NaN(), relativetime.Day)
	check(t, got, err, "in NaN days")
	got, err = en.Format(math.Inf(1), relativetime.Day)
	check(t, got, err, "in ∞ days")
	got, err = en.Format(math.Inf(-1), relativetime.Day)
	check(t, got, err, "∞ days ago")
	got, err = en.FormatDirectional(math.Inf(-1), relativetime.Next, relativetime.Day)
	check(t, got, err, "in -∞ days")
	got, err = en.FormatDirectional(math.NaN(), relativetime.Last, relativetime.Day)
	check(t, got, err, "NaN days ago")
	negNaN := math.Float64frombits(0xfff8000000000000)
	got, err = en.FormatNumeric(negNaN, relativetime.Day)
	check(t, got, err, "in -NaN days")
	ar := mustNew(t, "ar-EG", relativetime.Long)
	got, err = ar.Format(math.NaN(), relativetime.Day)
	check(t, got, err, "خلال ليس\u00a0رقمًا يوم")
	got, err = ar.FormatDirectional(-1.5, relativetime.Next, relativetime.Day)
	check(t, got, err, "خلال \u061c-١٫٥ يوم")
	got, err = ar.FormatDirectional(-1, relativetime.Next, relativetime.Day)
	check(t, got, err, "خلال يوم واحد")
}

func TestAbsoluteForms(t *testing.T) {
	en := mustNew(t, "en-US", relativetime.Long)
	cases := []struct {
		dir  relativetime.Direction
		unit relativetime.Unit
		want string
		ok   bool
	}{
		{relativetime.Last, relativetime.Day, "yesterday", true},
		{relativetime.This, relativetime.Day, "today", true},
		{relativetime.Next, relativetime.Day, "tomorrow", true},
		{relativetime.Plain, relativetime.Day, "day", true},
		{relativetime.Last, relativetime.Hour, "", false},
		{relativetime.This, relativetime.Hour, "this hour", true},
		{relativetime.Next, relativetime.Hour, "", false},
		{relativetime.This, relativetime.Second, "now", true},
		{relativetime.Plain, relativetime.Second, "second", true},
		{relativetime.Last, relativetime.Year, "last year", true},
		{relativetime.Next2, relativetime.Year, "", false},
		{relativetime.Last2, relativetime.Month, "", false},
	}
	for _, c := range cases {
		got, ok, err := en.FormatAbsolute(c.dir, c.unit)
		if err != nil {
			t.Errorf("FormatAbsolute(%v, %v): %v", c.dir, c.unit, err)
			continue
		}
		if ok != c.ok || got != c.want {
			t.Errorf("FormatAbsolute(%v, %v) = %q, %v; want %q, %v",
				c.dir, c.unit, got, ok, c.want, c.ok)
		}
	}
	name, err := en.UnitDisplayName(relativetime.Quarter)
	check(t, name, err, "quarter")
	narrow := mustNew(t, "en-US", relativetime.Narrow)
	name, err = narrow.UnitDisplayName(relativetime.Day)
	check(t, name, err, "day")
	name, err = narrow.UnitDisplayName(relativetime.Year)
	check(t, name, err, "yr")
}

func TestErrors(t *testing.T) {
	if _, err := relativetime.New(locale.Locale{}, relativetime.Long); !errors.Is(err, relativetime.ErrInvalidLocale) {
		t.Errorf("New(zero locale): %v", err)
	}
	en := locale.MustParse("en-US")
	if _, err := relativetime.New(en, relativetime.Style(7)); !errors.Is(err, relativetime.ErrInvalidStyle) {
		t.Errorf("New(style 7): %v", err)
	}
	f := mustNew(t, "en-US", relativetime.Long)
	if _, err := f.Format(1, relativetime.Unit(42)); !errors.Is(err, relativetime.ErrInvalidUnit) {
		t.Errorf("Format(unit 42): %v", err)
	}
	if _, err := f.FormatNumeric(1, relativetime.Unit(-1)); !errors.Is(err, relativetime.ErrInvalidUnit) {
		t.Errorf("FormatNumeric(unit -1): %v", err)
	}
	if _, _, err := f.FormatAbsolute(relativetime.Direction(9), relativetime.Day); !errors.Is(err, relativetime.ErrInvalidDirection) {
		t.Errorf("FormatAbsolute(dir 9): %v", err)
	}
	if _, err := f.UnitDisplayName(relativetime.Unit(8)); !errors.Is(err, relativetime.ErrInvalidUnit) {
		t.Errorf("UnitDisplayName(unit 8): %v", err)
	}
	if _, err := relativetime.Format(locale.Locale{}, relativetime.Long, 1, relativetime.Day); !errors.Is(err, relativetime.ErrInvalidLocale) {
		t.Errorf("Format(zero locale): %v", err)
	}
	if _, err := relativetime.FormatNumeric(en, relativetime.Style(-2), 1, relativetime.Day); !errors.Is(err, relativetime.ErrInvalidStyle) {
		t.Errorf("FormatNumeric(style -2): %v", err)
	}
}

func TestPackageLevelAndAppend(t *testing.T) {
	en := locale.MustParse("en-US")
	got, err := relativetime.Format(en, relativetime.Long, -1, relativetime.Day)
	check(t, got, err, "yesterday")
	got, err = relativetime.FormatNumeric(en, relativetime.Narrow, 3, relativetime.Hour)
	check(t, got, err, "in 3h")
	got, err = relativetime.FormatDirectional(en, relativetime.Long, 2, relativetime.Last, relativetime.Week)
	check(t, got, err, "2 weeks ago")
	abs, ok, err := relativetime.FormatAbsolute(en, relativetime.Long, relativetime.Next, relativetime.Month)
	if err != nil || !ok || abs != "next month" {
		t.Errorf("FormatAbsolute = %q, %v, %v", abs, ok, err)
	}
	f := mustNew(t, "en-US", relativetime.Long)
	b, err := f.AppendFormat([]byte("due: "), 2, relativetime.Day)
	if err != nil || string(b) != "due: in 2 days" {
		t.Errorf("AppendFormat = %q, %v", b, err)
	}
	b, err = f.AppendFormatNumeric([]byte("x"), -1, relativetime.Day)
	if err != nil || string(b) != "x1 day ago" {
		t.Errorf("AppendFormatNumeric = %q, %v", b, err)
	}
	b, err = f.AppendFormatDirectional(nil, 5, relativetime.Next, relativetime.Minute)
	if err != nil || string(b) != "in 5 minutes" {
		t.Errorf("AppendFormatDirectional = %q, %v", b, err)
	}
	if f.Locale().Tag() != "en-US" || f.Style() != relativetime.Long {
		t.Errorf("Locale/Style = %v %v", f.Locale(), f.Style())
	}
}

func TestStringMethods(t *testing.T) {
	if relativetime.Long.String() != "long" || relativetime.Narrow.String() != "narrow" {
		t.Errorf("Style.String: %q %q", relativetime.Long, relativetime.Narrow)
	}
	if relativetime.Day.String() != "day" || relativetime.Quarter.String() != "quarter" {
		t.Errorf("Unit.String: %q %q", relativetime.Day, relativetime.Quarter)
	}
	if relativetime.Next.String() != "next" || relativetime.Last2.String() != "last-2" {
		t.Errorf("Direction.String: %q %q", relativetime.Next, relativetime.Last2)
	}
}

func FuzzFormat(f *testing.F) {
	f.Add(uint64(0x3ff0000000000000), byte(4), byte(0), byte(3)) // 1.0, day, long, next
	f.Add(uint64(0x8000000000000000), byte(4), byte(0), byte(1)) // -0.0
	f.Add(uint64(0x7ff8000000000000), byte(7), byte(2), byte(5)) // NaN
	f.Add(uint64(0x7ff0000000000000), byte(0), byte(1), byte(2)) // +Inf
	f.Add(uint64(0x0000000000000001), byte(5), byte(0), byte(0)) // subnormal
	f.Add(uint64(0x7fefffffffffffff), byte(6), byte(2), byte(4)) // max float
	f.Add(uint64(0xfff8000000000000), byte(3), byte(0), byte(3)) // negative NaN
	f.Add(uint64(0x8000000000000011), byte(4), byte(0), byte(1)) // negative subnormal
	locs := []locale.Locale{
		locale.MustParse("en-US"),
		locale.MustParse("ar-EG"),
		locale.MustParse("ru-RU"),
		locale.MustParse("hi-IN"),
	}
	f.Fuzz(func(t *testing.T, bits uint64, unitB, styleB, dirB byte) {
		q := math.Float64frombits(bits)
		unit := relativetime.Unit(unitB % 10)
		style := relativetime.Style(styleB % 5)
		dir := relativetime.Direction(dirB % 8)
		loc := locs[bits%uint64(len(locs))]
		// Package-level calls must never panic; errors
		// are acceptable only for out-of-range enums.
		if _, err := relativetime.Format(loc, style, q, unit); err != nil &&
			style >= relativetime.Long && style <= relativetime.Narrow &&
			unit >= relativetime.Year && unit <= relativetime.Second {
			t.Errorf("Format(%v, %v, %v, %v): %v", loc, style, q, unit, err)
		}
		if _, err := relativetime.FormatNumeric(loc, style, q, unit); err != nil &&
			style >= relativetime.Long && style <= relativetime.Narrow &&
			unit >= relativetime.Year && unit <= relativetime.Second {
			t.Errorf("FormatNumeric(%v, %v, %v, %v): %v", loc, style, q, unit, err)
		}
		if _, err := relativetime.FormatDirectional(loc, style, q, dir, unit); err != nil &&
			style >= relativetime.Long && style <= relativetime.Narrow &&
			unit >= relativetime.Year && unit <= relativetime.Second &&
			(dir == relativetime.Last || dir == relativetime.Next) {
			t.Errorf("FormatDirectional(%v, %v, %v, %v, %v): %v", loc, style, q, dir, unit, err)
		}
		_, _, _ = relativetime.FormatAbsolute(loc, style, dir, unit)
	})
}

func BenchmarkFormat(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("en-US"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.Format(3, relativetime.Day)
		if err != nil || s == "" {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkFormatNumeric(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("ru-RU"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.FormatNumeric(21, relativetime.Day)
		if err != nil || s == "" {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkFormatDirectional(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("de-DE"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.FormatDirectional(1.5, relativetime.Next, relativetime.Hour)
		if err != nil || s == "" {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkFormatArabic(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("ar-EG"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.FormatNumeric(1000, relativetime.Day)
		if err != nil || s == "" {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkFormatLargeQuantity(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("en-US"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.FormatNumeric(1e21, relativetime.Day)
		if err != nil || s == "" {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkAppendFormat(b *testing.B) {
	f, err := relativetime.New(locale.MustParse("en-US"), relativetime.Long)
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 0, 64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf, err = f.AppendFormatNumeric(buf[:0], 1234567.891, relativetime.Day)
		if err != nil || len(buf) == 0 {
			b.Fatal(buf, err)
		}
	}
}
