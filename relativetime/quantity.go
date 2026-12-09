package relativetime

import (
	"math"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// numberFormat renders quantities with the locale's
// standard decimal format, replicating the ICU
// DecimalFormat that RelativeDateTimeFormatter uses by
// default: the CLDR decimal pattern (for example
// "#,##0.###") with grouping, at most three fraction
// digits, half-even rounding applied to the shortest
// decimal digits of the float64 value, and the locale's
// digits and symbols. ICU's legacy DecimalFormat groups
// a four-digit integer part even in locales whose CLDR
// minimumGroupingDigits is 2 (Spanish, Italian, Polish),
// so grouping applies whenever the integer part is
// longer than the primary grouping size.
type numberFormat struct {
	digits    []rune
	decimal   string
	group     string
	minus     string
	infinity  string
	nan       string
	primary   int // primary grouping size
	secondary int // secondary grouping size; 0 means primary
	maxFrac   int
	minFrac   int
}

func newNumberFormat(loc locale.Locale) *numberFormat {
	nd := cldrdata.Numbers[loc.Tag()]
	nf := &numberFormat{
		digits:   []rune(loc.Data().Digits),
		decimal:  nd.Symbols.Decimal,
		group:    nd.Symbols.Group,
		minus:    nd.Symbols.Minus,
		infinity: nd.Symbols.Infinity,
		nan:      nd.Symbols.NaN,
		primary:  3,
		maxFrac:  3,
	}
	nf.primary, nf.secondary, nf.minFrac, nf.maxFrac = parseDecimalPattern(nd.DecimalPattern)
	return nf
}

// parseDecimalPattern extracts grouping sizes and
// fraction digit bounds from a CLDR decimal pattern such
// as "#,##0.###" or "#,##,##0.###". Unrecognized shapes
// fall back to grouping 3 and at most three fraction
// digits, the values every supported locale uses.
func parseDecimalPattern(pattern string) (primary, secondary, minFrac, maxFrac int) {
	primary, maxFrac = 3, 3
	intPart, fracPart, hasDot := strings.Cut(pattern, ".")
	if i := strings.IndexByte(intPart, ';'); i >= 0 {
		intPart = intPart[:i]
	}
	if segs := strings.Split(intPart, ","); len(segs) > 1 {
		primary = len(segs[len(segs)-1])
		if len(segs) > 2 {
			secondary = len(segs[len(segs)-2])
		}
	}
	if hasDot {
		minFrac = strings.Count(fracPart, "0")
		maxFrac = minFrac + strings.Count(fracPart, "#")
	}
	if primary <= 0 {
		primary = 3
	}
	return primary, secondary, minFrac, maxFrac
}

// roundedQuantity is a non-negative finite quantity
// rounded to the format's fraction bounds, as ASCII
// digit strings.
type roundedQuantity struct {
	integer string // integer digits, no leading zeros except "0"
	frac    string // fraction digits, trimmed to minFrac
}

// decimal returns the plain decimal form used for
// plural-category selection, for example "1.5" or
// "1000000".
func (r roundedQuantity) decimal() string {
	if r.frac == "" {
		return r.integer
	}
	return r.integer + "." + r.frac
}

// round rounds the non-negative finite value q to at
// most maxFrac fraction digits, half-even, on the
// shortest decimal digits that round-trip to q. This
// matches ICU DecimalFormat, whose digit generation
// starts from the shortest representation: 0.0025
// formats as "0.002" (the shortest digits tie and round
// to even), not "0.003" as exact-binary rounding gives.
func (nf *numberFormat) round(q float64) roundedQuantity {
	if math.IsNaN(q) || math.IsInf(q, 0) {
		return roundedQuantity{integer: "0"}
	}
	if q == 0 {
		return roundedQuantity{integer: "0", frac: strings.Repeat("0", nf.minFrac)}
	}
	s := strconv.FormatFloat(q, 'e', -1, 64)
	mantissa, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mantissa, ".", "", 1)
	// point is the count of integer digits: the value is
	// digits with the decimal point after point digits.
	point := exp + 1
	var integer, frac string
	switch {
	case point <= 0:
		integer = "0"
		frac = strings.Repeat("0", -point) + digits
	case point >= len(digits):
		integer = digits + strings.Repeat("0", point-len(digits))
	default:
		integer = digits[:point]
		frac = digits[point:]
	}
	if len(frac) > nf.maxFrac {
		kept := frac[:nf.maxFrac]
		dropped := frac[nf.maxFrac:]
		if roundUp(integer, kept, dropped) {
			integer, kept = increment(integer, kept)
		}
		frac = kept
	}
	for len(frac) > nf.minFrac && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	for len(frac) < nf.minFrac {
		frac += "0"
	}
	return roundedQuantity{integer: integer, frac: frac}
}

