// Command datetime demonstrates cldrfmt date and time
// formatting: CLDR standard styles, a compiled LDML
// pattern, and AppendFormat.
//
// Run with: go run ./examples/datetime
package main

import (
	"fmt"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func main() {
	at := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)

	// Standard styles per locale.
	for _, tag := range []string{"en-US", "vi-VN", "de-DE", "ja-JP"} {
		loc := locale.MustParse(tag)
		s, err := datetime.FormatDateTime(loc, datetime.Full, datetime.Full, at)
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s: %s\n", tag, s)
	}

	// A compiled LDML pattern, reused across times.
	f, err := datetime.Compile(locale.MustParse("en-GB"), "EEEE d MMMM y, HH:mm:ss zzzz")
	if err != nil {
		panic(err)
	}
	fmt.Println(f.Format(at))

	// AppendFormat writes into a caller-owned buffer.
	buf := f.AppendFormat([]byte("at: "), at)
	fmt.Println(string(buf))
}
