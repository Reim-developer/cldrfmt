package number_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

// FuzzCompilePattern feeds hostile patterns to the
// compiler: compilation must return an error or a
// formatter that formats without panicking.
func FuzzCompilePattern(f *testing.F) {
	seeds := []string{
		"#,##0.###", "¤#,##0.00;(¤#,##0.00)", "#E0", ".00E0", "*x#,##0",
		"#,##,##0", "0.05", "'a'*x#,##0.00", "#,##0;(#,##0)", "", ";",
		"#,,##0", "#E#", "¤¤¤¤¤¤0", "'unterminated", "#,##0*", "@0",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	en := locale.MustParse("en-US")
	values := []float64{0, -0.0, 1.5, -1234.567, 999999, 5e-324, 1e21, math.NaN(), math.Inf(1), math.Inf(-1)}
	f.Fuzz(func(t *testing.T, pattern string) {
		formatter, err := number.Compile(en, pattern)
		if err != nil {
			return
		}
		for _, v := range values {
			_ = formatter.Format(v)
			_ = formatter.AppendFormat(nil, v)
		}
		if _, err := formatter.FormatDecimal("1234.5678"); err != nil {
			t.Fatalf("FormatDecimal: %v", err)
		}
	})
}

// FuzzFormatDecimal feeds hostile decimal strings to
// FormatDecimal: it must return an error or a result,
// never panic.
func FuzzFormatDecimal(f *testing.F) {
	for _, s := range []string{"0", "-0.00", "1.5e3", "abc", "1.2.3", "", "1e999999999", ".5", "5.", "+.5e-2"} {
		f.Add(s)
	}
	formatter, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = formatter.FormatDecimal(s)
	})
}
