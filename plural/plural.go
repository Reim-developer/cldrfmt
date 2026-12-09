package plural

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// Category is a CLDR plural category.
type Category int

// CLDR plural categories, in rule evaluation order.
const (
	Zero Category = iota
	One
	Two
	Few
	Many
	Other
)

var categoryNames = [...]string{"zero", "one", "two", "few", "many", "other"}

// String returns the CLDR category name, for example
// "few".
func (c Category) String() string {
	if c < Zero || c > Other {
		return "other"
	}
	return categoryNames[c]
}

// Type selects cardinal or ordinal plural rules.
type Type int

// Plural rule types.
const (
	Cardinal Type = iota
	Ordinal
)

func (t Type) valid() bool { return t == Cardinal || t == Ordinal }

// Error reports a malformed decimal input.
type Error struct {
	Input  string
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("plural: invalid decimal %q: %s", e.Input, e.Reason)
}

// operands carries the UTS #35 plural operands of one
// source number. Integer-valued operands carry an int64
// fast path (the xFits fields) used by rule evaluation;
// the big forms are the fallback for values beyond
// int64 range.
type operands struct {
	n    *big.Rat // absolute value; nil when nIsInt
	nInt int64
	// nIsInt reports that n is an integer fitting int64.
	nIsInt bool
	i      *big.Int // integer digits
	i64    int64
	iFits  bool
	v      int      // visible fraction digits, with trailing zeros
	w      int      // visible fraction digits, without trailing zeros
	f      *big.Int // visible fraction digits with trailing zeros, as integer
	f64    int64
	fFits  bool
	t      *big.Int // visible fraction digits without trailing zeros, as integer
	t64    int64
	tFits  bool
	e      int // compact decimal exponent

	// nSpecial marks a non-finite n operand from the
	// float64 path: relations on n then match nothing,
	// as in ICU.
	nSpecial nSpecialKind

	// nLongSat marks a float64 n whose Java (long)
	// conversion does not round-trip: ICU's
	// integersOnly constraint check (value minus
	// (long)value) then fails for integer range
	// relations on n, as for 1e19.
	nLongSat bool
}

// finishFits derives the int64 fast-path fields from the
// big forms.
func (o *operands) finishFits() {
	if o.i != nil && o.i.IsInt64() {
		o.i64, o.iFits = o.i.Int64(), true
	}
	if o.f != nil && o.f.IsInt64() {
		o.f64, o.fFits = o.f.Int64(), true
	}
	if o.t != nil && o.t.IsInt64() {
		o.t64, o.tFits = o.t.Int64(), true
	}
	if o.n != nil && o.n.IsInt() && o.n.Num().IsInt64() {
		o.nInt, o.nIsInt = o.n.Num().Int64(), true
		o.n = nil
	}
}

type nSpecialKind int

const (
	nFinite nSpecialKind = iota
	nInf
	nNaN
)

// Select returns the plural category of the decimal value
// for the locale and rule type. The decimal is given in
// string form so that visible fraction digits are
// preserved: "1.50" has v=2 while "1.5" has v=1, which
// changes the category in locales whose rules inspect v.
//
// Accepted forms are plain decimals ("123", "1.50",
// "-0.25"), scientific notation ("1.5e3", expanded before
// operand extraction, with e=0), and compact notation
// ("1.5c6"). Per UTS #35, compact operands are computed
// after shifting the decimal point by the exponent:
// "1.2005c3" has the operands of 1200.5 (i=1200, f=5),
// with the compact exponent operand e=3.
func Select(loc locale.Locale, typ Type, decimal string) (Category, error) {
	rules, err := rulesFor(loc, typ)
	if err != nil {
		return Other, err
	}
	ops, err := parseOperands(decimal)
	if err != nil {
		return Other, err
	}
	return rules.selectCategory(ops), nil
}

