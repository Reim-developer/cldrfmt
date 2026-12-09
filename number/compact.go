package number

import (
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
)

// formatCompact renders a compact decimal or currency
// value. The magnitude selects a pattern from the CLDR
// compact table; the pattern's zero count fixes the
// divisor; the scaled value is rounded to
// max(2, integerDigits) significant digits (ICU compact
// precision), and a rounding carry that changes the
// magnitude re-selects the pattern (999500 -> 1M).
func (f *Formatter) formatCompact(d decimal) string {
	if d.isZero() {
		return f.assembleCompact(f.shape("0"), d.neg, "0")
	}
	table := f.compactTable()
	magnitudeExp := d.magnitude()
	for iter := 0; iter < 8; iter++ {
		cats, divisorExp, ok := f.compactPattern(table, magnitudeExp)
		scaled := d.shift(-divisorExp)
		sig := max(2, scaled.magnitude()+1)
		scaled = scaled.roundSig(sig, f.rounding)
		if roundedMagnitude := scaled.shift(divisorExp).magnitude(); roundedMagnitude != magnitudeExp {
			magnitudeExp = roundedMagnitude
			continue
		}
		number := f.renderCompactNumber(scaled, cats, ok)
		selection := plainString(scaled.digits, scaled.exp)
		return f.assembleCompact(number, d.neg, selection)
	}
	// Unreachable in practice: magnitude bumps settle in
	// at most two iterations.
	scaled := d.roundSig(max(2, d.magnitude()+1), f.rounding)
	return f.assembleCompact(f.renderCompactNumber(scaled, nil, false), d.neg, plainString(scaled.digits, scaled.exp))
}

func (f *Formatter) compactTable() cldrdata.CompactPatterns {
	if f.compactCurrency || f.compactStyle == CompactShort {
		return f.data.CompactShort
	}
	return f.data.CompactLong
}

// compactPattern returns the category patterns for the
// magnitude and the divisor exponent. ok is false for
// the fallback (below the smallest compact magnitude,
// or a "0" pattern), where the value renders plainly
// with compact precision and divisor 1.
func (f *Formatter) compactPattern(table cldrdata.CompactPatterns, magnitudeExp int) (cats map[string]string, divisorExp int, ok bool) {
	if magnitudeExp < 3 || table == nil {
		return nil, 0, false
	}
	keyExp := min(magnitudeExp, maxCompactKeyExp(table))
	cats = table[pow10String(keyExp)]
	if cats == nil {
		return nil, 0, false
	}
	// The divisor follows the zero count of the "other"
	// pattern (all categories share it, except the
	// zero-less exact-count pattern "mille").
	base := cats["other"]
	if base == "" {
		for _, p := range cats {
			base = p
			break
		}
	}
	if base == "0" {
		return nil, 0, false
	}
	zeros := countCompactZeros(base)
	if zeros == 0 {
		return nil, 0, false
	}
	return cats, keyExp - zeros + 1, true
}

// maxCompactKeyExp returns the largest magnitude
// exponent in the table (14 for most locales, 19 for
// Japanese).
func maxCompactKeyExp(table cldrdata.CompactPatterns) int {
	maxExp := 0
	for key := range table {
		if exp := len(key) - 1; exp > maxExp {
			maxExp = exp
		}
	}
	return maxExp
}

func pow10String(exp int) string {
	return "1" + strings.Repeat("0", exp)
}

// scaledIsOne reports whether the scaled compact value
// is exactly 1.
func scaledIsOne(scaled decimal) bool {
	digits := strings.TrimRight(scaled.digits, "0")
	if digits != "1" {
		return false
	}
	// Value = digits x 10^exp; trailing zeros removed
	// from digits raise exp by their count.
	return scaled.exp+(len(scaled.digits)-len(digits)) == 0
}

func countCompactZeros(pattern string) int {
	n := 0
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '0' {
			n++
		}
	}
	return n
}

// renderCompactNumber renders the scaled value with the
// compact pattern chosen by plural category, or plainly
// (grouped) for the fallback.
func (f *Formatter) renderCompactNumber(scaled decimal, cats map[string]string, ok bool) string {
	intStr, fracStr := splitIntFrac(scaled)
	if !ok {
		return f.renderCompactPlain(intStr, fracStr)
	}
	selection := plainString(scaled.digits, scaled.exp)
	pattern := ""
	// An exact-count pattern (CLDR count-1, for example
	// French "mille") applies when the rounded scaled
	// value is exactly 1, ahead of plural-category
	// selection.
	if p, ok := cats["1"]; ok && scaledIsOne(scaled) {
		pattern = p
	} else {
		pattern = cats[f.compactCategory(selection)]
	}
	if pattern == "" {
		pattern = cats["other"]
	}
	if pattern == "" || pattern == "0" {
		return f.renderCompactPlain(intStr, fracStr)
	}
	prefix, suffix, hasZero := splitCompactPattern(pattern)
	if !hasZero {
		// Exact-count pattern such as Italian "mille":
		// the pattern text replaces the number.
		return prefix + suffix
	}
	return prefix + f.renderCompactPlain(intStr, fracStr) + suffix
}

func (f *Formatter) renderCompactPlain(intStr, fracStr string) string {
	primary, secondary := f.compactGrouping()
	// Compact grouping requires at least two digits in
	// the leading group beyond the primary size, as in
	// ICU: German compact 1235 stays ungrouped while
	// 999999 groups.
	if len(intStr) >= primary+max(f.data.MinGroupingDigits, 2) {
		intStr = groupDigits(intStr, primary, secondary, f.groupSep)
	}
	var b strings.Builder
	b.WriteString(f.shape(intStr))
	if fracStr != "" {
		b.WriteString(f.decimalSep)
		b.WriteString(f.shape(fracStr))
	}
	return b.String()
}

// compactGrouping returns the grouping sizes of the
// locale decimal pattern, used for compact scaled
// values that need grouping. The sizes are computed
// once at construction.
func (f *Formatter) compactGrouping() (primary, secondary int) {
	return f.compactPrimary, f.compactSecondary
}

// splitCompactPattern splits a compact pattern into the
// literal prefix before the first '0' and the suffix
// after the last '0', resolving quoted literals.
func splitCompactPattern(pattern string) (prefix, suffix string, hasZero bool) {
	first := strings.IndexByte(pattern, '0')
	if first < 0 {
		return unquoteCompact(pattern), "", false
	}
	last := strings.LastIndexByte(pattern, '0')
	return unquoteCompact(pattern[:first]), unquoteCompact(pattern[last+1:]), true
}

func unquoteCompact(s string) string {
	if !strings.Contains(s, "'") {
		return s
	}
	var b strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\'' {
			j := skipQuoted(s, i)
			if j < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(unquote(s[i:j]))
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// assembleCompact joins a compact number with currency
// affixes (for currency compact) and sign handling:
// negatives prepend the minus sign before the prefix.
func (f *Formatter) assembleCompact(number string, neg bool, selection string) string {
	if !f.compactCurrency {
		if neg {
			return f.data.Symbols.Minus + number
		}
		return number
	}
	return f.assembleAffixes(f.compactPrefix, f.compactSuffix, number, neg, selection, padNone, 0, 0)
}
