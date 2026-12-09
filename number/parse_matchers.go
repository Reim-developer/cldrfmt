package number

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// parseMatcher mirrors ICU NumberParseMatcher.
type parseMatcher interface {
	smoke(seg *parseSegment, res *parsedNumber) bool
	match(seg *parseSegment, res *parsedNumber) bool
	postProcess(res *parsedNumber)
}

func isFlexible(m parseMatcher) bool {
	fm, ok := m.(interface{ flexible() bool })
	return ok && fm.flexible()
}

// numberParser is the greedy matcher chain of ICU
// NumberParserImpl in lenient mode.
type numberParser struct {
	matchers []parseMatcher
}

func (p *numberParser) parse(s string) *parsedNumber {
	seg := &parseSegment{s: s}
	res := &parsedNumber{}
	for !seg.empty() {
		changed := false
		for _, m := range p.matchers {
			if seg.empty() {
				break
			}
			if !m.smoke(seg, res) {
				continue
			}
			before := seg.off
			m.match(seg, res)
			if seg.off != before {
				changed = true
				break
			}
		}
		if !changed {
			break
		}
	}
	for _, m := range p.matchers {
		m.postProcess(res)
	}
	if res.flags&flagNegative != 0 && res.q != nil {
		res.q.neg = !res.q.neg
	}
	return res
}

type symKind int

const (
	symMinus symKind = iota
	symPlus
	symApprox
	symPercent
	symPermille
	symNaN
	symInfinity
	symIgnorables
	symPadding
	symCodePoint
)

// symbolMatcher mirrors ICU SymbolMatcher: an exact
// (fold-case) string match, else a single codepoint
// from the set.
type symbolMatcher struct {
	str           string
	set           map[rune]bool
	kind          symKind
	cp            rune
	allowTrailing bool
}

func (m *symbolMatcher) flexible() bool {
	return m.kind == symIgnorables || m.kind == symPadding
}

func (m *symbolMatcher) disabled(res *parsedNumber) bool {
	switch m.kind {
	case symMinus, symPlus, symApprox:
		return !m.allowTrailing && res.seenNumber()
	case symPercent:
		return res.flags&flagPercent != 0
	case symPermille:
		return res.flags&flagPermille != 0
	case symNaN:
		return res.seenNumber()
	case symInfinity:
		return res.flags&flagInfinity != 0
	}
	return false
}

func (m *symbolMatcher) accept(seg *parseSegment, res *parsedNumber) {
	switch m.kind {
	case symIgnorables, symPadding:
		return
	}
	res.charEnd = seg.off
	switch m.kind {
	case symMinus:
		res.flags |= flagNegative
	case symPercent:
		res.flags |= flagPercent
	case symPermille:
		res.flags |= flagPermille
	case symNaN:
		res.flags |= flagNaN
	case symInfinity:
		res.flags |= flagInfinity
	}
}

func (m *symbolMatcher) smoke(seg *parseSegment, res *parsedNumber) bool {
	if seg.empty() {
		return false
	}
	cp, _ := seg.cp()
	if m.kind == symCodePoint {
		return cp == m.cp
	}
	if m.kind == symIgnorables {
		return isIgnorable(cp)
	}
	if m.str != "" && foldEq(cp, firstRune(m.str)) {
		return true
	}
	return m.set[cp]
}

func (m *symbolMatcher) match(seg *parseSegment, res *parsedNumber) bool {
	if m.disabled(res) {
		return false
	}
	if m.kind == symCodePoint {
		if cp, size := seg.cp(); cp == m.cp && size > 0 {
			seg.consume(size)
			res.charEnd = seg.off
			return false
		}
		return false
	}
	if m.kind == symIgnorables {
		if cp, size := seg.cp(); size > 0 && isIgnorable(cp) {
			seg.consume(size)
			return false
		}
		return seg.empty()
	}
	partial := false
	if m.str != "" {
		segBytes, _, full, part := seg.commonPrefix(m.str, true)
		if full {
			seg.consume(segBytes)
			m.accept(seg, res)
			return false
		}
		partial = part
	}
	if cp, size := seg.cp(); size > 0 && m.set[cp] {
		seg.consume(size)
		m.accept(seg, res)
		return false
	}
	if m.str == "" {
		return seg.empty()
	}
	return partial
}

