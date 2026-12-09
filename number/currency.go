package number

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

// ErrInvalidCurrency reports a malformed currency code.
var ErrInvalidCurrency = errors.New("number: invalid currency code")

// CurrencyError describes a currency code failure.
type CurrencyError struct {
	Code   string
	Reason string
}

func (e *CurrencyError) Error() string {
	return fmt.Sprintf("number: invalid currency code %q: %s", e.Code, e.Reason)
}

// Is reports whether target is ErrInvalidCurrency.
func (e *CurrencyError) Is(target error) bool { return target == ErrInvalidCurrency }

type currency struct {
	code      string
	symbol    string
	narrow    string
	name      string
	plural    map[string]string
	fracDigit int
	increment *decimal
}

// normalizeCurrencyCode validates and upper-cases an
// ISO 4217 code. An empty code selects the locale
// default.
func normalizeCurrencyCode(code string, data *cldrdata.NumberData) (string, error) {
	if code == "" {
		return data.DefaultCurrency, nil
	}
	if len(code) != 3 {
		return "", &CurrencyError{code, "code must be three ASCII letters"}
	}
	b := []byte(code)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z':
			b[i] = c - 'a' + 'A'
		case c >= 'A' && c <= 'Z':
		default:
			return "", &CurrencyError{code, "code must be three ASCII letters"}
		}
	}
	return string(b), nil
}

func resolveCurrency(loc locale.Locale, data *cldrdata.NumberData, code string) (*currency, error) {
	code, err := normalizeCurrencyCode(code, data)
	if err != nil {
		return nil, err
	}
	cur := &currency{code: code, symbol: code, name: code, fracDigit: 2}
	if info, ok := data.Currencies[code]; ok {
		cur.symbol = info.Symbol
		if cur.symbol == "" {
			cur.symbol = code
		}
		cur.narrow = info.Narrow
		cur.name = info.Name
		cur.plural = info.Plural
	}
	if fr, ok := cldrdata.CurrencyFractions[code]; ok {
		cur.fracDigit = fr.Digits
		if fr.Rounding != "" && fr.Rounding != "0" {
			inc, err := parseDecimal(fr.Rounding)
			if err == nil && !inc.isZero() {
				cur.increment = &inc
			}
		}
	}
	return cur, nil
}

// text returns the currency text for a ¤ count: 1
// symbol, 2 ISO code, 3 plural name selected on
// selection (the plain rendered value), 5 narrow
// symbol. Counts 4 and 6 or more render the
// replacement character U+FFFD, matching ICU.
func (c *currency) text(loc locale.Locale, count int, selection string) string {
	switch count {
	case 2:
		return c.code
	case 3:
		cat := plural.Other
		if selection != "" {
			if got, err := plural.Select(loc, plural.Cardinal, selection); err == nil {
				cat = got
			}
		}
		if c.plural != nil {
			if name, ok := c.plural[cat.String()]; ok && name != "" {
				return name
			}
			if name, ok := c.plural["other"]; ok && name != "" {
				return name
			}
		}
		if c.name != "" {
			return c.name
		}
		return c.code
	case 5:
		if c.narrow != "" {
			return c.narrow
		}
		return c.symbol
	case 1:
		return c.symbol
	default:
		return "\uFFFD"
	}
}

// spacingInsert returns the string to insert between a
// currency text and the number when the CLDR currency
// spacing rules match. before selects the
// beforeCurrency rules (currency in the prefix).
func spacingInsert(data *cldrdata.NumberData, before bool, currencyText, numberText string) string {
	sp := data.CurrencySpacing
	var currencyMatch, surroundingMatch, insert string
	var currencyRune, numberRune rune
	if before {
		currencyMatch, surroundingMatch, insert = sp.BeforeCurrencyMatch, sp.BeforeSurroundingMatch, sp.BeforeInsert
		currencyRune = lastRune(currencyText)
		numberRune = firstRune(numberText)
	} else {
		currencyMatch, surroundingMatch, insert = sp.AfterCurrencyMatch, sp.AfterSurroundingMatch, sp.AfterInsert
		currencyRune = firstRune(currencyText)
		numberRune = lastRune(numberText)
	}
	if insert == "" || currencyRune == 0 || numberRune == 0 {
		return ""
	}
	if unicodeSetMatch(currencyMatch, currencyRune) && unicodeSetMatch(surroundingMatch, numberRune) {
		return insert
	}
	return ""
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

var unicodeCategories = map[string]*unicode.RangeTable{
	"S": unicode.S, "Z": unicode.Z, "L": unicode.L, "N": unicode.N,
	"Nd": unicode.Nd, "digit": unicode.Nd,
	"Sc": unicode.Sc, "Zs": unicode.Zs,
}

// unicodeSetMatch evaluates the UnicodeSet patterns
// that occur in CLDR currency spacing data: bracketed
// terms "[:name:]" and "[:^name:]" combined with '&'
// (intersection) or juxtaposition (union).
func unicodeSetMatch(pattern string, r rune) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	if strings.HasPrefix(pattern, "[") && strings.HasSuffix(pattern, "]") {
		pattern = pattern[1 : len(pattern)-1]
	}
	if strings.Contains(pattern, "&") {
		for _, term := range strings.Split(pattern, "&") {
			if !unicodeSetTerm(term, r) {
				return false
			}
		}
		return true
	}
	return unicodeSetTerm(pattern, r)
}

func unicodeSetTerm(term string, r rune) bool {
	term = strings.TrimSpace(term)
	term = strings.TrimPrefix(term, "[")
	term = strings.TrimSuffix(term, "]")
	if !strings.HasPrefix(term, ":") || !strings.HasSuffix(term, ":") {
		return false
	}
	name := term[1 : len(term)-1]
	negate := strings.HasPrefix(name, "^")
	name = strings.TrimPrefix(name, "^")
	table, ok := unicodeCategories[name]
	if !ok {
		return false
	}
	match := unicode.Is(table, r)
	if negate {
		return !match
	}
	return match
}
