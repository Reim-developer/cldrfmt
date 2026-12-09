package number

import (
	"sort"
	"unicode/utf8"
)

// Compact parsing. ICU CompactDecimalFormat.parse
// throws UnsupportedOperationException, so compact
// parsing follows documented semantics of this
// package: a compact pattern's affixes are matched
// with the same series rules as DecimalFormat affix
// parsing (exact literal codepoints, ignorables
// skipped between tokens, currency text matched as
// symbol, ISO code, or long name), the number part is
// parsed with the lenient decimal rules, and the
// result is scaled by the pattern divisor. The
// candidate consuming the most input wins; a bare
// number parses as itself. Exact-count patterns such
// as French "mille" parse to their magnitude.
type compactParser struct {
	candidates     []compactCandidate
	decMatcher     *decimalMatcher
	sciMatcher     *scientificMatcher
	fallbackPrefix *affixPattern
	fallbackSuffix *affixPattern
	minusStr       string
	plusStr        string
	nanStr         string
	infStr         string
}

type compactCandidate struct {
	prefix     *affixPattern
	suffix     *affixPattern
	negPrefix  *affixPattern
	negSuffix  *affixPattern
	hasNeg     bool
	divisorExp int
	exact      *affixPattern
	exactExp   int
	affixLen   int
}

func compactAffixTokens(s string) []affixToken {
	var out []affixToken
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\'':
			j := skipQuoted(s, i)
			if j < 0 {
				j = len(s)
			}
			for _, qr := range unquote(s[i:j]) {
				out = append(out, affixToken{kind: affixLiteral, cp: qr})
			}
			i = j
		case r == '¤':
			n := countRunes(s[i:], '¤')
			out = append(out, affixToken{kind: affixCurrency, count: n})
			i += n * size
		case r == '-':
			out = append(out, affixToken{kind: affixMinus})
			i += size
		case r == '+':
			out = append(out, affixToken{kind: affixPlus})
			i += size
		case r == '%':
			out = append(out, affixToken{kind: affixPercent})
			i += size
		case r == '‰':
			out = append(out, affixToken{kind: affixPerMille})
			i += size
		default:
			out = append(out, affixToken{kind: affixLiteral, cp: r})
			i += size
		}
	}
	return out
}

func buildCompactParser(f *Formatter) *compactParser {
	sym := f.data.Symbols
	p := &compactParser{
		minusStr: customSymbolString(sym.Minus, minusSignSet),
		plusStr:  customSymbolString(sym.Plus, plusSignSet),
		nanStr:   sym.NaN,
		infStr:   customSymbolString(sym.Infinity, infinitySignSet),
	}
	var curMatcher *currencyMatcher
	if f.compactCurrency && f.currency != nil {
		names := []string{}
		if f.currency.name != "" {
			names = append(names, f.currency.name)
		}
		for _, n := range f.currency.plural {
			if n != "" {
				names = append(names, n)
			}
		}
		curMatcher = &currencyMatcher{
			symbol:             f.currency.symbol,
			code:               f.currency.code,
			longNames:          names,
			afterPrefixInsert:  f.data.CurrencySpacing.BeforeInsert,
			beforeSuffixInsert: f.data.CurrencySpacing.AfterInsert,
		}
	}
	tokenMatcher := func(t affixToken) parseMatcher {
		switch t.kind {
		case affixMinus:
			return &symbolMatcher{str: p.minusStr, set: minusSignSet, kind: symMinus, allowTrailing: true}
		case affixPlus:
			return &symbolMatcher{str: p.plusStr, set: plusSignSet, kind: symPlus, allowTrailing: true}
		case affixPercent:
			return &symbolMatcher{str: customSymbolString(sym.Percent, percentSignSet), set: percentSignSet, kind: symPercent}
		case affixPerMille:
			return &symbolMatcher{str: customSymbolString(sym.PerMille, permilleSignSet), set: permilleSignSet, kind: symPermille}
		case affixCurrency:
			if curMatcher != nil {
				return curMatcher
			}
			return &symbolMatcher{kind: symCodePoint, cp: '¤'}
		default:
			return &symbolMatcher{kind: symCodePoint, cp: t.cp}
		}
	}
	build := func(tokens []affixToken) *affixPattern {
		return buildCompactSeriesPattern(tokens, tokenMatcher)
	}

	p.decMatcher = newDecimalMatcher(f.decimalSep, f.groupSep, f.compactPrimary <= 0, false)
	p.sciMatcher = &scientificMatcher{
		expSep:     sym.Exponential,
		minusStr:   p.minusStr,
		plusStr:    p.plusStr,
		expMatcher: newDecimalMatcher(sym.Decimal, sym.Group, true, true),
	}
	if f.compactCurrency {
		p.fallbackPrefix = build(affixTokens(f.compactPrefix))
		p.fallbackSuffix = build(affixTokens(f.compactSuffix))
		p.candidates = append(p.candidates, compactCandidate{
			prefix:   p.fallbackPrefix,
			suffix:   p.fallbackSuffix,
			affixLen: affixLen(p.fallbackPrefix) + affixLen(p.fallbackSuffix),
		})
	}

	table := f.compactTable()
	seen := make(map[string]bool)
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) < len(keys[j]) })
	for _, key := range keys {
		cats := table[key]
		keyExp := len(key) - 1
		catNames := make([]string, 0, len(cats))
		for cat := range cats {
			catNames = append(catNames, cat)
		}
		sort.Strings(catNames)
		for _, cat := range catNames {
			pattern := cats[cat]
			pos, negPart, hasNeg := splitCompactSubpatterns(pattern)
			if pos == "0" {
				continue
			}
			zeros := countCompactZeros(pattern)
			if zeros == 0 {
				if cat != "1" {
					continue
				}
				exact := build(compactAffixTokens(pattern))
				if exact == nil {
					continue
				}
				id := "exact|" + exact.id
				if seen[id] {
					continue
				}
				seen[id] = true
				p.candidates = append(p.candidates, compactCandidate{
					exact:    exact,
					exactExp: keyExp,
					affixLen: exact.length,
				})
				continue
			}
			prefix, suffix, hasZero := splitCompactPattern(pos)
			if !hasZero {
				continue
			}
			cand := compactCandidate{
				prefix:     build(compactAffixTokens(prefix)),
				suffix:     build(compactAffixTokens(suffix)),
				divisorExp: keyExp - zeros + 1,
			}
			if hasNeg {
				np, ns, nhz := splitCompactPattern(negPart)
				if nhz {
					cand.negPrefix = build(compactAffixTokens(np))
					cand.negSuffix = build(compactAffixTokens(ns))
					cand.hasNeg = true
				}
			}
			cand.affixLen = affixLen(cand.prefix) + affixLen(cand.suffix)
			id := tokensID(compactAffixTokens(prefix)) + "|" + tokensID(compactAffixTokens(suffix)) +
				"|" + tokensID(compactAffixTokens(negPart)) + "|" + string(rune('0'+cand.divisorExp))
			if seen[id] {
				continue
			}
			seen[id] = true
			p.candidates = append(p.candidates, cand)
		}
	}
	sort.SliceStable(p.candidates, func(i, j int) bool {
		if p.candidates[i].affixLen != p.candidates[j].affixLen {
			return p.candidates[i].affixLen > p.candidates[j].affixLen
		}
		if p.candidates[i].divisorExp != p.candidates[j].divisorExp {
			return p.candidates[i].divisorExp > p.candidates[j].divisorExp
		}
		return candidateID(&p.candidates[i]) < candidateID(&p.candidates[j])
	})
	return p
}

