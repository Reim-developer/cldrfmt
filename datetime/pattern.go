package datetime

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// ErrInvalidPattern reports a malformed LDML pattern.
var ErrInvalidPattern = errors.New("datetime: invalid pattern")

// PatternError describes a pattern compilation failure.
type PatternError struct {
	Pattern string
	Offset  int // byte offset of the failure within Pattern
	Msg     string
}

func (e *PatternError) Error() string {
	return fmt.Sprintf("datetime: invalid pattern %q at offset %d: %s", e.Pattern, e.Offset, e.Msg)
}

// Is reports whether target is ErrInvalidPattern.
func (e *PatternError) Is(target error) bool { return target == ErrInvalidPattern }

type partKind int

const (
	partLiteral partKind = iota
	partField
)

type part struct {
	kind    partKind
	literal string
	field   byte
	count   int
}

// supportedFields is the set of LDML date field symbols
// (UTS #35, Part 4) this package implements.
const supportedFields = "GyYMLdDEecahHKkmsSzZXxBQqwWFAOvVburgU"

func isSupportedField(c byte) bool {
	return strings.IndexByte(supportedFields, c) >= 0
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// compilePattern parses an LDML pattern into parts.
// Quoted text ('...') is literal; two adjacent quotes
// (”) produce one literal quote. Unquoted ASCII letters
// must be supported field symbols; runs of one letter
// form a single field whose count selects the width.
func compilePattern(pattern string) ([]part, error) {
	var parts []part
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, part{kind: partLiteral, literal: lit.String()})
			lit.Reset()
		}
	}
	i := 0
	for i < len(pattern) {
		c := pattern[i]
		switch {
		case c == '\'':
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				lit.WriteByte('\'')
				i += 2
				continue
			}
			start := i
			i++
			closed := false
			for i < len(pattern) {
				if pattern[i] == '\'' {
					if i+1 < len(pattern) && pattern[i+1] == '\'' {
						lit.WriteByte('\'')
						i += 2
						continue
					}
					closed = true
					i++
					break
				}
				lit.WriteByte(pattern[i])
				i++
			}
			if !closed {
				return nil, &PatternError{Pattern: pattern, Offset: start, Msg: "unterminated quoted literal"}
			}
		case isASCIILetter(c):
			if !isSupportedField(c) {
				return nil, &PatternError{Pattern: pattern, Offset: i, Msg: fmt.Sprintf("unsupported field %q", rune(c))}
			}
			flush()
			j := i
			for j < len(pattern) && pattern[j] == c {
				j++
			}
			parts = append(parts, part{kind: partField, field: c, count: j - i})
			i = j
		default:
			lit.WriteByte(c)
			i++
		}
	}
	flush()
	return parts, nil
}

// Formatter formats times for one locale with one compiled
// LDML pattern. A Formatter is safe for concurrent use.
type Formatter struct {
	loc      locale.Locale
	pattern  string
	parts    []part
	cal      *calEngine
	cd       *cldrdata.CalendarData
	firstDay int
	minDays  int
	// numOverride is the algorithmic numbering system
	// ("hanidec" or "hebr") ICU applies to standard
	// formats for this calendar and locale; empty for
	// pattern-compiled formatters.
	numOverride string
	// chineseDay selects the zh Chinese day style
	// (初一, 廿一) for the day field.
	chineseDay bool
	// textualMonth reports whether the pattern has a
	// textual month field (M or L with count >= 3).
	textualMonth bool
	// japaneseGannen renders Japanese era year 1 as
	// 元, as ICU standard formats do.
	japaneseGannen bool
}

// Compile compiles an LDML date pattern (UTS #35, Part 4)
// for the locale. Supported field symbols are G, y, Y, u,
// r, U, M, L, Q, q, w, W, d, D, F, g, E, e, c, a, b, B,
// h, H, K, k, m, s, S, A, z, Z, O, v, V, X, and x; quoted
// text is literal. Fields render in the locale's
// selected calendar (see locale.Locale.Calendar). The
// cyclic year field U renders cyclic year names for
// calendars that have them (Chinese) and the year field
// numerically otherwise. Malformed patterns and
// unsupported fields return a *PatternError.
func Compile(loc locale.Locale, pattern string) (*Formatter, error) {
	if !loc.Valid() {
		return nil, fmt.Errorf("datetime: invalid locale")
	}
	parts, err := compilePattern(pattern)
	if err != nil {
		return nil, err
	}
	f := &Formatter{
		loc: loc, pattern: pattern, parts: parts,
		cal: engineFor(loc.Calendar()), cd: loc.CalendarData(),
		firstDay: loc.FirstDay(), minDays: loc.MinDays(),
	}
	for _, pt := range parts {
		if pt.kind == partField && (pt.field == 'M' || pt.field == 'L') && pt.count >= 3 {
			f.textualMonth = true
		}
	}
	return f, nil
}

// Pattern returns the pattern the Formatter was compiled
// from.
func (f *Formatter) Pattern() string { return f.pattern }

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }
