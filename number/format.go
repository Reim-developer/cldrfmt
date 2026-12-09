package number

import (
	"strings"
	"unicode/utf8"

	"github.com/Reim-developer/cldrfmt/plural"
)

// renderedNumber is the shaped number segment plus the
// plain selection string used for currency plural
// names.
type renderedNumber struct {
	text      string
	selection string
}

func (f *Formatter) formatDecimal(d decimal) string {
	if f.kind == kindCompact {
		return f.formatCompact(d)
	}
	return f.formatPattern(d)
}

func (f *Formatter) formatSpecial(kind specialKind) string {
	var num string
	neg := false
	switch kind {
	case specialNaN:
		num = f.data.Symbols.NaN
	case specialPosInf:
		num = f.data.Symbols.Infinity
	case specialNegInf:
		num = f.data.Symbols.Infinity
		neg = true
	}
	if f.kind == kindCompact {
		return f.assembleCompact(num, neg, "", false)
	}
	return f.assemble(num, neg, "")
}

// effectiveFrac returns the min/max fraction digits in
// force, applying the currency override.
func (f *Formatter) effectiveFrac() (minFrac, maxFrac int) {
	minFrac, maxFrac = f.compiled.minFrac, f.compiled.maxFrac
	if f.currency != nil && (f.compiled.currencyOverride || f.currencyForced()) {
		return f.currency.fracDigit, f.currency.fracDigit
	}
	return minFrac, maxFrac
}

func (f *Formatter) currencyForced() bool {
	// Compile applies the override whenever a currency
	// was resolved for a pattern formatter: either the
	// pattern carries ¤ or WithCurrency was given (the
	// standard currency constructors pass WithCurrency).
	return f.currency != nil
}

func (f *Formatter) effectiveIncrement() *decimal {
	if f.compiled.increment != nil {
		return f.compiled.increment
	}
	if f.currency != nil {
		return f.currency.increment
	}
	return nil
}

func (f *Formatter) formatPattern(d decimal) string {
	cp := f.compiled
	d = d.shift(cp.multiplier)
	var rn renderedNumber
	if cp.scientific {
		rn = f.renderScientific(d)
	} else {
		rn = f.renderPlain(d)
	}
	return f.assemble(rn.text, d.neg, rn.selection)
}

// renderPlain rounds and renders a non-scientific
// number segment.
func (f *Formatter) renderPlain(d decimal) renderedNumber {
	cp := f.compiled
	if cp.minSig > 0 {
		return f.renderSignificant(d)
	}
	minFrac, maxFrac := f.effectiveFrac()
	if inc := f.effectiveIncrement(); inc != nil {
		d = d.roundIncrement(*inc, f.rounding)
	}
	d = d.roundFrac(maxFrac, f.rounding)

	intStr, fracStr := splitIntFrac(d)
	for len(fracStr) < maxFrac {
		fracStr += "0"
	}
	for len(fracStr) > minFrac && strings.HasSuffix(fracStr, "0") {
		fracStr = fracStr[:len(fracStr)-1]
	}
	selection := intStr
	if len(fracStr) > 0 {
		selection = intStr + "." + fracStr
	}

	intDisplayed := intStr
	for len(intDisplayed) < cp.minInt {
		intDisplayed = "0" + intDisplayed
	}
	if cp.minInt == 0 && minFrac > 0 && len(fracStr) > 0 && intStr == "0" {
		intDisplayed = ""
	}
	if cp.grouping && intDisplayed != "" && len(intDisplayed) >= cp.primary+f.data.MinGroupingDigits {
		intDisplayed = groupDigits(intDisplayed, cp.primary, cp.secondary, f.groupSep)
	}

	var b strings.Builder
	b.WriteString(f.shape(intDisplayed))
	if len(fracStr) > 0 || (cp.hasDot && cp.maxFrac == 0) {
		b.WriteString(f.decimalSep)
		b.WriteString(f.shape(fracStr))
	}
	return renderedNumber{text: b.String(), selection: selection}
}

