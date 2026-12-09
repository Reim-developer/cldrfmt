package unit

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

// Errors returned by this package.
var (
	// ErrInvalidLocale reports a zero or unresolved
	// locale value.
	ErrInvalidLocale = errors.New("unit: invalid locale")
	// ErrInvalidWidth reports a width outside Long,
	// Short, and Narrow.
	ErrInvalidWidth = errors.New("unit: invalid width")
)

// Width selects a CLDR unit width.
type Width int

// CLDR unit widths, widest first. The values index
// the generated data tables.
const (
	Long Width = iota
	Short
	Narrow
)

var widthNames = [...]string{"long", "short", "narrow"}

// String returns the CLDR width name, for example
// "short".
func (w Width) String() string {
	if !w.valid() {
		return "long"
	}
	return widthNames[w]
}

func (w Width) valid() bool { return w >= Long && w <= Narrow }

// Measure is a quantity in a unit.
type Measure struct {
	Value float64
	Unit  Unit
}

// Formatter formats measured quantities for one locale
// and width. A Formatter is safe for concurrent use.
type Formatter struct {
	loc      locale.Locale
	width    Width
	data     *cldrdata.UnitData
	compound cldrdata.CompoundPatterns
	num      *numberFormat
}

// New returns a Formatter for the locale and width.
func New(loc locale.Locale, width Width) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	if !width.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidWidth, int(width))
	}
	data := cldrdata.Units[loc.Tag()]
	if data == nil {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocale, loc.Tag())
	}
	return &Formatter{
		loc:      loc,
		width:    width,
		data:     data,
		compound: data.Compound[width],
		num:      newNumberFormat(loc),
	}, nil
}

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }

// Width returns the Formatter's width.
func (f *Formatter) Width() Width { return f.width }

// Format formats value in the unit: Format(1.5, Meter)
// is "1.5 meters" in English at Long width. The
// quantity is rounded to at most three fraction
// digits and the plural category is selected from the
// rounded quantity. NaN and infinities render with
// the locale NaN and infinity symbols. An invalid
// (zero) Unit renders the bare number.
func (f *Formatter) Format(value float64, u Unit) string {
	return string(f.AppendFormat(nil, value, u))
}

// AppendFormat appends Format(value, u) to dst.
func (f *Formatter) AppendFormat(dst []byte, value float64, u Unit) []byte {
	return append(dst, f.formatMeasure(value, u)...)
}

// FormatMeasures formats a sequence of measures as a
// unit list: FormatMeasures(Measure{2, Hour},
// Measure{30, Minute}) is "2 hours, 30 minutes" in
// English at Long width. Every measure except the
// last is truncated toward zero to an integer, as ICU
// does; the measures are joined with the locale's
// unit list pattern at the Formatter's width. No
// measures format as the empty string.
func (f *Formatter) FormatMeasures(measures ...Measure) string {
	return string(f.AppendFormatMeasures(nil, measures...))
}

// AppendFormatMeasures appends FormatMeasures to dst.
func (f *Formatter) AppendFormatMeasures(dst []byte, measures ...Measure) []byte {
	if len(measures) == 0 {
		return dst
	}
	items := make([]string, len(measures))
	for i, m := range measures {
		v := m.Value
		if i < len(measures)-1 {
			v = math.Trunc(v)
		}
		items[i] = f.formatMeasure(v, m.Unit)
	}
	return append(dst, f.joinUnits(items)...)
}

// joinUnits joins formatted measures with the unit
// list pattern at the Formatter's width, mirroring
// ICU MeasureFormat.formatMeasures (which uses the
// ListFormatter units type at the corresponding
// width).
func (f *Formatter) joinUnits(items []string) string {
	patterns := cldrdata.Lists[f.loc.Tag()][2]
	var pat cldrdata.ListPattern
	switch f.width {
	case Long:
		pat = patterns[0]
	case Short:
		pat = patterns[1]
	case Narrow:
		pat = patterns[2]
	}
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return applyListPart(pat.Two, items[0], items[1])
	}
	tail := applyListPart(pat.End, items[len(items)-2], items[len(items)-1])
	for i := len(items) - 3; i >= 1; i-- {
		tail = applyListPart(pat.Middle, items[i], tail)
	}
	return applyListPart(pat.Start, items[0], tail)
}

