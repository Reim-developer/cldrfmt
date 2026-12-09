// Command number demonstrates the number package:
// locale decimal, percent, currency, accounting,
// scientific, and compact formatting, custom LDML
// patterns, and exact decimal-string input.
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
	hi := locale.MustParse("hi-IN")
	ar := locale.MustParse("ar-EG")

	dec := must(number.NewDecimal(en))
	fmt.Println("decimal en:", dec.Format(1234567.891))
	fmt.Println("decimal hi (Indian grouping):", must(number.NewDecimal(hi)).Format(12345678.9))
	fmt.Println("decimal ar (Arabic-Indic digits):", must(number.NewDecimal(ar)).Format(1234.5))

	pct := must(number.NewPercent(en))
	fmt.Println("percent:", pct.Format(0.02675))

	usd := must(number.NewCurrency(en, "USD"))
	fmt.Println("currency USD:", usd.Format(1234.5))
	eur := must(number.NewCurrency(de, "EUR"))
	fmt.Println("currency EUR de:", eur.Format(1234.5))
	acct := must(number.NewAccounting(en, "USD"))
	fmt.Println("accounting:", acct.Format(-1234.5))

	sci := must(number.NewScientific(en))
	fmt.Println("scientific:", sci.Format(12345))

	compact := must(number.NewCompact(en, number.CompactShort))
	fmt.Println("compact:", compact.Format(1234567), compact.Format(999950))
	compactCur := must(number.NewCompactCurrency(en, number.CompactShort, "USD"))
	fmt.Println("compact currency:", compactCur.Format(1234))

	custom := must(number.Compile(en, "#,##0.00;(#,##0.00)"))
	fmt.Println("custom pattern:", custom.Format(-1234.5))

	exact, err := dec.FormatDecimal("123456789012345678901234567890.5")
	if err != nil {
		panic(err)
	}
	fmt.Println("exact decimal string:", exact)
}
