package unit

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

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
	denName := f.denominatorName(u, deriveCategory(f.data.Derivations.PerPlural1, "other"))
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
	numeratorCat := deriveCategory(f.data.Derivations.PerPlural0, cat)
	numerator := substituteNumber(f.numeratorPattern(u.num, numeratorCat), number)
	if len(u.den) == 0 {
		return numerator
	}
	// A single denominator part naming a catalog unit
	// with a per-unit pattern composes through that
	// pattern.
	if u.constDen == 0 && len(u.den) == 1 {
		if id, ok := partCatalogAny(u.den[0]); ok {
			if per := f.data.Widths[f.width][id].PerPattern; per != "" {
				return substituteNumber(per, numerator)
			}
		}
	}
	denCat := deriveCategory(f.data.Derivations.PerPlural1, cat)
	if u.constDen > 0 {
		denCat = f.category(f.num.round(float64(u.constDen)))
	}
	denName := f.denominatorName(u, denCat)
	if f.compound.Per == "" {
		return numerator
	}
	return applyPerPattern(f.compound.Per, numerator, denName)
}

// deriveCategory applies a CLDR plural derivation
// rule: "one" selects the one category, "compound"
// selects the compound's category.
func deriveCategory(rule, compoundCat string) string {
	if rule == "one" {
		return "one"
	}
	return compoundCat
}

// partCategories returns the plural category of each
// part of a times compound at the compound category,
// folding the binary derivation rules from the left:
// part i takes derive0 of the running category (the
// final part takes derive1), and the running
// category advances by derive1.
func (f *Formatter) partCategories(parts []part, compoundCat string) []string {
	cats := make([]string, len(parts))
	current := compoundCat
	for i := range parts {
		if i == len(parts)-1 {
			cats[i] = deriveCategory(f.data.Derivations.TimesPlural1, current)
		} else {
			cats[i] = deriveCategory(f.data.Derivations.TimesPlural0, current)
			current = deriveCategory(f.data.Derivations.TimesPlural1, current)
		}
	}
	return cats
}

// numeratorPattern builds the unit pattern for the
// numerator parts at the compound category. The
// placeholder position and joiner character come
// from the first part, in processing order, whose
// base unit carries a pattern for the category, as
// ICU derives them.
func (f *Formatter) numeratorPattern(parts []part, cat string) string {
	if len(parts) == 1 {
		return f.partPattern(parts[0], cat)
	}
	name := f.assembleName(parts, cat)
	pos, joiner := f.placeholder(parts, cat)
	return joinPattern(pos, joiner, name)
}

// placeholder positions in a unit pattern.
const (
	posNone = iota
	posBeginning
	posEnd
	posMiddle
)

// effectivePart returns the part as ICU composes it
// inside a times compound: a kilogram part becomes
// a gram part with the kilo prefix, so composition
// applies the prefix pattern to the gram name. A
// part that is the whole side keeps its catalog
// representation.
func effectivePart(p part, inTimes bool) part {
	if inTimes && p.base == "mass-kilogram" {
		if combined, ok := combinePrefix10(p.prefix, 3); ok {
			p.base = "mass-gram"
			p.prefix = combined
		}
	}
	return p
}

// partPlurals returns each part's derived plural
// with the compound category left symbolic: "one"
// when the derivation fixes the part's category, ""
// when the part takes the compound's category.
func (f *Formatter) partPlurals(parts []part) []string {
	plurals := make([]string, len(parts))
	derive := func(rule, current string) string {
		if rule == "one" {
			return "one"
		}
		return current
	}
	current := ""
	for i := range parts {
		if i == len(parts)-1 {
			plurals[i] = derive(f.data.Derivations.TimesPlural1, current)
		} else {
			plurals[i] = derive(f.data.Derivations.TimesPlural0, current)
			current = derive(f.data.Derivations.TimesPlural1, current)
		}
	}
	return plurals
}