// renderSignificant renders a significant-digit (@)
// pattern: the value is rounded to at most maxSig
// significant digits, then padded with trailing zeros
// to at least minSig significant digits.
func (f *Formatter) renderSignificant(d decimal) renderedNumber {
	cp := f.compiled
	d = d.roundSig(cp.maxSig, f.rounding)
	var intStr, fracStr string
	sigCount := 0
	if d.isZero() {
		intStr = "0"
		fracStr = strings.Repeat("0", cp.minSig-1)
		sigCount = cp.minSig
	} else {
		digits := d.digits
		exp := d.exp
		for len(digits) < cp.minSig {
			digits += "0"
			exp--
		}
		sigCount = len(digits)
		intStr, fracStr = splitIntFrac(decimal{neg: d.neg, digits: digits, exp: exp})
		for len(fracStr) > 0 && sigCount > cp.minSig && strings.HasSuffix(fracStr, "0") {
			fracStr = fracStr[:len(fracStr)-1]
			sigCount--
		}
	}
	selection := intStr
	if len(fracStr) > 0 {
		selection = intStr + "." + fracStr
	}
	intDisplayed := intStr
	for len(intDisplayed) < cp.minInt {
		intDisplayed = "0" + intDisplayed
	}
	if cp.minInt == 0 && !d.isZero() && len(fracStr) > 0 && intStr == "0" {
		intDisplayed = ""
	}
	if cp.grouping && intDisplayed != "" && len(intDisplayed) >= cp.primary+f.data.MinGroupingDigits {
		intDisplayed = groupDigits(intDisplayed, cp.primary, cp.secondary, f.groupSep)
	}
	var b strings.Builder
	b.WriteString(f.shape(intDisplayed))
	if len(fracStr) > 0 || (cp.hasDot && cp.maxFrac == 0) {
		b.WriteString(f.decimalSep)
		b.WriteString(f.shape(fracStr))
	}
	return renderedNumber{text: b.String(), selection: selection}
}

// splitIntFrac splits a rounded decimal into integer
// digits (at least "0") and fraction digits (length
// max(0,-exp), untrimmed).
func splitIntFrac(d decimal) (intStr, fracStr string) {
	if d.isZero() {
		return "0", ""
	}
	intCount := len(d.digits) + d.exp
	switch {
	case intCount <= 0:
		return "0", strings.Repeat("0", -intCount) + d.digits
	case intCount >= len(d.digits):
		return d.digits + strings.Repeat("0", intCount-len(d.digits)), ""
	default:
		return d.digits[:intCount], d.digits[intCount:]
	}
}

func groupDigits(intStr string, primary, secondary int, sep string) string {
	if primary <= 0 || len(intStr) <= primary {
		return intStr
	}
	if secondary <= 0 {
		secondary = primary
	}
	var groups []string
	rest := intStr
	size := primary
	for len(rest) > size {
		groups = append(groups, rest[len(rest)-size:])
		rest = rest[:len(rest)-size]
		size = secondary
	}
	groups = append(groups, rest)
	for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
		groups[i], groups[j] = groups[j], groups[i]
	}
	return strings.Join(groups, sep)
}

