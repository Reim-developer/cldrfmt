// Regression 071: number parsing rejected the ASCII
// space as a grouping separator.
//
// Bug: Parse("1 234.56") on an en-US decimal
// formatter returned 1 instead of 1234.56. The ICU
// OTHER_GROUPING_SEPARATORS and ALL_SEPARATORS sets
// include U+0020 (the UnicodeSet pattern begins with
// an escaped space), which the separator tables
// omitted.
//
// Fix: include U+0020 in the grouping separator set.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression071ParseSpaceGrouping(t *testing.T) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]float64{
		"1 234.56": 1234.56,
		"1234 .56": 1234.56,
		"12 34.56": 1234.56,
	} {
		v, err := f.Parse(in)
		if err != nil || v != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", in, v, err, want)
		}
	}
}
