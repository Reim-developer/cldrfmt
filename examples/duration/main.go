// Command duration demonstrates the duration package:
// unit-based durations from time.Duration and from
// explicit fields, the three styles, and digital
// (h:mm:ss) durations.
package main

import (
	"fmt"
	"time"

	"github.com/Reim-developer/cldrfmt/duration"
	"github.com/Reim-developer/cldrfmt/locale"
)

func main() {
	en := locale.MustParse("en-US")
	f, err := duration.New(en)
	must(err)

	// Unit-based durations from time.Duration.
	for _, d := range []time.Duration{
		90 * time.Minute,
		2*time.Hour + 30*time.Minute + 15*time.Second,
		45 * time.Second,
		250 * time.Millisecond,
		-90 * time.Minute,
		0,
	} {
		s, err := f.Format(d, duration.Long)
		must(err)
		fmt.Printf("Format(%v, Long) = %q\n", d, s)
	}

	// Styles.
	d := 2*time.Hour + 30*time.Minute
	for _, style := range []duration.Style{duration.Long, duration.Short, duration.Narrow} {
		s, err := f.Format(d, style)
		must(err)
		fmt.Printf("Format(2h30m, %v) = %q\n", style, s)
	}

	// Explicit fields, including fractional seconds.
	s, err := f.FormatFields(duration.Fields{
		Years: 1, Months: 2, Days: 3, Hours: 4, Minutes: 5, Seconds: 6.5,
	}, duration.Long)
	must(err)
	fmt.Printf("FormatFields(1y2mo3d4h5m6.5s) = %q\n", s)

	// Digital durations.
	for _, d := range []time.Duration{
		90 * time.Minute,
		45 * time.Second,
		1500 * time.Millisecond,
		26 * time.Hour,
		-90 * time.Minute,
		0,
	} {
		fmt.Printf("FormatDigital(%v) = %q\n", d, f.FormatDigital(d))
	}

	// Other locales.
	ru, err := duration.New(locale.MustParse("ru-RU"))
	must(err)
	s, err = ru.Format(2*time.Hour+30*time.Minute, duration.Long)
	must(err)
	fmt.Printf("ru-RU Format(2h30m, Long) = %q\n", s)
	lt, err := duration.New(locale.MustParse("lt-LT"))
	must(err)
	fmt.Printf("lt-LT FormatDigital(90m) = %q\n", lt.FormatDigital(90*time.Minute))
	fi, err := duration.New(locale.MustParse("fi-FI"))
	must(err)
	fmt.Printf("fi-FI FormatDigital(0) = %q\n", fi.FormatDigital(0))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