// renderScientific rounds and renders a scientific
// number segment.
func (f *Formatter) renderScientific(d decimal) renderedNumber {
	cp := f.compiled
	sigMin := cp.minInt + cp.minFrac
	if sigMin == 0 {
		sigMin = 1
	}
	sigMax := 0 // 0 = unlimited
	if cp.minSig > 0 {
		sigMin = cp.minSig
		sigMax = cp.maxSig
	} else if cp.sciUnlimited {
		sigMax = 0
	} else if cp.minInt == 0 && cp.minFrac == 0 {
		if cp.maxFrac > 0 {
			sigMax = cp.maxFrac + 1
		}
	} else {
		sigMax = cp.minInt + cp.maxFrac
	}

	exponent := 0
	intDigits := 0
	var mantissa string
	if d.isZero() {
		if cp.maxInt == 0 {
			intDigits = 0
		} else {
			intDigits = max(cp.minInt, 1)
		}
		total := max(sigMin, intDigits)
		mantissa = strings.Repeat("0", total)
	} else {
		exp10 := d.magnitude()
		exponent, intDigits = scientificExponent(exp10, cp)
		dr := d
		if sigMax > 0 {
			dr = d.roundSig(sigMax, f.rounding)
			if dr.magnitude() != exp10 {
				exponent, intDigits = scientificExponent(dr.magnitude(), cp)
			}
		}
		total := len(dr.digits)
		if sigMax > 0 {
			total = max(intDigits, sigMax)
		} else {
			total = max(total, intDigits)
		}
		mantissa = dr.digits
		for len(mantissa) < total {
			mantissa += "0"
		}
		for len(mantissa) > sigMin && len(mantissa) > intDigits && strings.HasSuffix(mantissa, "0") {
			mantissa = mantissa[:len(mantissa)-1]
		}
		if inc := f.effectiveIncrement(); inc != nil {
			mantissa, intDigits, exponent = f.applyScientificIncrement(mantissa, intDigits, exponent, sigMin, *inc)
		}
	}

	selection := plainString(mantissa, intDigits-len(mantissa)+exponent)
	intPart := mantissa[:intDigits]
	fracPart := mantissa[intDigits:]
	var b strings.Builder
	b.WriteString(f.shape(intPart))
	if fracPart != "" {
		b.WriteString(f.decimalSep)
		b.WriteString(f.shape(fracPart))
	}
	b.WriteString(f.data.Symbols.Exponential)
	expDigits := itoa(abs(exponent))
	for len(expDigits) < cp.minExpDigits {
		expDigits = "0" + expDigits
	}
	if exponent < 0 {
		b.WriteString(f.data.Symbols.Minus)
	} else if cp.expForcePlus {
		b.WriteString(f.data.Symbols.Plus)
	}
	b.WriteString(f.shape(expDigits))
	return renderedNumber{text: b.String(), selection: selection}
}

func scientificExponent(exp10 int, cp *compiledPattern) (exponent, intDigits int) {
	if cp.maxInt == 0 {
		return exp10 + 1, 0
	}
	exponent = floorDiv(exp10, cp.maxInt) * cp.maxInt
	intDigits = exp10 - exponent + 1
	if intDigits < cp.minInt {
		exponent -= cp.minInt - intDigits
		intDigits = cp.minInt
	}
	return exponent, intDigits
}

