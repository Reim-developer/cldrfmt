// Regression 067: skeleton zone and hour lengths
// followed the wrong candidate in vi-VN.
//
// Bug: BestPattern("vi-VN", "Hmz") returned
// "H:mm z" where ICU returns "HH:mm z". A flat
// zone-char mismatch penalty made the Hm candidate
// (zone missing) beat the Hmv candidate, whose
// pattern carries the two-digit hour.
//
// Fix: the ICU type-value distance scores the z/v
// zone difference at 32, so the Hmv candidate wins
// and its pattern hour length is kept.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression067SkeletonZoneHour(t *testing.T) {
	for _, tc := range []struct{ loc, skel, want string }{
		{"vi-VN", "Hmz", "HH:mm z"},
		{"vi-VN", "Hm", "H:mm"},
		{"en-US", "yQ", "QQQ y"},
	} {
		got, err := datetime.BestPattern(locale.MustParse(tc.loc), tc.skel)
		if err != nil {
			t.Fatalf("BestPattern(%s, %q): %v", tc.loc, tc.skel, err)
		}
		if got != tc.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", tc.loc, tc.skel, got, tc.want)
		}
	}
}
