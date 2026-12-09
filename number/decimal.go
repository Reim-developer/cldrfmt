package number

import (
	"fmt"
	"math/big"
	"strings"
)

// decimal is an exact base-10 value: the integer formed
// by digits (most significant first, no leading or
// trailing zeros) times 10^exp. Zero has empty digits
// and exp 0; neg preserves the sign of a zero that came
// from a negative float64 or from rounding a negative
// nonzero value to zero.
type decimal struct {
	neg    bool
	digits string
	exp    int
}

func (d decimal) isZero() bool { return d.digits == "" }

// magnitude returns floor(log10(|d|)) for nonzero d.
func (d decimal) magnitude() int { return len(d.digits) + d.exp - 1 }

func normalizeDecimal(neg bool, digits string, exp int) decimal {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return decimal{neg: neg}
	}
	trimmed := strings.TrimRight(digits, "0")
	exp += len(digits) - len(trimmed)
	return decimal{neg: neg, digits: trimmed, exp: exp}
}

func (d decimal) shift(delta int) decimal {
	if d.isZero() {
		return d
	}
	d.exp += delta
	return d
}

// RoundingMode selects how a value is rounded to the
// precision a pattern or currency requires.
type RoundingMode int

// Rounding modes, with the semantics of the matching
// java.math.RoundingMode constants.
const (
	HalfEven RoundingMode = iota
	HalfUp
	HalfDown
	Up
	Down
	Ceiling
	Floor
)

func (m RoundingMode) valid() bool { return m >= HalfEven && m <= Floor }

func (m RoundingMode) String() string {
	switch m {
	case HalfEven:
		return "HALF_EVEN"
	case HalfUp:
		return "HALF_UP"
	case HalfDown:
		return "HALF_DOWN"
	case Up:
		return "UP"
	case Down:
		return "DOWN"
	case Ceiling:
		return "CEILING"
	case Floor:
		return "FLOOR"
	}
	return fmt.Sprintf("RoundingMode(%d)", int(m))
}

// roundUp reports whether the magnitude must increase
// when dropped (the digit string being discarded, of
// length drop) is removed. keptLast is the last kept
// digit, or '0' when nothing is kept.
func roundUp(mode RoundingMode, neg bool, dropped string, keptLast byte) bool {
	nonzero := strings.Trim(dropped, "0") != ""
	switch mode {
	case Down:
		return false
	case Up:
		return nonzero
	case Ceiling:
		return !neg && nonzero
	case Floor:
		return neg && nonzero
	}
	half := "5" + strings.Repeat("0", len(dropped)-1)
	cmp := strings.Compare(dropped, half)
	switch mode {
	case HalfUp:
		return cmp >= 0
	case HalfDown:
		return cmp > 0
	default: // HalfEven
		return cmp > 0 || (cmp == 0 && (keptLast-'0')%2 == 1)
	}
}

func incrementDigits(digits string) string {
	b := []byte(digits)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}

// roundFrac rounds d to a multiple of 10^-frac.
func (d decimal) roundFrac(frac int, mode RoundingMode) decimal {
	if d.isZero() {
		return d
	}
	target := -frac
	if d.exp >= target {
		return d
	}
	drop := target - d.exp
	kept, dropped := splitDropped(d.digits, drop)
	keptLast := byte('0')
	if kept != "" {
		keptLast = kept[len(kept)-1]
	}
	if roundUp(mode, d.neg, dropped, keptLast) {
		kept = incrementDigits(kept)
	}
	return normalizeDecimal(d.neg, kept, target)
}

// roundSig rounds d to sig significant digits.
func (d decimal) roundSig(sig int, mode RoundingMode) decimal {
	if d.isZero() || sig <= 0 || len(d.digits) <= sig {
		return d
	}
	drop := len(d.digits) - sig
	kept := d.digits[:sig]
	dropped := d.digits[sig:]
	if roundUp(mode, d.neg, dropped, kept[sig-1]) {
		kept = incrementDigits(kept)
	}
	return normalizeDecimal(d.neg, kept, d.exp+drop)
}

// splitDropped splits digits into the kept prefix and
// the dropped suffix of length drop, left-padding the
// dropped part with zeros when drop exceeds the digit
// count.
func splitDropped(digits string, drop int) (kept, dropped string) {
	if drop >= len(digits) {
		return "", strings.Repeat("0", drop-len(digits)) + digits
	}
	return digits[:len(digits)-drop], digits[len(digits)-drop:]
}

