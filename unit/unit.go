package unit

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
)

// ErrInvalidUnit reports a unit identifier that does
// not name a catalog unit or a compound unit in the
// supported grammar.
var ErrInvalidUnit = errors.New("unit: invalid unit")

// UnitError describes a unit identifier failure.
type UnitError struct {
	Identifier string
	Reason     string
}

func (e *UnitError) Error() string {
	return fmt.Sprintf("unit: invalid unit %q: %s", e.Identifier, e.Reason)
}

// Is reports whether target is ErrInvalidUnit.
func (e *UnitError) Is(target error) bool { return target == ErrInvalidUnit }

// part is one factor of a compound unit: a catalog
// unit with an optional SI or binary prefix and an
// optional power (2 or 3; 1 is the plain unit).
type part struct {
	base   string // CLDR unit identifier
	prefix string // compound prefix type ("10p3"), or ""
	power  int
}

// Unit is a unit of measure: a catalog unit or a
// compound unit composed from catalog units. Obtain
// units with ParseUnit or from the catalog variables
// (Meter, Hour, KilometerPerHour, ...). The zero Unit
// is invalid; formatting it renders the bare number.
type Unit struct {
	catalog  string // CLDR identifier, for catalog units
	num      []part // numerator parts, for compounds
	den      []part // denominator parts
	constDen int64  // constant denominator, 0 for none
}

// Valid reports whether the Unit came from ParseUnit
// or a catalog variable.
func (u Unit) Valid() bool { return u.catalog != "" || len(u.num) > 0 }

// Identifier returns the ICU-style unit identifier:
// the CLDR identifier without its category prefix for
// catalog units ("meter", "kilometer-per-hour"), and
// the composed identifier for compounds
// ("gram-per-second-squared").
func (u Unit) Identifier() string {
	if u.catalog != "" {
		return u.catalog[strings.Index(u.catalog, "-")+1:]
	}
	if len(u.num) == 0 {
		return ""
	}
	return compoundIdentifier(u.num, u.den, u.constDen)
}

// String returns the unit identifier.
func (u Unit) String() string { return u.Identifier() }

func compoundIdentifier(num, den []part, constDen int64) string {
	var nb []string
	for _, p := range num {
		nb = append(nb, partIdentifier(p, true))
	}
	id := strings.Join(nb, "-")
	if len(den) > 0 {
		var db []string
		for _, p := range den {
			db = append(db, partIdentifier(p, false))
		}
		d := strings.Join(db, "-")
		if constDen > 0 {
			d = strconv.FormatInt(constDen, 10) + "-" + d
		}
		id += "-per-" + d
	}
	return id
}

func partIdentifier(p part, numerator bool) string {
	sub := p.base[strings.Index(p.base, "-")+1:]
	name := prefixNames[p.prefix] + sub
	if numerator {
		switch p.power {
		case 2:
			return "square-" + name
		case 3:
			return "cubic-" + name
		}
		return name
	}
	switch p.power {
	case 2:
		return name + "-squared"
	case 3:
		return name + "-cubed"
	}
	return name
}

// compoundIdentifierDenPrefix is compoundIdentifier
// with denominator powers spelled as prefixes
// ("per-square-second"), the catalog spelling.
func compoundIdentifierDenPrefix(num, den []part, constDen int64) string {
	var nb []string
	for _, p := range num {
		nb = append(nb, partIdentifier(p, true))
	}
	id := strings.Join(nb, "-")
	if len(den) > 0 {
		var db []string
		for _, p := range den {
			db = append(db, partIdentifier(p, true))
		}
		d := strings.Join(db, "-")
		if constDen > 0 {
			d = strconv.FormatInt(constDen, 10) + "-" + d
		}
		id += "-per-" + d
	}
	return id
}