// placeholder derives the placeholder position and
// joiner character for a times compound at the
// category: parts and categories are scanned in
// ICU's order (parts left to right; categories zero,
// one, two, few, many, other), and the first part
// whose base unit carries a pattern for a category
// fixes that category's position, extracted from
// the part's pattern at its derived category (the
// scanned category when the derivation leaves it to
// the compound). The joiner is the last one fixed
// by that scan.
func (f *Formatter) placeholder(parts []part, cat string) (int, rune) {
	plurals := f.partPlurals(parts)
	positions := map[string]int{}
	var joiner rune
	for i, p := range parts {
		p = effectivePart(p, true)
		patterns := f.data.Widths[f.width][p.base].Patterns
		for _, c := range pluralCategoryOrder {
			if _, done := positions[c]; done {
				continue
			}
			if _, ok := patterns[c]; !ok {
				continue
			}
			extractCat := plurals[i]
			if extractCat == "" {
				extractCat = c
			}
			_, pos, j := extractCore(f.patternFor(p.base, extractCat))
			positions[c] = pos
			joiner = j
		}
	}
	if pos, ok := positions[cat]; ok {
		return pos, joiner
	}
	return positions["other"], joiner
}

// pluralCategoryOrder is the category scan order ICU
// uses when deriving compound patterns.
var pluralCategoryOrder = []string{"zero", "one", "two", "few", "many", "other"}

// joinPattern builds a unit pattern from a unit name
// and the placeholder position and joiner character.
func joinPattern(pos int, joiner rune, name string) string {
	j := ""
	if joiner != 0 {
		j = string(joiner)
	}
	switch pos {
	case posBeginning:
		return "{0}" + j + name
	case posEnd:
		return name + j + "{0}"
	default:
		return name
	}
}

// partCatalogAny reports the catalog unit a part
// names as a whole (base, prefix, and power
// together), if the catalog defines one: a meter
// part with power 2 names square-meter.
func partCatalogAny(p part) (string, bool) {
	id, ok := cldrdata.UnitSubtypes[partIdentifier(p, true)]
	return id, ok
}

// partPattern returns the pattern for one part at
// the part's compound category, for a part that is
// the whole numerator: a powered part naming a
// catalog unit uses that unit's pattern; other parts
// compose from the base unit's pattern, with the
// transformed name joined at the pattern's
// placeholder position.
func (f *Formatter) partPattern(p part, cat string) string {
	if p.power != 1 {
		if id, ok := partCatalogAny(p); ok {
			return f.catalogPattern(id, cat)
		}
	}
	pattern := f.catalogPattern(p.base, f.baseCategory(p, cat))
	if p.prefix == "" && p.power == 1 {
		return pattern
	}
	core, pos, joiner := extractCore(pattern)
	if pos == posMiddle {
		return replaceName(pattern, f.transformName(extractName(pattern), p, cat))
	}
	return joinPattern(pos, joiner, f.transformName(core, p, cat))
}

// assembleName builds the compound unit name for the
// parts at the compound category, each part
// inflected at its derived category, joined by the
// times pattern. A powered part uses its catalog
// name only when it is the whole side; inside a
// times compound it composes, as ICU composes it.
func (f *Formatter) assembleName(parts []part, compoundCat string) string {
	cats := f.partCategories(parts, compoundCat)
	catalogOK := len(parts) == 1
	name := f.partName(effectivePart(parts[0], !catalogOK), cats[0], catalogOK)
	for i := 1; i < len(parts); i++ {
		next := f.partName(effectivePart(parts[i], true), cats[i], catalogOK)
		if f.compound.Times != "" {
			name = applyPerPattern(f.compound.Times, name, next)
		} else {
			name = name + " " + next
		}
	}
	return name
}

// partName returns the unit name of one part at the
// part's compound category: the catalog name when a
// powered part names a catalog unit and catalogOK
// holds, otherwise the composed name.
func (f *Formatter) partName(p part, cat string, catalogOK bool) string {
	if catalogOK && p.power != 1 {
		if id, ok := partCatalogAny(p); ok {
			core, _, _ := extractCore(f.patternFor(id, cat))
			return core
		}
	}
	core, pos, _ := extractCore(f.catalogPattern(p.base, f.baseCategory(p, cat)))
	if pos == posMiddle {
		core = extractName(f.catalogPattern(p.base, f.baseCategory(p, cat)))
	}
	return f.transformName(core, p, cat)
}

// baseCategory derives the base unit's plural
// category from the part's compound category through
// the power and prefix derivation rules (the base
// unit is component 1 of both structures).
func (f *Formatter) baseCategory(p part, cat string) string {
	bc := cat
	if p.power != 1 {
		bc = deriveCategory(f.data.Derivations.PowerPlural1, bc)
	}
	if p.prefix != "" {
		bc = deriveCategory(f.data.Derivations.PrefixPlural1, bc)
	}
	return bc
}

