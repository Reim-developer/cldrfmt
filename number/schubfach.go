package number

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// decimalFromFloat converts a finite float64 to the
// decimal digits ICU DecimalFormat formats: the digits
// of Java Double.toString, produced by the Schubfach
// algorithm. Go's strconv shortest representation (Ryu)
// differs for subnormals: 5e-324 is "5" in Go but
// "4.9E-324" in Java, and ICU formats the Java digits.
func decimalFromFloat(f float64) decimal {
	if f == 0 {
		return decimal{neg: math.Signbit(f)}
	}
	neg := math.Signbit(f)
	bits := math.Float64bits(math.Abs(f))
	biasedExp := int(bits>>52) & 0x7ff
	if biasedExp != 0 {
		// For normal values the Schubfach digits are
		// the shortest, closest, even-last-digit digits,
		// which strconv's Ryu implementation also
		// produces; only subnormals deviate (the
		// two-digit floor), so they take the exact path
		// below.
		return decimalFromRyu(f)
	}
	mantissa := bits & (1<<52 - 1)
	var m uint64
	var e2 int
	if biasedExp == 0 {
		m = mantissa
		e2 = -1074
	} else {
		m = mantissa | 1<<52
		e2 = biasedExp - 1075
	}
	digits, exp := schubfachDigits(m, e2, biasedExp)
	return decimal{neg: neg, digits: digits, exp: exp}
}

// schubfachDigits returns the Schubfach digit string
// and decimal exponent for m*2^e2 (m > 0), such that
// the value is digits*10^exp. biasedExp is the biased
// binary exponent (0 for subnormals).
//
// The algorithm scales the binary rounding interval
// (vm, v, vp) to 17 decimal digits, strips digits while
// the stripped candidate keeps at least two digits and
// stays strictly inside the interval, then chooses the
// final candidate by exact closeness to v with ties to
// an even last digit. Interval boundaries are inclusive
// exactly when m is even. The two-digit floor is what
// makes 5e-324 produce "49" rather than "5".
func schubfachDigits(m uint64, e2, biasedExp int) (string, int) {
	var vmN, vN, vpN uint64
	var scaleExp int
	if m == 1<<52 && biasedExp > 1 {
		// The gap below a power of two is half the gap
		// above it.
		vmN, vN, vpN = 4*m-1, 4*m, 4*m+2
		scaleExp = e2 - 2
	} else {
		vmN, vN, vpN = 2*m-1, 2*m, 2*m+1
		scaleExp = e2 - 1
	}
	inclusive := m%2 == 0
	vm := scaledRat(vmN, scaleExp)
	v := scaledRat(vN, scaleExp)
	vp := scaledRat(vpN, scaleExp)

	e10 := floorLog10Rat(v)
	q := e10 - 16
	vmS := scaleByPow10(vm, -q)
	vS := scaleByPow10(v, -q)
	vpS := scaleByPow10(vp, -q)

	nMin := ratCeil(vmS)
	if !inclusive {
		nMin = new(big.Int).Add(ratFloor(vmS), big.NewInt(1))
	}
	nMax := ratFloor(vpS)
	if !inclusive {
		nMax = new(big.Int).Sub(ratCeil(vpS), big.NewInt(1))
	}
	center := vS
	cur := ratFloor(vS)

	ten := big.NewInt(10)
	for {
		vr := new(big.Int).Quo(cur, ten)
		if vr.Cmp(ten) < 0 {
			break
		}
		// Strip one digit while both coarser candidates
		// vr and vr+1 stay inside the interval.
		vr10 := new(big.Int).Mul(vr, ten)
		vr10p := new(big.Int).Add(vr10, ten)
		if vr10.Cmp(nMin) >= 0 && vr10p.Cmp(nMax) <= 0 {
			cur = vr
			nMin = ceilDiv10(nMin)
			nMax = new(big.Int).Quo(nMax, ten)
			center = new(big.Rat).Quo(center, big.NewRat(10, 1))
			q++
			continue
		}
		break
	}

	cand := chooseCandidate(cur, nMin, nMax, center, q)
	digits := cand.String()
	for len(digits) > 1 && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
		q++
	}
	return digits, q
}