func applyListPart(part, a, b string) string {
	part = strings.Replace(part, "{0}", a, 1)
	part = strings.Replace(part, "{1}", b, 1)
	return part
}

// DisplayName returns the unit's display name at the
// Formatter's width: "meters" for Meter in English at
// Long width, "m" at Short width. Compound display
// names are composed from the parts. An invalid Unit
// returns the empty string.
func (f *Formatter) DisplayName(u Unit) string {
	if u.catalog != "" {
		return f.data.Widths[f.width][u.catalog].DisplayName
	}
	if len(u.num) == 0 {
		return ""
	}
	name := f.assembleName(u.num, "other")
	if len(u.den) == 0 {
		return name
	}
	denName := f.denominatorName(u, "one")
	if f.compound.Per == "" {
		return name
	}
	return applyPerPattern(f.compound.Per, name, denName)
}

// category returns the cardinal plural category of
// the rounded quantity.
func (f *Formatter) category(r roundedQuantity) string {
	cat, err := plural.Select(f.loc, plural.Cardinal, r.decimal())
	if err != nil {
		return "other"
	}
	return cat.String()
}

// patternFor returns the unit pattern for a catalog
// unit and plural category, falling back to "other".
func (f *Formatter) patternFor(cldrID, cat string) string {
	up := f.data.Widths[f.width][cldrID]
	if p, ok := up.Patterns[cat]; ok {
		return p
	}
	return up.Patterns["other"]
}

// formatMeasure formats one measure.
func (f *Formatter) formatMeasure(value float64, u Unit) string {
	rounded := f.num.round(math.Abs(value))
	number := f.num.format(value, rounded)
	if !u.Valid() {
		return number
	}
	cat := "other"
	if !math.IsNaN(value) && !math.IsInf(value, 0) {
		cat = f.category(rounded)
	}
	if u.catalog != "" {
		return substituteNumber(f.catalogPattern(u.catalog, cat), number)
	}
	return f.formatCompound(value, number, cat, u)
}

// catalogPattern returns the pattern for a catalog
// unit, applying the percent and permille rule: ICU
// MeasureFormat renders those units as the bare
// number at Short and Narrow widths.
func (f *Formatter) catalogPattern(cldrID, cat string) string {
	if f.width != Long && (cldrID == "concentr-percent" || cldrID == "concentr-permille") {
		return "{0}"
	}
	return f.patternFor(cldrID, cat)
}

// formatCompound formats a compound unit measure.
func (f *Formatter) formatCompound(value float64, number, cat string, u Unit) string {
	numerator := substituteNumber(f.numeratorPattern(u.num, cat), number)
	if len(u.den) == 0 {
		return numerator
	}
	// A single plain denominator with a per-unit
	// pattern composes through that pattern.
	if u.constDen == 0 && len(u.den) == 1 && u.den[0].power == 1 && u.den[0].prefix == "" {
		if per := f.data.Widths[f.width][u.den[0].base].PerPattern; per != "" {
			return substituteNumber(per, numerator)
		}
	}
	denCat := "one"
	if u.constDen > 0 {
		denCat = f.category(f.num.round(float64(u.constDen)))
	}
	denName := f.denominatorName(u, denCat)
	if f.compound.Per == "" {
		return numerator
	}
	return applyPerPattern(f.compound.Per, numerator, denName)
}

// numeratorPattern builds the unit pattern for the
// numerator parts at the plural category.
func (f *Formatter) numeratorPattern(parts []part, cat string) string {
	if len(parts) == 1 {
		return f.partPattern(parts[0], cat)
	}
	// Times compound: the final part's pattern carries
	// the assembled name.
	last := parts[len(parts)-1]
	pattern := f.partPattern(last, cat)
	name := f.assembleName(parts, cat)
	return replaceName(pattern, name)
}