func (m *symbolMatcher) postProcess(res *parsedNumber) {}

// currencyMatcher mirrors ICU CombinedCurrencyMatcher
// in its parse (non-parseCurrency) configuration: the
// locale symbol (case-sensitive), the ISO code, and
// the locale long names (fold-case, longest wins),
// with optional currency-spacing inserts.
type currencyMatcher struct {
	symbol             string
	code               string
	longNames          []string
	afterPrefixInsert  string
	beforeSuffixInsert string
}

func (m *currencyMatcher) smoke(seg *parseSegment, res *parsedNumber) bool {
	if seg.empty() {
		return false
	}
	cp, _ := seg.cp()
	for _, s := range []string{m.symbol, m.code, m.afterPrefixInsert, m.beforeSuffixInsert} {
		if s != "" && foldEq(cp, firstRune(s)) {
			return true
		}
	}
	for _, s := range m.longNames {
		if s != "" && foldEq(cp, firstRune(s)) {
			return true
		}
	}
	return false
}

func (m *currencyMatcher) match(seg *parseSegment, res *parsedNumber) bool {
	if res.currencySet {
		return false
	}
	start := seg.off
	partial := false
	if res.seenNumber() && m.beforeSuffixInsert != "" {
		segBytes, _, full, part := seg.commonPrefix(m.beforeSuffixInsert, true)
		if full {
			seg.consume(segBytes)
		} else if part {
			partial = true
		}
	}
	if !partial {
		partial = m.matchCurrency(seg, res)
	}
	if !res.currencySet {
		seg.setOffset(start)
		return partial
	}
	if !res.seenNumber() && m.afterPrefixInsert != "" {
		segBytes, _, full, part := seg.commonPrefix(m.afterPrefixInsert, true)
		if full {
			seg.consume(segBytes)
		} else if part {
			partial = true
		}
	}
	return partial
}

func (m *currencyMatcher) matchCurrency(seg *parseSegment, res *parsedNumber) bool {
	partial := false
	if m.symbol != "" {
		segBytes, _, full, part := seg.commonPrefix(m.symbol, false)
		if full {
			seg.consume(segBytes)
			res.currencyCode = m.code
			res.currencySet = true
			res.charEnd = seg.off
			return false
		}
		partial = part
	}
	if m.code != "" {
		segBytes, _, full, part := seg.commonPrefix(m.code, true)
		if full {
			seg.consume(segBytes)
			res.currencyCode = m.code
			res.currencySet = true
			res.charEnd = seg.off
			return partial
		}
		partial = partial || part
	}
	bestBytes, bestUnits := 0, 0
	for _, name := range m.longNames {
		if name == "" {
			continue
		}
		segBytes, _, full, part := seg.commonPrefix(name, true)
		if full && utf16Len(name) > bestUnits {
			bestUnits = utf16Len(name)
			bestBytes = segBytes
		}
		partial = partial || part
	}
	if bestBytes > 0 {
		seg.consume(bestBytes)
		res.currencyCode = m.code
		res.currencySet = true
		res.charEnd = seg.off
	}
	return partial
}

func (m *currencyMatcher) postProcess(res *parsedNumber) {}

// decimalMatcher mirrors ICU DecimalMatcher in lenient
// mode: grouping sizes are not enforced beyond the
// one-digit middle-group rule, and separators are
// recognized from the ICU separator sets.
type decimalMatcher struct {
	decSep           string
	grpSep           string
	decSet           map[rune]bool
	grpSet           map[rune]bool
	groupingDisabled bool
	integerOnly      bool
}

func newDecimalMatcher(decSep, grpSep string, groupingDisabled, integerOnly bool) *decimalMatcher {
	return &decimalMatcher{
		decSep:           decSep,
		grpSep:           grpSep,
		decSet:           decimalSepSet(decSep),
		grpSet:           groupingSepSet(grpSep),
		groupingDisabled: groupingDisabled,
		integerOnly:      integerOnly,
	}
}

