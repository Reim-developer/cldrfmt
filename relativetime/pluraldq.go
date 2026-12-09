package relativetime

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// This file selects the plural category of a rounded
// quantity with the operands ICU derives from the
// DecimalQuantity behind its formatted number, which is
// what RelativeDateTimeFormatter uses. Those operands
// differ from both exact decimal operands and ICU
// FixedDecimal(double) operands, so neither
// plural.Select nor plural.SelectFloat reproduces them:
//
//   - n is the rounded quantity converted to float64:
//     1234567890123456800 has n%100 = 68 (the float64
//     value is 1234567890123456768), not 0.
//   - i is the integer part modulo 10^18, converted to
//     float64: 10^21 has i = 0, so Portuguese selects
//     "one" ("i = 0..1") for it.
//   - v, w, f, and t come from the displayed fraction
//     digits of the rounded quantity; e is 0.
//
// Rule evaluation mirrors ICU PluralRules constraint
// semantics: "=" on a range first requires the operand
// to survive a float64-to-int64 round trip unchanged
// (value - float64(int64(value)) == 0, with Java's
// saturating conversion), so an n operand above the
// int64 range satisfies no "=" relation even when its
// remainder would fall in range; "%" is then the
// truncated float64 remainder, and "within" admits
// decimals. Non-finite quantities select "other", as
// ICU does for infinite and NaN DecimalQuantities.

// dqOperands carries the DecimalQuantity plural
// operands of one rounded quantity.
type dqOperands struct {
	n, i, v, w, f, t, e float64
}

func operandsFor(r roundedQuantity) dqOperands {
	n, _ := strconv.ParseFloat(r.decimal(), 64)
	intDigits := r.integer
	if len(intDigits) > 18 {
		intDigits = intDigits[len(intDigits)-18:]
	}
	iv, _ := strconv.ParseUint(intDigits, 10, 64)
	trimmed := strings.TrimRight(r.frac, "0")
	return dqOperands{
		n: n,
		i: float64(iv),
		v: float64(len(r.frac)),
		w: float64(len(trimmed)),
		f: float64(parseDigits(r.frac)),
		t: float64(parseDigits(trimmed)),
		e: 0,
	}
}

