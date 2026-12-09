// Command relativetime demonstrates the relativetime
// package: the auto form with its relative
// substitutions ("yesterday", "today", "tomorrow"), the
// numeric form, the directional form with an explicit
// direction, absolute forms and unit display names,
// styles, and locale quantity formatting with
// plural-category agreement.
package main

import (
	"fmt"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func main() {
	en := locale.MustParse("en-US")

	// Auto form: signed quantity, relative forms at
	// -1, 0, and 1.
	for _, q := range []float64{-2, -1, 0, 1, 3} {
		s, err := relativetime.Format(en, relativetime.Long, q, relativetime.Day)
		must(err)
		fmt.Printf("Format(%v, Day) = %q\n", q, s)
	}

	// Numeric form: signed quantity, always numeric.
	s, err := relativetime.FormatNumeric(en, relativetime.Long, -1, relativetime.Day)
	must(err)
	fmt.Printf("FormatNumeric(-1, Day) = %q\n", s)
	s, err = relativetime.FormatNumeric(en, relativetime.Long, 1000, relativetime.Day)
	must(err)
	fmt.Printf("FormatNumeric(1000, Day) = %q\n", s)

	// Directional form: explicit direction.
	s, err = relativetime.FormatDirectional(en, relativetime.Long, 2, relativetime.Last, relativetime.Week)
	must(err)
	fmt.Printf("FormatDirectional(2, Last, Week) = %q\n", s)

	// Styles.
	for _, style := range []relativetime.Style{relativetime.Long, relativetime.Short, relativetime.Narrow} {
		s, err = relativetime.FormatNumeric(en, style, 2, relativetime.Year)
		must(err)
		fmt.Printf("FormatNumeric(2, %v, Year) = %q\n", style, s)
	}

	// Absolute forms and display names.
	abs, ok, err := relativetime.FormatAbsolute(en, relativetime.Long, relativetime.Next, relativetime.Month)
	must(err)
	fmt.Printf("FormatAbsolute(Next, Month) = %q, %v\n", abs, ok)
	f, err := relativetime.New(en, relativetime.Long)
	must(err)
	name, err := f.UnitDisplayName(relativetime.Quarter)
	must(err)
	fmt.Printf("UnitDisplayName(Quarter) = %q\n", name)

	// Locale quantity formatting and plural agreement.
	ru := locale.MustParse("ru-RU")
	for _, q := range []float64{1, 2, 5, 21} {
		s, err = relativetime.FormatNumeric(ru, relativetime.Long, q, relativetime.Day)
		must(err)
		fmt.Printf("ru-RU FormatNumeric(%v, Day) = %q\n", q, s)
	}
	ar := locale.MustParse("ar-EG")
	s, err = relativetime.FormatNumeric(ar, relativetime.Long, 1000, relativetime.Day)
	must(err)
	fmt.Printf("ar-EG FormatNumeric(1000, Day) = %q\n", s)
	hi := locale.MustParse("hi-IN")
	s, err = relativetime.FormatNumeric(hi, relativetime.Long, 100000, relativetime.Day)
	must(err)
	fmt.Printf("hi-IN FormatNumeric(100000, Day) = %q\n", s)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
