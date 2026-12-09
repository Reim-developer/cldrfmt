// Command datetimeparse demonstrates datetime
// parsing: localized text parsed back to time.Time
// against a compiled LDML pattern, with ICU lenient
// field resolution, two-digit-year pivoting, zone
// name and offset parsing, and typed errors carrying
// byte positions.
package main

import (
	"fmt"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func must(f *datetime.Formatter, err error) *datetime.Formatter {
	if err != nil {
		panic(err)
	}
	return f
}

func show(label string, t time.Time, err error) {
	if err != nil {
		fmt.Printf("%s: error %v\n", label, err)
		return
	}
	fmt.Printf("%s: %s\n", label, t.Format(time.RFC3339Nano))
}

func main() {
	en := locale.MustParse("en-US")
	de := locale.MustParse("de-DE")

	f := must(datetime.Compile(en, "EEEE, MMMM d, y h:mm a"))
	t, err := f.Parse("Wednesday, December 9, 2026 1:30 PM")
	show("named fields", t, err)

	compact := must(datetime.Compile(en, "yyMMdd"))
	t, err = compact.Parse("261209")
	show("two-digit year pivot", t, err)

	zoned := must(datetime.Compile(en, "yyyy-MM-dd HH:mm zzzz"))
	t, err = zoned.Parse("2026-12-09 08:30 Eastern Standard Time")
	show("zone name", t, err)

	iso := must(datetime.Compile(en, "yyyy-MM-dd HH:mm:ss.SSSXXX"))
	t, err = iso.Parse("2026-12-09 13:30:45.250+07:00")
	show("ISO offset", t, err)

	german := must(datetime.Compile(de, "dd.MM.yyyy HH:mm"))
	t, n, err := german.ParsePrefix("09.12.2026 13:30 Uhr", time.UTC)
	fmt.Printf("prefix: %s consumed %d err %v\n", t.Format(time.RFC3339Nano), n, err)

	t, err = datetime.ParseDate(en, datetime.Long, "December 9, 2026")
	show("standard date", t, err)

	lenient := must(datetime.Compile(en, "yyyy-MM-dd"))
	t, err = lenient.Parse("2026-02-30")
	show("lenient overflow", t, err)

	if _, err := f.Parse("Wednesday, Smarch 9, 2026 1:30 PM"); err != nil {
		fmt.Println("error:", err)
	}
}