// buildCompactSeriesPattern builds a compact affix
// series with an ignorables matcher before every
// token after the first: compact affix spaces are
// formatting spaces, and compact parsing has no
// greedy ignorables pass to absorb them.
func buildCompactSeriesPattern(tokens []affixToken, tokenMatcher func(affixToken) parseMatcher) *affixPattern {
	if len(tokens) == 0 {
		return nil
	}
	var series []parseMatcher
	for _, t := range tokens {
		if t.kind == affixLiteral && isIgnorable(t.cp) {
			continue
		}
		if len(series) > 0 {
			series = append(series, &symbolMatcher{kind: symIgnorables})
		}
		series = append(series, tokenMatcher(t))
	}
	patStr := tokensPatternString(tokens)
	return &affixPattern{
		id:     tokensID(tokens),
		series: series,
		length: utf16Len(patStr),
		hash:   javaHash(patStr),
	}
}

func candidateID(c *compactCandidate) string {
	id := ""
	if c.exact != nil {
		id += "x" + c.exact.id
	}
	if c.prefix != nil {
		id += "p" + c.prefix.id
	}
	if c.suffix != nil {
		id += "s" + c.suffix.id
	}
	return id
}

func skipIgnorablesSeg(seg *parseSegment) {
	for !seg.empty() {
		cp, size := seg.cp()
		if !isIgnorable(cp) {
			return
		}
		seg.consume(size)
	}
}

func consumeSign(seg *parseSegment, str string, set map[rune]bool) bool {
	if str != "" {
		if b, _, full, _ := seg.commonPrefix(str, true); full {
			seg.consume(b)
			return true
		}
	}
	if cp, size := seg.cp(); size > 0 && set[cp] {
		seg.consume(size)
		return true
	}
	return false
}

func (p *compactParser) parse(s string) *parsedNumber {
	if res := p.trySpecials(s); res != nil {
		return res
	}
	var best *parsedNumber
	bestConsumed := -1
	for i := range p.candidates {
		cand := &p.candidates[i]
		if cand.exact != nil {
			if res, consumed, ok := p.tryExact(s, cand); ok && consumed > bestConsumed {
				best, bestConsumed = res, consumed
			}
			continue
		}
		negOptions := []bool{false}
		if cand.hasNeg {
			negOptions = []bool{true, false}
		}
		for _, useNeg := range negOptions {
			if res, consumed, ok := p.tryCandidate(s, cand, useNeg); ok && consumed > bestConsumed {
				best, bestConsumed = res, consumed
			}
		}
	}
	if res, consumed, ok := p.tryPlain(s); ok && consumed > bestConsumed {
		best = res
	}
	if best == nil {
		seg := &parseSegment{s: s}
		skipIgnorablesSeg(seg)
		if !consumeSign(seg, p.minusStr, minusSignSet) {
			consumeSign(seg, p.plusStr, plusSignSet)
		}
		skipIgnorablesSeg(seg)
		return &parsedNumber{flags: flagFail, charEnd: seg.off}
	}
	return best
}

