// Regression 080: offset-first GMT formats and
// empty GMT prefixes broke zone parsing.
//
// Bug: fa-IR renders GMT offsets offset-first
// ("+1" in Persian digits followed by the GMT
// suffix). Parsing that text produced offset 0:
// the GMT parser matched the format's empty prefix
// and returned a bare zero offset. The same empty
// prefix made pt-BR zone parsing succeed without
// consuming any input, so unknown zone text was
// accepted as offset zero.
//
// Fix: an empty GMT prefix never matches bare; an
// offset-first GMT format parses the signed offset
// (with leading bidi marks skipped) and then the
// suffix.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression080OffsetFirstGMT(t *testing.T) {
	fa, err := datetime.Compile(locale.MustParse("fa-IR-u-ca-gregory"), "yyyy-MM-dd HH:mm z")
	if err != nil {
		t.Fatal(err)
	}
	got, err := fa.Parse("۲۰۲۶-۱۲-۰۹ ۱۴:۳۰ ‏+۱ گرینویچ")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("fa Parse = %v; want %v", got, want)
	}
	pt, err := datetime.Compile(locale.MustParse("pt-BR"), "yyyy-MM-dd HH:mm z")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pt.Parse("2026-12-09 13:30 EST"); err == nil {
		t.Errorf("pt-BR Parse with unknown zone EST succeeded; want error")
	}
}