func groupingSepSet(sep string) map[rune]bool {
	r, size := utf8.DecodeRuneInString(sep)
	if size == 0 {
		return nil
	}
	if size == len(sep) {
		if allSeparatorSet[r] {
			return allSeparatorSet
		}
		if otherGroupingSet[r] {
			return otherGroupingSet
		}
	}
	return singleSet(r)
}

func decimalSepSet(sep string) map[rune]bool {
	r, size := utf8.DecodeRuneInString(sep)
	if size == 0 {
		return nil
	}
	if size == len(sep) {
		if commaSet[r] {
			return commaSet
		}
		if periodSet[r] {
			return periodSet
		}
	}
	return singleSet(r)
}

func (m *decimalMatcher) smoke(seg *parseSegment, res *parsedNumber) bool {
	if seg.empty() {
		return false
	}
	cp, _ := seg.cp()
	return digitValue(cp) >= 0 || allSeparatorSet[cp] || m.decSet[cp] || m.grpSet[cp]
}

func (m *decimalMatcher) match(seg *parseSegment, res *parsedNumber) bool {
	return m.matchExponent(seg, res, 0)
}

func validateGroup(groupType, size int) bool {
	if groupType == 1 {
		return size != 1
	}
	return true
}

func (m *decimalMatcher) matchExponent(seg *parseSegment, res *parsedNumber, exponentSign int) bool {
	if res.seenNumber() && exponentSign == 0 {
		return false
	}
	start := seg.off
	partial := false
	var q *parseQuantity
	fracDigits := 0
	groupSepUsed, decSepUsed := "", ""
	groupStart := start
	groupType, groupSize := 0, 0
	prevStart, prevType, prevSize := -1, -1, -1

	for !seg.empty() {
		cp, size := seg.cp()
		if d := digitValue(cp); d >= 0 {
			seg.consume(size)
			if q == nil {
				q = &parseQuantity{}
			}
			q.appendDigit(d)
			groupSize++
			if decSepUsed != "" {
				fracDigits++
			}
			continue
		}
		isDec, isGrp := false, false
		decBytes, grpBytes := 0, 0
		if decSepUsed == "" && m.decSep != "" {
			segBytes, _, full, part := seg.commonPrefix(m.decSep, true)
			partial = partial || part
			if full {
				isDec = true
				decSepUsed = m.decSep
				decBytes = segBytes
			}
		}
		if groupSepUsed != "" {
			segBytes, _, full, part := seg.commonPrefix(groupSepUsed, true)
			partial = partial || part
			if full {
				isGrp = true
				grpBytes = segBytes
			}
		} else if !m.groupingDisabled && decSepUsed == "" && m.grpSep != "" {
			segBytes, _, full, part := seg.commonPrefix(m.grpSep, true)
			partial = partial || part
			if full {
				isGrp = true
				groupSepUsed = m.grpSep
				grpBytes = segBytes
			}
		}
		if !isGrp && decSepUsed == "" && m.decSet[cp] {
			isDec = true
			decSepUsed = string(cp)
			decBytes = size
		}
		if !m.groupingDisabled && groupSepUsed == "" && decSepUsed == "" && m.grpSet[cp] {
			isGrp = true
			groupSepUsed = string(cp)
			grpBytes = size
		}
		if !isDec && !isGrp {
			break
		}
		if isDec && m.integerOnly {
			break
		}
		if groupType == 2 && isGrp {
			break
		}
		prevValid := validateGroup(prevType, prevSize)
		currValid := validateGroup(groupType, groupSize)
		if !(prevValid && (!isDec || currValid)) {
			break
		}
		prevStart = groupStart
		prevSize = groupSize
		if isDec {
			prevType = -1
		} else {
			prevType = groupType
		}
		if groupSize != 0 {
			groupStart = seg.off
		}
		if isDec {
			groupType = 2
		} else {
			groupType = 1
		}
		groupSize = 0
		if isDec {
			seg.consume(decBytes)
		} else {
			seg.consume(grpBytes)
		}
	}

	if groupType != 2 && groupSize == 0 {
		partial = true
		seg.setOffset(groupStart)
		groupStart = prevStart
		groupType = prevType
		groupSize = prevSize
		prevStart, prevType, prevSize = -1, 0, 1
	}
	prevValid := validateGroup(prevType, prevSize)
	currValid := validateGroup(groupType, groupSize)
	remove := 0
	if !prevValid {
		seg.setOffset(prevStart)
		remove += prevSize + groupSize
	} else if !currValid {
		if prevType != 0 || prevSize != 0 {
			partial = true
			seg.setOffset(groupStart)
			remove += groupSize
		}
	}
	if remove != 0 && q != nil {
		q.removeLast(remove)
	}
	if q == nil {
		seg.setOffset(start)
		return partial || seg.empty()
	}
	q.adjustMagnitude(-fracDigits)
	if exponentSign != 0 {
		if seg.off == start {
			return partial || seg.empty()
		}
		overflow := true
		if q.fitsInLong() && q.toLong() <= 2147483647 {
			overflow = res.q.adjustMagnitude(exponentSign * int(q.toLong()))
		}
		if overflow {
			if exponentSign == -1 {
				res.q.clear()
			} else {
				res.q = nil
				res.flags |= flagInfinity
			}
		}
	} else {
		res.q = q
	}
	if decSepUsed != "" {
		res.flags |= flagDecimalSep
	}
	res.charEnd = seg.off
	return partial || seg.empty()
}

