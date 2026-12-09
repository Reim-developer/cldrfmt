package number

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrInvalidPattern reports a malformed LDML number
// pattern.
var ErrInvalidPattern = errors.New("number: invalid pattern")

// PatternError describes a pattern compilation failure.
type PatternError struct {
	Pattern string
	Offset  int // byte offset of the failure within Pattern
	Msg     string
}

func (e *PatternError) Error() string {
	return fmt.Sprintf("number: invalid pattern %q at offset %d: %s", e.Pattern, e.Offset, e.Msg)
}

// Is reports whether target is ErrInvalidPattern.
func (e *PatternError) Is(target error) bool { return target == ErrInvalidPattern }

type affixKind int

const (
	affixLiteral affixKind = iota
	affixCurrency
	affixPercent
	affixPerMille
	affixPlus
	affixMinus
)

type affix struct {
	kind    affixKind
	literal string
	count   int // currency sign count for affixCurrency
}

type padPosition int

const (
	padNone padPosition = iota
	padBeforePrefix
	padAfterPrefix
	padBeforeSuffix
	padAfterSuffix
)

type compiledPattern struct {
	prefix    []affix
	suffix    []affix
	negPrefix []affix
	negSuffix []affix
	hasNeg    bool

	minInt  int
	maxInt  int
	minFrac int
	maxFrac int
	hasDot  bool

	// minSig and maxSig are the significant-digit
	// bounds of an @ pattern; zero when the pattern is
	// not a significant-digit pattern.
	minSig int
	maxSig int

	grouping  bool
	primary   int
	secondary int

	multiplier int // decimal exponent shift: 2 percent, 3 permille

	scientific   bool
	minExpDigits int
	expForcePlus bool
	sciUnlimited bool

	increment *decimal

	padChar  rune
	padPos   padPosition
	padWidth int

	currencyOverride bool
}

type subpattern struct {
	prefix []affix
	suffix []affix

	minInt  int
	maxInt  int
	minFrac int
	maxFrac int
	hasDot  bool
	hasNum  bool

	minSig int
	maxSig int

	grouping  bool
	primary   int
	secondary int

	scientific   bool
	minExpDigits int
	expForcePlus bool
	sciUnlimited bool

	increment *decimal

	padChar        rune
	padPos         padPosition
	hasPad         bool
	padSuffixIndex int

	numericChars int
	affixRunes   int // rendered-length contribution of affixes
	hasCurrency  bool
	hasPercent   bool
	hasPerMille  bool
}

// compilePattern compiles an LDML number pattern (UTS
// #35, Part 3) with ICU DecimalFormat semantics,
// including rounding increments spelled with pattern
// digits 1-9.
func compilePattern(pattern string) (*compiledPattern, error) {
	posText, negText, hasNeg, negOff, err := splitSubpatterns(pattern)
	if err != nil {
		return nil, err
	}
	pos, err := parseSubpattern(pattern, posText, 0)
	if err != nil {
		return nil, err
	}
	if pattern == "" {
		// The empty pattern is special in ICU: it keeps
		// up to three fraction digits.
		pos.minInt = 1
		pos.maxFrac = 3
	}
	cp := &compiledPattern{
		prefix:           pos.prefix,
		suffix:           pos.suffix,
		minInt:           pos.minInt,
		maxInt:           pos.maxInt,
		minFrac:          pos.minFrac,
		maxFrac:          pos.maxFrac,
		hasDot:           pos.hasDot,
		minSig:           pos.minSig,
		maxSig:           pos.maxSig,
		grouping:         pos.grouping,
		primary:          pos.primary,
		secondary:        pos.secondary,
		scientific:       pos.scientific,
		minExpDigits:     pos.minExpDigits,
		expForcePlus:     pos.expForcePlus,
		sciUnlimited:     pos.sciUnlimited,
		increment:        pos.increment,
		currencyOverride: pos.hasCurrency,
	}
	if pos.hasPercent {
		cp.multiplier = 2
	} else if pos.hasPerMille {
		cp.multiplier = 3
	}
	if pos.hasPad {
		cp.padChar = pos.padChar
		cp.padPos = pos.padPos
		cp.padWidth = pos.affixRunes + pos.numericChars
	}
	if hasNeg && negText != "" {
		neg, err := parseSubpattern(pattern, negText, negOff)
		if err != nil {
			return nil, err
		}
		cp.hasNeg = true
		cp.negPrefix = neg.prefix
		cp.negSuffix = neg.suffix
		if !neg.hasNum {
			// A negative subpattern with no numeric part
			// contributes its affixes as the prefix.
			cp.negPrefix = append(append([]affix{}, neg.prefix...), neg.suffix...)
			cp.negSuffix = nil
		}
	}
	return cp, nil
}

