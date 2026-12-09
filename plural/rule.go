package plural

import (
	"fmt"
	"math/big"
	"strings"
)

// ruleSet is a compiled set of plural rules, evaluated in
// category order zero, one, two, few, many; other is the
// fallback.
type ruleSet struct {
	rules [5]*condition // zero..many; nil means no rule
}

func (rs *ruleSet) selectCategory(ops operands) Category {
	for i, r := range rs.rules {
		if r != nil && r.eval(ops) {
			return Category(i)
		}
	}
	return Other
}

// condition is a disjunction of conjunctions of
// relations, per the UTS #35 plural rule grammar.
type condition struct {
	ors [][]relation
}

func (c *condition) eval(ops operands) bool {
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

// relation is one comparison: operand [% modulus]
// operator range-list.
type relation struct {
	operand byte
	modulus *big.Rat // nil when no modulus
	op      relOp
	ranges  []valueRange

	// int64 fast path, valid when intOK: the modulus
	// and every range bound are int64 integers.
	intOK   bool
	hasMod  bool
	modI    int64
	rangesI [][2]int64
}

type relOp int

const (
	opIn        relOp = iota // '=' or 'in': integer within a range
	opNotIn                  // '!=' or 'not in'
	opWithin                 // 'within': decimal within a range
	opNotWithin              // 'not within'
)

type valueRange struct {
	lo, hi *big.Rat
}

// operandValue extracts an operand as a rational. The
// dispatch table maps operand symbols to extractors.
var operandValue = map[byte]func(operands) *big.Rat{
	'n': func(o operands) *big.Rat {
		if o.n != nil {
			return o.n
		}
		return new(big.Rat).SetInt64(o.nInt)
	},
	'i': func(o operands) *big.Rat { return intOperand(o.i, o.i64) },
	'v': func(o operands) *big.Rat { return big.NewRat(int64(o.v), 1) },
	'w': func(o operands) *big.Rat { return big.NewRat(int64(o.w), 1) },
	'f': func(o operands) *big.Rat { return intOperand(o.f, o.f64) },
	't': func(o operands) *big.Rat { return intOperand(o.t, o.t64) },
	'e': func(o operands) *big.Rat { return big.NewRat(int64(o.e), 1) },
}

// intOperand returns an integer operand as a rational,
// preferring the int64 form when the big form was not
// materialized.
func intOperand(bigForm *big.Int, i64 int64) *big.Rat {
	if bigForm != nil {
		return new(big.Rat).SetInt(bigForm)
	}
	return new(big.Rat).SetInt64(i64)
}

// operandInt64 extracts an operand as int64 when it is
// an integer in int64 range.
var operandInt64 = map[byte]func(operands) (int64, bool){
	'n': func(o operands) (int64, bool) { return o.nInt, o.nIsInt },
	'i': func(o operands) (int64, bool) { return o.i64, o.iFits },
	'v': func(o operands) (int64, bool) { return int64(o.v), true },
	'w': func(o operands) (int64, bool) { return int64(o.w), true },
	'f': func(o operands) (int64, bool) { return o.f64, o.fFits },
	't': func(o operands) (int64, bool) { return o.t64, o.tFits },
	'e': func(o operands) (int64, bool) { return int64(o.e), true },
}

func (r *relation) eval(ops operands) bool {
	if r.operand == 'n' && ops.nSpecial != nFinite {
		// A non-finite n satisfies no range relation, as
		// in ICU (NaN comparisons and Inf bounds are
		// false); negated operators therefore hold.
		return r.op == opNotIn || r.op == opNotWithin
	}
	if r.operand == 'n' && ops.nLongSat && r.intOK && (r.op == opIn || r.op == opNotIn) {
		// ICU's integersOnly check fails when the
		// (long) conversion of n does not round-trip
		// (1e19 saturates), so integer range relations
		// on n do not hold; negated relations do.
		return r.op == opNotIn
	}
	if r.intOK {
		if val, ok := operandInt64[r.operand](ops); ok {
			if r.hasMod {
				val %= r.modI
			}
			in := false
			for _, rg := range r.rangesI {
				if val >= rg[0] && val <= rg[1] {
					in = true
					break
				}
			}
			if r.op == opIn || r.op == opWithin {
				return in
			}
			return !in
		}
	}
	v := operandValue[r.operand](ops)
	if r.modulus != nil {
		v = ratMod(v, r.modulus)
	}
	switch r.op {
	case opIn:
		return inRanges(v, r.ranges)
	case opNotIn:
		return !inRanges(v, r.ranges)
	case opWithin:
		return withinRanges(v, r.ranges)
	case opNotWithin:
		return !withinRanges(v, r.ranges)
	}
	return false
}

// inRanges reports whether v is an integer inside one of
// the ranges (UTS #35 'in' semantics; '=' on a range has
// the same meaning).
func inRanges(v *big.Rat, ranges []valueRange) bool {
	if !v.IsInt() {
		return false
	}
	return withinRanges(v, ranges)
}

func withinRanges(v *big.Rat, ranges []valueRange) bool {
	for _, r := range ranges {
		if v.Cmp(r.lo) >= 0 && v.Cmp(r.hi) <= 0 {
			return true
		}
	}
	return false
}

// ratMod returns v mod m with truncated division, as in
// ICU's double remainder: v - trunc(v/m)*m. The result
// carries the sign of v (relevant only for the float64
// path, whose i operand can be negative after ICU's
// 32-bit truncation).
func ratMod(v, m *big.Rat) *big.Rat {
	q := new(big.Rat).Quo(v, m)
	trunc := new(big.Int).Quo(q.Num(), q.Denom())
	return new(big.Rat).Sub(v, new(big.Rat).Mul(m, new(big.Rat).SetInt(trunc)))
}

// --- rule parsing ---

type tokenKind int

const (
	tokOperand tokenKind = iota
	tokNumber
	tokMod
	tokEq
	tokNeq
	tokRange
	tokComma
	tokAnd
	tokOr
	tokIn
	tokWithin
	tokNot
	tokIs
)

type token struct {
	kind    tokenKind
	operand byte
	number  *big.Rat
}

func tokenizeRule(s string) ([]token, error) {
	var toks []token
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '%':
			toks = append(toks, token{kind: tokMod})
			i++
		case c == '=':
			toks = append(toks, token{kind: tokEq})
			i++
		case c == '!' && i+1 < len(s) && s[i+1] == '=':
			toks = append(toks, token{kind: tokNeq})
			i += 2
		case c == ',':
			toks = append(toks, token{kind: tokComma})
			i++
		case c == '.' && i+1 < len(s) && s[i+1] == '.':
			toks = append(toks, token{kind: tokRange})
			i += 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || s[j] == '.') {
				// A '..' ends the number.
				if s[j] == '.' && j+1 < len(s) && s[j+1] == '.' {
					break
				}
				j++
			}
			r, ok := new(big.Rat).SetString(s[i:j])
			if !ok {
				return nil, fmt.Errorf("plural: bad number %q in rule %q", s[i:j], s)
			}
			toks = append(toks, token{kind: tokNumber, number: r})
			i = j
		case (c >= 'a' && c <= 'z'):
			j := i
			for j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
				j++
			}
			word := s[i:j]
			switch word {
			case "n", "i", "v", "w", "f", "t", "e":
				toks = append(toks, token{kind: tokOperand, operand: word[0]})
			case "mod":
				toks = append(toks, token{kind: tokMod})
			case "and":
				toks = append(toks, token{kind: tokAnd})
			case "or":
				toks = append(toks, token{kind: tokOr})
			case "in":
				toks = append(toks, token{kind: tokIn})
			case "within":
				toks = append(toks, token{kind: tokWithin})
			case "not":
				toks = append(toks, token{kind: tokNot})
			case "is":
				toks = append(toks, token{kind: tokIs})
			default:
				return nil, fmt.Errorf("plural: unknown word %q in rule %q", word, s)
			}
			i = j
		default:
			return nil, fmt.Errorf("plural: unexpected character %q in rule %q", string(c), s)
		}
	}
	return toks, nil
}

