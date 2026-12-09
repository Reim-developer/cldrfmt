package unit

import (
	"errors"
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
)

func mustFormatter(t *testing.T, tag string, w Width) *Formatter {
	t.Helper()
	f, err := New(locale.MustParse(tag), w)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFormat(t *testing.T) {
	en := mustFormatter(t, "en-US", Long)
	cases := []struct {
		v    float64
		u    Unit
		want string
	}{
		{1, Meter, "1 meter"},
		{1.5, Meter, "1.5 meters"},
		{0, Meter, "0 meters"},
		{-2, Meter, "-2 meters"},
		{1234.567, Meter, "1,234.567 meters"},
		{0.0005, Meter, "0 meters"},
		{1000000, Meter, "1,000,000 meters"},
		{21.5, Celsius, "21.5 degrees Celsius"},
		{60, KilometerPerHour, "60 kilometers per hour"},
		{1, KilometerPerHour, "1 kilometer per hour"},
		{3, SquareMeter, "3 square meters"},
		{3, CubicMeter, "3 cubic meters"},
		{50, Percent, "50 percent"},
		{math.NaN(), Meter, "NaN meters"},
		{math.Inf(1), Meter, "∞ meters"},
	}
	for _, c := range cases {
		if got := en.Format(c.v, c.u); got != c.want {
			t.Errorf("Format(%v, %v) = %q, want %q", c.v, c.u, got, c.want)
		}
	}
	short := mustFormatter(t, "en-US", Short)
	if got := short.Format(1.5, Meter); got != "1.5 m" {
		t.Errorf("short meter = %q", got)
	}
	if got := short.Format(50, Percent); got != "50" {
		t.Errorf("short percent = %q, want bare number (ICU behavior)", got)
	}
	narrow := mustFormatter(t, "en-US", Narrow)
	if got := narrow.Format(1.5, Meter); got != "1.5m" {
		t.Errorf("narrow meter = %q", got)
	}
	de := mustFormatter(t, "de-DE", Long)
	if got := de.Format(1.5, Meter); got != "1,5 Meter" {
		t.Errorf("de meter = %q", got)
	}
	ru := mustFormatter(t, "ru-RU", Long)
	if got := ru.Format(1, Meter); got != "1 метр" {
		t.Errorf("ru 1 meter = %q", got)
	}
	if got := ru.Format(5, Meter); got != "5 метров" {
		t.Errorf("ru 5 meter = %q", got)
	}
	if got := ru.Format(1.0004, Meter); got != "1 метр" {
		t.Errorf("ru 1.0004 meter = %q, want category of rounded value", got)
	}
	ar := mustFormatter(t, "ar-EG", Long)
	if got := ar.Format(1, Meter); got != "متر" {
		t.Errorf("ar 1 meter = %q", got)
	}
}

func TestFormatCompound(t *testing.T) {
	en := mustFormatter(t, "en-US", Long)
	must := func(id string) Unit {
		u, err := ParseUnit(id)
		if err != nil {
			t.Fatalf("ParseUnit(%q): %v", id, err)
		}
		return u
	}
	cases := []struct {
		v    float64
		id   string
		want string
	}{
		{5, "gram-per-second-squared", "5 grams per square second"},
		{1, "gram-per-second-squared", "1 gram per square second"},
		{5, "kilogram-per-square-meter", "5 kilograms per square meter"},
		{5, "meter-second", "5 meter-seconds"},
		{5, "kilosecond", "5 kiloseconds"},
		{5, "megameter", "5 megameters"},
		{1, "megameter", "1 megameter"},
		{5, "meter-per-second", "5 meters per second"},
		{5, "meter-per-second-squared", "5 meters per second squared"},
		{5, "square-kilometer-per-second", "5 square kilometers per second"},
		{5, "liter-per-100-kilometer", "5 liters per 100 kilometers"},
		{5, "mole-per-liter", "5 moles per liter"},
	}
	for _, c := range cases {
		if got := en.Format(c.v, must(c.id)); got != c.want {
			t.Errorf("Format(%v, %q) = %q, want %q", c.v, c.id, got, c.want)
		}
	}
	short := mustFormatter(t, "en-US", Short)
	if got := short.Format(5, must("gram-per-second-squared")); got != "5 g/sec²" {
		t.Errorf("short g/s2 = %q", got)
	}
	if got := short.Format(5, must("meter-second")); got != "5 m⋅sec" {
		t.Errorf("short m*s = %q", got)
	}
}

func TestFormatMeasures(t *testing.T) {
	en := mustFormatter(t, "en-US", Long)
	cases := []struct {
		ms   []Measure
		want string
	}{
		{nil, ""},
		{[]Measure{{2, Hour}, {30, Minute}}, "2 hours, 30 minutes"},
		{[]Measure{{1.5, Hour}, {30, Minute}}, "1 hour, 30 minutes"},
		{[]Measure{{0.5, Hour}, {30, Minute}}, "0 hours, 30 minutes"},
		{[]Measure{{1, Hour}, {30.5, Minute}}, "1 hour, 30.5 minutes"},
		{[]Measure{{1, Hour}, {90, Minute}}, "1 hour, 90 minutes"},
		{[]Measure{{-2, Hour}, {30, Minute}}, "-2 hours, 30 minutes"},
		{[]Measure{{2, Day}, {3, Hour}, {4, Minute}}, "2 days, 3 hours, 4 minutes"},
	}
	for _, c := range cases {
		if got := en.FormatMeasures(c.ms...); got != c.want {
			t.Errorf("FormatMeasures(%v) = %q, want %q", c.ms, got, c.want)
		}
	}
	short := mustFormatter(t, "en-US", Short)
	if got := short.FormatMeasures(Measure{2, Hour}, Measure{30, Minute}, Measure{15, Second}); got != "2 hr, 30 min, 15 sec" {
		t.Errorf("short measures = %q", got)
	}
}

func TestParseUnit(t *testing.T) {
	valid := []struct{ id, want string }{
		{"meter", "meter"},
		{"length-meter", "meter"},
		{"METER", "meter"},
		{"kilometer-per-hour", "kilometer-per-hour"},
		{"meter-per-second-squared", "meter-per-square-second"},
		{"meter-per-square-second", "meter-per-square-second"},
		{"square-meter", "square-meter"},
		{"gram-per-second-squared", "gram-per-second-squared"},
		{"liter-per-100-kilometer", "liter-per-100-kilometer"},
		{"kilosecond", "kilosecond"},
	}
	for _, c := range valid {
		u, err := ParseUnit(c.id)
		if err != nil {
			t.Errorf("ParseUnit(%q): %v", c.id, err)
			continue
		}
		if u.Identifier() != c.want {
			t.Errorf("ParseUnit(%q).Identifier() = %q, want %q", c.id, u.Identifier(), c.want)
		}
		if !u.Valid() {
			t.Errorf("ParseUnit(%q): not valid", c.id)
		}
	}
	for _, id := range []string{"", "smoot", "meter-per", "per-meter", "meter-per-second-per-second", "square-square-meter", "meter-per-0-kilometer", "meter-", "-meter"} {
		if _, err := ParseUnit(id); !errors.Is(err, ErrInvalidUnit) {
			t.Errorf("ParseUnit(%q): err = %v, want ErrInvalidUnit", id, err)
		}
	}
}

func TestDisplayName(t *testing.T) {
	en := mustFormatter(t, "en-US", Long)
	if got := en.DisplayName(Meter); got != "meters" {
		t.Errorf("DisplayName(Meter) = %q", got)
	}
	short := mustFormatter(t, "en-US", Short)
	if got := short.DisplayName(Meter); got != "m" {
		t.Errorf("short DisplayName(Meter) = %q", got)
	}
	u, err := ParseUnit("meter-per-second")
	if err != nil {
		t.Fatal(err)
	}
	if got := en.DisplayName(u); got != "meters per second" {
		t.Errorf("DisplayName(m/s) = %q", got)
	}
	if got := en.DisplayName(Unit{}); got != "" {
		t.Errorf("DisplayName(zero) = %q", got)
	}
}

func TestZeroUnit(t *testing.T) {
	en := mustFormatter(t, "en-US", Long)
	if got := en.Format(1.5, Unit{}); got != "1.5" {
		t.Errorf("Format(zero unit) = %q", got)
	}
}

func TestNewErrors(t *testing.T) {
	if _, err := New(locale.Locale{}, Long); err == nil {
		t.Error("New(zero locale): want error")
	}
	if _, err := New(locale.MustParse("en-US"), Width(9)); err == nil {
		t.Error("New(bad width): want error")
	}
}