// applyScientificIncrement rounds the mantissa to the
// increment multiple, as ICU does for scientific
// patterns with increment digits (5E0 formats 9999 as
// 0E4).
func (f *Formatter) applyScientificIncrement(mantissa string, intDigits, exponent, sigMin int, inc decimal) (string, int, int) {
	cp := f.compiled
	m := normalizeDecimal(false, mantissa, intDigits-len(mantissa))
	m = m.roundIncrement(inc, f.rounding)
	if m.isZero() {
		id := 0
		if cp.maxInt > 0 {
			id = max(cp.minInt, 1)
		}
		return strings.Repeat("0", max(sigMin, id)), id, exponent
	}
	newInt := m.magnitude() + 1
	for cp.maxInt > 0 && newInt > cp.maxInt {
		m = m.shift(-cp.maxInt)
		exponent += cp.maxInt
		newInt = m.magnitude() + 1
	}
	if cp.maxInt == 0 && newInt > 0 {
		m = m.shift(-newInt)
		exponent += newInt
		newInt = 0
	}
	digits := m.digits
	total := max(newInt, sigMin)
	for len(digits) < total {
		digits += "0"
	}
	// The mantissa digits must cover newInt integer
	// digits; digits from m may be shorter when m has
	// trailing zeros trimmed.
	for len(digits)+m.exp < newInt {
		digits += "0"
	}
	for len(digits) > sigMin && len(digits) > newInt && strings.HasSuffix(digits, "0") {
		digits = digits[:len(digits)-1]
	}
	return digits, newInt, exponent
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// assemble joins prefix, number, and suffix with sign
// handling, currency spacing, and padding.
func (f *Formatter) assemble(number string, neg bool, selection string) string {
	cp := f.compiled
	prefix, suffix := cp.prefix, cp.suffix
	minus := false
	if neg {
		if cp.hasNeg {
			prefix, suffix = cp.negPrefix, cp.negSuffix
		} else {
			minus = true
		}
	}
	return f.assembleAffixes(prefix, suffix, number, minus, selection, cp.padPos, cp.padChar, cp.padWidth)
}

func (f *Formatter) assembleAffixes(prefix, suffix []affix, number string, minus bool, selection string, padPos padPosition, padChar rune, padWidth int) string {
	prefixText := f.renderAffixes(prefix, selection)
	suffixText := f.renderAffixes(suffix, selection)

	// Currency spacing at the number boundary.
	if f.currency != nil {
		if len(prefix) > 0 && prefix[len(prefix)-1].kind == affixCurrency && padPos != padAfterPrefix {
			prefixText += spacingInsert(f.data, true, f.currencyText(prefix[len(prefix)-1], selection), number)
		}
		if len(suffix) > 0 && suffix[0].kind == affixCurrency && padPos != padBeforeSuffix {
			suffixText = spacingInsert(f.data, false, f.currencyText(suffix[0], selection), number) + suffixText
		}
	}

	var b strings.Builder
	if minus {
		b.WriteString(f.data.Symbols.Minus)
	}
	b.WriteString(prefixText)
	b.WriteString(number)
	b.WriteString(suffixText)
	out := b.String()

	if padPos == padNone || padWidth == 0 {
		return out
	}
	padCount := padWidth - utf8.RuneCountInString(out)
	if padCount <= 0 {
		return out
	}
	pad := strings.Repeat(string(padChar), padCount)
	switch padPos {
	case padBeforePrefix:
		return pad + out
	case padAfterPrefix:
		head := prefixText
		if minus {
			head = f.data.Symbols.Minus + head
		}
		return head + pad + number + suffixText
	case padBeforeSuffix:
		head := prefixText
		if minus {
			head = f.data.Symbols.Minus + head
		}
		return head + number + pad + suffixText
	default: // padAfterSuffix
		return out + pad
	}
}

func (f *Formatter) currencyText(a affix, selection string) string {
	if f.currency == nil {
		return "¤"
	}
	return f.currency.text(f.loc, a.count, selection)
}

func (f *Formatter) renderAffixes(affixes []affix, selection string) string {
	var b strings.Builder
	for _, a := range affixes {
		switch a.kind {
		case affixLiteral:
			b.WriteString(a.literal)
		case affixCurrency:
			b.WriteString(f.currencyText(a, selection))
		case affixPercent:
			b.WriteString(f.data.Symbols.Percent)
		case affixPerMille:
			b.WriteString(f.data.Symbols.PerMille)
		case affixPlus:
			b.WriteString(f.data.Symbols.Plus)
		case affixMinus:
			b.WriteString(f.data.Symbols.Minus)
		}
	}
	return b.String()
}

// shape maps ASCII digits to the locale numbering
// system.
func (f *Formatter) shape(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			b.WriteRune(f.digits[c-'0'])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// compactCategory selects the plural category for a
// compact mantissa selection string.
func (f *Formatter) compactCategory(selection string) string {
	cat, err := plural.Select(f.loc, plural.Cardinal, selection)
	if err != nil {
		return "other"
	}
	return cat.String()
}
