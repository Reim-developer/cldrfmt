package duration

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

// Errors returned by this package.
var (
	// ErrInvalidLocale reports a zero or unresolved
	// locale value.
	ErrInvalidLocale = errors.New("duration: invalid locale")
	// ErrInvalidStyle reports a style outside Long,
	// Short, and Narrow.
	ErrInvalidStyle = errors.New("duration: invalid style")
	// ErrInvalidFields reports duration fields that
	// cannot be formatted: mixed signs, non-finite
	// seconds, or year, month, or week fields in
	// digital formatting.
	ErrInvalidFields = errors.New("duration: invalid fields")
)

// Style selects the unit width of unit-based
// durations.
type Style int

// Unit-based duration styles, widest first.
const (
	Long Style = iota
	Short
	Narrow
)

var styleNames = [...]string{"long", "short", "narrow"}

// String returns the style name, for example "short".
func (s Style) String() string {
	if !s.valid() {
		return "long"
	}
	return styleNames[s]
}

func (s Style) valid() bool { return s >= Long && s <= Narrow }

func (s Style) unitWidth() unit.Width {
	switch s {
	case Short:
		return unit.Short
	case Narrow:
		return unit.Narrow
	}
	return unit.Long
}

// Fields is a duration given as calendar and clock
// fields. Fields must not mix signs: every nonzero
// field has the same sign. Seconds may carry a
// fractional part. Field values are not normalized:
// Minutes 90 formats as "90 minutes".
type Fields struct {
	Years   int64
	Months  int64
	Weeks   int64
	Days    int64
	Hours   int64
	Minutes int64
	Seconds float64
}

// Formatter formats durations for one locale. A
// Formatter is safe for concurrent use.
type Formatter struct {
	loc      locale.Locale
	units    [3]*unit.Formatter
	digits   []rune
	decimal  string
	minus    string
	patterns map[string]string
}

// New returns a Formatter for the locale.
func New(loc locale.Locale) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	data := cldrdata.Units[loc.Tag()]
	if data == nil {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocale, loc.Tag())
	}
	f := &Formatter{loc: loc, patterns: data.DurationPatterns}
	f.digits = []rune(loc.Data().Digits)
	if len(f.digits) != 10 {
		f.digits = []rune("0123456789")
	}
	nd := cldrdata.Numbers[loc.Tag()]
	f.decimal = nd.Symbols.Decimal
	f.minus = nd.Symbols.Minus
	for i, w := range []unit.Width{unit.Long, unit.Short, unit.Narrow} {
		uf, err := unit.New(loc, w)
		if err != nil {
			return nil, err
		}
		f.units[i] = uf
	}
	return f, nil
}

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }

// Format formats d as a unit-based duration at the
// style: Format(90*time.Minute, Long) is "1 hour, 30
// minutes" in English. The duration decomposes into
// days, hours, minutes, and seconds; a nonzero
// sub-second remainder renders as fractional seconds,
// and a duration below one second renders in
// milliseconds, microseconds, or nanoseconds. Zero
// formats as "0 seconds". A negative duration carries
// its sign on the first component.
func (f *Formatter) Format(d time.Duration, style Style) (string, error) {
	b, err := f.AppendFormat(nil, d, style)
	return string(b), err
}

// AppendFormat appends Format(d, style) to dst.
func (f *Formatter) AppendFormat(dst []byte, d time.Duration, style Style) ([]byte, error) {
	if !style.valid() {
		return dst, fmt.Errorf("%w: %d", ErrInvalidStyle, int(style))
	}
	return f.units[style].AppendFormatMeasures(dst, decompose(d)...), nil
}

// FormatFields formats the fields as a unit-based
// duration at the style. Zero fields are omitted; all
// zero fields format as "0 seconds". The sign of a
// negative duration applies to the first component.
func (f *Formatter) FormatFields(fields Fields, style Style) (string, error) {
	b, err := f.AppendFormatFields(nil, fields, style)
	return string(b), err
}

// AppendFormatFields appends FormatFields to dst.
func (f *Formatter) AppendFormatFields(dst []byte, fields Fields, style Style) ([]byte, error) {
	if !style.valid() {
		return dst, fmt.Errorf("%w: %d", ErrInvalidStyle, int(style))
	}
	measures, err := fieldsMeasures(fields)
	if err != nil {
		return dst, err
	}
	return f.units[style].AppendFormatMeasures(dst, measures...), nil
}

