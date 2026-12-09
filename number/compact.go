package number

import (
	"strings"
	"unicode"
	"unicode/utf8"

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
		return f.assembleCompact(f.shape("0"), d.neg, "0", false)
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
		number, signHandled := f.renderCompactNumber(scaled, cats, ok, d.neg)
		selection := plainString(scaled.digits, scaled.exp)
		return f.assembleCompact(number, d.neg && !signHandled, selection, ok)
	}
	// Unreachable in practice: magnitude bumps settle in
	// at most two iterations.
	scaled := d.roundSig(max(2, d.magnitude()+1), f.rounding)
	number, _ := f.renderCompactNumber(scaled, nil, false, d.neg)
	return f.assembleCompact(number, d.neg, plainString(scaled.digits, scaled.exp), false)
}

func (f *Formatter) compactTable() cldrdata.CompactPatterns {
	if f.compactCurrency {
		return f.data.CurrencyCompact
	}
	if f.compactStyle == CompactShort {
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
	if pos, _, _ := splitCompactSubpatterns(base); pos == "0" {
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

// countCompactZeros counts the unquoted '0' digits of
// the positive subpattern; a negative subpattern after
// ';' (for example sw "elfu 0;elfu -0") does not
// contribute to the divisor.
func countCompactZeros(pattern string) int {
	pos, _, _ := splitCompactSubpatterns(pattern)
	n := 0
	for i := 0; i < len(pos); i++ {
		if pos[i] == '\'' {
			if j := skipQuoted(pos, i); j > 0 {
				i = j - 1
				continue
			}
		}
		if pos[i] == '0' {
			n++
		}
	}
	return n
}

// splitCompactSubpatterns splits a compact pattern on
// the unquoted ';' into positive and negative
// subpatterns.
func splitCompactSubpatterns(pattern string) (pos, neg string, hasNeg bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			if j := skipQuoted(pattern, i); j > 0 {
				i = j - 1
				continue
			}
		}
		if pattern[i] == ';' {
			return pattern[:i], pattern[i+1:], true
		}
	}
	return pattern, "", false
}

// renderCompactNumber renders the scaled value with the
// compact pattern chosen by plural category, or plainly
// (grouped) for the fallback. The second result reports
// whether a negative subpattern already carries the
// sign, as in sw "elfu -1.2".
func (f *Formatter) renderCompactNumber(scaled decimal, cats map[string]string, ok bool, neg bool) (string, bool) {
	intStr, fracStr := splitIntFrac(scaled)
	if !ok {
		return f.renderCompactPlain(intStr, fracStr), false
	}
	selection := plainString(scaled.digits, scaled.exp)
	cat := f.compactCategory(selection)
	pattern := ""
	// An exact-count pattern (CLDR count-1, for example
	// French "mille") applies when the rounded scaled
	// value is exactly 1, ahead of plural-category
	// selection.
	if p, ok := cats["1"]; ok && scaledIsOne(scaled) {
		pattern = p
		cat = "1"
	} else {
		pattern = cats[cat]
	}
	if pattern == "" {
		pattern = cats["other"]
		cat = "other"
	}
	// Currency compact patterns carry an
	// alphaNextToNumber variant for alphabetic
	// currency symbols (for example "CHF" next to the
	// number takes a no-break space).
	alphaApplied := false
	if f.compactCurrency && f.currencyAlpha() {
		if alt := cats[cat+"-alpha"]; alt != "" {
			pattern = alt
			alphaApplied = true
		}
	}
	if pattern == "" {
		return f.renderCompactPlain(intStr, fracStr), false
	}
	pos, negPart, hasNeg := splitCompactSubpatterns(pattern)
	chosen := pos
	signHandled := false
	if neg && hasNeg {
		chosen = negPart
		signHandled = true
	}
	if chosen == "0" {
		return f.renderCompactPlain(intStr, fracStr), false
	}
	prefix, suffix, hasZero := splitCompactPattern(chosen)
	if !hasZero {
		// Exact-count pattern such as Italian "mille":
		// the pattern text replaces the number.
		return f.compactAffixText(prefix, selection, signHandled), signHandled
	}
	number := f.renderCompactPlain(intStr, fracStr)
	prefixText := f.compactAffixText(prefix, selection, signHandled)
	suffixText := f.compactAffixText(suffix, selection, signHandled)
	if f.compactCurrency && !alphaApplied {
		// Currency spacing inserts at a ¤ boundary
		// adjacent to the number, as in id-ID "Rp"
		// taking a no-break space. An applied
		// alphaNextToNumber variant already carries
		// the space.
		if strings.HasSuffix(prefix, "¤") {
			n := 0
			for s := prefix; strings.HasSuffix(s, "¤"); s = s[:len(s)-len("¤")] {
				n++
			}
			prefixText += spacingInsert(f.data, true, f.currency.text(f.loc, n, selection), number)
		}
		if strings.HasPrefix(suffix, "¤") {
			suffixText = spacingInsert(f.data, false, f.currency.text(f.loc, countRunes(suffix, '¤'), selection), number) + suffixText
		}
	}
	return prefixText + number + suffixText, signHandled
}

// currencyAlpha reports whether the currency symbol
// consists entirely of letters, selecting
// alphaNextToNumber compact pattern variants. A mixed
// symbol such as "US$" is not alphabetic.
func (f *Formatter) currencyAlpha() bool {
	if f.currency == nil || f.currency.symbol == "" {
		return false
	}
	for _, r := range f.currency.symbol {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// compactAffixText renders a compact pattern affix:
// quoted literals resolve, ¤ runs become currency
// text, and in a negative subpattern '-' becomes the
// locale minus sign.
func (f *Formatter) compactAffixText(s, selection string, negative bool) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\'':
			j := skipQuoted(s, i)
			if j < 0 {
				b.WriteString(s[i:])
				i = len(s)
				continue
			}
			b.WriteString(unquote(s[i:j]))
			i = j
		case r == '¤' && f.currency != nil:
			n := countRunes(s[i:], '¤')
			b.WriteString(f.currency.text(f.loc, n, selection))
			i += n * size
		case r == '-' && negative:
			b.WriteString(f.data.Symbols.Minus)
			i += size
		default:
			b.WriteRune(r)
			i += size
		}
	}
	return b.String()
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

// splitCompactPattern splits a compact subpattern into
// the raw prefix before the first unquoted '0' and the
// raw suffix after the last unquoted '0'. Quoted
// literals and ¤ runs stay in the affixes for
// compactAffixText to resolve.
func splitCompactPattern(pattern string) (prefix, suffix string, hasZero bool) {
	first, last := -1, -1
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			if j := skipQuoted(pattern, i); j > 0 {
				i = j - 1
				continue
			}
		}
		if pattern[i] == '0' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return pattern, "", false
	}
	return pattern[:first], pattern[last+1:], true
}

// assembleCompact joins a compact number with sign
// handling. When a compact pattern applied, the number
// text already carries the currency affixes from the
// pattern, and a negative value prepends the minus
// sign. The fallback (below the compact magnitudes)
// uses the standard currency pattern affixes.
func (f *Formatter) assembleCompact(number string, neg bool, selection string, patternApplied bool) string {
	if f.compactCurrency && !patternApplied {
		return f.assembleAffixes(f.compactPrefix, f.compactSuffix, number, neg, selection, padNone, 0, 0)
	}
	if neg {
		return f.data.Symbols.Minus + number
	}
	return number
}