// roundIncrement rounds d to a multiple of inc (a
// positive nonzero decimal).
func (d decimal) roundIncrement(inc decimal, mode RoundingMode) decimal {
	if d.isZero() {
		return d
	}
	// quotient = d / inc = (D/I) * 10^(d.exp-inc.exp).
	num := new(big.Int)
	num.SetString(d.digits, 10)
	den := new(big.Int)
	den.SetString(inc.digits, 10)
	if shift := d.exp - inc.exp; shift >= 0 {
		num.Mul(num, pow10Int(shift))
	} else {
		den.Mul(den, pow10Int(-shift))
	}
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if r.Sign() != 0 {
		twice := new(big.Int).Lsh(r, 1)
		cmp := twice.Cmp(den)
		up := false
		switch mode {
		case Down:
		case Up:
			up = true
		case Ceiling:
			up = !d.neg
		case Floor:
			up = d.neg
		case HalfUp:
			up = cmp >= 0
		case HalfDown:
			up = cmp > 0
		default: // HalfEven
			up = cmp > 0 || (cmp == 0 && q.Bit(0) == 1)
		}
		if up {
			q.Add(q, big.NewInt(1))
		}
	}
	if q.Sign() == 0 {
		return decimal{neg: d.neg}
	}
	coeff := new(big.Int).Mul(q, den0(inc))
	return normalizeDecimal(d.neg, coeff.String(), inc.exp)
}

func den0(inc decimal) *big.Int {
	n := new(big.Int)
	n.SetString(inc.digits, 10)
	return n
}

func pow10Int(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// plainString renders digits*10^exp without grouping,
// preserving trailing zeros implied by digits and exp:
// plainString("120", -2) is "1.20".
func plainString(digits string, exp int) string {
	if digits == "" {
		return "0"
	}
	if exp >= 0 {
		return digits + strings.Repeat("0", exp)
	}
	point := len(digits) + exp
	if point > 0 {
		return digits[:point] + "." + digits[point:]
	}
	return "0." + strings.Repeat("0", -point) + digits
}

// parseDecimal parses an exact decimal string with the
// syntax of java.math.BigDecimal: an optional sign,
// digits with an optional decimal point (at least one
// digit in total), and an optional exponent. An exact
// zero result is positive, as in BigDecimal.
func parseDecimal(s string) (decimal, error) {
	orig := s
	if s == "" {
		return decimal{}, &DecimalError{Input: orig, Reason: "empty input"}
	}
	neg := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		s = s[1:]
	}
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := parseDecimalExponent(s[i+1:])
		if err != nil {
			return decimal{}, &DecimalError{Input: orig, Reason: "invalid exponent"}
		}
		exp = e
		s = s[:i]
	}
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if strings.Contains(fracPart, ".") || !isASCIIDigits(intPart) || !isASCIIDigits(fracPart) || (intPart == "" && fracPart == "") {
		return decimal{}, &DecimalError{Input: orig, Reason: "malformed decimal"}
	}
	_ = hasDot
	digits := intPart + fracPart
	if len(digits) > 100000 {
		return decimal{}, &DecimalError{Input: orig, Reason: "too many digits"}
	}
	d := normalizeDecimal(neg, digits, exp-len(fracPart))
	if d.isZero() {
		d.neg = false
	}
	return d, nil
}

func parseDecimalExponent(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty exponent")
	}
	neg := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if !isASCIIDigits(s) || s == "" {
		return 0, fmt.Errorf("malformed exponent")
	}
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
		if n > 1000000 {
			return 0, fmt.Errorf("exponent out of range")
		}
	}
	if neg {
		n = -n
	}
	return n, nil
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decimalFromInt64(v int64) decimal {
	if v == 0 {
		return decimal{}
	}
	neg := v < 0
	u := uint64(v)
	if neg {
		u = uint64(-(v + 1)) + 1
	}
	return normalizeDecimal(neg, fmt.Sprintf("%d", u), 0)
}

// decimalFromRat converts an exact rational with a
// denominator of the form 2^a*5^b (as produced by
// big.Float) to a decimal.
func decimalFromRat(r *big.Rat) (decimal, error) {
	if r.Sign() == 0 {
		return decimal{}, nil
	}
	neg := r.Sign() < 0
	num := new(big.Int).Abs(r.Num())
	den := new(big.Int).Set(r.Denom())
	twos := 0
	for den.Bit(0) == 0 {
		den.Rsh(den, 1)
		twos++
	}
	fives := 0
	five := big.NewInt(5)
	rem := new(big.Int)
	for {
		q, m := new(big.Int).QuoRem(den, five, rem)
		if m.Sign() != 0 {
			break
		}
		den.Set(q)
		fives++
	}
	if den.Cmp(big.NewInt(1)) != 0 {
		return decimal{}, fmt.Errorf("number: value has no finite decimal expansion")
	}
	scale := max(twos, fives)
	if scale-twos > 0 {
		num.Mul(num, new(big.Int).Exp(big.NewInt(2), big.NewInt(int64(scale-twos)), nil))
	}
	if scale-fives > 0 {
		num.Mul(num, new(big.Int).Exp(five, big.NewInt(int64(scale-fives)), nil))
	}
	digits := num.String()
	if len(digits) > 2000000 {
		return decimal{}, fmt.Errorf("number: value exceeds 2000000 decimal digits")
	}
	return normalizeDecimal(neg, digits, -scale), nil
}
