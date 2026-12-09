// Regression 046: plural-count week formats matched
// as ordinary candidates.
//
// Bug: skeletons whose best match is a plural-count
// available format (yw, MMMMW) returned a pattern
// built from the count-other variant, but ICU
// rejects them ("Illegal datetime field: t") because
// the count placeholder is not a formattable field.
//
// Fix: count-variant candidates are marked during
// engine construction and a best match on one returns
// a SkeletonError. This test fails when count
// variants compete as ordinary candidates.
package regressions_test

import (
	"errors"
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression046CountVariantSkeletonError(t *testing.T) {
	en := locale.MustParse("en-US")
	for _, skel := range []string{"yw", "MMMMW"} {
		_, err := datetime.BestPattern(en, skel)
		if !errors.Is(err, datetime.ErrInvalidSkeleton) {
			t.Errorf("BestPattern(en-US, %q) error = %v, want ErrInvalidSkeleton", skel, err)
		}
		var skelErr *datetime.SkeletonError
		if !errors.As(err, &skelErr) {
			t.Errorf("BestPattern(en-US, %q) error type = %T, want *SkeletonError", skel, err)
		}
	}
}
