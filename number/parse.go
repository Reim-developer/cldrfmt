package number

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrParse reports a number parse failure.
var ErrParse = errors.New("number: parse error")

// ParseError describes a parse failure. Pos is the
// byte offset at which parsing stopped, mirroring the
// error index of ICU ParsePosition converted to bytes.
type ParseError struct {
	Pos    int
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("number: parse error at offset %d: %s", e.Pos, e.Reason)
}

// Is reports whether target is ErrParse.
func (e *ParseError) Is(target error) bool { return target == ErrParse }

// Parse parses a number from the start of s with the
// semantics of ICU DecimalFormat.parse: leading
// ignorables (Unicode space separators, tab, bidi
// controls, variation selectors), signs, affixes, and
// currency text are consumed as the pattern requires,
// grouping placement is lenient (a grouping separator
// is accepted between any two digit groups except a
// one-digit middle group, and any separator from the
// ICU separator sets is recognized), an exponent is
// accepted even in non-scientific patterns, and
// trailing text after the number is ignored. Use
// ParsePrefix to learn how much input was consumed.
// An error is returned only when no number is found.
func (f *Formatter) Parse(s string) (float64, error) {
	v, _, err := f.ParsePrefix(s)
	return v, err
}

// ParsePrefix is Parse and additionally returns the
// number of bytes consumed, mirroring ICU
// ParsePosition.getIndex.
func (f *Formatter) ParsePrefix(s string) (float64, int, error) {
	res, err := f.parseInternal(s)
	if err != nil {
		return 0, res.charEnd, err
	}
	return res.floatValue(), res.charEnd, nil
}

// ParseExact parses s like Parse and returns the exact
// decimal value. The result is plain notation when the
// adjusted exponent is in [-6, 21) and scientific
// notation d.dddE±X otherwise; non-finite results are
// "NaN", "Infinity", and "-Infinity", and a negative
// zero is "-0". Magnitudes beyond the ICU BigDecimal
// scale range (±999999999) collapse to the infinity or
// zero ICU returns for them.
func (f *Formatter) ParseExact(s string) (string, error) {
	res, err := f.parseInternal(s)
	if err != nil {
		return "", err
	}
	return res.exactString(), nil
}

func (f *Formatter) parseInternal(s string) (*parsedNumber, error) {
	var res *parsedNumber
	if f.kind == kindCompact {
		p := f.compactParser
		if p == nil {
			p = buildCompactParser(f)
		}
		res = p.parse(s)
	} else {
		p := f.parser
		if p == nil {
			p = buildNumberParser(f)
		}
		res = p.parse(s)
	}
	if !res.success() {
		reason := "no number found"
		if s == "" {
			reason = "empty input"
		}
		return res, &ParseError{Pos: res.charEnd, Reason: reason}
	}
	return res, nil
}

// Parsed-number flags, mirroring ICU ParsedNumber.
const (
	flagNegative = 1 << iota
	flagPercent
	flagPermille
	flagExponent
	flagDecimalSep
	flagNaN
	flagInfinity
	flagFail
)

// parsedNumber accumulates a parse in progress.
type parsedNumber struct {
	q            *parseQuantity
	charEnd      int
	flags        int
	prefixID     string
	hasPrefix    bool
	suffixID     string
	hasSuffix    bool
	currencyCode string
	currencySet  bool
}

func (r *parsedNumber) seenNumber() bool {
	return r.q != nil || r.flags&(flagNaN|flagInfinity) != 0
}

func (r *parsedNumber) success() bool {
	return r.charEnd > 0 && r.flags&flagFail == 0
}

