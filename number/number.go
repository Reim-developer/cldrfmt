package number

import (
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// ErrInvalidDecimal reports a malformed decimal input.
var ErrInvalidDecimal = errors.New("number: invalid decimal")

// DecimalError describes a decimal input failure.
type DecimalError struct {
	Input  string
	Reason string
}

func (e *DecimalError) Error() string {
	return fmt.Sprintf("number: invalid decimal %q: %s", e.Input, e.Reason)
}

// Is reports whether target is ErrInvalidDecimal.
func (e *DecimalError) Is(target error) bool { return target == ErrInvalidDecimal }

// ErrInvalidLocale reports a zero locale.Locale.
var ErrInvalidLocale = errors.New("number: invalid locale")

// CompactStyle selects short or long compact patterns.
type CompactStyle int

// Compact styles.
const (
	CompactShort CompactStyle = iota
	CompactLong
)

func (s CompactStyle) valid() bool { return s == CompactShort || s == CompactLong }

type options struct {
	currency    string
	hasCurrency bool
	rounding    RoundingMode
}

// Option configures a Formatter at construction time.
type Option func(*options) error

// WithCurrency sets the currency used by ¤ pattern
// elements and by currency fraction-digit override.
// The code is an ISO 4217 code, case-insensitive; an
// empty code selects the locale default currency.
func WithCurrency(code string) Option {
	return func(o *options) error {
		o.currency = code
		o.hasCurrency = true
		return nil
	}
}

// WithRoundingMode sets the rounding mode. The default
// is HalfEven, as in ICU.
func WithRoundingMode(mode RoundingMode) Option {
	return func(o *options) error {
		if !mode.valid() {
			return fmt.Errorf("number: invalid rounding mode %d", int(mode))
		}
		o.rounding = mode
		return nil
	}
}

type formatterKind int

const (
	kindPattern formatterKind = iota
	kindCompact
)

// Formatter formats numbers for one locale. A Formatter
// is immutable and safe for concurrent use.
type Formatter struct {
	loc      locale.Locale
	data     *cldrdata.NumberData
	pattern  string
	kind     formatterKind
	compiled *compiledPattern
	currency *currency
	rounding RoundingMode

	compactStyle    CompactStyle
	compactCurrency bool
	compactPrefix   []affix
	compactSuffix   []affix

	digits     []rune
	decimalSep string
	groupSep   string

	compactPrimary   int
	compactSecondary int

	parser        *numberParser
	compactParser *compactParser
}

// Locale returns the Formatter's locale.
func (f *Formatter) Locale() locale.Locale { return f.loc }

// Pattern returns the LDML pattern the Formatter was
// compiled from, or "" for compact formatters.
func (f *Formatter) Pattern() string { return f.pattern }

func newFormatter(loc locale.Locale, opts []Option) (*Formatter, *options, error) {
	if !loc.Valid() {
		return nil, nil, ErrInvalidLocale
	}
	data := cldrdata.Numbers[loc.Tag()]
	if data == nil {
		return nil, nil, ErrInvalidLocale
	}
	o := &options{rounding: HalfEven}
	for _, opt := range opts {
		if err := opt(o); err != nil {
			return nil, nil, err
		}
	}
	f := &Formatter{loc: loc, data: data, rounding: o.rounding}
	f.digits = []rune(loc.Data().Digits)
	if len(f.digits) != 10 {
		f.digits = []rune("0123456789")
	}
	f.decimalSep = data.Symbols.Decimal
	f.groupSep = data.Symbols.Group
	f.compactPrimary, f.compactSecondary = 3, 3
	if cp, err := compilePattern(data.DecimalPattern); err == nil && cp.grouping {
		f.compactPrimary, f.compactSecondary = cp.primary, cp.secondary
	}
	return f, o, nil
}

// Compile compiles an LDML number pattern (UTS #35,
// Part 3) for the locale. Patterns with a ¤ element in
// the positive subpattern use currency fraction digits;
// the currency is the locale default unless WithCurrency
// selects another. Malformed patterns return a
// *PatternError.
func Compile(loc locale.Locale, pattern string, opts ...Option) (*Formatter, error) {
	f, o, err := newFormatter(loc, opts)
	if err != nil {
		return nil, err
	}
	cp, err := compilePattern(pattern)
	if err != nil {
		return nil, err
	}
	f.pattern = pattern
	f.compiled = cp
	if cp.currencyOverride || o.hasCurrency {
		cur, err := resolveCurrency(loc, f.data, o.currency)
		if err != nil {
			return nil, err
		}
		f.currency = cur
		if cp.currencyOverride || o.hasCurrency {
			f.applyCurrencySeparators()
		}
	}
	f.parser = buildNumberParser(f)
	return f, nil
}

func (f *Formatter) applyCurrencySeparators() {
	if f.data.Symbols.CurrencyDec != "" {
		f.decimalSep = f.data.Symbols.CurrencyDec
	}
	if f.data.Symbols.CurrencyGroup != "" {
		f.groupSep = f.data.Symbols.CurrencyGroup
	}
}

func compileStandard(loc locale.Locale, pattern, currencyCode string, forceCurrency bool, opts []Option) (*Formatter, error) {
	if forceCurrency {
		opts = append([]Option{WithCurrency(currencyCode)}, opts...)
	}
	return Compile(loc, pattern, opts...)
}

// NewDecimal returns a formatter using the locale's
// standard decimal pattern.
func NewDecimal(loc locale.Locale, opts ...Option) (*Formatter, error) {
	f, _, err := newFormatter(loc, nil)
	if err != nil {
		return nil, err
	}
	return compileStandard(loc, f.data.DecimalPattern, "", false, opts)
}

// NewPercent returns a formatter using the locale's
// percent pattern. Values are multiplied by 100, as in
// ICU: Format(0.5) renders "50%".
func NewPercent(loc locale.Locale, opts ...Option) (*Formatter, error) {
	f, _, err := newFormatter(loc, nil)
	if err != nil {
		return nil, err
	}
	return compileStandard(loc, f.data.PercentPattern, "", false, opts)
}

// NewCurrency returns a formatter using the locale's
// standard currency pattern for the given ISO 4217
// code. An empty code selects the locale default
// currency. Fraction digits come from the currency
// (JPY 0, BHD 3, most others 2).
func NewCurrency(loc locale.Locale, code string, opts ...Option) (*Formatter, error) {
	f, _, err := newFormatter(loc, nil)
	if err != nil {
		return nil, err
	}
	return compileStandard(loc, f.data.CurrencyPattern, code, true, opts)
}

// NewAccounting returns a formatter using the locale's
// accounting currency pattern (parenthesized negatives
// in locales that define them).
func NewAccounting(loc locale.Locale, code string, opts ...Option) (*Formatter, error) {
	f, _, err := newFormatter(loc, nil)
	if err != nil {
		return nil, err
	}
	return compileStandard(loc, f.data.AccountingPattern, code, true, opts)
}

// NewScientific returns a formatter using the locale's
// scientific pattern.
func NewScientific(loc locale.Locale, opts ...Option) (*Formatter, error) {
	f, _, err := newFormatter(loc, nil)
	if err != nil {
		return nil, err
	}
	return compileStandard(loc, f.data.ScientificPattern, "", false, opts)
}

// NewCompact returns a compact decimal formatter
// ("1.2K", "1.2 thousand") in the given style.
func NewCompact(loc locale.Locale, style CompactStyle, opts ...Option) (*Formatter, error) {
	return newCompact(loc, style, "", false, opts)
}

// NewCompactCurrency returns a compact currency
// formatter ("$1.2K"). CLDR defines no long currency
// compact patterns, so CompactLong uses the short
// patterns, as ICU does.
func NewCompactCurrency(loc locale.Locale, style CompactStyle, code string, opts ...Option) (*Formatter, error) {
	return newCompact(loc, style, code, true, opts)
}

func newCompact(loc locale.Locale, style CompactStyle, code string, currencyCompact bool, opts []Option) (*Formatter, error) {
	if !style.valid() {
		return nil, fmt.Errorf("number: invalid compact style %d", int(style))
	}
	f, o, err := newFormatter(loc, opts)
	if err != nil {
		return nil, err
	}
	f.kind = kindCompact
	f.compactStyle = style
	f.compactCurrency = currencyCompact
	if currencyCompact {
		cur, err := resolveCurrency(loc, f.data, code)
		if err != nil {
			return nil, err
		}
		f.currency = cur
		f.applyCurrencySeparators()
		// Affixes come from the locale currency pattern's
		// positive subpattern.
		cp, err := compilePattern(f.data.CurrencyPattern)
		if err != nil {
			return nil, err
		}
		f.compactPrefix = cp.prefix
		f.compactSuffix = cp.suffix
	} else if o.hasCurrency {
		cur, err := resolveCurrency(loc, f.data, o.currency)
		if err != nil {
			return nil, err
		}
		f.currency = cur
	}
	f.compactParser = buildCompactParser(f)
	return f, nil
}

// Format formats a float64. The digits are those of
// Java Double.toString (Schubfach), matching ICU
// DecimalFormat exactly, including for subnormals.
// Negative zero keeps its sign; NaN and infinities
// render as the locale NaN and infinity symbols.
func (f *Formatter) Format(v float64) string {
	return string(f.AppendFormat(nil, v))
}

// AppendFormat appends Format(v) to dst.
func (f *Formatter) AppendFormat(dst []byte, v float64) []byte {
	switch {
	case math.IsNaN(v):
		return append(dst, f.formatSpecial(specialNaN)...)
	case math.IsInf(v, 1):
		return append(dst, f.formatSpecial(specialPosInf)...)
	case math.IsInf(v, -1):
		return append(dst, f.formatSpecial(specialNegInf)...)
	}
	return append(dst, f.formatDecimal(decimalFromFloat(v))...)
}

// FormatDecimal formats an exact decimal string with
// java.math.BigDecimal syntax: an optional sign, digits
// with an optional decimal point, and an optional
// exponent. Unlike Format, an exact zero input is
// positive, as in BigDecimal.
func (f *Formatter) FormatDecimal(s string) (string, error) {
	d, err := parseDecimal(s)
	if err != nil {
		return "", err
	}
	return f.formatDecimal(d), nil
}

// AppendFormatDecimal appends FormatDecimal(s) to dst.
func (f *Formatter) AppendFormatDecimal(dst []byte, s string) ([]byte, error) {
	out, err := f.FormatDecimal(s)
	if err != nil {
		return dst, err
	}
	return append(dst, out...), nil
}

// FormatInt formats an int64 exactly.
func (f *Formatter) FormatInt(v int64) string {
	return f.formatDecimal(decimalFromInt64(v))
}

// FormatBig formats a big.Float exactly: the value is
// converted through its exact rational form, so the
// result depends only on the Float's value, not on its
// precision setting. The cost is proportional to the
// number of decimal digits in the exact expansion,
// which for a Float with precision p can reach roughly
// p/3 digits; values beyond 2,000,000 decimal digits
// return an error. Infinities render as the locale
// infinity symbol.
func (f *Formatter) FormatBig(x *big.Float) (string, error) {
	if x == nil {
		return "", fmt.Errorf("number: nil *big.Float")
	}
	if x.IsInf() {
		if x.Sign() < 0 {
			return f.formatSpecial(specialNegInf), nil
		}
		return f.formatSpecial(specialPosInf), nil
	}
	r, _ := x.Rat(nil)
	d, err := decimalFromRat(r)
	if err != nil {
		return "", err
	}
	if x.Sign() == 0 && x.Signbit() {
		d.neg = true
	}
	return f.formatDecimal(d), nil
}

type specialKind int

const (
	specialNaN specialKind = iota
	specialPosInf
	specialNegInf
)