// decompose splits a duration into day, hour, minute,
// and second measures (or a single sub-second
// measure), with the sign on the first measure.
func decompose(d time.Duration) []unit.Measure {
	neg := d < 0
	a := d
	if neg {
		a = -a
	}
	var measures []unit.Measure
	if a > 0 && a < time.Second {
		switch {
		case a%time.Millisecond == 0:
			measures = []unit.Measure{{Value: float64(a / time.Millisecond), Unit: unit.Millisecond}}
		case a%time.Microsecond == 0:
			measures = []unit.Measure{{Value: float64(a / time.Microsecond), Unit: unit.Microsecond}}
		default:
			measures = []unit.Measure{{Value: float64(a), Unit: unit.Nanosecond}}
		}
	} else {
		days := int64(a / (24 * time.Hour))
		a -= time.Duration(days) * 24 * time.Hour
		hours := int64(a / time.Hour)
		a -= time.Duration(hours) * time.Hour
		minutes := int64(a / time.Minute)
		a -= time.Duration(minutes) * time.Minute
		seconds := float64(a) / float64(time.Second)
		if days > 0 {
			measures = append(measures, unit.Measure{Value: float64(days), Unit: unit.Day})
		}
		if hours > 0 {
			measures = append(measures, unit.Measure{Value: float64(hours), Unit: unit.Hour})
		}
		if minutes > 0 {
			measures = append(measures, unit.Measure{Value: float64(minutes), Unit: unit.Minute})
		}
		if seconds > 0 || len(measures) == 0 {
			measures = append(measures, unit.Measure{Value: seconds, Unit: unit.Second})
		}
	}
	if neg && len(measures) > 0 {
		measures[0].Value = -measures[0].Value
	}
	return measures
}

// fieldsMeasures validates the fields and converts
// them to measures, with the sign on the first
// measure.
func fieldsMeasures(f Fields) ([]unit.Measure, error) {
	if math.IsNaN(f.Seconds) || math.IsInf(f.Seconds, 0) {
		return nil, fmt.Errorf("%w: seconds is not finite", ErrInvalidFields)
	}
	sign := 0
	check := func(v int64) error {
		s := 0
		if v > 0 {
			s = 1
		} else if v < 0 {
			s = -1
		}
		if s != 0 {
			if sign != 0 && sign != s {
				return fmt.Errorf("%w: mixed signs", ErrInvalidFields)
			}
			sign = s
		}
		return nil
	}
	for _, v := range []int64{f.Years, f.Months, f.Weeks, f.Days, f.Hours, f.Minutes} {
		if err := check(v); err != nil {
			return nil, err
		}
	}
	if f.Seconds != 0 {
		s := 1
		if f.Seconds < 0 {
			s = -1
		}
		if sign != 0 && sign != s {
			return nil, fmt.Errorf("%w: mixed signs", ErrInvalidFields)
		}
		sign = s
	}
	abs := func(v int64) float64 {
		if v < 0 {
			return float64(-v)
		}
		return float64(v)
	}
	var measures []unit.Measure
	add := func(v int64, u unit.Unit) {
		if v != 0 {
			measures = append(measures, unit.Measure{Value: abs(v), Unit: u})
		}
	}
	add(f.Years, unit.Year)
	add(f.Months, unit.Month)
	add(f.Weeks, unit.Week)
	add(f.Days, unit.Day)
	add(f.Hours, unit.Hour)
	add(f.Minutes, unit.Minute)
	if f.Seconds != 0 || len(measures) == 0 {
		measures = append(measures, unit.Measure{Value: math.Abs(f.Seconds), Unit: unit.Second})
	}
	if sign < 0 && len(measures) > 0 {
		measures[0].Value = -measures[0].Value
	}
	return measures, nil
}

// FormatDigital formats d in digital form from the
// CLDR durationUnit patterns: total hours with the
// "hms" pattern ("2:30:15" in English), or total
// minutes with the "ms" pattern below one hour
// ("1:30"). Fractional seconds are appended with the
// locale decimal separator when the duration has a
// sub-second part, with trailing zeros trimmed. A
// negative duration carries the locale minus sign.
func (f *Formatter) FormatDigital(d time.Duration) string {
	return string(f.AppendFormatDigital(nil, d))
}

// AppendFormatDigital appends FormatDigital(d) to
// dst.
func (f *Formatter) AppendFormatDigital(dst []byte, d time.Duration) []byte {
	neg := d < 0
	a := d
	if neg {
		a = -a
	}
	totalSeconds := int64(a / time.Second)
	fracNanos := int64(a % time.Second)
	return f.appendDigital(dst, neg, totalSeconds, fracDigits(fracNanos))
}

// FormatDigitalFields formats the fields in digital
// form. Days fold into total hours; Years, Months,
// and Weeks fields return ErrInvalidFields, as they
// have no fixed length in hours. The fractional part
// of Seconds renders as fractional seconds.
func (f *Formatter) FormatDigitalFields(fields Fields) (string, error) {
	b, err := f.AppendFormatDigitalFields(nil, fields)
	return string(b), err
}