func (m *decimalMatcher) postProcess(res *parsedNumber) {}

// scientificMatcher mirrors ICU ScientificMatcher.
type scientificMatcher struct {
	expSep     string
	minusStr   string
	plusStr    string
	expMatcher *decimalMatcher
}

func (m *scientificMatcher) smoke(seg *parseSegment, res *parsedNumber) bool {
	_, _, full, _ := seg.commonPrefix(m.expSep, true)
	return full
}

func skipStrictIgnorables(seg *parseSegment) {
	for !seg.empty() {
		cp, size := seg.cp()
		if !isBidiControl(cp) {
			return
		}
		seg.consume(size)
	}
}

func (m *scientificMatcher) match(seg *parseSegment, res *parsedNumber) bool {
	if !res.seenNumber() || res.flags&flagExponent != 0 {
		return false
	}
	segBytes, _, full, part := seg.commonPrefix(m.expSep, true)
	if !full {
		return part
	}
	if seg.remaining() == segBytes {
		return true
	}
	start := seg.off
	seg.consume(segBytes)
	skipStrictIgnorables(seg)
	if seg.empty() {
		seg.setOffset(start)
		return true
	}
	sign := 1
	cp, size := seg.cp()
	switch {
	case minusSignSet[cp]:
		sign = -1
		seg.consume(size)
	case plusSignSet[cp]:
		seg.consume(size)
	default:
		consumed := false
		if m.minusStr != "" {
			b, _, f, p := seg.commonPrefix(m.minusStr, true)
			if p && !f {
				seg.setOffset(start)
				return true
			}
			if f {
				sign = -1
				seg.consume(b)
				consumed = true
			}
		}
		if !consumed && m.plusStr != "" {
			b, _, f, p := seg.commonPrefix(m.plusStr, true)
			if p && !f {
				seg.setOffset(start)
				return true
			}
			if f {
				seg.consume(b)
			}
		}
	}
	skipStrictIgnorables(seg)
	if seg.empty() {
		seg.setOffset(start)
		return true
	}
	wasNull := res.q == nil
	if wasNull {
		res.q = &parseQuantity{}
	}
	expStart := seg.off
	ret := m.expMatcher.matchExponent(seg, res, sign)
	if seg.off != expStart {
		res.flags |= flagExponent
	} else {
		seg.setOffset(start)
	}
	if wasNull {
		res.q = nil
	}
	return ret
}

func (m *scientificMatcher) postProcess(res *parsedNumber) {}

// affixToken is one element of a parse affix pattern.
type affixToken struct {
	kind  affixKind
	cp    rune
	count int
}

func affixTokens(affs []affix) []affixToken {
	var out []affixToken
	for _, a := range affs {
		if a.kind == affixLiteral {
			for _, r := range a.literal {
				out = append(out, affixToken{kind: affixLiteral, cp: r})
			}
			continue
		}
		out = append(out, affixToken{kind: a.kind, count: a.count})
	}
	return out
}