func (r *parsedNumber) floatValue() float64 {
	if r.flags&flagNaN != 0 {
		return math.NaN()
	}
	if r.flags&flagInfinity != 0 {
		if r.flags&flagNegative != 0 {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	q := r.q
	if q == nil || len(q.digits) == 0 {
		if q != nil && q.neg {
			return math.Copysign(0, -1)
		}
		return 0
	}
	if q.scale <= -2147483648 {
		// ICU DecimalQuantity.toBigDecimal returns
		// BigDecimal.ZERO at this scale boundary.
		return 0
	}
	text := string(q.digits) + "E" + strconv.Itoa(q.scale)
	if q.neg {
		text = "-" + text
	}
	v, _ := strconv.ParseFloat(text, 64)
	return v
}

func (r *parsedNumber) exactString() string {
	if r.flags&flagNaN != 0 {
		return "NaN"
	}
	if r.flags&flagInfinity != 0 {
		if r.flags&flagNegative != 0 {
			return "-Infinity"
		}
		return "Infinity"
	}
	q := r.q
	if q == nil || len(q.digits) == 0 {
		if q != nil && q.neg {
			return "-0"
		}
		return "0"
	}
	if q.scale <= -2147483648 {
		return "0"
	}
	if q.scale > 999999999 {
		if q.neg {
			return "-Infinity"
		}
		return "Infinity"
	}
	if q.scale < -999999999 {
		if q.neg {
			return "-0"
		}
		return "0"
	}
	d := normalizeDecimal(q.neg, string(q.digits), q.scale)
	sign := ""
	if d.neg {
		sign = "-"
	}
	adj := d.magnitude()
	if adj >= -6 && adj < 21 {
		return sign + plainString(d.digits, d.exp)
	}
	mant := d.digits[:1]
	if len(d.digits) > 1 {
		mant += "." + d.digits[1:]
	}
	exp := strconv.Itoa(adj)
	if adj >= 0 {
		exp = "+" + exp
	}
	return sign + mant + "E" + exp
}

// parseQuantity is an exact decimal under construction:
// the integer formed by digits times 10^scale. An
// empty digits slice is a present zero (ICU
// DecimalQuantity precision 0).
type parseQuantity struct {
	digits []byte
	scale  int
	neg    bool
}

func (q *parseQuantity) appendDigit(d int) {
	if len(q.digits) == 0 && d == 0 {
		return
	}
	q.digits = append(q.digits, byte('0'+d))
}

// adjustMagnitude adds delta to the scale, reporting
// the int32 overflow ICU DecimalQuantity signals with
// ArithmeticException. A zero quantity is unaffected.
func (q *parseQuantity) adjustMagnitude(delta int) (overflow bool) {
	if len(q.digits) == 0 {
		return false
	}
	ns := int64(q.scale) + int64(delta)
	if ns > 2147483647 || ns < -2147483648 || ns+int64(len(q.digits)) > 2147483647 {
		return true
	}
	q.scale = int(ns)
	return false
}

func (q *parseQuantity) removeLast(n int) {
	if n >= len(q.digits) {
		q.digits = q.digits[:0]
		return
	}
	q.digits = q.digits[:len(q.digits)-n]
}

func (q *parseQuantity) clear() {
	q.digits = q.digits[:0]
	q.scale = 0
	q.neg = false
}

func (q *parseQuantity) fitsInLong() bool {
	digits := strings.TrimRight(string(q.digits), "0")
	scale := q.scale + (len(q.digits) - len(digits))
	if digits == "" {
		return true
	}
	if scale < 0 {
		return false
	}
	total := len(digits) + scale
	if total < 19 {
		return true
	}
	if total > 19 {
		return false
	}
	return digits+strings.Repeat("0", scale) <= "9223372036854775807"
}

func (q *parseQuantity) toLong() int64 {
	digits := strings.TrimRight(string(q.digits), "0")
	scale := q.scale + (len(q.digits) - len(digits))
	if digits == "" {
		return 0
	}
	v, _ := strconv.ParseInt(digits+strings.Repeat("0", scale), 10, 64)
	return v
}

// parseSegment is the input cursor, mirroring ICU
// StringSegment over bytes.
type parseSegment struct {
	s   string
	off int
}

func (seg *parseSegment) remaining() int { return len(seg.s) - seg.off }
func (seg *parseSegment) empty() bool    { return seg.off >= len(seg.s) }

func (seg *parseSegment) cp() (rune, int) {
	if seg.empty() {
		return 0, 0
	}
	r, size := utf8.DecodeRuneInString(seg.s[seg.off:])
	return r, size
}

func (seg *parseSegment) consume(n int) { seg.off += n }
func (seg *parseSegment) setOffset(n int) {
	if n < 0 {
		n = 0
	}
	if n > len(seg.s) {
		n = len(seg.s)
	}
	seg.off = n
}

// commonPrefix matches str against the segment,
// comparing codepoints exactly or under simple case
// folding. It returns the segment bytes and str bytes
// matched, whether str matched in full, and whether
// the match consumed the whole remaining segment (the
// ICU partial-match signal).
func (seg *parseSegment) commonPrefix(str string, fold bool) (segBytes, strBytes int, full, partial bool) {
	i, j := seg.off, 0
	for j < len(str) {
		if i >= len(seg.s) {
			return i - seg.off, j, false, true
		}
		r1, s1 := utf8.DecodeRuneInString(seg.s[i:])
		r2, s2 := utf8.DecodeRuneInString(str[j:])
		if fold {
			if !foldEq(r1, r2) {
				break
			}
		} else if r1 != r2 {
			break
		}
		i += s1
		j += s2
	}
	return i - seg.off, j, j == len(str), i == len(seg.s)
}

func foldEq(a, b rune) bool {
	if a == b {
		return true
	}
	return foldMin(a) == foldMin(b)
}

func foldMin(r rune) rune {
	m := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < m {
			m = f
		}
	}
	return m
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// digitValue returns the value of a Unicode Nd digit,
// or -1.
func digitValue(r rune) int {
	if !unicode.IsDigit(r) {
		return -1
	}
	for _, rg := range unicode.Nd.R16 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) / int(rg.Stride) % 10
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) / int(rg.Stride) % 10
		}
	}
	return -1
}

