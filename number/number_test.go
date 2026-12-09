package number_test

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func mustDecimal(t *testing.T, tag string) *number.Formatter {
	t.Helper()
	f, err := number.NewDecimal(locale.MustParse(tag))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func mustCompile(t *testing.T, tag, pattern string, opts ...number.Option) *number.Formatter {
	t.Helper()
	f, err := number.Compile(locale.MustParse(tag), pattern, opts...)
	if err != nil {
		t.Fatalf("Compile(%q): %v", pattern, err)
	}
	return f
}

func TestDecimalStandard(t *testing.T) {
	en := mustDecimal(t, "en-US")
	cases := []struct {
		v    float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "-0"},
		{1.5, "1.5"},
		{1234567.891, "1,234,567.891"},
		{1234.5678, "1,234.568"},
		{-1234.5, "-1,234.5"},
		{0.0001, "0"},
		{1e21, "1,000,000,000,000,000,000,000"},
		{math.NaN(), "NaN"},
		{math.Inf(1), "∞"},
		{math.Inf(-1), "-∞"},
	}
	for _, c := range cases {
		if got := en.Format(c.v); got != c.want {
			t.Errorf("en Format(%v) = %q, want %q", c.v, got, c.want)
		}
	}
	hi := mustDecimal(t, "hi-IN")
	if got := hi.Format(12345678.9); got != "1,23,45,678.9" {
		t.Errorf("hi Format = %q, want Indian grouping", got)
	}
	pl := mustDecimal(t, "pl-PL")
	if got := pl.Format(1000); got != "1000" {
		t.Errorf("pl Format(1000) = %q, want ungrouped (minGroupingDigits=2)", got)
	}
	if got := pl.Format(10000); got != "10\u00a0000" {
		t.Errorf("pl Format(10000) = %q, want grouped", got)
	}
	ar := mustDecimal(t, "ar-EG")
	if got := ar.Format(1234.5); got != "١٬٢٣٤٫٥" {
		t.Errorf("ar Format = %q, want Arabic-Indic digits", got)
	}
}

func TestFloatDigitGeneration(t *testing.T) {
	// ICU formats the Java Double.toString digits,
	// rounded half-even: 2.675 -> 2.68 (not the exact
	// binary expansion 2.67), and 5e-324 keeps the
	// Schubfach digits "49".
	f := mustCompile(t, "en-US", "#.00")
	cases := []struct {
		v    float64
		want string
	}{
		{2.675, "2.68"},
		{0.125, ".12"},
		{1.005, "1.00"},
		{2.665, "2.66"},
		{-0.001, "-.00"},
	}
	for _, c := range cases {
		if got := f.Format(c.v); got != c.want {
			t.Errorf("Format(%v) = %q, want %q", c.v, got, c.want)
		}
	}
	sci := mustCompile(t, "en-US", "#E0")
	if got := sci.Format(5e-324); got != "4.9E-324" {
		t.Errorf("Format(5e-324) = %q, want 4.9E-324", got)
	}
	if got := sci.Format(2 * 5e-324); got != "9.9E-324" {
		t.Errorf("Format(2*5e-324) = %q, want 9.9E-324", got)
	}
	full := mustCompile(t, "en-US", "0.####################")
	if got := full.Format(123456789.123456789); got != "123456789.12345679" {
		t.Errorf("Format = %q, want shortest digits preserved", got)
	}
}

func TestPlainPatterns(t *testing.T) {
	cases := []struct {
		pattern string
		v       float64
		want    string
	}{
		{"#.00", 0.5, ".50"},
		{"#.##", 0.5, "0.5"},
		{"#.##", 5, "5"},
		{"#.", 5, "5."},
		{"#.0#", 0, ".0"},
		{"#", 2.5, "2"},
		{"#", 3.5, "4"},
		{"000,000", 12, "000,012"},
		{"#,##,##0", 12345678, "1,23,45,678"},
		{"#,##0;(#,##0)", -1234, "(1,234)"},
		{"#,##0.00;(#,##0)", -12, "(12.00)"},
		{"-#,##0", 1234, "-1,234"},
		{"-#,##0", -1234, "--1,234"},
		{"+#,##0", -1234, "-+1,234"},
		{"0.00%", 0.02675, "2.68%"},
		{"0.0‰", 0.02675, "26.8‰"},
		{"*x#,##0", 12, "xxx12"},
		{"*x#,##0", -12, "xx-12"},
		{"'a'*x#,##0", -12, "-axx12"},
		{"#,##0*x", -12, "-12xx"},
		{"0.05", 1.23, "1.25"},
		{"#,##5", 1234.5, "1,235"},
		{"12", 5, "00"},
		{"", 1234.5, "1234.5"},
		{";", 0.5, "0"},
		{";#,##0", -1234, "1234"},
		{"#,##0;", -1234, "-1,234"},
	}
	for _, c := range cases {
		f := mustCompile(t, "en-US", c.pattern)
		if got := f.Format(c.v); got != c.want {
			t.Errorf("pattern %q Format(%v) = %q, want %q", c.pattern, c.v, got, c.want)
		}
	}
}