func tokensID(tokens []affixToken) string {
	var b strings.Builder
	for _, t := range tokens {
		switch t.kind {
		case affixLiteral:
			b.WriteByte('L')
			b.WriteRune(t.cp)
		case affixCurrency:
			b.WriteByte('C')
			b.WriteString(strconv.Itoa(t.count))
		case affixPercent:
			b.WriteByte('P')
		case affixPerMille:
			b.WriteByte('M')
		case affixPlus:
			b.WriteByte('+')
		case affixMinus:
			b.WriteByte('-')
		}
		b.WriteByte(';')
	}
	return b.String()
}

// tokensPatternString reconstructs the ICU affix
// pattern string for length and hash purposes.
func tokensPatternString(tokens []affixToken) string {
	var b strings.Builder
	quoted := false
	for _, t := range tokens {
		if t.kind == affixLiteral && strings.ContainsRune("-+~%‰¤'", t.cp) {
			if !quoted {
				b.WriteByte('\'')
				quoted = true
			}
			b.WriteRune(t.cp)
			continue
		}
		if quoted {
			b.WriteByte('\'')
			quoted = false
		}
		switch t.kind {
		case affixLiteral:
			b.WriteRune(t.cp)
		case affixCurrency:
			b.WriteString(strings.Repeat("¤", t.count))
		case affixPercent:
			b.WriteByte('%')
		case affixPerMille:
			b.WriteString("‰")
		case affixPlus:
			b.WriteByte('+')
		case affixMinus:
			b.WriteByte('-')
		}
	}
	if quoted {
		b.WriteByte('\'')
	}
	return b.String()
}

func javaHash(s string) int32 {
	var h int32
	for _, r := range s {
		if r > 0xFFFF {
			r -= 0x10000
			h = 31*h + int32(0xD800+(r>>10))
			h = 31*h + int32(0xDC00+(r&0x3FF))
		} else {
			h = 31*h + int32(r)
		}
	}
	return h
}

// affixPattern mirrors ICU AffixPatternMatcher: a
// series of token matchers with ignorables inserted
// between tokens.
type affixPattern struct {
	id     string
	series []parseMatcher
	length int
	hash   int32
}

func (p *affixPattern) smokeSeries(seg *parseSegment, res *parsedNumber) bool {
	if p == nil || len(p.series) == 0 {
		return false
	}
	return p.series[0].smoke(seg, res)
}

func (p *affixPattern) matchSeries(seg *parseSegment, res *parsedNumber) bool {
	if len(p.series) == 0 {
		return false
	}
	startOff := seg.off
	snap := *res
	ret := false
	for i := 0; i < len(p.series); {
		if seg.empty() {
			if isFlexible(p.series[i]) {
				i++
				continue
			}
			seg.setOffset(startOff)
			*res = snap
			return true
		}
		before := seg.off
		ret = p.series[i].match(seg, res)
		consumed := seg.off != before
		if consumed {
			if isFlexible(p.series[i]) {
				continue
			}
			i++
			if i < len(p.series) && seg.off != res.charEnd && res.charEnd > startOff {
				seg.setOffset(res.charEnd)
			}
			continue
		}
		if isFlexible(p.series[i]) {
			i++
			continue
		}
		seg.setOffset(startOff)
		*res = snap
		return ret
	}
	return ret
}

// affixMatcher mirrors ICU AffixMatcher.
type affixMatcher struct {
	prefix *affixPattern
	suffix *affixPattern
	neg    bool
}

func (m *affixMatcher) smoke(seg *parseSegment, res *parsedNumber) bool {
	if !res.seenNumber() {
		return m.prefix.smokeSeries(seg, res)
	}
	return m.suffix.smokeSeries(seg, res)
}

func (m *affixMatcher) match(seg *parseSegment, res *parsedNumber) bool {
	if !res.seenNumber() {
		if res.hasPrefix || m.prefix == nil {
			return false
		}
		before := seg.off
		ret := m.prefix.matchSeries(seg, res)
		if seg.off != before {
			res.prefixID = m.prefix.id
			res.hasPrefix = true
		}
		return ret
	}
	if res.hasSuffix || m.suffix == nil {
		return false
	}
	if !affixMatched(m.prefix, res.prefixID, res.hasPrefix) {
		return false
	}
	before := seg.off
	ret := m.suffix.matchSeries(seg, res)
	if seg.off != before {
		res.suffixID = m.suffix.id
		res.hasSuffix = true
	}
	return ret
}

