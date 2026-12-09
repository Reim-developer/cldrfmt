// Command skeleton demonstrates CLDR skeleton
// matching: BestPattern resolves an LDML skeleton
// (a field set such as yMMMdHm) to the best locale
// pattern, and CompileSkeleton formats with it
// directly.
//
// Run with: go run ./examples/skeleton
package main

import (
	"fmt"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func main() {
	at := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)

	// The same skeleton resolves to different patterns
	// per locale; j follows the locale hour cycle.
	for _, tag := range []string{"en-US", "en-GB", "de-DE", "ja-JP", "vi-VN"} {
		loc := locale.MustParse(tag)
		pattern, err := datetime.BestPattern(loc, "yMMMdHm")
		if err != nil {
			panic(err)
		}
		f, err := datetime.CompileSkeleton(loc, "yMMMdHm")
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s: %-24s %s\n", tag, pattern, f.Format(at))
	}

	// jms requests the locale-preferred hour field
	// with minutes and seconds.
	for _, tag := range []string{"en-US", "de-DE"} {
		loc := locale.MustParse(tag)
		pattern, err := datetime.BestPattern(loc, "jms")
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s jms: %s\n", tag, pattern)
	}

	// Invalid skeletons return a typed error.
	_, err := datetime.BestPattern(locale.MustParse("en-US"), "yY")
	fmt.Printf("yY: %v\n", err)
}
