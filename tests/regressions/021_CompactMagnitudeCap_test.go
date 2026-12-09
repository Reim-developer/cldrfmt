// Regression 021: compact magnitudes were capped at
// 10^14 for every locale.
//
// Bug: compact pattern selection clamped the magnitude
// exponent to 14, the largest CLDR magnitude for most
// locales. Japanese compact data runs to 10^19 (京 at
// 10^16), so ja-JP compact 1e18 rendered with the
// 10^14 pattern as "1,000,000兆" instead of ICU's
// "100京".
//
// Fix: clamp to the largest magnitude present in the
// locale's compact table. This test fails against the
// fixed 10^14 cap and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression021CompactMagnitudeCap(t *testing.T) {
	f, err := number.NewCompact(locale.MustParse("ja-JP"), number.CompactShort)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Format(1e18); got != "100京" {
		t.Errorf("ja compact 1e18 = %q, want 100京", got)
	}
	if got := f.Format(1e16); got != "1京" {
		t.Errorf("ja compact 1e16 = %q, want 1京", got)
	}
	en, err := number.NewCompact(locale.MustParse("en-US"), number.CompactShort)
	if err != nil {
		t.Fatal(err)
	}
	if got := en.Format(1e18); got != "1,000,000T" {
		t.Errorf("en compact 1e18 = %q, want 1,000,000T", got)
	}
}
