package unit_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

// FuzzParseUnit feeds hostile identifiers to the
// parser: parsing must return an error or a unit
// that formats without panicking at every width.
func FuzzParseUnit(f *testing.F) {
	seeds := []string{
		"meter", "kilogram-meter-per-second", "square-meter",
		"meter-per-second-squared", "liter-per-100-kilometer",
		"kilosecond", "gibibyte-per-second", "smoot", "",
		"-per-", "square-", "meter-per-per-second",
		"cubic-parsec-per-fortnight", "METER", "meter--second",
		"per-meter", "meter-per", "10p3meter", "milli-kilogram",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	locales := []locale.Locale{
		locale.MustParse("en-US"), locale.MustParse("ar-EG"),
		locale.MustParse("fr-FR"), locale.MustParse("si-LK"),
		locale.MustParse("he-IL"), locale.MustParse("de-DE"),
	}
	values := []float64{0, 1, 1.5, -2.5, 999999.999, 1e21, math.NaN(), math.Inf(1), math.Inf(-1)}
	f.Fuzz(func(t *testing.T, id string) {
		u, err := unit.ParseUnit(id)
		if err != nil {
			return
		}
		for _, loc := range locales {
			for _, w := range []unit.Width{unit.Long, unit.Short, unit.Narrow} {
				formatter, err := unit.New(loc, w)
				if err != nil {
					t.Fatal(err)
				}
				for _, v := range values {
					_ = formatter.Format(v, u)
					_ = formatter.AppendFormat(nil, v, u)
				}
				_ = formatter.DisplayName(u)
				_ = formatter.FormatMeasures(
					unit.Measure{Value: 1.5, Unit: u},
					unit.Measure{Value: 2, Unit: u},
				)
			}
		}
	})
}

// FuzzFormat formats hostile values in catalog units
// across locales and widths: formatting must never
// panic.
func FuzzFormat(f *testing.F) {
	f.Add(1.5, uint8(0), uint8(0))
	f.Add(-0.0005, uint8(3), uint8(2))
	f.Add(1e21, uint8(7), uint8(1))
	tags := []string{"en-US", "ru-RU", "ar-EG", "fr-FR", "pt-BR", "hi-IN", "zh-TW", "bn-BD"}
	units := []unit.Unit{
		unit.Meter, unit.Kilogram, unit.Second, unit.Percent,
		unit.Celsius, unit.Gigabyte, unit.KilowattHour, unit.DotPerCentimeter,
	}
	f.Fuzz(func(t *testing.T, v float64, li, ui uint8) {
		loc := locale.MustParse(tags[int(li)%len(tags)])
		u := units[int(ui)%len(units)]
		for _, w := range []unit.Width{unit.Long, unit.Short, unit.Narrow} {
			formatter, err := unit.New(loc, w)
			if err != nil {
				t.Fatal(err)
			}
			_ = formatter.Format(v, u)
		}
	})
}
