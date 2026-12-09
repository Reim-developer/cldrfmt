// Regression 045: numeric weekday requests kept the
// pattern weekday character.
//
// Bug: fr-FR yMde produced a textual E weekday, but
// ICU converts a pattern E field to the numeric e
// field when the skeleton requests e or c with a
// numeric length: "e dd/MM/y".
//
// Fix: weekday adjustment maps pattern E to e for
// numeric e and c requests and keeps the pattern
// character otherwise. This test fails against
// character-preserving adjustment.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression045WeekdayNumericSubstitution(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fr-FR"), "yMde")
	if err != nil {
		t.Fatal(err)
	}
	if want := "e dd/MM/y"; got != want {
		t.Errorf("BestPattern(fr-FR, yMde) = %q, want %q", got, want)
	}
}