func isBidiControl(r rune) bool {
	return r == 0x061C || r == 0x200E || r == 0x200F ||
		(r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

func isVariationSelector(r rune) bool {
	return (r >= 0x180B && r <= 0x180D) || (r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0xE0100 && r <= 0xE01EF)
}

// isIgnorable reports membership in the ICU lenient
// ignorables set: Zs, tab, Bidi_Control, and
// Variation_Selector.
func isIgnorable(r rune) bool {
	return r == '\t' || unicode.Is(unicode.Zs, r) || isBidiControl(r) || isVariationSelector(r)
}

func runeSet(ranges ...[2]rune) map[rune]bool {
	m := make(map[rune]bool)
	for _, rg := range ranges {
		for r := rg[0]; r <= rg[1]; r++ {
			m[r] = true
		}
	}
	return m
}

func singleSet(rs ...rune) map[rune]bool {
	m := make(map[rune]bool, len(rs))
	for _, r := range rs {
		m[r] = true
	}
	return m
}

func mergeSets(sets ...map[rune]bool) map[rune]bool {
	m := make(map[rune]bool)
	for _, s := range sets {
		for r := range s {
			m[r] = true
		}
	}
	return m
}

// ICU StaticUnicodeSets contents.
var (
	commaSet  = singleSet(0x002C, 0x060C, 0x066B, 0x2E41, 0x3001, 0xFE10, 0xFE11, 0xFE50, 0xFE51, 0xFF0C, 0xFF64)
	periodSet = singleSet(0x002E, 0x2024, 0x3002, 0xFE12, 0xFE52, 0xFF0E, 0xFF61)

	otherGroupingSet = mergeSets(
		singleSet(0x0020, 0x0027, 0x00A0, 0x02BC, 0x055A, 0x066C, 0x1FBD, 0x1FBF, 0x2018, 0x2019, 0x202F, 0x205F, 0x3000, 0xFF07),
		runeSet([2]rune{0x2000, 0x200A}),
	)

	allSeparatorSet = mergeSets(commaSet, periodSet, otherGroupingSet,
		singleSet(0x002C, 0x002E, 0x066C, 0xFE12))

	minusSignSet    = mergeSets(singleSet(0x002D, 0x207B, 0x208B, 0x2212, 0x2796, 0xFE63, 0xFF0D), runeSet([2]rune{0x2010, 0x2013}))
	plusSignSet     = singleSet(0x002B, 0x207A, 0x208A, 0x2795, 0xFB29, 0xFE62, 0xFF0B)
	percentSignSet  = singleSet(0x0025, 0x066A, 0xFE6A, 0xFF05)
	permilleSignSet = singleSet(0x0609, 0x2030)
	approxSignSet   = singleSet(0x007E, 0x223C, 0x2243, 0x2248, 0x7D04)
	infinitySignSet = singleSet(0x221E)
)
