// Command plural demonstrates CLDR plural category
// selection: cardinal and ordinal categories for decimal
// strings (which preserve visible fraction digits) and
// for float64 values.
package main

import (
	"fmt"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func main() {
	ru := locale.MustParse("ru-RU")
	for _, v := range []string{"1", "3", "5", "21", "1.5", "1.50"} {
		cat, err := plural.Select(ru, plural.Cardinal, v)
		if err != nil {
			panic(err)
		}
		fmt.Printf("ru cardinal %s -> %s\n", v, cat)
	}
	en := locale.MustParse("en-US")
	for _, v := range []string{"1", "2", "3", "4", "23"} {
		cat, err := plural.Select(en, plural.Ordinal, v)
		if err != nil {
			panic(err)
		}
		fmt.Printf("en ordinal %s -> %s\n", v, cat)
	}
	ar := locale.MustParse("ar-EG")
	cat, err := plural.SelectFloat(ar, plural.Cardinal, 103.0)
	if err != nil {
		panic(err)
	}
	fmt.Printf("ar cardinal 103.0 -> %s\n", cat)
}