func parseDigits(s string) uint64 {
	if s == "" {
		return 0
	}
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

func (o dqOperands) value(operand byte) float64 {
	switch operand {
	case 'n':
		return o.n
	case 'i':
		return o.i
	case 'v':
		return o.v
	case 'w':
		return o.w
	case 'f':
		return o.f
	case 't':
		return o.t
	case 'e':
		return o.e
	}
	return 0
}

// dqRelation is one comparison: operand [% modulus]
// operator range-list, with float64 bounds.
type dqRelation struct {
	operand byte
	modulus float64 // 0 means no modulus
	op      dqOp
	ranges  [][2]float64
}

type dqOp int

const (
	dqIn dqOp = iota
	dqNotIn
	dqWithin
	dqNotWithin
)

func (r dqRelation) eval(ops dqOperands) bool {
	v := ops.value(r.operand)
	if r.op == dqIn || r.op == dqNotIn {
		// ICU RangeConstraint integersOnly pre-check:
		// the operand must round-trip through int64.
		if v-float64(javaLong(v)) != 0 {
			return r.op == dqNotIn
		}
	}
	if r.modulus != 0 {
		v = math.Mod(v, r.modulus)
	}
	in := false
	for _, rg := range r.ranges {
		if v >= rg[0] && v <= rg[1] {
			in = true
			break
		}
	}
	if r.op == dqIn || r.op == dqWithin {
		return in
	}
	return !in
}

// javaLong converts v to int64 with Java's saturating
// double-to-long semantics. Operands in this package
// are never negative or NaN.
func javaLong(v float64) int64 {
	if v >= 9223372036854775808.0 { // 2^63
		return math.MaxInt64
	}
	return int64(v)
}

// dqCondition is a disjunction of conjunctions of
// relations, per the UTS #35 plural rule grammar.
type dqCondition struct {
	ors [][]dqRelation
}

func (c *dqCondition) eval(ops dqOperands) bool {
	for _, and := range c.ors {
		ok := true
		for _, r := range and {
			if !r.eval(ops) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// dqRuleSet holds the compiled cardinal conditions of
// one locale in category order zero, one, two, few,
// many; other is the fallback.
type dqRuleSet struct {
	rules [5]*dqCondition
}

func (rs *dqRuleSet) selectCategory(ops dqOperands) string {
	for i, r := range rs.rules {
		if r != nil && r.eval(ops) {
			return dqCategoryNames[i]
		}
	}
	return "other"
}

var dqCategoryNames = [...]string{"zero", "one", "two", "few", "many"}

// cardinalRules compiles the cardinal rule set of every
// supported locale once.
var cardinalRules = func() map[string]*dqRuleSet {
	m := map[string]*dqRuleSet{}
	for _, tag := range locale.Supported() {
		rs, err := compileDQRuleSet(cldrdata.Plurals[tag].Cardinal)
		if err != nil {
			panic(fmt.Sprintf("relativetime: CLDR cardinal rules for %s: %v", tag, err))
		}
		m[tag] = rs
	}
	return m
}()

func compileDQRuleSet(rules map[string]string) (*dqRuleSet, error) {
	rs := &dqRuleSet{}
	for i, name := range dqCategoryNames {
		s, ok := rules[name]
		if !ok {
			continue
		}
		expr := s
		if j := strings.Index(expr, "@"); j >= 0 {
			expr = expr[:j]
		}
		expr = strings.TrimSpace(expr)
		if expr == "" {
			continue
		}
		cond, err := parseDQCondition(expr)
		if err != nil {
			return nil, err
		}
		rs.rules[i] = cond
	}
	return rs, nil
}

// selectCategory returns the cardinal plural category
// of the rounded quantity for the locale, with ICU
// DecimalQuantity operands. Non-finite quantities are
// handled by the caller.
func selectCategory(loc locale.Locale, r roundedQuantity) string {
	return cardinalRules[loc.Tag()].selectCategory(operandsFor(r))
}

// --- rule parsing ---

type dqTokenKind int

const (
	dqTokOperand dqTokenKind = iota
	dqTokNumber
	dqTokMod
	dqTokEq
	dqTokNeq
	dqTokRange
	dqTokComma
	dqTokAnd
	dqTokOr
	dqTokIn
	dqTokWithin
	dqTokNot
	dqTokIs
)

type dqToken struct {
	kind    dqTokenKind
	operand byte
	number  float64
}

func tokenizeDQRule(s string) ([]dqToken, error) {
	var toks []dqToken
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '%':
			toks = append(toks, dqToken{kind: dqTokMod})
			i++
		case c == '=':
			toks = append(toks, dqToken{kind: dqTokEq})
			i++
		case c == '!' && i+1 < len(s) && s[i+1] == '=':
			toks = append(toks, dqToken{kind: dqTokNeq})
			i += 2
		case c == ',':
			toks = append(toks, dqToken{kind: dqTokComma})
			i++
		case c == '.' && i+1 < len(s) && s[i+1] == '.':
			toks = append(toks, dqToken{kind: dqTokRange})
			i += 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || s[j] == '.') {
				if s[j] == '.' && j+1 < len(s) && s[j+1] == '.' {
					break
				}
				j++
			}
			n, err := strconv.ParseFloat(s[i:j], 64)
			if err != nil {
				return nil, fmt.Errorf("relativetime: bad number %q in rule %q", s[i:j], s)
			}
			toks = append(toks, dqToken{kind: dqTokNumber, number: n})
			i = j
		case c >= 'a' && c <= 'z':
			j := i
			for j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
				j++
			}
			switch word := s[i:j]; word {
			case "n", "i", "v", "w", "f", "t", "e":
				toks = append(toks, dqToken{kind: dqTokOperand, operand: word[0]})
			case "mod":
				toks = append(toks, dqToken{kind: dqTokMod})
			case "and":
				toks = append(toks, dqToken{kind: dqTokAnd})
			case "or":
				toks = append(toks, dqToken{kind: dqTokOr})
			case "in":
				toks = append(toks, dqToken{kind: dqTokIn})
			case "within":
				toks = append(toks, dqToken{kind: dqTokWithin})
			case "not":
				toks = append(toks, dqToken{kind: dqTokNot})
			case "is":
				toks = append(toks, dqToken{kind: dqTokIs})
			default:
				return nil, fmt.Errorf("relativetime: unknown word %q in rule %q", word, s)
			}
			i = j
		default:
			return nil, fmt.Errorf("relativetime: unexpected character %q in rule %q", string(c), s)
		}
	}
	return toks, nil
}