// prefixNames maps compound prefix types to the
// identifier prefix names.
var prefixNames = map[string]string{
	"10p-1": "deci", "10p-2": "centi", "10p-3": "milli",
	"10p-6": "micro", "10p-9": "nano", "10p-12": "pico",
	"10p-15": "femto", "10p-18": "atto", "10p-21": "zepto",
	"10p-24": "yocto", "10p-27": "ronto", "10p-30": "quecto",
	"10p1": "deka", "10p2": "hecto", "10p3": "kilo",
	"10p6": "mega", "10p9": "giga", "10p12": "tera",
	"10p15": "peta", "10p18": "exa", "10p21": "zetta",
	"10p24": "yotta", "10p27": "ronna", "10p30": "quetta",
	"1024p1": "kibi", "1024p2": "mebi", "1024p3": "gibi",
	"1024p4": "tebi", "1024p5": "pebi", "1024p6": "exbi",
	"1024p7": "zebi", "1024p8": "yobi",
}

// prefixTypes maps identifier prefix names to compound
// prefix types, longest first for matching.
var prefixTypes = func() []struct{ name, typ string } {
	var out []struct{ name, typ string }
	for typ, name := range prefixNames {
		out = append(out, struct{ name, typ string }{name, typ})
	}
	// Longest names first so "milli" wins over "m"
	// prefixes of other names.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if len(out[j].name) > len(out[i].name) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}()

// catalogSet holds the CLDR catalog identifiers.
var catalogSet = func() map[string]bool {
	m := map[string]bool{}
	for _, id := range cldrdata.UnitCatalog {
		m[id] = true
	}
	return m
}()

// simpleUnit reports whether a catalog unit can serve
// as a compound part: its subtype does not itself
// encode a per, power, or constant compound.
func simpleUnit(cldrID string) bool {
	sub := cldrID[strings.Index(cldrID, "-")+1:]
	if strings.Contains(sub, "-per-") {
		return false
	}
	if strings.HasPrefix(sub, "square-") || strings.HasPrefix(sub, "cubic-") {
		return false
	}
	if strings.HasSuffix(sub, "-squared") || strings.HasSuffix(sub, "-cubed") {
		return false
	}
	return true
}

// ParseUnit parses a unit identifier. It accepts CLDR
// identifiers ("length-meter"), ICU-style identifiers
// ("meter"), and compound identifiers composed with
// "-per-", "square-"/"cubic-" prefixes, "-squared"/
// "-cubed" suffixes, SI and binary prefixes
// ("kilosecond"), times compounds ("meter-second"),
// and constant denominators ("liter-per-100-kilometer").
// Identifiers are case-insensitive. A compound that
// names a catalog unit resolves to that unit.
func ParseUnit(identifier string) (Unit, error) {
	id := strings.ToLower(strings.TrimSpace(identifier))
	if id == "" {
		return Unit{}, &UnitError{Identifier: identifier, Reason: "empty identifier"}
	}
	if catalogSet[id] {
		return Unit{catalog: id}, nil
	}
	if cldrID, ok := cldrdata.UnitSubtypes[id]; ok {
		return Unit{catalog: cldrID}, nil
	}
	numStr, denStr, hasDen := strings.Cut(id, "-per-")
	if strings.Contains(denStr, "-per-") {
		return Unit{}, &UnitError{Identifier: identifier, Reason: "multiple -per- separators"}
	}
	num, err := parseParts(numStr)
	if err != nil {
		return Unit{}, &UnitError{Identifier: identifier, Reason: err.Error()}
	}
	var den []part
	var constDen int64
	if hasDen {
		constDen, den, err = parseDenominator(denStr)
		if err != nil {
			return Unit{}, &UnitError{Identifier: identifier, Reason: err.Error()}
		}
	}
	u := Unit{num: num, den: den, constDen: constDen}
	// A compound naming a catalog unit resolves to it,
	// so catalog patterns apply. The catalog spells
	// denominator powers both ways ("meter-per-second-
	// squared" in ICU identifiers, "meter-per-square-
	// second" in the catalog), so both candidate forms
	// are tried.
	for _, cand := range []string{
		u.Identifier(),
		compoundIdentifierDenPrefix(num, den, constDen),
	} {
		if cldrID, ok := cldrdata.UnitSubtypes[cand]; ok {
			return Unit{catalog: cldrID}, nil
		}
	}
	return u, nil
}

func parseDenominator(s string) (int64, []part, error) {
	var constDen int64
	if i := strings.IndexByte(s, '-'); i > 0 {
		if n, err := strconv.ParseInt(s[:i], 10, 64); err == nil {
			if n <= 0 {
				return 0, nil, fmt.Errorf("constant denominator must be positive")
			}
			constDen = n
			s = s[i+1:]
		}
	}
	parts, err := parseParts(s)
	return constDen, parts, err
}

// parseParts parses a hyphen-joined sequence of unit
// parts.
func parseParts(s string) ([]part, error) {
	if s == "" {
		return nil, fmt.Errorf("empty unit part")
	}
	var parts []part
	rest := s
	for rest != "" {
		p, n, err := parsePart(rest)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
		rest = rest[n:]
		if rest == "" {
			break
		}
		if !strings.HasPrefix(rest, "-") {
			return nil, fmt.Errorf("unexpected %q", rest)
		}
		rest = rest[1:]
		if rest == "" {
			return nil, fmt.Errorf("trailing separator")
		}
	}
	return parts, nil
}

// parsePart parses one unit part at the start of s and
// returns it with the number of bytes consumed.
func parsePart(s string) (part, int, error) {
	p := part{power: 1}
	rest := s
	consumed := 0
	switch {
	case strings.HasPrefix(rest, "square-"):
		p.power = 2
		rest = rest[len("square-"):]
		consumed += len("square-")
	case strings.HasPrefix(rest, "cubic-"):
		p.power = 3
		rest = rest[len("cubic-"):]
		consumed += len("cubic-")
	}
	base, prefix, n, ok := matchUnit(rest)
	if !ok {
		return p, 0, fmt.Errorf("unknown unit at %q", s)
	}
	p.base = base
	p.prefix = prefix
	rest = rest[n:]
	consumed += n
	switch {
	case strings.HasPrefix(rest, "-squared"):
		if p.power != 1 {
			return p, 0, fmt.Errorf("conflicting powers at %q", s)
		}
		p.power = 2
		consumed += len("-squared")
	case strings.HasPrefix(rest, "-cubed"):
		if p.power != 1 {
			return p, 0, fmt.Errorf("conflicting powers at %q", s)
		}
		p.power = 3
		consumed += len("-cubed")
	}
	return p, consumed, nil
}

// combinePrefix10 adds delta to a decimal prefix
// type ("10p3" with delta 3 is "10p6"); the empty
// prefix is 10p0, and a combined exponent of 0 is
// the empty prefix. Binary prefixes do not combine.
func combinePrefix10(prefix string, delta int) (string, bool) {
	exp := 0
	if prefix != "" {
		if !strings.HasPrefix(prefix, "10p") {
			return "", false
		}
		n, err := strconv.Atoi(prefix[len("10p"):])
		if err != nil {
			return "", false
		}
		exp = n
	}
	exp += delta
	if exp == 0 {
		return "", true
	}
	typ := "10p" + strconv.Itoa(exp)
	if _, ok := prefixNames[typ]; !ok {
		return "", false
	}
	return typ, true
}

// matchUnit matches a simple catalog unit at the start
// of s, with an optional attached prefix name. It
// returns the CLDR identifier, the prefix type, and
// the bytes consumed. The longest subtype match wins.
func matchUnit(s string) (string, string, int, bool) {
	best := ""
	bestPrefix := ""
	bestLen := 0
	consider := func(sub, prefix string, n int) {
		cldrID, ok := cldrdata.UnitSubtypes[sub]
		if !ok || !simpleUnit(cldrID) {
			return
		}
		if n > bestLen {
			best, bestPrefix, bestLen = cldrID, prefix, n
		}
	}
	// Direct subtype matches: the subtype must end at
	// a hyphen or at the end of the string.
	for sub := range cldrdata.UnitSubtypes {
		if s == sub || strings.HasPrefix(s, sub+"-") {
			consider(sub, "", len(sub))
		}
	}
	// Prefixed matches: a prefix name attached to a
	// subtype.
	for _, pf := range prefixTypes {
		if !strings.HasPrefix(s, pf.name) {
			continue
		}
		rest := s[len(pf.name):]
		for sub := range cldrdata.UnitSubtypes {
			if rest == sub || strings.HasPrefix(rest, sub+"-") {
				consider(sub, pf.typ, len(pf.name)+len(sub))
			}
		}
	}
	if best == "" {
		return "", "", 0, false
	}
	return best, bestPrefix, bestLen, true
}
