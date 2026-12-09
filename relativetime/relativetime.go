package relativetime

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// Errors returned by this package.
var (
	// ErrInvalidLocale reports a zero or unresolved
	// locale value.
	ErrInvalidLocale = errors.New("relativetime: invalid locale")
	// ErrInvalidStyle reports a style outside Long,
	// Short, and Narrow.
	ErrInvalidStyle = errors.New("relativetime: invalid style")
	// ErrInvalidUnit reports a unit outside Year
	// through Second.
	ErrInvalidUnit = errors.New("relativetime: invalid unit")
	// ErrInvalidDirection reports a direction that the
	// called form does not accept.
	ErrInvalidDirection = errors.New("relativetime: invalid direction")
	// ErrInvalidWeekday reports a weekday outside
	// Sunday through Saturday.
	ErrInvalidWeekday = errors.New("relativetime: invalid weekday")
)

// Style selects a CLDR relative time width.
type Style int

// CLDR relative time widths, widest first. The values
// index the generated data tables.
const (
	Long Style = iota
	Short
	Narrow
)

var styleNames = [...]string{"long", "short", "narrow"}

// String returns the CLDR width name, for example
// "narrow".
func (s Style) String() string {
	if !s.valid() {
		return "long"
	}
	return styleNames[s]
}

func (s Style) valid() bool { return s >= Long && s <= Narrow }

// Unit is a relative time unit.
type Unit int

// Relative time units, in CLDR data order.
const (
	Year Unit = iota
	Quarter
	Month
	Week
	Day
	Hour
	Minute
	Second
)

// String returns the CLDR unit name, for example "day".
func (u Unit) String() string {
	if !u.valid() {
		return "day"
	}
	return cldrdata.RelativeUnitNames[u]
}

func (u Unit) valid() bool { return u >= Year && u <= Second }

// Direction selects an absolute relative form, mirroring
// ICU RelativeDateTimeFormatter.Direction. Last2 and
// Next2 name the CLDR relative types -2 and 2, which
// CLDR carries only for the day unit in most locales.
type Direction int

// Absolute directions.
const (
	Last2 Direction = iota
	Last
	This
	Next
	Next2
	Plain
)

var directionNames = [...]string{
	"last-2", "last", "this", "next", "next-2", "plain",
}

// String returns the direction name, for example "next".
func (d Direction) String() string {
	if !d.valid() {
		return "plain"
	}
	return directionNames[d]
}

func (d Direction) valid() bool { return d >= Last2 && d <= Plain }

// relativeKey maps an absolute direction to its CLDR
// relative type. Plain has no relative type.
func (d Direction) relativeKey() (int, bool) {
	switch d {
	case Last2:
		return -2, true
	case Last:
		return -1, true
	case This:
		return 0, true
	case Next:
		return 1, true
	case Next2:
		return 2, true
	}
	return 0, false
}

// Weekday is a day of the week. The values match
// time.Weekday, Sunday first.
type Weekday int

// Days of the week.
const (
	Sunday Weekday = iota
	Monday
	Tuesday
	Wednesday
	Thursday
	Friday
	Saturday
)

var weekdayNames = [...]string{
	"Sunday", "Monday", "Tuesday", "Wednesday",
	"Thursday", "Friday", "Saturday",
}

// String returns the English weekday name, for example
// "Sunday".
func (w Weekday) String() string {
	if !w.valid() {
		return "Sunday"
	}
	return weekdayNames[w]
}

func (w Weekday) valid() bool { return w >= Sunday && w <= Saturday }

// Formatter formats relative time spans for one locale
// and style. A Formatter is safe for concurrent use.
type Formatter struct {
	loc   locale.Locale
	style Style
	units [8]cldrdata.RelativeUnit
	// Fallback unit data for narrower styles, in
	// fallback order (narrow falls back to short, then
	// long; short falls back to long).
	fallback        [][8]cldrdata.RelativeUnit
	weekdays        [7]cldrdata.RelativeUnit
	weekdayFallback [][7]cldrdata.RelativeUnit
	num             *numberFormat
}

// New returns a Formatter for the locale and style.
func New(loc locale.Locale, style Style) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	if !style.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidStyle, int(style))
	}
	rt, ok := cldrdata.RelativeTimes[loc.Tag()]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocale, loc.Tag())
	}
	f := &Formatter{loc: loc, style: style, units: rt[style]}
	for s := style - 1; s >= Long; s-- {
		f.fallback = append(f.fallback, rt[s])
	}
	if rw, ok := cldrdata.RelativeWeekdays[loc.Tag()]; ok {
		f.weekdays = rw[style]
		for s := style - 1; s >= Long; s-- {
			f.weekdayFallback = append(f.weekdayFallback, rw[s])
		}
	}
	f.num = newNumberFormat(loc)
	return f, nil
}

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }

