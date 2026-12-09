// Regression 001: likely-subtag maximization dropped
// compound keys.
//
// Bug: internal/gen filtered the CLDR likelySubtags table
// by splitting keys on "_", but CLDR 49 writes keys with
// hyphens ("zh-Hant"). The generated subset kept only
// bare-language keys, so maximization silently failed for
// tags needing compound lookups: Parse("en") resolved to
// en-GB instead of en-US, Parse("zh-Hant") to zh-CN
// instead of zh-TW, and Parse("und") errored.
//
// Fix: generator commit "Fix likelySubtags subset
// normalization in generator" (hyphen-aware language
// extraction, underscore normalization of keys/values).
// This test fails against the pre-fix generated table
// and passes after regeneration.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression001LikelySubtagsMaximization(t *testing.T) {
	cases := map[string]string{
		"en":      "en-US",
		"zh-Hant": "zh-TW",
		"zh-HK":   "zh-TW",
		"und":     "en-US",
	}
	for in, want := range cases {
		loc, err := locale.Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error %v", in, err)
			continue
		}
		if loc.Tag() != want {
			t.Errorf("Parse(%q) = %q, want %q", in, loc.Tag(), want)
		}
	}
}