func TestScientificPatterns(t *testing.T) {
	cases := []struct {
		pattern string
		v       float64
		want    string
	}{
		{"#E0", 12345, "1.2345E4"},
		{"0.00E0", 12345, "1.23E4"},
		{"##0.###E0", 999999, "1E6"},
		{"#0E0", 9.999, "10E0"},
		{"000E0", 0, "000E0"},
		{"#.000E0", 0, "0.00E0"},
		{".00E0", 5, ".50E1"},
		{".00E0", 9999, ".10E5"},
		{".E0", 12345, "1.2345E4"},
		{"0E+00", 12345, "1E+04"},
		{"0.00E0", math.Inf(1), "∞"},
		{"5E0", 9999, "0E4"},
	}
	for _, c := range cases {
		f := mustCompile(t, "en-US", c.pattern)
		if got := f.Format(c.v); got != c.want {
			t.Errorf("pattern %q Format(%v) = %q, want %q", c.pattern, c.v, got, c.want)
		}
	}
	sv := mustCompile(t, "sv-SE", "#E0")
	if got := sv.Format(12345); got != "1,2345×10^4" {
		t.Errorf("sv scientific = %q", got)
	}
	if got := sv.Format(0.001); got != "1×10^−3" {
		t.Errorf("sv scientific negative exponent = %q", got)
	}
}

func TestCurrency(t *testing.T) {
	en := locale.MustParse("en-US")
	usd, err := number.NewCurrency(en, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if got := usd.Format(1234.5); got != "$1,234.50" {
		t.Errorf("USD = %q", got)
	}
	if got := usd.Format(math.NaN()); got != "$NaN" {
		t.Errorf("USD NaN = %q", got)
	}
	jpy, _ := number.NewCurrency(en, "JPY")
	if got := jpy.Format(1234.5); got != "¥1,234" {
		t.Errorf("JPY = %q, want 0 fraction digits half-even", got)
	}
	bhd, _ := number.NewCurrency(en, "BHD")
	if got := bhd.Format(1); got != "BHD\u00a01.000" {
		t.Errorf("BHD = %q, want spacing insert", got)
	}
	unknown, _ := number.NewCurrency(en, "ZZZ")
	if got := unknown.Format(1); got != "ZZZ\u00a01.00" {
		t.Errorf("ZZZ = %q, want code as symbol", got)
	}
	acct, _ := number.NewAccounting(en, "USD")
	if got := acct.Format(-1234.5); got != "($1,234.50)" {
		t.Errorf("accounting = %q", got)
	}
	code := mustCompile(t, "en-US", "¤¤#,##0.00", number.WithCurrency("USD"))
	if got := code.Format(1); got != "USD\u00a01.00" {
		t.Errorf("ISO code = %q", got)
	}
	name := mustCompile(t, "en-US", "¤¤¤#,##0.00", number.WithCurrency("USD"))
	if got := name.Format(1); got != "US dollars\u00a01.00" {
		t.Errorf("plural name v=2 = %q", got)
	}
	name0 := mustCompile(t, "en-US", "¤¤¤#,##0", number.WithCurrency("JPY"))
	if got := name0.Format(1); got != "Japanese yen\u00a01" {
		t.Errorf("plural name v=0 = %q", got)
	}
	narrow := mustCompile(t, "en-US", "¤¤¤¤¤#,##0.00", number.WithCurrency("USD"))
	if got := narrow.Format(1); got != "$1.00" {
		t.Errorf("narrow = %q", got)
	}
	quad := mustCompile(t, "en-US", "¤¤¤¤#,##0.00", number.WithCurrency("USD"))
	if got := quad.Format(1); got != "\uFFFD1.00" {
		t.Errorf("four currency signs = %q, want replacement character", got)
	}
	six := mustCompile(t, "en-US", "¤¤¤¤¤¤#,##0.00", number.WithCurrency("USD"))
	if got := six.Format(1); got != "\uFFFD1.00" {
		t.Errorf("six currency signs = %q, want replacement character", got)
	}
	def, _ := number.NewCurrency(en, "")
	if got := def.Format(1); got != "$1.00" {
		t.Errorf("default currency = %q", got)
	}
	if _, err := number.NewCurrency(en, "US"); !errors.Is(err, number.ErrInvalidCurrency) {
		t.Errorf("short code err = %v", err)
	}
	if _, err := number.NewCurrency(en, "U1D"); !errors.Is(err, number.ErrInvalidCurrency) {
		t.Errorf("digit code err = %v", err)
	}
}

func TestCompact(t *testing.T) {
	en := locale.MustParse("en-US")
	short, err := number.NewCompact(en, number.CompactShort)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		v    float64
		want string
	}{
		{999, "999"},
		{999.9, "1K"},
		{1000, "1K"},
		{1234, "1.2K"},
		{2450, "2.4K"},
		{1050, "1K"},
		{999500, "1M"},
		{999950, "1M"},
		{998500, "998K"},
		{1234567, "1.2M"},
		{-1234, "-1.2K"},
		{0.001, "0.001"},
		{1e18, "1,000,000T"},
		{math.Copysign(0, -1), "-0"},
	}
	for _, c := range cases {
		if got := short.Format(c.v); got != c.want {
			t.Errorf("compact Format(%v) = %q, want %q", c.v, got, c.want)
		}
	}
	long, _ := number.NewCompact(en, number.CompactLong)
	if got := long.Format(1234); got != "1.2 thousand" {
		t.Errorf("compact long = %q", got)
	}
	ru, _ := number.NewCompact(locale.MustParse("ru-RU"), number.CompactShort)
	if got := ru.Format(2100); got != "2,1\u00a0тыс." {
		t.Errorf("ru compact 2100 = %q", got)
	}
	cur, _ := number.NewCompactCurrency(en, number.CompactShort, "USD")
	if got := cur.Format(1234); got != "$1.2K" {
		t.Errorf("compact currency = %q", got)
	}
	if got := cur.Format(5); got != "$5" {
		t.Errorf("compact currency 5 = %q", got)
	}
}