func affixMatched(p *affixPattern, id string, has bool) bool {
	if p == nil {
		return !has
	}
	return has && p.id == id
}

func (m *affixMatcher) postProcess(res *parsedNumber) {
	if affixMatched(m.prefix, res.prefixID, res.hasPrefix) &&
		affixMatched(m.suffix, res.suffixID, res.hasSuffix) {
		if !res.hasPrefix {
			res.prefixID = ""
			res.hasPrefix = true
		}
		if !res.hasSuffix {
			res.suffixID = ""
			res.hasSuffix = true
		}
		if m.neg {
			res.flags |= flagNegative
		}
	}
}

func (m *affixMatcher) hashCode() int32 {
	var ph, sh int32
	if m.prefix != nil {
		ph = m.prefix.hash
	}
	if m.suffix != nil {
		sh = m.suffix.hash
	}
	h := ph ^ sh
	if m.neg {
		h ^= 1
	}
	return h
}

type requireNumberMatcher struct{}

func (requireNumberMatcher) smoke(seg *parseSegment, res *parsedNumber) bool { return true }
func (requireNumberMatcher) match(seg *parseSegment, res *parsedNumber) bool { return false }
func (requireNumberMatcher) postProcess(res *parsedNumber) {
	if !res.seenNumber() {
		res.flags |= flagFail
	}
}

type multiplierMatcher struct{ shift int }

func (multiplierMatcher) smoke(seg *parseSegment, res *parsedNumber) bool { return true }
func (multiplierMatcher) match(seg *parseSegment, res *parsedNumber) bool { return false }
func (m multiplierMatcher) postProcess(res *parsedNumber) {
	if res.q != nil {
		res.q.adjustMagnitude(-m.shift)
	}
}

// customSymbolString returns the symbol string to
// match literally, or "" when the string is a single
// codepoint already covered by the set.
func customSymbolString(s string, set map[rune]bool) string {
	r, size := utf8.DecodeRuneInString(s)
	if size > 0 && size == len(s) && set[r] {
		return ""
	}
	return s
}

func affixesContainKind(affs []affix, kind affixKind) bool {
	for _, a := range affs {
		if a.kind == kind {
			return true
		}
	}
	return false
}

