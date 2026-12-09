// Command numberparse demonstrates number parsing:
// localized decimal, currency, percent, accounting,
// and compact text parsed back to float64 and exact
// decimal values, with ICU lenient grouping and
// prefix consumption.
package main

import (
	"fmt"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func must(f *number.Formatter, err error) *number.Formatter {
	if err != nil {
		panic(err)
	}
	return f
}

func main() {
	en := locale.MustParse("en-US")
	de := locale.MustParse("de-DE")

	dec := must(number.NewDecimal(en))
	v, n, err := dec.ParsePrefix("1,234.56 USD")
	fmt.Printf("decimal prefix: %v consumed %d err %v\n", v, n, err)
	fmt.Println("lenient grouping:", must2(dec.Parse("1 234.56")))

	cur := must(number.NewCurrency(en, "USD"))
	fmt.Println("currency:", must2(cur.Parse("USD 1,234.56")))
	fmt.Println("currency exact:", must2(cur.ParseExact("$1,234.5600")))

	acct := must(number.NewAccounting(en, "USD"))
	fmt.Println("accounting:", must2(acct.Parse("($1,234.56)")))

	pct := must(number.NewPercent(en))
	fmt.Println("percent:", must2(pct.Parse("50%")))

	decDE := must(number.NewDecimal(de))
	fmt.Println("german decimal:", must2(decDE.Parse("1.234,56")))

	compact := must(number.NewCompact(en, number.CompactShort))
	fmt.Println("compact:", must2(compact.Parse("1.2M")))

	if _, err := dec.Parse("abc"); err != nil {
		fmt.Println("error:", err)
	}
}

func must2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