type ruleParser struct {
	toks []token
	pos  int
	src  string
}

func (p *ruleParser) peek() (token, bool) {
	if p.pos < len(p.toks) {
		return p.toks[p.pos], true
	}
	return token{}, false
}

func (p *ruleParser) next() (token, error) {
	t, ok := p.peek()
	if !ok {
		return t, fmt.Errorf("plural: unexpected end of rule %q", p.src)
	}
	p.pos++
	return t, nil
}

func (p *ruleParser) expect(kind tokenKind) error {
	t, err := p.next()
	if err != nil {
		return err
	}
	if t.kind != kind {
		return fmt.Errorf("plural: unexpected token in rule %q", p.src)
	}
	return nil
}

func (p *ruleParser) parseCondition() (*condition, error) {
	cond := &condition{}
	for {
		var and []relation
		for {
			r, err := p.parseRelation()
			if err != nil {
				return nil, err
			}
			and = append(and, r)
			if t, ok := p.peek(); ok && t.kind == tokAnd {
				p.pos++
				continue
			}
			break
		}
		cond.ors = append(cond.ors, and)
		if t, ok := p.peek(); ok && t.kind == tokOr {
			p.pos++
			continue
		}
		break
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("plural: trailing tokens in rule %q", p.src)
	}
	return cond, nil
}