func buildNumberParser(f *Formatter) *numberParser {
	cp := f.compiled
	sym := f.data.Symbols

	minusStr := customSymbolString(sym.Minus, minusSignSet)
	plusStr := customSymbolString(sym.Plus, plusSignSet)
	percentStr := customSymbolString(sym.Percent, percentSignSet)
	permilleStr := customSymbolString(sym.PerMille, permilleSignSet)
	infinityStr := customSymbolString(sym.Infinity, infinitySignSet)

	hasCurrency := affixesContainKind(cp.prefix, affixCurrency) ||
		affixesContainKind(cp.suffix, affixCurrency) ||
		affixesContainKind(cp.negPrefix, affixCurrency) ||
		affixesContainKind(cp.negSuffix, affixCurrency)
	hasPercent := affixesContainKind(cp.prefix, affixPercent) ||
		affixesContainKind(cp.suffix, affixPercent) ||
		affixesContainKind(cp.negPrefix, affixPercent) ||
		affixesContainKind(cp.negSuffix, affixPercent)
	hasPerMille := affixesContainKind(cp.prefix, affixPerMille) ||
		affixesContainKind(cp.suffix, affixPerMille) ||
		affixesContainKind(cp.negPrefix, affixPerMille) ||
		affixesContainKind(cp.negSuffix, affixPerMille)

	var curMatcher *currencyMatcher
	if hasCurrency {
		cur := f.currency
		if cur == nil {
			cur, _ = resolveCurrency(f.loc, f.data, "")
		}
		names := []string{}
		if cur.name != "" {
			names = append(names, cur.name)
		}
		for _, n := range cur.plural {
			if n != "" {
				names = append(names, n)
			}
		}
		curMatcher = &currencyMatcher{
			symbol:             cur.symbol,
			code:               cur.code,
			longNames:          names,
			afterPrefixInsert:  f.data.CurrencySpacing.BeforeInsert,
			beforeSuffixInsert: f.data.CurrencySpacing.AfterInsert,
		}
	}

	tokenMatcher := func(t affixToken) parseMatcher {
		switch t.kind {
		case affixMinus:
			return &symbolMatcher{str: minusStr, set: minusSignSet, kind: symMinus, allowTrailing: true}
		case affixPlus:
			return &symbolMatcher{str: plusStr, set: plusSignSet, kind: symPlus, allowTrailing: true}
		case affixPercent:
			return &symbolMatcher{str: percentStr, set: percentSignSet, kind: symPercent}
		case affixPerMille:
			return &symbolMatcher{str: permilleStr, set: permilleSignSet, kind: symPermille}
		case affixCurrency:
			return curMatcher
		default:
			return &symbolMatcher{kind: symCodePoint, cp: t.cp}
		}
	}

	buildPattern := func(tokens []affixToken) *affixPattern {
		return buildSeriesPattern(tokens, tokenMatcher)
	}

	p := &numberParser{}

	if affixesInteresting(cp) {
		p.matchers = append(p.matchers, buildAffixMatchers(cp, buildPattern)...)
	}
	if curMatcher != nil {
		p.matchers = append(p.matchers, curMatcher)
	}
	if hasPercent {
		p.matchers = append(p.matchers, &symbolMatcher{str: percentStr, set: percentSignSet, kind: symPercent})
	}
	if hasPerMille {
		p.matchers = append(p.matchers, &symbolMatcher{str: permilleStr, set: permilleSignSet, kind: symPermille})
	}
	p.matchers = append(p.matchers,
		&symbolMatcher{str: plusStr, set: plusSignSet, kind: symPlus},
		&symbolMatcher{str: minusStr, set: minusSignSet, kind: symMinus},
		&symbolMatcher{set: approxSignSet, kind: symApprox},
		&symbolMatcher{str: sym.NaN, kind: symNaN},
		&symbolMatcher{str: infinityStr, set: infinitySignSet, kind: symInfinity},
	)
	if cp.padPos != padNone && !isIgnorable(cp.padChar) {
		p.matchers = append(p.matchers, &symbolMatcher{str: string(cp.padChar), kind: symPadding})
	}
	decSep, grpSep := sym.Decimal, sym.Group
	if hasCurrency {
		if sym.CurrencyDec != "" {
			decSep = sym.CurrencyDec
		}
		if sym.CurrencyGroup != "" {
			grpSep = sym.CurrencyGroup
		}
	}
	p.matchers = append(p.matchers,
		&symbolMatcher{kind: symIgnorables},
		newDecimalMatcher(decSep, grpSep, !cp.grouping, false),
		&scientificMatcher{
			expSep:     sym.Exponential,
			minusStr:   minusStr,
			plusStr:    plusStr,
			expMatcher: newDecimalMatcher(sym.Decimal, sym.Group, true, true),
		},
		requireNumberMatcher{},
	)
	if cp.multiplier != 0 {
		p.matchers = append(p.matchers, multiplierMatcher{shift: cp.multiplier})
	}
	return p
}

func affixesInteresting(cp *compiledPattern) bool {
	lists := [][]affix{cp.prefix, cp.suffix}
	if cp.hasNeg {
		lists = append(lists, cp.negPrefix, cp.negSuffix)
	}
	for _, affs := range lists {
		for _, a := range affs {
			if a.kind == affixLiteral {
				for _, r := range a.literal {
					if !isIgnorable(r) {
						return true
					}
				}
			}
		}
	}
	suffixes := [][]affix{cp.suffix}
	if cp.hasNeg {
		suffixes = append(suffixes, cp.negSuffix)
	}
	for _, affs := range suffixes {
		if affixesContainKind(affs, affixMinus) || affixesContainKind(affs, affixPlus) {
			return true
		}
	}
	return false
}

const (
	signPos = iota
	signPosSign
	signNeg
)

