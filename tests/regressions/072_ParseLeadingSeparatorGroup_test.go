// Regression 072: number parsing dropped the digit
// group after a leading grouping separator.
//
// Bug: Parse(",2.34") returned 0 instead of 2 and
// Parse(",1E2") returned 0 instead of 100. The
// decimal matcher's end handling removed the final
// one-digit group even when the preceding group was
// the empty group before a leading separator; ICU
// keeps the digits in that case and removes them
// only when a non-empty group precedes.
//
// Fix: remove the trailing group only when the
// preceding group is non-empty.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression072ParseLeadingSeparatorGroup(t *testing.T) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want float64
		n    int
	}{
		{",2.34", 2, 2},
		{",1E2", 100, 4},
		{"1,2.34", 1, 1},
		{",12,3.4", 12, 3},
	}
	for _, c := range cases {
		v, n, err := f.ParsePrefix(c.in)
		if err != nil || v != c.want || n != c.n {
			t.Errorf("ParsePrefix(%q) = %v, %d, %v; want %v, %d", c.in, v, n, err, c.want, c.n)
		}
	}
}
