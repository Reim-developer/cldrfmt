package number

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
)

func mustParseLocale(t *testing.T, tag string) locale.Locale {
	t.Helper()
	loc, err := locale.Parse(tag)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseDecimal(t *testing.T) {
	en := mustParseLocale(t, "en-US")
	f, err := NewDecimal(en)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want float64
		n    int
	}{
		{"1,234.56", 1234.56, 8},
		{"1,23,4567.89", 1234567.89, 12},
		{"1,2,3.45", 1, 1},
		{",123.45", 123.45, 7},
		{"123,.45", 123.45, 7},
		{"1,,234.56", 1234.56, 9},
		{"1 234.56", 1234.56, 8},
		{"1.234,56", 1.234, 5},
		{"1234,56", 123456, 7},
		{"1,234.5,6", 1234.5, 7},
		{",,123", 123, 5},
		{"123,,", 123, 3},
		{"1,234.", 1234, 6},
		{".56", 0.56, 3},
		{"1234.", 1234, 5},
		{" 1234.56", 1234.56, 8},
		{"1234.56abc", 1234.56, 7},
		{"--1234", -1234, 6},
		{"+-1234.56", -1234.56, 9},
		{"-+1234.56", -1234.56, 9},
		{"1.23E4", 12300, 6},
		{"1.23e4", 12300, 6},
		{"1.23E", 1.23, 4},
		{"1.23 E4", 12300, 7},
		{"1.23E 4", 1.23, 4},
		{"1,234E2", 123400, 7},
		{"12abc34", 12, 2},
		{"1234 .56", 1234.56, 8},
		{"1234. 56", 1234, 5},
		{",12,3.4", 12, 3},
		{"1,2.34", 1, 1},
		{",2.34", 2, 2},
		{",,12.5", 12.5, 6},
		{"1,,,2", 1, 1},
		{",1E2", 100, 4},
		{"1,23,456,7", 123456, 8},
		{",123,45.6", 12345.6, 9},
		{"12,345,6.7", 12345, 6},
		{",.5E2", 50, 5},
		{"1,.5E2", 150, 6},
		{"1,,23,4", 123, 5},
		{"1,23,,4", 123, 4},
		{",,12,34", 1234, 7},
	}
	for _, c := range cases {
		v, n, err := f.ParsePrefix(c.in)
		if err != nil {
			t.Errorf("ParsePrefix(%q): error %v", c.in, err)
			continue
		}
		if v != c.want || n != c.n {
			t.Errorf("ParsePrefix(%q) = %v, %d; want %v, %d", c.in, v, n, c.want, c.n)
		}
	}
	for _, in := range []string{"", " ", "abc1234.56", ".", "..5", "$1234.56", "(1234.56)", ",,1.5", ",1,2", ",,,1", ",1,234.5", "-"} {
		if _, err := f.Parse(in); err == nil {
			t.Errorf("Parse(%q): want error", in)
		}
	}
	if v, err := f.Parse("-0"); err != nil || v != 0 || !math.Signbit(v) {
		t.Errorf("Parse(-0) = %v, %v; want negative zero", v, err)
	}
	if s, err := f.ParseExact("1,234.5600"); err != nil || s != "1234.56" {
		t.Errorf("ParseExact = %q, %v", s, err)
	}
	if s, err := f.ParseExact("1E1000000000"); err != nil || s != "Infinity" {
		t.Errorf("ParseExact overflow = %q, %v", s, err)
	}
	if v, err := f.Parse("1E1000000000"); err != nil || !math.IsInf(v, 1) {
		t.Errorf("Parse overflow = %v, %v", v, err)
	}
	if v, err := f.Parse("0E2147483648"); err != nil || !math.IsInf(v, 1) {
		t.Errorf("Parse zero overflow = %v, %v", v, err)
	}
	if v, err := f.Parse("0E1000000000"); err != nil || v != 0 {
		t.Errorf("Parse zero big exponent = %v, %v", v, err)
	}
	if v, err := f.Parse("-1.5E-2147483647"); err != nil || v != 0 || math.Signbit(v) {
		t.Errorf("Parse scale boundary = %v, %v; want +0", v, err)
	}
}