// SelectFloat returns the plural category of a float64
// value. Operand extraction replicates ICU
// PluralRules.select(double) exactly, including the
// FixedDecimal(double) derivation of v, w, f, and t and
// its 32-bit truncation of the i operand for large
// magnitudes, so categories agree with ICU for every
// float64 input.
func SelectFloat(loc locale.Locale, typ Type, f float64) (Category, error) {
	rules, err := rulesFor(loc, typ)
	if err != nil {
		return Other, err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		// ICU PluralRules.select returns other for NaN
		// and for infinities.
		return Other, nil
	}
	return rules.selectCategory(floatOperands(f)), nil
}

// icuIntegerCap is the cap ICU FixedDecimal applies to
// its integer value.
const icuIntegerCap int64 = 1_000_000_000_000_000_000

// floatOperands derives operands from a float64 exactly
// as ICU FixedDecimal(double) does: v from
// FixedDecimal.decimals, f from getFractionalDigits,
// i from the 32-bit truncation of the integer value
// (itself capped at 10^18), and n as the exact binary
// value.
func floatOperands(f float64) operands {
	ops := operands{f: big.NewInt(0), t: big.NewInt(0), i: big.NewInt(0)}
	switch {
	case math.IsNaN(f):
		ops.nSpecial = nNaN
		ops.n = big.NewRat(0, 1)
		return ops
	case math.IsInf(f, 0):
		ops.nSpecial = nInf
		ops.n = big.NewRat(0, 1)
		capVal := icuIntegerCap
		ops.i = big.NewInt(int64(int32(capVal)))
		return ops
	}
	src := math.Abs(f)
	ops.n = new(big.Rat).SetFloat64(src)
	// ICU RangeConstraint checks integer range
	// relations with value - (long)value == 0 in
	// double arithmetic; the (long) conversion
	// saturates above 2^63, so large integer doubles
	// such as 1e19 fail the check.
	var longVal int64
	if src >= 9223372036854775808.0 {
		longVal = math.MaxInt64
	} else {
		longVal = int64(src)
	}
	ops.nLongSat = src != float64(longVal)
	v := icuDecimals(src)
	ops.v = v
	fdigits := icuFractionalDigits(src, v)
	ops.f = big.NewInt(fdigits)
	ops.w, ops.t = trimFraction(ops.f, v)
	var integerValue int64
	if src > 1e18 {
		integerValue = 1_000_000_000_000_000_000
	} else {
		integerValue = int64(src)
	}
	ops.i = big.NewInt(int64(int32(integerValue)))
	ops.finishFits()
	return ops
}

// icuDecimals replicates ICU FixedDecimal.decimals for a
// non-negative finite value.
func icuDecimals(n float64) int {
	if n == math.Floor(n) {
		return 0
	}
	if n < 1e9 {
		f6 := int64(n*1e6) % 1_000_000
		pow := int64(10)
		for v := 6; v > 0; v-- {
			if f6%pow != 0 {
				return v
			}
			pow *= 10
		}
		return 0
	}
	// ICU formats with %1.15e and derives v from the
	// mantissa digits and exponent.
	s := strconv.FormatFloat(n, 'e', 15, 64)
	eIdx := strings.LastIndexByte(s, 'e')
	exp, err := strconv.Atoi(s[eIdx+1:])
	if err != nil {
		return 0
	}
	v := eIdx - 2 - exp
	if v < 0 {
		return 0
	}
	pos := eIdx - 1
	for v > 0 && s[pos] == '0' {
		v--
		pos--
	}
	return v
}

// icuFractionalDigits replicates ICU
// FixedDecimal.getFractionalDigits: round(|n| x 10^v)
// mod 10^v, with Java Math.round semantics.
func icuFractionalDigits(n float64, v int) int64 {
	if v == 0 {
		return 0
	}
	pow10v := int64(math.Pow(10, float64(v)))
	return javaRound(n*float64(pow10v)) % pow10v
}

// javaRound replicates Java Math.round(double): floor of
// a+0.5 computed in double arithmetic, saturating to the
// int64 range.
func javaRound(a float64) int64 {
	if math.IsNaN(a) {
		return 0
	}
	r := math.Floor(a + 0.5)
	if r >= 9.223372036854776e18 {
		return math.MaxInt64
	}
	if r <= -9.223372036854776e18 {
		return math.MinInt64
	}
	return int64(r)
}

