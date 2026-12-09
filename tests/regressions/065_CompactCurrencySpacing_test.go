// Regression 065: compact currency spacing and
// latn-fallback compact tables were missing.
//
// Bug: id-ID compact currency rendered "Rp1,2 rb"
// where ICU renders "Rp\u00a01,2 rb": currency spacing
// inserts at a ¤ boundary adjacent to the number in
// compact patterns too. ar-EG compact currency fell
// back to plain rendering because the generated
// CurrencyCompact table was empty: ar carries
// currency compact patterns only under the latn
// numbering system while its default system is arab.
//
// Fix: compact currency rendering applies currency
// spacing at ¤ boundaries (unless an
// alphaNextToNumber variant already carries the
// space), and the generator falls back to the latn
// currency compact table.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression065CompactCurrencySpacing(t *testing.T) {
	id, err := number.NewCompactCurrency(locale.MustParse("id-ID"), number.CompactShort, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := id.Format(1234); got != "Rp\u00a01,2\u00a0rb" {
		t.Errorf("id-ID Format(1234) = %q, want %q", got, "Rp\u00a01,2\u00a0rb")
	}
	ar, err := number.NewCompactCurrency(locale.MustParse("ar-EG"), number.CompactShort, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := ar.Format(1234); got != "\u200f١٫٢\u00a0ألف\u00a0ج.م.\u200f" {
		t.Errorf("ar-EG Format(1234) = %q, want %q", got, "\u200f١٫٢\u00a0ألف\u00a0ج.م.\u200f")
	}
}
