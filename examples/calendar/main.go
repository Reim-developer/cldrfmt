// Command calendar demonstrates cldrfmt non-Gregorian
// calendars: CLDR default-calendar selection, the BCP 47
// -u-ca- calendar keyword, era and cyclic year names,
// and parsing in the selected calendar.
//
// Run with: go run ./examples/calendar
package main

import (
	"fmt"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func main() {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	// Default calendars: th-TH formats in the Buddhist
	// calendar and fa-IR in the Persian calendar unless
	// the tag selects another calendar.
	for _, tag := range []string{"th-TH", "th-TH-u-ca-gregory", "fa-IR", "ja-JP-u-ca-japanese", "zh-CN-u-ca-chinese", "en-US-u-ca-hebrew", "en-US-u-ca-islamic-umalqura"} {
		loc := locale.MustParse(tag)
		s, err := datetime.FormatDate(loc, datetime.Full, at)
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s (%s): %s\n", tag, loc.Calendar(), s)
	}

	// Era and cyclic year names through a compiled
	// pattern: the Japanese era for 2026 is Reiwa 8.
	f, err := datetime.Compile(locale.MustParse("ja-JP-u-ca-japanese"), "GGGG y年M月d日")
	if err != nil {
		panic(err)
	}
	fmt.Println(f.Format(at))

	// Parsing resolves fields in the selected
	// calendar: the Buddhist year 2569 is 2026.
	loc := locale.MustParse("th-TH")
	parsed, err := datetime.ParseDate(loc, datetime.Short, "15/6/2569")
	if err != nil {
		panic(err)
	}
	fmt.Println(parsed.Format("2006-01-02"))
}