func rulesFor(loc locale.Locale, typ Type) (*ruleSet, error) {
	if !loc.Valid() {
		return nil, fmt.Errorf("plural: invalid locale")
	}
	if !typ.valid() {
		return nil, fmt.Errorf("plural: invalid type %d", int(typ))
	}
	rs := compiled[loc.Tag()]
	if typ == Cardinal {
		return rs.cardinal, nil
	}
	return rs.ordinal, nil
}

type compiledRules struct {
	cardinal *ruleSet
	ordinal  *ruleSet
}

var compiled = func() map[string]compiledRules {
	m := map[string]compiledRules{}
	for tag, pr := range cldrdata.Plurals {
		card, err := compileRuleSet(pr.Cardinal)
		if err != nil {
			panic(fmt.Sprintf("plural: CLDR cardinal rules for %s: %v", tag, err))
		}
		ord, err := compileRuleSet(pr.Ordinal)
		if err != nil {
			panic(fmt.Sprintf("plural: CLDR ordinal rules for %s: %v", tag, err))
		}
		m[tag] = compiledRules{cardinal: card, ordinal: ord}
	}
	return m
}()

// parseOperands extracts the UTS #35 operands from a
// decimal string in plain, scientific, or compact form.
func parseOperands(s string) (operands, error) {
	orig := s
	if s == "" {
		return operands{}, &Error{orig, "empty input"}
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	// Split off a compact ('c') or scientific ('e'/'E')
	// exponent suffix.
	compactExp := -1
	sciExp := 0
	hasSci := false
	if i := strings.IndexByte(s, 'c'); i >= 0 {
		exp, err := parseExponent(s[i+1:], false)
		if err != nil {
			return operands{}, &Error{orig, "invalid compact exponent"}
		}
		compactExp = exp
		s = s[:i]
	} else if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, err := parseExponent(s[i+1:], true)
		if err != nil {
			return operands{}, &Error{orig, "invalid exponent"}
		}
		sciExp = exp
		hasSci = true
		s = s[:i]
	}
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if !isDigits(intPart) || (hasDot && !isDigits(fracPart)) || (intPart == "" && fracPart == "") {
		return operands{}, &Error{orig, "malformed mantissa"}
	}
	if strings.Contains(fracPart, ".") {
		return operands{}, &Error{orig, "multiple decimal points"}
	}
	if len(intPart)+len(fracPart) > 10000 {
		return operands{}, &Error{orig, "too many digits"}
	}

	ops := operands{}
	shift := 0
	if hasSci {
		shift = sciExp
	}
	if compactExp >= 0 {
		// UTS #35: compact operands are computed after
		// shifting the decimal point by the exponent, so
		// expansion is identical to scientific notation;
		// only the e operand differs.
		shift = compactExp
		ops.e = compactExp
	}
	if len(intPart)+len(fracPart) <= 18 {
		if ops, ok := fastOperands(intPart, fracPart, shift, ops.e); ok {
			return ops, nil
		}
	}
	if hasSci || compactExp >= 0 {
		// Expand: value = digits x 10^(shift-len(fracPart)).
		digits := new(big.Int)
		digits.SetString(intPart+fracPart, 10)
		scale := len(fracPart) - shift
		if scale <= 0 {
			ops.i = new(big.Int).Mul(digits, pow10(-scale))
			ops.v, ops.w = 0, 0
			ops.f, ops.t = big.NewInt(0), big.NewInt(0)
		} else {
			ops.v = scale
			ops.i = new(big.Int).Quo(digits, pow10(scale))
			ops.f = new(big.Int).Rem(digits, pow10(scale))
			ops.w, ops.t = trimFraction(ops.f, scale)
		}
	} else {
		ops.i = new(big.Int)
		if intPart != "" {
			ops.i.SetString(intPart, 10)
		}
		ops.v = len(fracPart)
		ops.f = new(big.Int)
		if fracPart != "" {
			ops.f.SetString(fracPart, 10)
		}
		ops.w, ops.t = trimFraction(ops.f, ops.v)
	}
	ops.n = new(big.Rat).SetInt(ops.i)
	if ops.v > 0 {
		frac := new(big.Rat).SetFrac(ops.f, pow10(ops.v))
		ops.n.Add(ops.n, frac)
	}
	ops.finishFits()
	return ops, nil
}