// Style returns the Formatter's style.
func (f *Formatter) Style() Style { return f.style }

// Format formats quantity in the auto form: the signed
// quantity selects the direction (negative is past,
// positive and zero are future, negative zero is past),
// and when the quantity rounds to -2, -1, 0, 1, or 2 at
// two decimal places the CLDR relative form is used
// where one exists ("yesterday", "today", "tomorrow",
// "now"); otherwise a numeric pattern is used. This matches ICU
// RelativeDateTimeFormatter.format(double,
// RelativeDateTimeUnit), including its two-decimal
// rounding of the absolute-form test: 0.995 days formats
// as "tomorrow" and 0.005 days as "in 0.005 days".
//
// NaN formats with the future pattern and the locale's
// NaN symbol; infinities format with the infinity
// symbol. Neither is an error, matching ICU.
func (f *Formatter) Format(quantity float64, unit Unit) (string, error) {
	b, err := f.AppendFormat(nil, quantity, unit)
	return string(b), err
}

// AppendFormat appends the auto form to dst.
func (f *Formatter) AppendFormat(dst []byte, quantity float64, unit Unit) ([]byte, error) {
	if !unit.valid() {
		return dst, fmt.Errorf("%w: %d", ErrInvalidUnit, int(unit))
	}
	past := isPast(quantity)
	if key, ok := absoluteKey(quantity, past); ok {
		if s, ok := f.relativeForm(unit, key); ok {
			return append(dst, s...), nil
		}
	}
	return f.appendNumeric(dst, quantity, unit, past, false)
}

// FormatNumeric formats quantity always with a numeric
// pattern: the sign selects the direction as in Format,
// and the absolute value is substituted into the pattern.
// This matches ICU formatNumeric. A quantity of -0
// formats in the past ("0 days ago" in English).
func (f *Formatter) FormatNumeric(quantity float64, unit Unit) (string, error) {
	b, err := f.AppendFormatNumeric(nil, quantity, unit)
	return string(b), err
}

// AppendFormatNumeric appends the numeric form to dst.
func (f *Formatter) AppendFormatNumeric(dst []byte, quantity float64, unit Unit) ([]byte, error) {
	if !unit.valid() {
		return dst, fmt.Errorf("%w: %d", ErrInvalidUnit, int(unit))
	}
	return f.appendNumeric(dst, quantity, unit, isPast(quantity), false)
}

// FormatDirectional formats quantity with the pattern
// for dir, which must be Last or Next; any other
// direction returns ErrInvalidDirection, mirroring ICU's
// IllegalArgumentException. Unlike the numeric form, the
// quantity is substituted as given, including its sign:
// FormatDirectional(-1, Next, Day) is "in -1 day" in
// English. The plural category is selected from the
// absolute rounded quantity.
func (f *Formatter) FormatDirectional(quantity float64, dir Direction, unit Unit) (string, error) {
	b, err := f.AppendFormatDirectional(nil, quantity, dir, unit)
	return string(b), err
}

// AppendFormatDirectional appends the directional form
// to dst.
func (f *Formatter) AppendFormatDirectional(dst []byte, quantity float64, dir Direction, unit Unit) ([]byte, error) {
	if !unit.valid() {
		return dst, fmt.Errorf("%w: %d", ErrInvalidUnit, int(unit))
	}
	if dir != Last && dir != Next {
		return dst, fmt.Errorf("%w: %s", ErrInvalidDirection, dir)
	}
	return f.appendNumeric(dst, quantity, unit, dir == Last, true)
}

// FormatAbsolute returns the CLDR absolute form for the
// direction and unit: Last, This, and Next return the
// relative forms for -1, 0, and 1 ("yesterday", "today",
// "tomorrow"), Last2 and Next2 return the forms for -2
// and 2 where CLDR carries them (the day unit in most
// locales), and Plain returns the unit display name
// ("day"). The second result reports whether a form
// exists; Hour, Minute, and Second have no Last or Next
// forms. Second with This returns the "now" form. This
// mirrors ICU format(Direction, AbsoluteUnit), which
// returns null for absent forms; ICU exposes "now" as a
// separate absolute unit restricted to Plain, where this
// package maps it to Second with This.
func (f *Formatter) FormatAbsolute(dir Direction, unit Unit) (string, bool, error) {
	if !unit.valid() {
		return "", false, fmt.Errorf("%w: %d", ErrInvalidUnit, int(unit))
	}
	if !dir.valid() {
		return "", false, fmt.Errorf("%w: %d", ErrInvalidDirection, int(dir))
	}
	if dir == Plain {
		return f.displayName(unit), true, nil
	}
	key, _ := dir.relativeKey()
	s, ok := f.relativeForm(unit, key)
	return s, ok, nil
}