// partPattern returns the pattern for one part at the
// plural category, with prefix and power name
// transforms applied.
func (f *Formatter) partPattern(p part, cat string) string {
	pattern := f.catalogPattern(p.base, cat)
	if p.prefix == "" && p.power == 1 {
		return pattern
	}
	name := extractName(pattern)
	name = f.transformName(name, p, cat)
	return replaceName(pattern, name)
}

// assembleName builds the compound unit name for the
// parts: non-final parts use the "one" category name,
// the final part uses cat, joined by the times
// pattern.
func (f *Formatter) assembleName(parts []part, cat string) string {
	name := f.partName(parts[0], partCategory(parts, 0, cat))
	for i := 1; i < len(parts); i++ {
		next := f.partName(parts[i], partCategory(parts, i, cat))
		if f.compound.Times != "" {
			name = applyPerPattern(f.compound.Times, name, next)
		} else {
			name = name + " " + next
		}
	}
	return name
}

func partCategory(parts []part, i int, cat string) string {
	if i == len(parts)-1 {
		return cat
	}
	return "one"
}

// partName returns the transformed unit name of one
// part at the plural category.
func (f *Formatter) partName(p part, cat string) string {
	name := extractName(f.catalogPattern(p.base, cat))
	return f.transformName(name, p, cat)
}

// transformName applies the prefix and power patterns
// to a unit name.
func (f *Formatter) transformName(name string, p part, cat string) string {
	if p.prefix != "" {
		if pat, ok := f.compound.Prefixes[p.prefix]; ok && pat != "" {
			name = substituteNumber(pat, name)
		}
	}
	switch p.power {
	case 2:
		name = substituteNumber(f.powerPattern(f.compound.Power2, cat), name)
	case 3:
		name = substituteNumber(f.powerPattern(f.compound.Power3, cat), name)
	}
	return name
}

func (f *Formatter) powerPattern(m map[string]string, cat string) string {
	if p, ok := m[cat]; ok {
		return p
	}
	if p, ok := m["other"]; ok {
		return p
	}
	return m[""]
}

// denominatorName builds the denominator name: the
// parts assembled with the given category on the
// final part, prefixed by the constant denominator
// when present.
func (f *Formatter) denominatorName(u Unit, cat string) string {
	name := f.assembleName(u.den, cat)
	if u.constDen > 0 {
		name = f.num.formatConstant(u.constDen) + " " + name
	}
	return name
}

// extractName extracts the unit name from a unit
// pattern: the text after the "{0}" placeholder,
// trimmed. A pattern without a placeholder is its
// own name.
func extractName(pattern string) string {
	i := strings.Index(pattern, "{0}")
	if i < 0 {
		return strings.TrimSpace(pattern)
	}
	return strings.TrimSpace(pattern[i+len("{0}"):])
}

// replaceName replaces the unit name in a pattern
// with the transformed name.
func replaceName(pattern, name string) string {
	i := strings.Index(pattern, "{0}")
	if i < 0 {
		return name
	}
	suffix := pattern[i+len("{0}"):]
	old := strings.TrimSpace(suffix)
	if old == "" {
		return pattern + name
	}
	return pattern[:i+len("{0}")] + strings.Replace(suffix, old, name, 1)
}

// substituteNumber replaces the "{0}" placeholder of
// a pattern with the formatted number (or, for
// prefix and power patterns, with the unit name).
func substituteNumber(pattern, number string) string {
	return strings.Replace(pattern, "{0}", number, 1)
}

// applyPerPattern substitutes the {0} and {1}
// placeholders of a per or times pattern.
func applyPerPattern(pattern, a, b string) string {
	pattern = strings.Replace(pattern, "{0}", a, 1)
	pattern = strings.Replace(pattern, "{1}", b, 1)
	return pattern
}
