// Regression 007: flexible day period field B was
// unsupported, and its rules resolved to the root
// am/pm set for locales such as zh-TW.
//
// Bug: zh-Hant standard time patterns use the B field
// ("Bh:mm:ss [zzzz]"), which the compiler rejected.
// After adding B, rule resolution followed the
// inheritance chain only, missing the language-level
// rule set (zh), so zh-TW rendered am/pm names instead
// of flexible periods such as 凌晨 and 中午.
//
// Fix: formatter commit 70f0251 (B field) and generator
// commit f606095 (day period rules with language
// fallback).
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression007FlexibleDayPeriod(t *testing.T) {
	cases := []struct {
		tag  string
		hour int
		want string
	}{
		{"en-US", 0, "in the morning"},
		{"en-US", 12, "noon"},
		{"en-US", 21, "at night"},
		{"zh-TW", 0, "凌晨"},
		{"zh-TW", 12, "中午"},
		{"vi-VN", 0, "đêm"},
		{"vi-VN", 21, "đêm"},
	}
	for _, tc := range cases {
		f, err := datetime.Compile(locale.MustParse(tc.tag), "B")
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 15, tc.hour, 30, 0, 0, time.UTC)
		if got := f.Format(at); got != tc.want {
			t.Errorf("%s B at %02d:30 = %q, want %q", tc.tag, tc.hour, got, tc.want)
		}
	}
}