// UnitDisplayName returns the CLDR display name of the
// unit at the Formatter's style, for example "day" or
// "d".
func (f *Formatter) UnitDisplayName(unit Unit) (string, error) {
	if !unit.valid() {
		return "", fmt.Errorf("%w: %d", ErrInvalidUnit, int(unit))
	}
	return f.displayName(unit), nil
}

// FormatWeekday returns the CLDR absolute weekday form
// for the direction: Last, This, and Next return the
// relative forms for -1, 0, and 1 ("last Sunday",
// "this Sunday", "next Sunday"), and Plain returns the
// weekday name at the Formatter's style ("Sunday").
// Last2 and Next2 have no weekday forms and report
// false. The second result reports whether a form
// exists. This mirrors ICU
// format(Direction, AbsoluteUnit) for the weekday
// absolute units SUNDAY through SATURDAY. CLDR carries
// numeric weekday patterns ("in {0} Sundays"), but ICU
// exposes no numeric weekday unit, and neither does
// this package.
func (f *Formatter) FormatWeekday(dir Direction, wd Weekday) (string, bool, error) {
	if !wd.valid() {
		return "", false, fmt.Errorf("%w: %d", ErrInvalidWeekday, int(wd))
	}
	if !dir.valid() {
		return "", false, fmt.Errorf("%w: %d", ErrInvalidDirection, int(dir))
	}
	if dir == Plain {
		return f.weekdayName(wd), true, nil
	}
	key, _ := dir.relativeKey()
	s, ok := f.weekdayForm(wd, key)
	return s, ok, nil
}

// WeekdayDisplayName returns the weekday name at the
// Formatter's style, for example "Sunday" or "Su".
func (f *Formatter) WeekdayDisplayName(wd Weekday) (string, error) {
	if !wd.valid() {
		return "", fmt.Errorf("%w: %d", ErrInvalidWeekday, int(wd))
	}
	return f.weekdayName(wd), nil
}

// weekdayName returns the stand-alone weekday name at
// the Formatter's style width: wide for Long, short
// for Short, narrow for Narrow. The Short style uses
// the CLDR short day width (for example "Su"), not the
// abbreviated width ("Sun"), matching ICU plain
// weekday forms, which use stand-alone day names.
func (f *Formatter) weekdayName(wd Weekday) string {
	width := 0
	switch f.style {
	case Short:
		width = 2
	case Narrow:
		width = 3
	}
	return f.loc.Data().DaysStand[width][wd]
}

// weekdayForm returns the CLDR relative weekday form
// for the relative type, falling back through wider
// styles as CLDR width inheritance prescribes.
func (f *Formatter) weekdayForm(wd Weekday, key int) (string, bool) {
	if s, ok := f.weekdays[wd].Relative[key]; ok {
		return s, true
	}
	for _, fb := range f.weekdayFallback {
		if s, ok := fb[wd].Relative[key]; ok {
			return s, true
		}
	}
	return "", false
}

// isPast reports whether the numeric and auto forms
// treat quantity as past: strictly negative values and
// negative zero are past; NaN is future, matching ICU.
func isPast(q float64) bool {
	return q < 0 || (q == 0 && math.Signbit(q))
}

// absoluteKey returns the CLDR relative type the auto
// form substitutes for quantity, if any. ICU rounds the
// absolute quantity to two decimal places (Java
// Math.round semantics on quantity*100) and substitutes
// the relative form when the rounded magnitude is 0, 1,
// or 2. CLDR carries relative types -2 and 2 only for
// the day unit ("day after tomorrow" and its past
// counterpart) in most locales; where the generated
// data has no such form the numeric pattern is used.
func absoluteKey(q float64, past bool) (int, bool) {
	r := math.Floor(math.Abs(q)*100 + 0.5)
	switch r {
	case 0:
		return 0, true
	case 100:
		if past {
			return -1, true
		}
		return 1, true
	case 200:
		if past {
			return -2, true
		}
		return 2, true
	}
	return 0, false
}

// relativeForm returns the CLDR relative form for the
// unit and relative type, falling back through wider
// styles as CLDR width inheritance prescribes.
func (f *Formatter) relativeForm(unit Unit, key int) (string, bool) {
	if s, ok := f.units[unit].Relative[key]; ok {
		return s, true
	}
	for _, fb := range f.fallback {
		if s, ok := fb[unit].Relative[key]; ok {
			return s, true
		}
	}
	return "", false
}

