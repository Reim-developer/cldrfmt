// Regression 104: the units list type fell back
// through widths in the wrong candidate order.
//
// Bug: Format(de-DE, Units, Wide, ["a" "b"]) returned
// "a und b", but ICU returns "a, b": the unit-short
// two pattern precedes the standard-wide pattern in
// ICU's candidate order for the units type. The
// end part follows a different candidate than the
// two part (bg units-narrow end is the unit-short
// end while its two is the standard-wide two).
//
// Fix: resolve each list part over the ICU candidate
// sequence for its type and width.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/list"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression104ListUnitsCandidateOrder(t *testing.T) {
	f, err := list.New(locale.MustParse("de-DE"), list.Units, list.Wide)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format([]string{"a", "b"}), "a, b"; got != want {
		t.Errorf("Format(de-DE, Units, Wide) = %q, want %q", got, want)
	}
	f, err = list.New(locale.MustParse("bg-BG"), list.Units, list.Narrow)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format([]string{"a", "b"}), "a и b"; got != want {
		t.Errorf("Format(bg-BG, Units, Narrow, 2) = %q, want %q", got, want)
	}
	if got, want := f.Format([]string{"a", "b", "c"}), "a, b, c"; got != want {
		t.Errorf("Format(bg-BG, Units, Narrow, 3) = %q, want %q", got, want)
	}
	f, err = list.New(locale.MustParse("ms-MY"), list.Units, list.Short)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format([]string{"a", "b"}), "a dan b"; got != want {
		t.Errorf("Format(ms-MY, Units, Short) = %q, want %q", got, want)
	}
}
