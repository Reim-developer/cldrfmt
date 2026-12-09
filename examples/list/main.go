// Command list demonstrates the list package: the
// standard, or, and units list types at the three
// widths, and the edge cases of zero, one, and two
// items.
package main

import (
	"fmt"

	"github.com/Reim-developer/cldrfmt/list"
	"github.com/Reim-developer/cldrfmt/locale"
)

func main() {
	en := locale.MustParse("en-US")
	items := []string{"apples", "bananas", "cherries", "dates"}

	// Types.
	for _, typ := range []list.Type{list.And, list.Or, list.Units} {
		f, err := list.New(en, typ, list.Wide)
		must(err)
		fmt.Printf("Format(%v, Wide) = %q\n", typ, f.Format(items))
	}

	// Widths.
	for _, w := range []list.Width{list.Wide, list.Short, list.Narrow} {
		f, err := list.New(en, list.And, w)
		must(err)
		fmt.Printf("Format(And, %v) = %q\n", w, f.Format(items))
	}

	// Edge cases.
	f, err := list.New(en, list.And, list.Wide)
	must(err)
	fmt.Printf("Format([]) = %q\n", f.Format(nil))
	fmt.Printf("Format([one]) = %q\n", f.Format([]string{"one"}))
	fmt.Printf("Format([one two]) = %q\n", f.Format([]string{"one", "two"}))
	fmt.Printf("Format([\"\" two]) = %q\n", f.Format([]string{"", "two"}))

	// Other locales.
	de, err := list.New(locale.MustParse("de-DE"), list.And, list.Wide)
	must(err)
	fmt.Printf("de-DE Format = %q\n", de.Format([]string{"Äpfel", "Birnen", "Kirschen"}))
	ja, err := list.New(locale.MustParse("ja-JP"), list.And, list.Wide)
	must(err)
	fmt.Printf("ja-JP Format = %q\n", ja.Format([]string{"りんご", "バナナ", "さくらんぼ"}))
	ar, err := list.New(locale.MustParse("ar-EG"), list.Or, list.Wide)
	must(err)
	fmt.Printf("ar-EG Format(Or) = %q\n", ar.Format([]string{"تفاح", "موز", "كرز"}))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