// roundUp reports whether the dropped fraction digits
// round the kept digits up under half-even.
func roundUp(integer, kept, dropped string) bool {
	if dropped == "" {
		return false
	}
	if dropped[0] > '5' {
		return true
	}
	if dropped[0] < '5' {
		return false
	}
	for i := 1; i < len(dropped); i++ {
		if dropped[i] != '0' {
			return true
		}
	}
	// Exact tie: round to even.
	last := byte('0')
	if kept != "" {
		last = kept[len(kept)-1]
	} else if integer != "" {
		last = integer[len(integer)-1]
	}
	return (last-'0')%2 == 1
}

// increment adds one unit in the last kept place,
// carrying into the integer digits.
func increment(integer, kept string) (string, string) {
	digits := []byte(integer + kept)
	for i := len(digits) - 1; i >= 0; i-- {
		if digits[i] < '9' {
			digits[i]++
			return string(digits[:len(integer)]), string(digits[len(integer):])
		}
		digits[i] = '0'
	}
	return "1" + string(digits[:len(integer)]), string(digits[len(integer):])
}

// formatAbs renders the quantity for the numeric and
// auto forms: the absolute value, except that NaN keeps
// its sign ("-NaN"), as ICU's number format renders it.
func (nf *numberFormat) formatAbs(q float64, r roundedQuantity) string {
	if math.IsNaN(q) {
		return nf.formatNaN(q)
	}
	return nf.formatRounded(math.Abs(q), r, false)
}

// formatSigned renders the quantity for the directional
// form: as given, including the sign of negative zero
// and negative infinity.
func (nf *numberFormat) formatSigned(q float64, r roundedQuantity) string {
	if math.IsNaN(q) {
		return nf.formatNaN(q)
	}
	return nf.formatRounded(q, r, math.Signbit(q))
}

func (nf *numberFormat) formatNaN(q float64) string {
	if math.Signbit(q) {
		return nf.minus + nf.nan
	}
	return nf.nan
}

// formatRounded renders a quantity whose rounded digits
// are r. q supplies only the infinity case; negative
// reports whether the minus sign is shown.
func (nf *numberFormat) formatRounded(q float64, r roundedQuantity, negative bool) string {
	var b strings.Builder
	if negative {
		b.WriteString(nf.minus)
	}
	if math.IsInf(q, 0) {
		b.WriteString(nf.infinity)
		return b.String()
	}
	b.WriteString(nf.grouped(r.integer))
	if r.frac != "" {
		b.WriteString(nf.decimal)
		b.WriteString(nf.localize(r.frac))
	}
	return b.String()
}

// grouped renders integer digits with grouping
// separators and locale digits.
func (nf *numberFormat) grouped(integer string) string {
	secondary := nf.secondary
	if secondary == 0 {
		secondary = nf.primary
	}
	if len(integer) <= nf.primary {
		return nf.localize(integer)
	}
	// Split off the primary group, then secondary-sized
	// groups from the right.
	head := integer[:len(integer)-nf.primary]
	tail := integer[len(integer)-nf.primary:]
	var groups []string
	for len(head) > secondary {
		groups = append(groups, head[len(head)-secondary:])
		head = head[:len(head)-secondary]
	}
	groups = append(groups, head)
	var b strings.Builder
	for i := len(groups) - 1; i >= 0; i-- {
		b.WriteString(nf.localize(groups[i]))
		b.WriteString(nf.group)
	}
	b.WriteString(nf.localize(tail))
	return b.String()
}

// localize transliterates ASCII digits to the locale's
// numbering system digits.
func (nf *numberFormat) localize(s string) string {
	if len(nf.digits) != 10 || nf.digits[0] == '0' {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteRune(nf.digits[s[i]-'0'])
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
