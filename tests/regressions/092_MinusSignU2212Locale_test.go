// Regression 092: parsing a negative year failed in
// locales whose minus sign is U+2212.
//
// Bug: the sign parser consumed the locale minus sign
// and then demanded a second U+2212, so input such as
// "−43" (U+2212) failed with "expected number" in sv-SE.
//
// Fix: a consumed locale minus sign is itself the sign;
// U+2212 remains accepted in every locale.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression092MinusSignU2212Locale(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("sv-SE-u-ca-iso8601"), "Y")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("−43")
	if err != nil {
		t.Fatal(err)
	}
	// ICU resolves a bare week year to the Monday of
	// its first week under the locale week rules.
	if want := time.Date(-44, 12, 24, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse(−43) = %v; want %v", got, want)
	}
	g, err := datetime.Compile(locale.MustParse("en-US"), "y-MM-dd")
	if err != nil {
		t.Fatal(err)
	}
	got, err = g.Parse("-44-03-15")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(-44, 3, 15, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse(-44-03-15) = %v; want %v", got, want)
	}
}