func TestParsePercentCurrency(t *testing.T) {
	en := mustParseLocale(t, "en-US")
	pct, err := NewPercent(en)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]float64{
		"50%": 0.5, "50 %": 0.5, "%50": 0.5, "50": 0.5, "0.5": 0.005, "50‰": 0.5,
	} {
		if v, err := pct.Parse(in); err != nil || v != want {
			t.Errorf("percent Parse(%q) = %v, %v; want %v", in, v, err, want)
		}
	}
	cur, err := NewCurrency(en, "USD")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want float64
		n    int
	}{
		{"$1,234.56", 1234.56, 9},
		{"1,234.56", 1234.56, 8},
		{"$ 1,234.56", 1234.56, 10},
		{"1,234.56 $", 1234.56, 10},
		{"USD 1,234.56", 1234.56, 12},
		{"usd 1,234.56", 1234.56, 12},
		{"1,234.56 USD", 1234.56, 12},
		{"1,234.56 EUR", 1234.56, 8},
		{"US dollars 1,234.56", 1234.56, 19},
		{"-$1,234.56", -1234.56, 10},
		{"$-1,234.56", -1234.56, 10},
		{"$1,234.56 USD", 1234.56, 9},
	}
	for _, c := range cases {
		v, n, err := cur.ParsePrefix(c.in)
		if err != nil || v != c.want || n != c.n {
			t.Errorf("currency ParsePrefix(%q) = %v, %d, %v; want %v, %d", c.in, v, n, err, c.want, c.n)
		}
	}
	for _, in := range []string{"US$1,234.56", "EUR 1,234.56", "dollars 1,234.56", "($1,234.56)"} {
		if _, err := cur.Parse(in); err == nil {
			t.Errorf("currency Parse(%q): want error", in)
		}
	}
	acct, err := NewAccounting(en, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := acct.Parse("($1,234.56)"); err != nil || v != -1234.56 {
		t.Errorf("accounting Parse = %v, %v", v, err)
	}
	if v, n, err := acct.ParsePrefix("($1,234.56"); err != nil || v != -1234.56 || n != 10 {
		t.Errorf("accounting partial = %v, %d, %v", v, n, err)
	}
	if _, err := acct.Parse("(1,234.56)"); err == nil {
		t.Error("accounting Parse((1,234.56)): want error")
	}
}

func TestParseGermanAndDigits(t *testing.T) {
	de := mustParseLocale(t, "de-DE")
	f, err := NewDecimal(de)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := f.Parse("1.234,56"); err != nil || v != 1234.56 {
		t.Errorf("de Parse = %v, %v", v, err)
	}
	if v, err := f.Parse(".56"); err != nil || v != 56 {
		t.Errorf("de Parse(.56) = %v, %v; want 56", v, err)
	}
	en := mustParseLocale(t, "en-US")
	fe, err := NewDecimal(en)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := fe.Parse("١٢٣٤٫٥٦"); err != nil || v != 123456 {
		t.Errorf("arabic digits Parse = %v, %v", v, err)
	}
	ar := mustParseLocale(t, "ar-EG")
	fa, err := NewDecimal(ar)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := fa.Parse("١٢٣٤٫٥٦"); err != nil || v != 1234.56 {
		t.Errorf("ar Parse = %v, %v", v, err)
	}
	if v, err := fe.Parse("１２３４．５６"); err != nil || v != 1234.56 {
		t.Errorf("fullwidth Parse = %v, %v", v, err)
	}
}

func TestParseCompact(t *testing.T) {
	en := mustParseLocale(t, "en-US")
	f, err := NewCompact(en, CompactShort)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want float64
	}{
		{"1.2K", 1200},
		{"1.2M", 1200000},
		{"-1.2K", -1200},
		{"123", 123},
		{"1.2", 1.2},
		{"999", 999},
	}
	for _, c := range cases {
		if v, err := f.Parse(c.in); err != nil || v != c.want {
			t.Errorf("compact Parse(%q) = %v, %v; want %v", c.in, v, err, c.want)
		}
	}
	for _, x := range []float64{0, 1, 12.5, 999, 1000, 1234, 999500, 1234567, -1234, 1e12} {
		s := f.Format(x)
		v, err := f.Parse(s)
		if err != nil {
			t.Errorf("compact round trip %v -> %q: %v", x, s, err)
			continue
		}
		if got := f.Format(v); got != s {
			t.Errorf("compact round trip %v -> %q -> %v -> %q", x, s, v, got)
		}
	}
	cur, err := NewCompactCurrency(en, CompactShort, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := cur.Parse("$1.2K"); err != nil || v != 1200 {
		t.Errorf("compact currency Parse = %v, %v", v, err)
	}
	if v, err := cur.Parse("$1,234.56"); err != nil || v != 1234.56 {
		t.Errorf("compact currency fallback Parse = %v, %v", v, err)
	}
	sw := mustParseLocale(t, "sw-KE")
	fsw, err := NewCompact(sw, CompactLong)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := fsw.Parse("elfu -1.2"); err != nil || v != -1200 {
		t.Errorf("sw compact Parse = %v, %v", v, err)
	}
}