// transformName applies the prefix and power
// patterns to a unit name. At Long width the name is
// lowercased before each application, as ICU does.
// The power pattern is selected by the part's
// category and the base unit's gender.
func (f *Formatter) transformName(name string, p part, cat string) string {
	if p.prefix != "" {
		if pat, ok := f.compound.Prefixes[p.prefix]; ok && pat != "" {
			name = substituteNumber(pat, f.lowerName(name))
		}
	}
	if p.power != 1 {
		m := f.compound.Power2
		if p.power == 3 {
			m = f.compound.Power3
		}
		gender := f.data.Widths[f.width][p.base].Gender
		if pat := powerPattern(m, cat, gender); pat != "" {
			name = substituteNumber(pat, f.lowerName(name))
		}
	}
	return name
}

// lowerName lowercases a unit name at Long width;
// at other widths the name is unchanged.
func (f *Formatter) lowerName(name string) string {
	if f.width != Long {
		return name
	}
	switch f.loc.Language() {
	case "tr", "az":
		return strings.ToLowerSpecial(unicode.TurkishCase, name)
	}
	return strings.ToLower(name)
}

// powerPattern selects a power pattern by category
// and gender, falling back to the ungendered and
// other forms.
func powerPattern(m map[string]string, cat, gender string) string {
	keys := []string{cat, "other", ""}
	if gender != "" {
		keys = []string{
			cat + "\x00" + gender,
			cat,
			"other\x00" + gender,
			"other",
			"\x00" + gender,
			"",
		}
	}
	for _, key := range keys {
		if s, ok := m[key]; ok {
			return s
		}
	}
	return ""
}

// extractCore splits a unit pattern into its core
// unit name, placeholder position, and joiner
// character, mirroring ICU's extraction: a pattern
// starting with "{0}" has the placeholder at the
// beginning, a pattern ending with "{0}" at the end,
// and a space character adjacent to the placeholder
// is the joiner.
func extractCore(pattern string) (core string, pos int, joiner rune) {
	if strings.HasPrefix(pattern, "{0}") {
		rest := pattern[3:]
		if rest != "" {
			if r, size := utf8.DecodeRuneInString(rest); unicode.IsSpace(r) {
				return rest[size:], posBeginning, r
			}
		}
		return rest, posBeginning, 0
	}
	if strings.HasSuffix(pattern, "{0}") {
		rest := pattern[:len(pattern)-3]
		if rest != "" {
			if r, size := utf8.DecodeLastRuneInString(rest); unicode.IsSpace(r) {
				return rest[:len(rest)-size], posEnd, r
			}
		}
		return rest, posEnd, 0
	}
	if strings.Contains(pattern, "{0}") {
		return pattern, posMiddle, 0
	}
	return pattern, posNone, 0
}

// denominatorName builds the denominator name: the
// parts assembled at the denominator category,
// prefixed by the constant denominator when present.
func (f *Formatter) denominatorName(u Unit, cat string) string {
	name := f.assembleName(u.den, cat)
	if u.constDen > 0 {
		name = f.num.formatConstant(u.constDen) + " " + name
	}
	return name
}

// extractName extracts the unit name from a unit
// pattern: the pattern text around the placeholder.
// A pattern without a placeholder is its own name.
func extractName(pattern string) string {
	i := strings.Index(pattern, "{0}")
	if i < 0 {
		return strings.TrimSpace(pattern)
	}
	pre := strings.TrimSpace(pattern[:i])
	suf := strings.TrimSpace(pattern[i+3:])
	switch {
	case pre != "" && suf != "":
		return pre + " " + suf
	case suf != "":
		return suf
	default:
		return pre
	}
}

// replaceName substitutes a new unit name into a
// unit pattern, preserving the placeholder position
// and spacing. A placeholder-less pattern carries no
// number; the result is the name alone.
func replaceName(pattern, name string) string {
	i := strings.Index(pattern, "{0}")
	if i < 0 {
		return name
	}
	pre, suf := pattern[:i], pattern[i+3:]
	if trimmed := strings.TrimSpace(suf); trimmed != "" {
		return pre + "{0}" + strings.Replace(suf, trimmed, name, 1)
	}
	if trimmed := strings.TrimSpace(pre); trimmed != "" {
		return strings.Replace(pre, trimmed, name, 1) + "{0}"
	}
	return pattern + name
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
