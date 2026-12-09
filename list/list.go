package list

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// Errors returned by this package.
var (
	// ErrInvalidLocale reports a zero or unresolved
	// locale value.
	ErrInvalidLocale = errors.New("list: invalid locale")
	// ErrInvalidType reports a type outside And, Or,
	// and Units.
	ErrInvalidType = errors.New("list: invalid type")
	// ErrInvalidWidth reports a width outside Wide,
	// Short, and Narrow.
	ErrInvalidWidth = errors.New("list: invalid width")
)

// Type selects a CLDR list pattern type.
type Type int

// CLDR list pattern types. The values index the
// generated data tables.
const (
	And Type = iota
	Or
	Units
)

var typeNames = [...]string{"and", "or", "units"}

// String returns the type name, for example "or".
func (t Type) String() string {
	if !t.valid() {
		return "and"
	}
	return typeNames[t]
}

func (t Type) valid() bool { return t >= And && t <= Units }

// Width selects a CLDR list pattern width.
type Width int

// CLDR list pattern widths, widest first. The values
// index the generated data tables.
const (
	Wide Width = iota
	Short
	Narrow
)

var widthNames = [...]string{"wide", "short", "narrow"}

// String returns the width name, for example "short".
func (w Width) String() string {
	if !w.valid() {
		return "wide"
	}
	return widthNames[w]
}

func (w Width) valid() bool { return w >= Wide && w <= Narrow }

// Formatter formats lists for one locale, type, and
// width. A Formatter is safe for concurrent use.
type Formatter struct {
	loc     locale.Locale
	typ     Type
	width   Width
	pattern cldrdata.ListPattern
}

// New returns a Formatter for the locale, type, and
// width.
func New(loc locale.Locale, typ Type, width Width) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	if !typ.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidType, int(typ))
	}
	if !width.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidWidth, int(width))
	}
	patterns, ok := cldrdata.Lists[loc.Tag()]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocale, loc.Tag())
	}
	return &Formatter{loc: loc, typ: typ, width: width, pattern: patterns[typ][width]}, nil
}

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }

// Type returns the Formatter's list type.
func (f *Formatter) Type() Type { return f.typ }

// Width returns the Formatter's width.
func (f *Formatter) Width() Width { return f.width }

// Format formats the items as a list. An empty list
// formats as the empty string; a single item formats as
// itself; two items use the pattern's two part; longer
// lists combine the end, middle, and start parts.
func (f *Formatter) Format(items []string) string {
	return string(f.AppendFormat(nil, items))
}

// AppendFormat appends the formatted list to dst.
func (f *Formatter) AppendFormat(dst []byte, items []string) []byte {
	switch len(items) {
	case 0:
		return dst
	case 1:
		return append(dst, items[0]...)
	case 2:
		return appendPart(dst, f.pattern.Two, items[0], items[1])
	}
	// Build from the end: end joins the last two items,
	// middle joins each inner item with the accumulated
	// tail, and start joins the first item.
	tail := applyPart(f.pattern.End, items[len(items)-2], items[len(items)-1])
	for i := len(items) - 3; i >= 1; i-- {
		tail = applyPart(f.pattern.Middle, items[i], tail)
	}
	return appendPart(dst, f.pattern.Start, items[0], tail)
}

// applyPart substitutes the {0} and {1} placeholders of
// a list pattern part.
func applyPart(part, a, b string) string {
	var sb strings.Builder
	sb.Grow(len(part) + len(a) + len(b))
	for {
		i := strings.IndexByte(part, '{')
		if i < 0 || i+2 >= len(part) || part[i+2] != '}' {
			sb.WriteString(part)
			return sb.String()
		}
		sb.WriteString(part[:i])
		switch part[i+1] {
		case '0':
			sb.WriteString(a)
		case '1':
			sb.WriteString(b)
		default:
			sb.WriteString(part[i : i+3])
		}
		part = part[i+3:]
	}
}

func appendPart(dst []byte, part, a, b string) []byte {
	return append(dst, applyPart(part, a, b)...)
}

// formatters caches one Formatter per locale, type, and
// width for the package-level Format function.
var formatters = func() map[string][3][3]*Formatter {
	m := map[string][3][3]*Formatter{}
	for _, tag := range locale.Supported() {
		loc := locale.MustParse(tag)
		var byType [3][3]*Formatter
		for t := And; t <= Units; t++ {
			for w := Wide; w <= Narrow; w++ {
				f, err := New(loc, t, w)
				if err != nil {
					panic(fmt.Sprintf("list: %s: %v", tag, err))
				}
				byType[t][w] = f
			}
		}
		m[tag] = byType
	}
	return m
}()

// Format formats the items as a list for the locale,
// type, and width. See Formatter.Format.
func Format(loc locale.Locale, typ Type, width Width, items []string) (string, error) {
	if !loc.Valid() {
		return "", ErrInvalidLocale
	}
	if !typ.valid() {
		return "", fmt.Errorf("%w: %d", ErrInvalidType, int(typ))
	}
	if !width.valid() {
		return "", fmt.Errorf("%w: %d", ErrInvalidWidth, int(width))
	}
	return formatters[loc.Tag()][typ][width].Format(items), nil
}