func buildAffixMatchers(cp *compiledPattern, buildPattern func([]affixToken) *affixPattern) []parseMatcher {
	posHasPlus := affixesContainKind(cp.prefix, affixPlus) || affixesContainKind(cp.suffix, affixPlus)
	negHasMinus := cp.hasNeg && (affixesContainKind(cp.negPrefix, affixMinus) || affixesContainKind(cp.negSuffix, affixMinus))
	signAlwaysShown := posHasPlus

	buildAffix := func(signType int, isPrefix bool) []affixToken {
		needsPlus := signType == signPosSign && !posHasPlus
		useNeg := cp.hasNeg && (signType == signNeg || (negHasMinus && needsPlus))
		var src []affix
		switch {
		case useNeg && isPrefix:
			src = cp.negPrefix
		case useNeg:
			src = cp.negSuffix
		case isPrefix:
			src = cp.prefix
		default:
			src = cp.suffix
		}
		tokens := affixTokens(src)
		if needsPlus {
			for i, t := range tokens {
				if t.kind == affixMinus {
					tokens[i].kind = affixPlus
				}
			}
		}
		if isPrefix && !useNeg && (signType == signNeg || needsPlus) {
			tok := affixToken{kind: affixMinus}
			if needsPlus {
				tok.kind = affixPlus
			}
			tokens = append([]affixToken{tok}, tokens...)
		}
		return tokens
	}

	same := func(a, b *affixPattern) bool {
		if a == nil || b == nil {
			return a == b
		}
		return a.id == b.id
	}

	var out []*affixMatcher
	var posPre, posSuf *affixPattern
	for _, st := range []int{signPos, signPosSign, signNeg} {
		if st == signPos && signAlwaysShown {
			continue
		}
		if st == signPosSign && !signAlwaysShown {
			continue
		}
		pre := buildPattern(buildAffix(st, true))
		suf := buildPattern(buildAffix(st, false))
		if st == signPos {
			posPre, posSuf = pre, suf
		} else if same(pre, posPre) && same(suf, posSuf) {
			continue
		}
		neg := st == signNeg
		out = append(out, &affixMatcher{prefix: pre, suffix: suf, neg: neg})
		if pre != nil && suf != nil {
			if st == signPos || !same(pre, posPre) {
				out = append(out, &affixMatcher{prefix: pre, neg: neg})
			}
			if st == signPos || !same(suf, posSuf) {
				out = append(out, &affixMatcher{suffix: suf, neg: neg})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		li, lj := affixLen(out[i].prefix), affixLen(out[j].prefix)
		if li != lj {
			return li > lj
		}
		li, lj = affixLen(out[i].suffix), affixLen(out[j].suffix)
		if li != lj {
			return li > lj
		}
		return out[i].hashCode() > out[j].hashCode()
	})
	matchers := make([]parseMatcher, len(out))
	for i, m := range out {
		matchers[i] = m
	}
	return matchers
}

// buildSeriesPattern builds an affix pattern series
// from tokens, inserting ignorables matchers between
// tokens as ICU AffixPatternMatcher does.
func buildSeriesPattern(tokens []affixToken, tokenMatcher func(affixToken) parseMatcher) *affixPattern {
	if len(tokens) == 0 {
		return nil
	}
	var series []parseMatcher
	var lastCP rune
	lastWasCP, haveLast := false, false
	for _, t := range tokens {
		if t.kind == affixLiteral && isIgnorable(t.cp) {
			lastCP, lastWasCP, haveLast = t.cp, true, true
			continue
		}
		if len(series) > 0 && !(haveLast && lastWasCP && isIgnorable(lastCP)) {
			series = append(series, &symbolMatcher{kind: symIgnorables})
		}
		series = append(series, tokenMatcher(t))
		if t.kind == affixLiteral {
			lastCP, lastWasCP = t.cp, true
		} else {
			lastWasCP = false
		}
		haveLast = true
	}
	patStr := tokensPatternString(tokens)
	return &affixPattern{
		id:     tokensID(tokens),
		series: series,
		length: utf16Len(patStr),
		hash:   javaHash(patStr),
	}
}

func affixLen(p *affixPattern) int {
	if p == nil {
		return 0
	}
	return p.length
}