type dqParser struct {
	toks []dqToken
	pos  int
	src  string
}

func parseDQCondition(expr string) (*dqCondition, error) {
	toks, err := tokenizeDQRule(expr)
	if err != nil {
		return nil, err
	}
	p := &dqParser{toks: toks, src: expr}
	cond := &dqCondition{}
	for {
		var and []dqRelation
		for {
			r, err := p.parseRelation()
			if err != nil {
				return nil, err
			}
			and = append(and, r)
			if t, ok := p.peek(); ok && t.kind == dqTokAnd {
				p.pos++
				continue
			}
			break
		}
		cond.ors = append(cond.ors, and)
		if t, ok := p.peek(); ok && t.kind == dqTokOr {
			p.pos++
			continue
		}
		break
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("relativetime: trailing tokens in rule %q", expr)
	}
	return cond, nil
}

func (p *dqParser) peek() (dqToken, bool) {
	if p.pos < len(p.toks) {
		return p.toks[p.pos], true
	}
	return dqToken{}, false
}

func (p *dqParser) next() (dqToken, error) {
	t, ok := p.peek()
	if !ok {
		return t, fmt.Errorf("relativetime: unexpected end of rule %q", p.src)
	}
	p.pos++
	return t, nil
}

func (p *dqParser) parseRelation() (dqRelation, error) {
	var r dqRelation
	t, err := p.next()
	if err != nil {
		return r, err
	}
	if t.kind != dqTokOperand {
		return r, fmt.Errorf("relativetime: expected operand in rule %q", p.src)
	}
	r.operand = t.operand
	if t, ok := p.peek(); ok && t.kind == dqTokMod {
		p.pos++
		mt, err := p.next()
		if err != nil {
			return r, err
		}
		if mt.kind != dqTokNumber {
			return r, fmt.Errorf("relativetime: expected modulus in rule %q", p.src)
		}
		r.modulus = mt.number
	}
	ot, err := p.next()
	if err != nil {
		return r, err
	}
	switch ot.kind {
	case dqTokEq, dqTokIn:
		r.op = dqIn
	case dqTokNeq:
		r.op = dqNotIn
	case dqTokWithin:
		r.op = dqWithin
	case dqTokNot:
		nt, err := p.next()
		if err != nil {
			return r, err
		}
		switch nt.kind {
		case dqTokIn:
			r.op = dqNotIn
		case dqTokWithin:
			r.op = dqNotWithin
		default:
			return r, fmt.Errorf("relativetime: expected 'in' or 'within' after 'not' in rule %q", p.src)
		}
	case dqTokIs:
		r.op = dqIn
		if nt, ok := p.peek(); ok && nt.kind == dqTokNot {
			p.pos++
			r.op = dqNotIn
		}
	default:
		return r, fmt.Errorf("relativetime: expected operator in rule %q", p.src)
	}
	for {
		lo, err := p.next()
		if err != nil {
			return r, err
		}
		if lo.kind != dqTokNumber {
			return r, fmt.Errorf("relativetime: expected value in rule %q", p.src)
		}
		rg := [2]float64{lo.number, lo.number}
		if t, ok := p.peek(); ok && t.kind == dqTokRange {
			p.pos++
			hi, err := p.next()
			if err != nil {
				return r, err
			}
			if hi.kind != dqTokNumber {
				return r, fmt.Errorf("relativetime: expected range end in rule %q", p.src)
			}
			rg[1] = hi.number
		}
		r.ranges = append(r.ranges, rg)
		if t, ok := p.peek(); ok && t.kind == dqTokComma {
			p.pos++
			continue
		}
		break
	}
	return r, nil
}
