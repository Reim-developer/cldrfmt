// Command unit demonstrates the unit package: catalog
// units at the three widths, plural-category
// agreement, compound units composed from parts,
// measure sequences, display names, and unit
// identifiers parsed from strings.
package main

import (
	"fmt"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func main() {
	en := locale.MustParse("en-US")

	// Widths and plural agreement.
	for _, w := range []unit.Width{unit.Long, unit.Short, unit.Narrow} {
		f, err := unit.New(en, w)
		must(err)
		fmt.Printf("Format(%v, 1, Meter) = %q\n", w, f.Format(1, unit.Meter))
		fmt.Printf("Format(%v, 1.5, Meter) = %q\n", w, f.Format(1.5, unit.Meter))
		fmt.Printf("Format(%v, 2, Meter) = %q\n", w, f.Format(2, unit.Meter))
	}

	// Catalog units across categories.
	f, err := unit.New(en, unit.Long)
	must(err)
	fmt.Printf("Format(21, Celsius) = %q\n", f.Format(21, unit.Celsius))
	fmt.Printf("Format(60, KilometerPerHour) = %q\n", f.Format(60, unit.KilometerPerHour))
	fmt.Printf("Format(2.5, Gigabyte) = %q\n", f.Format(2.5, unit.Gigabyte))

	// Compound units parsed from identifiers.
	for _, id := range []string{
		"kilogram-meter-per-second",
		"gram-per-second-squared",
		"liter-per-100-kilometer",
		"kilosecond",
	} {
		u, err := unit.ParseUnit(id)
		must(err)
		fmt.Printf("Format(5, %s) = %q\n", id, f.Format(5, u))
	}

	// Measure sequences truncate all but the last
	// measure and join with the unit list pattern.
	fmt.Printf("FormatMeasures(2h, 30m) = %q\n", f.FormatMeasures(
		unit.Measure{Value: 2, Unit: unit.Hour},
		unit.Measure{Value: 30, Unit: unit.Minute},
	))
	fmt.Printf("FormatMeasures(1.5h, 30.5m) = %q\n", f.FormatMeasures(
		unit.Measure{Value: 1.5, Unit: unit.Hour},
		unit.Measure{Value: 30.5, Unit: unit.Minute},
	))

	// Display names.
	fmt.Printf("DisplayName(Meter) = %q\n", f.DisplayName(unit.Meter))
	fs, err := unit.New(en, unit.Short)
	must(err)
	fmt.Printf("DisplayName(Short, Meter) = %q\n", fs.DisplayName(unit.Meter))

	// Locale digits, grouping, and plural agreement.
	ru, err := unit.New(locale.MustParse("ru-RU"), unit.Long)
	must(err)
	for _, v := range []float64{1, 2, 5, 21, 1234.5} {
		fmt.Printf("ru-RU Format(%v, Meter) = %q\n", v, ru.Format(v, unit.Meter))
	}
	ar, err := unit.New(locale.MustParse("ar-EG"), unit.Long)
	must(err)
	fmt.Printf("ar-EG Format(5, MeterSecond) = %q\n", ar.Format(5, mustUnit("meter-second")))
}

func mustUnit(id string) unit.Unit {
	u, err := unit.ParseUnit(id)
	must(err)
	return u
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