func (f *Formatter) displayName(unit Unit) string {
	if s := f.units[unit].DisplayName; s != "" {
		return s
	}
	for _, fb := range f.fallback {
		if s := fb[unit].DisplayName; s != "" {
			return s
		}
	}
	return ""
}

// pattern returns the numeric pattern for the unit,
// direction, and plural category, with CLDR fallback to
// the "other" category and then to wider styles.
func (f *Formatter) pattern(unit Unit, past bool, cat string) string {
	patterns := func(u cldrdata.RelativeUnit) map[string]string {
		if past {
			return u.Past
		}
		return u.Future
	}
	if p, ok := patterns(f.units[unit])[cat]; ok {
		return p
	}
	if p, ok := patterns(f.units[unit])["other"]; ok {
		return p
	}
	for _, fb := range f.fallback {
		if p, ok := patterns(fb[unit])[cat]; ok {
			return p
		}
		if p, ok := patterns(fb[unit])["other"]; ok {
			return p
		}
	}
	return ""
}

// appendNumeric renders a numeric pattern. When signed
// is false the absolute quantity is substituted (NaN
// keeps its sign, as ICU's number format does); when
// signed is true the quantity is substituted as given.
func (f *Formatter) appendNumeric(dst []byte, q float64, unit Unit, past, signed bool) ([]byte, error) {
	rounded := f.num.round(math.Abs(q))
	cat := "other"
	if !math.IsNaN(q) && !math.IsInf(q, 0) {
		cat = selectCategory(f.loc, rounded)
	}
	pat := f.pattern(unit, past, cat)
	if pat == "" {
		return dst, fmt.Errorf("relativetime: no pattern for %s %s", f.loc.Tag(), unit)
	}
	var quantity string
	if signed {
		quantity = f.num.formatSigned(q, rounded)
	} else {
		quantity = f.num.formatAbs(q, rounded)
	}
	dst = appendPattern(dst, pat, quantity)
	return dst, nil
}

// appendPattern appends pattern with each "{0}"
// placeholder replaced by quantity. CLDR relative time
// patterns for the supported locales carry at most one
// placeholder and no quoting; Arabic one and two
// patterns carry none.
func appendPattern(dst []byte, pattern, quantity string) []byte {
	for {
		i := strings.Index(pattern, "{0}")
		if i < 0 {
			return append(dst, pattern...)
		}
		dst = append(dst, pattern[:i]...)
		dst = append(dst, quantity...)
		pattern = pattern[i+len("{0}"):]
	}
}

// formatters caches one Formatter per locale and style
// for the package-level functions.
var formatters = func() map[string][3]*Formatter {
	m := map[string][3]*Formatter{}
	for _, tag := range locale.Supported() {
		loc := locale.MustParse(tag)
		var styles [3]*Formatter
		for s := Long; s <= Narrow; s++ {
			f, err := New(loc, s)
			if err != nil {
				panic(fmt.Sprintf("relativetime: %s: %v", tag, err))
			}
			styles[s] = f
		}
		m[tag] = styles
	}
	return m
}()

func formatterFor(loc locale.Locale, style Style) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	if !style.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidStyle, int(style))
	}
	return formatters[loc.Tag()][style], nil
}

// Format formats quantity in the auto form for the
// locale and style. See Formatter.Format.
func Format(loc locale.Locale, style Style, quantity float64, unit Unit) (string, error) {
	f, err := formatterFor(loc, style)
	if err != nil {
		return "", err
	}
	return f.Format(quantity, unit)
}

// FormatNumeric formats quantity in the numeric form
// for the locale and style. See Formatter.FormatNumeric.
func FormatNumeric(loc locale.Locale, style Style, quantity float64, unit Unit) (string, error) {
	f, err := formatterFor(loc, style)
	if err != nil {
		return "", err
	}
	return f.FormatNumeric(quantity, unit)
}

// FormatDirectional formats quantity in the directional
// form for the locale and style. See
// Formatter.FormatDirectional.
func FormatDirectional(loc locale.Locale, style Style, quantity float64, dir Direction, unit Unit) (string, error) {
	f, err := formatterFor(loc, style)
	if err != nil {
		return "", err
	}
	return f.FormatDirectional(quantity, dir, unit)
}

// FormatAbsolute returns the absolute form for the
// locale and style. See Formatter.FormatAbsolute.
func FormatAbsolute(loc locale.Locale, style Style, dir Direction, unit Unit) (string, bool, error) {
	f, err := formatterFor(loc, style)
	if err != nil {
		return "", false, err
	}
	return f.FormatAbsolute(dir, unit)
}