func TestDecimalStringAndBig(t *testing.T) {
	f := mustCompile(t, "en-US", "#.00")
	if got, err := f.FormatDecimal("2.675"); err != nil || got != "2.68" {
		t.Errorf("FormatDecimal(2.675) = %q, %v", got, err)
	}
	if got, err := f.FormatDecimal("-0.00"); err != nil || got != ".00" {
		t.Errorf("FormatDecimal(-0.00) = %q, %v; want positive zero", got, err)
	}
	if got, err := f.FormatDecimal("-0.0001"); err != nil || got != "-.00" {
		t.Errorf("FormatDecimal(-0.0001) = %q, %v", got, err)
	}
	if _, err := f.FormatDecimal("1.2.3"); !errors.Is(err, number.ErrInvalidDecimal) {
		t.Errorf("bad decimal err = %v", err)
	}
	if got := f.FormatInt(9007199254740993); got != "9007199254740993.00" {
		t.Errorf("FormatInt = %q", got)
	}
	x, _, _ := big.ParseFloat("1234.5", 10, 200, big.ToNearestEven)
	if got, err := f.FormatBig(x); err != nil || got != "1234.50" {
		t.Errorf("FormatBig = %q, %v", got, err)
	}
	if _, err := f.FormatBig(nil); err == nil {
		t.Error("FormatBig(nil) should error")
	}
}

func TestPatternErrors(t *testing.T) {
	bad := []string{"#,,##0", "#,##0,", "#.0#0", "0#", "#E#", "#E5", "#,##0.00.0", "'abc", "#,##0;(#,##0);x", "#,##0¤.00", "#,##0*", "@0", "0@", "@#@", "@@@.@@@", "#,##0x0"}
	for _, p := range bad {
		_, err := number.Compile(locale.MustParse("en-US"), p)
		if err == nil {
			t.Errorf("Compile(%q) succeeded, want error", p)
			continue
		}
		if !errors.Is(err, number.ErrInvalidPattern) {
			t.Errorf("Compile(%q) err = %v, want ErrInvalidPattern", p, err)
		}
	}
}

func TestRoundingModes(t *testing.T) {
	up := mustCompile(t, "en-US", "#.00", number.WithRoundingMode(number.HalfUp))
	if got := up.Format(0.125); got != ".13" {
		t.Errorf("HALF_UP 0.125 = %q", got)
	}
	down := mustCompile(t, "en-US", "#.00", number.WithRoundingMode(number.Down))
	if got := down.Format(2.679); got != "2.67" {
		t.Errorf("DOWN 2.679 = %q", got)
	}
	ceil := mustCompile(t, "en-US", "#", number.WithRoundingMode(number.Ceiling))
	if got := ceil.Format(-1.1); got != "-1" {
		t.Errorf("CEILING -1.1 = %q", got)
	}
}