var pow10i64Table = [...]int64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000, 10000000000, 100000000000, 1000000000000, 10000000000000, 100000000000000, 1000000000000000, 10000000000000000, 100000000000000000, 1000000000000000000}

// fastOperands computes operands with int64 arithmetic
// for mantissas of at most 18 digits. It reports false
// when the shifted value overflows int64.
func fastOperands(intPart, fracPart string, shift, e int) (operands, bool) {
	var digits int64
	for i := 0; i < len(intPart); i++ {
		digits = digits*10 + int64(intPart[i]-'0')
	}
	for i := 0; i < len(fracPart); i++ {
		digits = digits*10 + int64(fracPart[i]-'0')
	}
	ops := operands{e: e}
	scale := len(fracPart) - shift
	if scale <= 0 {
		pow := -scale
		if pow > 18 || (pow > 0 && digits > math.MaxInt64/pow10i64Table[pow]) {
			return ops, false
		}
		ops.i64 = digits * pow10i64Table[pow]
		ops.iFits = true
		ops.fFits, ops.tFits = true, true
		ops.nInt, ops.nIsInt = ops.i64, true
		return ops, true
	}
	ops.v = scale
	if scale <= 18 {
		pow := pow10i64Table[scale]
		ops.i64 = digits / pow
		ops.f64 = digits % pow
	} else {
		ops.i64 = 0
		ops.f64 = digits
	}
	ops.iFits, ops.fFits = true, true
	ops.w, ops.t64 = trimFraction64(ops.f64, scale)
	ops.tFits = true
	if ops.f64 == 0 {
		ops.nInt, ops.nIsInt = ops.i64, true
	} else if scale <= 18 {
		ops.n = new(big.Rat).SetFrac64(digits, pow10i64Table[scale])
	} else {
		ops.n = new(big.Rat).SetFrac(big.NewInt(digits), pow10(scale))
	}
	return ops, true
}

// trimFraction64 returns w and t for a fraction integer
// f with v visible digits.
func trimFraction64(f int64, v int) (int, int64) {
	if v == 0 || f == 0 {
		return 0, 0
	}
	s := strconv.FormatInt(f, 10)
	if pad := v - len(s); pad > 0 {
		s = strings.Repeat("0", pad) + s
	}
	s = strings.TrimRight(s, "0")
	t, _ := strconv.ParseInt(s, 10, 64)
	return len(s), t
}

func parseExponent(s string, signed bool) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty exponent")
	}
	neg := false
	if s[0] == '+' || s[0] == '-' {
		if !signed && s[0] == '-' {
			return 0, fmt.Errorf("negative compact exponent")
		}
		neg = s[0] == '-'
		s = s[1:]
	}
	if !isDigits(s) || s == "" {
		return 0, fmt.Errorf("malformed exponent")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n > 100000 {
		return 0, fmt.Errorf("exponent out of range")
	}
	if neg {
		n = -n
	}
	return n, nil
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// trimFraction returns w and t for a fraction integer f
// with v visible digits: trailing zeros are removed.
func trimFraction(f *big.Int, v int) (int, *big.Int) {
	if v == 0 || f.Sign() == 0 {
		return 0, big.NewInt(0)
	}
	s := f.String()
	if pad := v - len(s); pad > 0 {
		s = strings.Repeat("0", pad) + s
	}
	s = strings.TrimRight(s, "0")
	t := new(big.Int)
	t.SetString(s, 10)
	return len(s), t
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}