// splitSubpatterns splits pattern on the unquoted ';'.
// It returns the positive text, the negative text, and
// the byte offset of the negative text.
func splitSubpatterns(pattern string) (pos, neg string, hasNeg bool, negOff int, err error) {
	i := 0
	for i < len(pattern) {
		switch pattern[i] {
		case '\'':
			i = skipQuoted(pattern, i)
			if i < 0 {
				return "", "", false, 0, &PatternError{pattern, len(pattern) - 1, "unterminated quoted literal"}
			}
		case ';':
			if hasNeg {
				return "", "", false, 0, &PatternError{pattern, i, "multiple subpattern separators"}
			}
			pos = pattern[:i]
			hasNeg = true
			negOff = i + 1
			i++
		default:
			i++
		}
	}
	if !hasNeg {
		return pattern, "", false, 0, nil
	}
	return pos, pattern[negOff:], true, negOff, nil
}

// skipQuoted returns the index just past the quoted
// literal starting at i (pattern[i] == '\”), or -1 when
// the quote is unterminated.
func skipQuoted(s string, i int) int {
	if i+1 < len(s) && s[i+1] == '\'' {
		return i + 2
	}
	i++
	for i < len(s) {
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return -1
}

type parseState int

const (
	statePrefix parseState = iota
	stateNumeric
	stateSuffix
)

// parseSubpattern parses one subpattern. base is the
// byte offset of text within the full pattern, used for
// error offsets.
func parseSubpattern(full, text string, base int) (*subpattern, error) {
	sp := &subpattern{}
	state := statePrefix
	var lit strings.Builder
	flushLit := func() {
		if lit.Len() == 0 {
			return
		}
		a := affix{kind: affixLiteral, literal: lit.String()}
		sp.affixRunes += utf8.RuneCountInString(a.literal)
		if state == statePrefix {
			sp.prefix = append(sp.prefix, a)
		} else {
			sp.suffix = append(sp.suffix, a)
		}
		lit.Reset()
	}
	addAffix := func(a affix) {
		flushLit()
		sp.affixRunes++
		if state == statePrefix {
			sp.prefix = append(sp.prefix, a)
		} else {
			sp.suffix = append(sp.suffix, a)
		}
	}

	var intPart, fracPart strings.Builder
	var intDigits, fracDigits strings.Builder // '0'-'9' chars only, for the increment
	seenZeroClassInt := false
	seenHashFrac := false
	seenHashAfterAt := false
	hasIncrementDigit := false
	inFrac := false
	lastComma := false
	commaCount := 0
	digitAfterComma := 0 // digit/# chars since the last comma
	prevGroupSize := 0

	i := 0
	for i < len(text) {
		r, size := utf8.DecodeRuneInString(text[i:])
		off := base + i
		switch state {
		case statePrefix:
			switch {
			case r == '\'':
				j := skipQuoted(text, i)
				if j < 0 {
					return nil, &PatternError{full, off, "unterminated quoted literal"}
				}
				lit.WriteString(unquote(text[i:j]))
				i = j
				continue
			case r == '*':
				flushLit()
				if err := sp.setPad(full, text, &i, off); err != nil {
					return nil, err
				}
				continue
			case r == '¤':
				n := countRunes(text[i:], '¤')
				sp.hasCurrency = true
				addAffix(affix{kind: affixCurrency, count: n})
				i += n * size
				continue
			case r == '%':
				sp.hasPercent = true
				addAffix(affix{kind: affixPercent})
			case r == '‰':
				sp.hasPerMille = true
				addAffix(affix{kind: affixPerMille})
			case r == '+':
				addAffix(affix{kind: affixPlus})
			case r == '-':
				addAffix(affix{kind: affixMinus})
			case isPatternDigit(r) || r == '#' || r == '.' || r == ',' || r == '@':
				flushLit()
				state = stateNumeric
				sp.hasNum = true
				continue // reprocess in numeric state
			default:
				lit.WriteRune(r)
			}
			i += size
		case stateNumeric:
			switch {
			case r == '¤':
				// A currency sign ends the numeric part
				// and begins the suffix, as in
				// "#,##0.00¤".
				state = stateSuffix
				continue // reprocess in suffix state
			case r == '@':
				if inFrac {
					return nil, &PatternError{full, off, "significant-digit sign in fraction part"}
				}
				if seenZeroClassInt {
					return nil, &PatternError{full, off, "cannot mix 0 and @"}
				}
				if seenHashAfterAt {
					return nil, &PatternError{full, off, "cannot nest # inside of a run of @"}
				}
				lastComma = false
				sp.numericChars++
				sp.minSig++
				sp.maxSig++
				sp.maxInt++
				intPart.WriteRune(r)
				digitAfterComma++
			case r == 'E' && !inFrac || r == 'E':
				// Exponent: E, optional '+', one or more '0'.
				j := i + size
				forcePlus := false
				if j < len(text) && text[j] == '+' {
					forcePlus = true
					j++
				}
				zeros := 0
				for j < len(text) && text[j] == '0' {
					zeros++
					j++
				}
				if zeros == 0 {
					// A bare E is consumed silently and the
					// pattern stays plain.
					sp.numericChars++
					state = stateSuffix
					i += size
					continue
				}
				if commaCount > 0 {
					return nil, &PatternError{full, off, "grouping separator in scientific pattern"}
				}
				sp.scientific = true
				sp.minExpDigits = zeros
				sp.expForcePlus = forcePlus
				sp.numericChars += 1 + zeros
				if forcePlus {
					sp.numericChars++
				}
				state = stateSuffix
				i = j
				continue
			case r == ',':
				if inFrac {
					return nil, &PatternError{full, off, "grouping separator in fraction part"}
				}
				if lastComma {
					return nil, &PatternError{full, off, "empty grouping width"}
				}
				commaCount++
				if commaCount == 1 {
					sp.grouping = true
				} else {
					prevGroupSize = digitAfterComma
				}
				digitAfterComma = 0
				lastComma = true
				intPart.WriteByte(',')
				sp.numericChars++
			case r == '.':
				if inFrac {
					return nil, &PatternError{full, off, "multiple decimal points"}
				}
				if lastComma {
					return nil, &PatternError{full, off, "trailing grouping separator"}
				}
				inFrac = true
				sp.hasDot = true
				sp.numericChars++
			case isPatternDigit(r) || r == '#':
				lastComma = false
				sp.numericChars++
				if !inFrac {
					intPart.WriteRune(r)
					digitAfterComma++
					sp.maxInt++
					if r == '#' {
						if seenZeroClassInt {
							return nil, &PatternError{full, off, "# cannot follow a digit in the integer part"}
						}
						if sp.minSig > 0 {
							// A # after the @ run raises the
							// maximum significant digits.
							sp.maxSig++
							seenHashAfterAt = true
						}
					} else {
						if sp.minSig > 0 {
							return nil, &PatternError{full, off, "cannot mix @ and 0"}
						}
						seenZeroClassInt = true
						sp.minInt++
						intDigits.WriteRune(r)
						if r != '0' {
							hasIncrementDigit = true
						}
					}
				} else {
					fracPart.WriteRune(r)
					sp.maxFrac++
					if r == '#' {
						seenHashFrac = true
					} else {
						if seenHashFrac {
							return nil, &PatternError{full, off, "digit cannot follow # in the fraction part"}
						}
						sp.minFrac++
						fracDigits.WriteRune(r)
						if r != '0' {
							hasIncrementDigit = true
						}
					}
				}
			default:
				state = stateSuffix
				continue // reprocess in suffix state
			}
			i += size
		case stateSuffix:
			switch {
			case r == '\'':
				j := skipQuoted(text, i)
				if j < 0 {
					return nil, &PatternError{full, off, "unterminated quoted literal"}
				}
				lit.WriteString(unquote(text[i:j]))
				i = j
				continue
			case r == '*':
				flushLit()
				if err := sp.setPad(full, text, &i, off); err != nil {
					return nil, err
				}
				continue
			case r == '¤':
				n := countRunes(text[i:], '¤')
				sp.hasCurrency = true
				addAffix(affix{kind: affixCurrency, count: n})
				i += n * size
				continue
			case r == '%':
				sp.hasPercent = true
				addAffix(affix{kind: affixPercent})
			case r == '‰':
				sp.hasPerMille = true
				addAffix(affix{kind: affixPerMille})
			case r == '+':
				addAffix(affix{kind: affixPlus})
			case r == '-':
				addAffix(affix{kind: affixMinus})
			case r == '@':
				return nil, &PatternError{full, off, "significant-digit sign in suffix"}
			case isPatternDigit(r) || r == '#' || r == '.' || r == ',':
				return nil, &PatternError{full, off, "unquoted special character in suffix"}
			default:
				lit.WriteRune(r)
			}
			i += size
		}
	}
	if lastComma {
		return nil, &PatternError{full, base + len(text), "trailing grouping separator"}
	}
	flushLit()

	if sp.grouping {
		sp.primary = digitAfterComma
		if sp.primary == 0 {
			return nil, &PatternError{full, base + len(text), "empty grouping width"}
		}
		sp.secondary = sp.primary
		if commaCount >= 2 {
			sp.secondary = prevGroupSize
			if sp.secondary == 0 {
				return nil, &PatternError{full, base + len(text), "empty grouping width"}
			}
		}
	}
	if sp.minSig > 0 {
		// Significant-digit patterns: the fraction part
		// contributes no digit bounds. A required
		// fraction digit (a '0' in the fraction part)
		// drops the minimum integer digits to zero, as
		// in "@@@.00" rendering 0.5 as ".500"; otherwise
		// one integer digit is required. The scientific
		// exponent interval is one digit.
		if sp.minFrac > 0 {
			sp.minInt = 0
			sp.minFrac = 1
		} else {
			sp.minInt = 1
			sp.minFrac = 0
		}
		sp.maxInt = 1
	}
	if !sp.hasNum {
		sp.minInt = 1
		sp.maxFrac = 0
	}
	if !sp.scientific && sp.minSig == 0 && sp.minInt == 0 && sp.minFrac == 0 && sp.hasNum {
		// ICU requires at least one digit somewhere: a
		// pattern with integer-part digits gets one
		// minimum integer digit ("#.##"), while a
		// pattern with an empty integer part gets one
		// minimum fraction digit (".##" renders 0 as
		// ".0").
		if sp.maxInt > 0 || sp.maxFrac == 0 {
			sp.minInt = 1
		} else {
			sp.minFrac = 1
		}
	}
	if sp.scientific && sp.minInt == 0 && sp.maxFrac == 0 && sp.minFrac == 0 {
		sp.sciUnlimited = true
		if sp.maxInt == 0 {
			// ".E0" behaves like "#E0".
			sp.minInt = 1
			sp.maxInt = 1
		}
	}
	if hasIncrementDigit {
		inc := normalizeDecimal(false, intDigits.String()+fracDigits.String(), -fracDigits.Len())
		if !inc.isZero() {
			sp.increment = &inc
		}
	}
	if sp.hasPad {
		sp.padPos = sp.padPosition()
	}
	return sp, nil
}

func (sp *subpattern) setPad(full, text string, i *int, off int) error {
	if sp.hasPad {
		return &PatternError{full, off, "multiple padding specifications"}
	}
	rest := text[*i+1:]
	if rest == "" {
		return &PatternError{full, off, "padding specification without a pad character"}
	}
	r, size := utf8.DecodeRuneInString(rest)
	sp.padChar = r
	sp.hasPad = true
	// Record where the pad sits: prefix or suffix, and
	// whether any affix precedes it. The final suffix
	// position is resolved by padPosition once parsing
	// ends.
	if !sp.hasNum {
		if len(sp.prefix) == 0 {
			sp.padPos = padBeforePrefix
		} else {
			sp.padPos = padAfterPrefix
		}
	} else {
		sp.padPos = padBeforeSuffix
		sp.padSuffixIndex = len(sp.suffix)
	}
	*i += 1 + size
	return nil
}

// padPosition resolves the final pad position from the
// marker recorded by setPad and the parsed affixes.
func (sp *subpattern) padPosition() padPosition {
	if sp.padPos == padBeforeSuffix && len(sp.suffix) == sp.padSuffixIndex {
		return padAfterSuffix
	}
	return sp.padPos
}

func isPatternDigit(r rune) bool { return r >= '0' && r <= '9' }

func countRunes(s string, want rune) int {
	n := 0
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r != want {
			break
		}
		n++
		s = s[size:]
	}
	return n
}

// unquote resolves a quoted literal segment (including
// the surrounding quotes, or the ” escape) to its text.
func unquote(seg string) string {
	if seg == "''" {
		return "'"
	}
	inner := seg[1 : len(seg)-1]
	return strings.ReplaceAll(inner, "''", "'")
}