// AppendFormatDigitalFields appends
// FormatDigitalFields to dst.
func (f *Formatter) AppendFormatDigitalFields(dst []byte, fields Fields) ([]byte, error) {
	if fields.Years != 0 || fields.Months != 0 || fields.Weeks != 0 {
		return dst, fmt.Errorf("%w: year, month, and week fields have no digital form", ErrInvalidFields)
	}
	if math.IsNaN(fields.Seconds) || math.IsInf(fields.Seconds, 0) {
		return dst, fmt.Errorf("%w: seconds is not finite", ErrInvalidFields)
	}
	if _, err := fieldsMeasures(fields); err != nil {
		return dst, err
	}
	neg := fields.Days < 0 || fields.Hours < 0 || fields.Minutes < 0 || fields.Seconds < 0
	abs := func(v int64) int64 {
		if v < 0 {
			return -v
		}
		return v
	}
	totalSeconds := abs(fields.Days)*86400 + abs(fields.Hours)*3600 + abs(fields.Minutes)*60 + int64(math.Abs(fields.Seconds))
	frac := math.Abs(fields.Seconds) - math.Floor(math.Abs(fields.Seconds))
	return f.appendDigital(dst, neg, totalSeconds, fracFloatDigits(frac)), nil
}

// fracDigits renders a nanosecond fraction as decimal
// digits with trailing zeros trimmed.
func fracDigits(nanos int64) string {
	if nanos == 0 {
		return ""
	}
	s := fmt.Sprintf("%09d", nanos)
	return strings.TrimRight(s, "0")
}

// fracFloatDigits renders a fractional second in
// (0, 1) as decimal digits from its shortest
// representation, at most nine digits.
func fracFloatDigits(frac float64) string {
	if frac == 0 {
		return ""
	}
	s := strconv.FormatFloat(frac, 'f', -1, 64)
	s = strings.TrimPrefix(s, "0.")
	if len(s) > 9 {
		s = s[:9]
	}
	return strings.TrimRight(s, "0")
}

// appendDigital renders the digital form: the "hms"
// pattern with total hours, or the "ms" pattern with
// total minutes below one hour.
func (f *Formatter) appendDigital(dst []byte, neg bool, totalSeconds int64, frac string) []byte {
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60
	var pattern string
	if hours > 0 {
		pattern = f.patterns["hms"]
	} else {
		pattern = f.patterns["ms"]
		minutes = totalSeconds / 60
	}
	if pattern == "" {
		pattern = "h:mm:ss"
		if hours == 0 {
			pattern = "m:ss"
		}
	}
	var b strings.Builder
	if neg {
		b.WriteString(f.minus)
	}
	rest := pattern
	for len(rest) > 0 {
		c := rest[0]
		if c != 'h' && c != 'm' && c != 's' {
			b.WriteByte(c)
			rest = rest[1:]
			continue
		}
		n := 0
		for n < len(rest) && rest[n] == c {
			n++
		}
		var v int64
		switch c {
		case 'h':
			v = hours
		case 'm':
			v = minutes
		case 's':
			v = seconds
		}
		b.WriteString(f.padNumber(v, n))
		if c == 's' && frac != "" {
			b.WriteString(f.decimal)
			b.WriteString(f.localize(frac))
		}
		rest = rest[n:]
	}
	return append(dst, b.String()...)
}

// padNumber renders v with locale digits, zero-padded
// to at least width digits.
func (f *Formatter) padNumber(v int64, width int) string {
	s := strconv.FormatInt(v, 10)
	for len(s) < width {
		s = "0" + s
	}
	return f.localize(s)
}

func (f *Formatter) localize(s string) string {
	if len(f.digits) != 10 || f.digits[0] == '0' {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteRune(f.digits[s[i]-'0'])
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// formatters caches one Formatter per locale for the
// package-level functions.
var formatters = func() map[string]*Formatter {
	m := map[string]*Formatter{}
	for _, tag := range locale.Supported() {
		f, err := New(locale.MustParse(tag))
		if err != nil {
			panic(fmt.Sprintf("duration: %s: %v", tag, err))
		}
		m[tag] = f
	}
	return m
}()

func formatterFor(loc locale.Locale) (*Formatter, error) {
	if !loc.Valid() {
		return nil, ErrInvalidLocale
	}
	return formatters[loc.Tag()], nil
}

// Format formats d as a unit-based duration for the
// locale and style. See Formatter.Format.
func Format(loc locale.Locale, d time.Duration, style Style) (string, error) {
	f, err := formatterFor(loc)
	if err != nil {
		return "", err
	}
	return f.Format(d, style)
}

// FormatFields formats the fields as a unit-based
// duration for the locale and style. See
// Formatter.FormatFields.
func FormatFields(loc locale.Locale, fields Fields, style Style) (string, error) {
	f, err := formatterFor(loc)
	if err != nil {
		return "", err
	}
	return f.FormatFields(fields, style)
}

// FormatDigital formats d in digital form for the
// locale. See Formatter.FormatDigital.
func FormatDigital(loc locale.Locale, d time.Duration) (string, error) {
	f, err := formatterFor(loc)
	if err != nil {
		return "", err
	}
	return f.FormatDigital(d), nil
}