// chooseCandidate picks the final digit integer at the
// current scale. When stripping one more digit keeps at
// least two digits, the coarser candidates cur/10 and
// cur/10+1 are considered first; otherwise the
// candidates are cur and cur+1. Among valid candidates
// (inside [nMin, nMax] at the relevant scale) the one
// closest to center wins, with ties to an even
// candidate.
func chooseCandidate(cur, nMin, nMax *big.Int, center *big.Rat, q int) *big.Int {
	ten := big.NewInt(10)
	vr := new(big.Int).Quo(cur, ten)
	if vr.Cmp(ten) >= 0 {
		nMin10 := ceilDiv10(nMin)
		nMax10 := new(big.Int).Quo(nMax, ten)
		if c, ok := pickBetween(vr, nMin10, nMax10, new(big.Rat).Quo(center, big.NewRat(10, 1))); ok {
			return new(big.Int).Mul(c, ten)
		}
	}
	if c, ok := pickBetween(cur, nMin, nMax, center); ok {
		return c
	}
	return cur
}

// pickBetween chooses between lo and lo+1: valid
// candidates lie in [nMin, nMax]; the closer to center
// wins and ties go to the even candidate. It reports
// false when neither candidate is valid.
func pickBetween(lo, nMin, nMax *big.Int, center *big.Rat) (*big.Int, bool) {
	hi := new(big.Int).Add(lo, big.NewInt(1))
	loValid := lo.Cmp(nMin) >= 0 && lo.Cmp(nMax) <= 0
	hiValid := hi.Cmp(nMin) >= 0 && hi.Cmp(nMax) <= 0
	switch {
	case loValid && !hiValid:
		return lo, true
	case hiValid && !loValid:
		return hi, true
	case !loValid && !hiValid:
		return nil, false
	}
	mid := new(big.Rat).SetInt(lo)
	mid.Add(mid, big.NewRat(1, 2))
	switch center.Cmp(mid) {
	case -1:
		return lo, true
	case 1:
		return hi, true
	default:
		if lo.Bit(0) == 0 {
			return lo, true
		}
		return hi, true
	}
}

func scaledRat(n uint64, e2 int) *big.Rat {
	r := new(big.Rat).SetUint64(n)
	if e2 >= 0 {
		r.Mul(r, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(e2))))
	} else {
		r.Quo(r, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(-e2))))
	}
	return r
}

func scaleByPow10(r *big.Rat, e int) *big.Rat {
	out := new(big.Rat).Set(r)
	if e >= 0 {
		out.Mul(out, new(big.Rat).SetInt(pow10Int(e)))
	} else {
		out.Quo(out, new(big.Rat).SetInt(pow10Int(-e)))
	}
	return out
}

func floorLog10Rat(r *big.Rat) int {
	e := len(r.Num().String()) - len(r.Denom().String())
	for r.Cmp(pow10Rat(e)) < 0 {
		e--
	}
	for r.Cmp(pow10Rat(e+1)) >= 0 {
		e++
	}
	return e
}

func pow10Rat(e int) *big.Rat {
	if e >= 0 {
		return new(big.Rat).SetInt(pow10Int(e))
	}
	return new(big.Rat).SetFrac(big.NewInt(1), pow10Int(-e))
}

func ratFloor(r *big.Rat) *big.Int {
	q, _ := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	return q
}

func ratCeil(r *big.Rat) *big.Int {
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if rem.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

func ceilDiv10(n *big.Int) *big.Int {
	q, rem := new(big.Int).QuoRem(n, big.NewInt(10), new(big.Int))
	if rem.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// decimalFromRyu extracts the shortest-representation
// digits of a normal finite float64 from strconv.
func decimalFromRyu(f float64) decimal {
	neg := math.Signbit(f)
	s := strconv.FormatFloat(math.Abs(f), 'e', -1, 64)
	mantissa, expText, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expText)
	intPart, fracPart, _ := strings.Cut(mantissa, ".")
	return normalizeDecimal(neg, intPart+fracPart, exp-len(fracPart))
}
