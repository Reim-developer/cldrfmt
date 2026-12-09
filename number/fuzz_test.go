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

// FuzzParse feeds hostile text to the parsers: parsing
// must return a value or an error, never panic, and
// Parse, ParsePrefix, and ParseExact must agree.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"1,234.56", "$1,234.56", "($1,234.56)", "50%", "1.2K", "1.23E4",
		",2.34", "1 234.56", "NaN", "-∞", "١٢٣٤٫٥٦", "", "-", "abc",
		"1E1000000000", "1,2,3.45", "USD 1,234.56", "1.2 thousand",
	} {
		f.Add(s)
	}
	en := locale.MustParse("en-US")
	de := locale.MustParse("de-DE")
	ar := locale.MustParse("ar-EG")
	formatters := []*number.Formatter{}
	for _, mk := range []func() (*number.Formatter, error){
		func() (*number.Formatter, error) { return number.NewDecimal(en) },
		func() (*number.Formatter, error) { return number.NewCurrency(en, "USD") },
		func() (*number.Formatter, error) { return number.NewAccounting(en, "USD") },
		func() (*number.Formatter, error) { return number.NewPercent(en) },
		func() (*number.Formatter, error) { return number.NewScientific(en) },
		func() (*number.Formatter, error) { return number.NewCompact(en, number.CompactShort) },
		func() (*number.Formatter, error) { return number.NewCompactCurrency(en, number.CompactShort, "USD") },
		func() (*number.Formatter, error) { return number.NewDecimal(de) },
		func() (*number.Formatter, error) { return number.NewDecimal(ar) },
	} {
		formatter, err := mk()
		if err != nil {
			f.Fatal(err)
		}
		formatters = append(formatters, formatter)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, formatter := range formatters {
			v, n, err := formatter.ParsePrefix(s)
			exact, exactErr := formatter.ParseExact(s)
			if (err == nil) != (exactErr == nil) {
				t.Fatalf("ParsePrefix(%q) err=%v, ParseExact err=%v", s, err, exactErr)
			}
			if err != nil {
				continue
			}
			if n < 0 || n > len(s) {
				t.Fatalf("ParsePrefix(%q) consumed %d", s, n)
			}
			switch exact {
			case "NaN":
				if !math.IsNaN(v) {
					t.Fatalf("Parse(%q) = %v, exact NaN", s, v)
				}
			case "Infinity":
				if !math.IsInf(v, 1) {
					t.Fatalf("Parse(%q) = %v, exact Infinity", s, v)
				}
			case "-Infinity":
				if !math.IsInf(v, -1) {
					t.Fatalf("Parse(%q) = %v, exact -Infinity", s, v)
				}
			}
		}
	})
}

// FuzzParseRoundTrip checks format -> parse -> format
// stability for exact decimal inputs.
func FuzzParseRoundTrip(f *testing.F) {
	for _, s := range []string{"0", "1.5", "1234.5678", "-987.65", "1e21", "5e-10", "999999999"} {
		f.Add(s)
	}
	en := locale.MustParse("en-US")
	formatters := []*number.Formatter{}
	for _, mk := range []func() (*number.Formatter, error){
		func() (*number.Formatter, error) { return number.NewDecimal(en) },
		func() (*number.Formatter, error) { return number.NewCurrency(en, "USD") },
		func() (*number.Formatter, error) { return number.NewPercent(en) },
		func() (*number.Formatter, error) { return number.NewScientific(en) },
		func() (*number.Formatter, error) { return number.NewCompact(en, number.CompactShort) },
	} {
		formatter, err := mk()
		if err != nil {
			f.Fatal(err)
		}
		formatters = append(formatters, formatter)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, formatter := range formatters {
			formatted, err := formatter.FormatDecimal(s)
			if err != nil {
				continue
			}
			exact, err := formatter.ParseExact(formatted)
			if err != nil {
				t.Fatalf("ParseExact(%q) from %q: %v", formatted, s, err)
			}
			if exact == "NaN" || exact == "Infinity" || exact == "-Infinity" {
				continue
			}
			if exact == "-0" {
				// FormatDecimal treats an exact zero
				// as positive (BigDecimal semantics);
				// the float path preserves the sign.
				v, err := formatter.Parse(formatted)
				if err != nil {
					t.Fatalf("Parse(%q): %v", formatted, err)
				}
				if got := formatter.Format(v); got != formatted {
					t.Fatalf("round trip %q -> %q -> %v -> %q", s, formatted, v, got)
				}
				continue
			}
			again, err := formatter.FormatDecimal(exact)
			if err != nil {
				// ParseExact's range exceeds
				// FormatDecimal's exponent cap.
				continue
			}
			if again != formatted {
				t.Fatalf("round trip %q -> %q -> %q -> %q", s, formatted, exact, again)
			}
		}
	})
}
