// Regression 008: locale inheritance chain skipped
// parentLocales overrides and script parents.
//
// Bug: the generator built inheritance chains by plain
// subtag truncation, so zh-TW inherited Simplified
// Chinese (zh) data instead of zh-Hant. A maximize-first
// variant then skipped parentLocales overrides, so
// en-GB lost its en-001 parent and formatted dates in
// en-US order.
//
// Fix: generator commit f606095 (UTS #35 chain:
// parentLocales overrides at every step, otherwise
// maximized-form truncation).
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression008InheritanceChain(t *testing.T) {
	at := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	got, err := datetime.FormatDate(locale.MustParse("en-GB"), datetime.Full, at)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Wednesday, 9 December 2026"; got != want {
		t.Errorf("en-GB full date = %q, want %q", got, want)
	}

	f, err := datetime.Compile(locale.MustParse("zh-TW"), "G")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Format(at); got != "西元" {
		t.Errorf("zh-TW era = %q, want %q", got, "西元")
	}
}