func (p *ruleParser) parseRelation() (relation, error) {
	var r relation
	t, err := p.next()
	if err != nil {
		return r, err
	}
	if t.kind != tokOperand {
		return r, fmt.Errorf("plural: expected operand in rule %q", p.src)
	}
	r.operand = t.operand
	if t, ok := p.peek(); ok && t.kind == tokMod {
		p.pos++
		mt, err := p.next()
		if err != nil {
			return r, err
		}
		if mt.kind != tokNumber {
			return r, fmt.Errorf("plural: expected modulus in rule %q", p.src)
		}
		r.modulus = mt.number
	}
	// Operator: '=', '!=', 'in', 'within', 'not in',
	// 'not within', 'is', 'is not'.
	ot, err := p.next()
	if err != nil {
		return r, err
	}
	switch ot.kind {
	case tokEq, tokIn:
		r.op = opIn
	case tokNeq:
		r.op = opNotIn
	case tokWithin:
		r.op = opWithin
	case tokNot:
		nt, err := p.next()
		if err != nil {
			return r, err
		}
		switch nt.kind {
		case tokIn:
			r.op = opNotIn
		case tokWithin:
			r.op = opNotWithin
		default:
			return r, fmt.Errorf("plural: expected 'in' or 'within' after 'not' in rule %q", p.src)
		}
	case tokIs:
		r.op = opIn
		if nt, ok := p.peek(); ok && nt.kind == tokNot {
			p.pos++
			r.op = opNotIn
		}
	default:
		return r, fmt.Errorf("plural: expected operator in rule %q", p.src)
	}
	// Range list.
	for {
		lo, err := p.next()
		if err != nil {
			return r, err
		}
		if lo.kind != tokNumber {
			return r, fmt.Errorf("plural: expected value in rule %q", p.src)
		}
		vr := valueRange{lo: lo.number, hi: lo.number}
		if t, ok := p.peek(); ok && t.kind == tokRange {
			p.pos++
			hi, err := p.next()
			if err != nil {
				return r, err
			}
			if hi.kind != tokNumber {
				return r, fmt.Errorf("plural: expected range end in rule %q", p.src)
			}
			vr.hi = hi.number
		}
		r.ranges = append(r.ranges, vr)
		if t, ok := p.peek(); ok && t.kind == tokComma {
			p.pos++
			continue
		}
		break
	}
	r.compileIntPath()
	return r, nil
}

// compileIntPath prepares the int64 fast path when the
// modulus and all bounds are int64 integers.
func (r *relation) compileIntPath() {
	if r.modulus != nil {
		if !r.modulus.IsInt() || !r.modulus.Num().IsInt64() {
			return
		}
		r.hasMod = true
		r.modI = r.modulus.Num().Int64()
		if r.modI == 0 {
			return
		}
	}
	for _, vr := range r.ranges {
		if !vr.lo.IsInt() || !vr.hi.IsInt() || !vr.lo.Num().IsInt64() || !vr.hi.Num().IsInt64() {
			r.rangesI = nil
			return
		}
		r.rangesI = append(r.rangesI, [2]int64{vr.lo.Num().Int64(), vr.hi.Num().Int64()})
	}
	r.intOK = true
}

// compileRuleSet compiles the CLDR rule strings of one
// locale and type. Sample sections (@integer, @decimal)
// are stripped before parsing.
func compileRuleSet(rules map[string]string) (*ruleSet, error) {
	rs := &ruleSet{}
	for i, name := range categoryNames[:5] {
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
		toks, err := tokenizeRule(expr)
		if err != nil {
			return nil, err
		}
		cond, err := (&ruleParser{toks: toks, src: expr}).parseCondition()
		if err != nil {
			return nil, err
		}
		rs.rules[i] = cond
	}
	return rs, nil
}
