// Regression 087: a bare GMT prefix did not
// consume a following sign rune.
//
// Bug: parsing the fi-FI zzzz text "UTC-yleisaika"
// consumed only "UTC". ICU consumes "UTC-": its GMT
// parser consumes the sign even when no offset
// digits follow. The instant agreed; the consumed
// length did not.
//
// Fix: a bare GMT prefix consumes one following
// sign rune when no offset parses.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression087GMTBareSign(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("fi-FI"), "H.mm.ss zzzz")
	if err != nil {
		t.Fatal(err)
	}
	_, n, err := f.ParsePrefix("13.30.45 UTC-yleisaika", nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 13 {
		t.Errorf("ParsePrefix consumed %d bytes; want 13", n)
	}
}