func (p *compactParser) trySpecials(s string) *parsedNumber {
	seg := &parseSegment{s: s}
	res := &parsedNumber{}
	skipIgnorablesSeg(seg)
	neg := false
	if consumeSign(seg, p.minusStr, minusSignSet) {
		neg = true
	} else {
		consumeSign(seg, p.plusStr, plusSignSet)
	}
	skipIgnorablesSeg(seg)
	if p.fallbackPrefix != nil {
		p.fallbackPrefix.matchSeries(seg, res)
	}
	matched := false
	if p.nanStr != "" {
		if b, _, full, _ := seg.commonPrefix(p.nanStr, true); full {
			seg.consume(b)
			res.flags |= flagNaN
			matched = true
		}
	}
	if !matched {
		inf := false
		if p.infStr != "" {
			if b, _, full, _ := seg.commonPrefix(p.infStr, true); full {
				seg.consume(b)
				inf = true
			}
		}
		if !inf {
			if cp, size := seg.cp(); size > 0 && infinitySignSet[cp] {
				seg.consume(size)
				inf = true
			}
		}
		if inf {
			res.flags |= flagInfinity
			if neg {
				res.flags |= flagNegative
			}
			matched = true
		}
	}
	if !matched {
		return nil
	}
	res.charEnd = seg.off
	if p.fallbackSuffix != nil {
		skipIgnorablesSeg(seg)
		before := seg.off
		p.fallbackSuffix.matchSeries(seg, res)
		if seg.off != before {
			res.charEnd = seg.off
		}
	}
	return res
}

func (p *compactParser) tryExact(s string, cand *compactCandidate) (*parsedNumber, int, bool) {
	seg := &parseSegment{s: s}
	res := &parsedNumber{}
	skipIgnorablesSeg(seg)
	neg := false
	if consumeSign(seg, p.minusStr, minusSignSet) {
		neg = true
	} else {
		consumeSign(seg, p.plusStr, plusSignSet)
	}
	skipIgnorablesSeg(seg)
	before := seg.off
	cand.exact.matchSeries(seg, res)
	if seg.off == before && len(cand.exact.series) > 0 {
		return nil, 0, false
	}
	res.q = &parseQuantity{digits: []byte{'1'}, scale: cand.exactExp, neg: neg}
	res.charEnd = seg.off
	return res, seg.off, true
}

func (p *compactParser) tryCandidate(s string, cand *compactCandidate, useNeg bool) (*parsedNumber, int, bool) {
	seg := &parseSegment{s: s}
	res := &parsedNumber{}
	skipIgnorablesSeg(seg)
	neg := useNeg
	prefix, suffix := cand.prefix, cand.suffix
	if useNeg {
		prefix, suffix = cand.negPrefix, cand.negSuffix
	} else {
		if consumeSign(seg, p.minusStr, minusSignSet) {
			neg = true
		} else {
			consumeSign(seg, p.plusStr, plusSignSet)
		}
		skipIgnorablesSeg(seg)
	}
	if prefix != nil {
		before := seg.off
		prefix.matchSeries(seg, res)
		if seg.off == before && len(prefix.series) > 0 {
			return nil, 0, false
		}
	}
	p.decMatcher.matchExponent(seg, res, 0)
	if res.q == nil {
		return nil, 0, false
	}
	p.sciMatcher.match(seg, res)
	if suffix != nil {
		skipIgnorablesSeg(seg)
		before := seg.off
		suffix.matchSeries(seg, res)
		if seg.off == before && len(suffix.series) > 0 {
			return nil, 0, false
		}
	}
	res.q.adjustMagnitude(cand.divisorExp)
	if neg {
		res.q.neg = true
	}
	res.charEnd = seg.off
	return res, seg.off, true
}

func (p *compactParser) tryPlain(s string) (*parsedNumber, int, bool) {
	seg := &parseSegment{s: s}
	res := &parsedNumber{}
	skipIgnorablesSeg(seg)
	neg := false
	if consumeSign(seg, p.minusStr, minusSignSet) {
		neg = true
	} else {
		consumeSign(seg, p.plusStr, plusSignSet)
	}
	skipIgnorablesSeg(seg)
	p.decMatcher.matchExponent(seg, res, 0)
	if res.q == nil {
		return nil, 0, false
	}
	p.sciMatcher.match(seg, res)
	if neg {
		res.q.neg = true
	}
	res.charEnd = seg.off
	return res, seg.off, true
}
