package datetime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// ErrInvalidSkeleton reports a malformed LDML skeleton.
var ErrInvalidSkeleton = errors.New("datetime: invalid skeleton")

// SkeletonError describes a skeleton validation failure.
type SkeletonError struct {
	Skeleton string
	Offset   int // byte offset of the failure within Skeleton
	Msg      string
}

func (e *SkeletonError) Error() string {
	return fmt.Sprintf("datetime: invalid skeleton %q at offset %d: %s", e.Skeleton, e.Offset, e.Msg)
}

// Is reports whether target is ErrInvalidSkeleton.
func (e *SkeletonError) Is(target error) bool { return target == ErrInvalidSkeleton }

// fieldType identifies a skeleton field family. Fields
// of one type conflict with each other in a skeleton.
type fieldType int

const (
	typeEra fieldType = iota
	typeYear
	typeQuarter
	typeMonth
	typeWeekOfYear
	typeWeekOfMonth
	typeDay
	typeDayOfYear
	typeDayOfWeekInMonth
	typeWeekday
	typeDayPeriod
	typeHour
	typeMinute
	typeSecond
	typeFractional
	typeZone
	typeCount
)

// fieldTypeOf maps an LDML field symbol to its type.
// j, J, and C map to typeHour and are resolved against
// the locale hour cycle during skeleton parsing.
var fieldTypeOf = func() [256]fieldType {
	var t [256]fieldType
	for i := range t {
		t[i] = typeCount
	}
	for _, c := range []byte("G") {
		t[c] = typeEra
	}
	for _, c := range []byte("yYuUr") {
		t[c] = typeYear
	}
	for _, c := range []byte("Qq") {
		t[c] = typeQuarter
	}
	for _, c := range []byte("ML") {
		t[c] = typeMonth
	}
	t['w'] = typeWeekOfYear
	t['W'] = typeWeekOfMonth
	for _, c := range []byte("dg") {
		t[c] = typeDay
	}
	t['D'] = typeDayOfYear
	t['F'] = typeDayOfWeekInMonth
	for _, c := range []byte("Eec") {
		t[c] = typeWeekday
	}
	for _, c := range []byte("abB") {
		t[c] = typeDayPeriod
	}
	for _, c := range []byte("hHKkjJC") {
		t[c] = typeHour
	}
	t['m'] = typeMinute
	for _, c := range []byte("sA") {
		t[c] = typeSecond
	}
	t['S'] = typeFractional
	for _, c := range []byte("zZOvVXx") {
		t[c] = typeZone
	}
	return t
}()

func isSkeletonField(c byte) bool { return fieldTypeOf[c] != typeCount }

type skelField struct {
	char byte
	len  int
}

// skeletonFields is a parsed skeleton: one field per
// type, plus hour-cycle resolution state.
type skeletonFields struct {
	fields     map[fieldType]skelField
	fromJ      bool // skeleton used J (hour without day period)
	preferred  byte // locale preferred hour symbol
	hourIs12   bool // resolved hour field is a 12-hour field
	original   string
	rawOffsets map[fieldType]int
}

// parseSkeletonFields parses a skeleton key into fields
// without validation, for candidate distance fields.
func parseSkeletonFields(key string) (map[fieldType]skelField, error) {
	fields := map[fieldType]skelField{}
	i := 0
	for i < len(key) {
		c := key[i]
		if !isASCIILetter(c) {
			i++
			continue
		}
		if !isSkeletonField(c) {
			return nil, fmt.Errorf("bad field %q", rune(c))
		}
		j := i
		for j < len(key) && key[j] == c {
			j++
		}
		fields[fieldTypeOf[c]] = skelField{char: c, len: j - i}
		i = j
	}
	return fields, nil
}

// parseSkeleton parses and validates a skeleton against
// the LDML field set. Quoted text and non-letter
// characters are ignored, mirroring ICU skeleton
// parsing. Conflicting fields (two fields of one type),
// unknown field letters, and day-period fields made
// conflicting by j/C hour-cycle expansion return a
// *SkeletonError.
func parseSkeleton(skeleton string, sd *cldrdata.SkeletonData) (*skeletonFields, error) {
	sf := &skeletonFields{
		fields:     map[fieldType]skelField{},
		original:   skeleton,
		rawOffsets: map[fieldType]int{},
	}
	if sd != nil && len(sd.PreferredHour) > 0 {
		sf.preferred = sd.PreferredHour[0]
	} else {
		sf.preferred = 'H'
	}
	type run struct {
		char   byte
		len    int
		offset int
	}
	var runs []run
	i := 0
	for i < len(skeleton) {
		c := skeleton[i]
		if c == '\'' {
			if i+1 < len(skeleton) && skeleton[i+1] == '\'' {
				i += 2
				continue
			}
			i++
			for i < len(skeleton) {
				if skeleton[i] == '\'' {
					if i+1 < len(skeleton) && skeleton[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if !isASCIILetter(c) {
			i++
			continue
		}
		if !isSkeletonField(c) {
			return nil, &SkeletonError{Skeleton: skeleton, Offset: i, Msg: fmt.Sprintf("illegal datetime field %q", rune(c))}
		}
		start := i
		for i < len(skeleton) && skeleton[i] == c {
			i++
		}
		runs = append(runs, run{char: c, len: i - start, offset: start})
	}
	var hourRun *run
	for idx := range runs {
		r := &runs[idx]
		typ := fieldTypeOf[r.char]
		if prev, ok := sf.fields[typ]; ok {
			return nil, &SkeletonError{Skeleton: skeleton, Offset: r.offset, Msg: fmt.Sprintf("conflicting fields %q, %q", rune(prev.char), rune(r.char))}
		}
		sf.fields[typ] = skelField{char: r.char, len: r.len}
		sf.rawOffsets[typ] = r.offset
		if typ == typeHour {
			hourRun = r
		}
	}
	// Resolve j, J, C against the locale hour cycle.
	if hourRun != nil {
		switch hourRun.char {
		case 'j', 'C':
			sf.fields[typeHour] = skelField{char: sf.preferred, len: hourRun.len}
			if sf.preferred == 'h' || sf.preferred == 'K' {
				if prev, ok := sf.fields[typeDayPeriod]; ok {
					return nil, &SkeletonError{Skeleton: skeleton, Offset: sf.rawOffsets[typeDayPeriod], Msg: fmt.Sprintf("conflicting fields %q, %q", rune('a'), rune(prev.char))}
				}
				sf.fields[typeDayPeriod] = skelField{char: 'a', len: 1}
			}
		case 'J':
			sf.fromJ = true
			sf.fields[typeHour] = skelField{char: sf.preferred, len: hourRun.len}
			delete(sf.fields, typeDayPeriod)
		}
	}
	if hf, ok := sf.fields[typeHour]; ok {
		sf.hourIs12 = hf.char == 'h' || hf.char == 'K'
		if !sf.hourIs12 {
			// A day-period field has no meaning with a
			// 24-hour field; ICU drops it.
			delete(sf.fields, typeDayPeriod)
		}
	}
	return sf, nil
}

// ppart is one part of a candidate pattern: a literal
// run or a field run.
type ppart struct {
	literal bool
	lit     string // unquoted literal text
	raw     string // literal text as written in the pattern
	field   byte
	count   int
}

// parsePatternParts parses a candidate LDML pattern
// into literal and field parts. Unlike compilePattern
// it accepts the full LDML field set. Literal parts
// keep their raw pattern text so rendering preserves
// the source quoting exactly.
func parsePatternParts(pattern string) ([]ppart, error) {
	var parts []ppart
	var lit, raw strings.Builder
	flush := func() {
		if raw.Len() > 0 {
			parts = append(parts, ppart{literal: true, lit: lit.String(), raw: raw.String()})
			lit.Reset()
			raw.Reset()
		}
	}
	i := 0
	for i < len(pattern) {
		c := pattern[i]
		switch {
		case c == '\'':
			start := i
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				lit.WriteByte('\'')
				raw.WriteString("''")
				i += 2
				continue
			}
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
				return nil, fmt.Errorf("unterminated quote at %d", start)
			}
			raw.WriteString(pattern[start:i])
		case isASCIILetter(c):
			if !isSkeletonField(c) || c == 'j' || c == 'J' || c == 'C' {
				return nil, fmt.Errorf("unsupported field %q in pattern", rune(c))
			}
			flush()
			j := i
			for j < len(pattern) && pattern[j] == c {
				j++
			}
			parts = append(parts, ppart{field: c, count: j - i})
			i = j
		default:
			lit.WriteByte(c)
			raw.WriteByte(c)
			i++
		}
	}
	flush()
	return parts, nil
}

func renderParts(parts []ppart) string {
	var b strings.Builder
	for _, p := range parts {
		if p.literal {
			b.WriteString(p.raw)
			continue
		}
		for i := 0; i < p.count; i++ {
			b.WriteByte(p.field)
		}
	}
	return b.String()
}

// candidate is one pattern competing in skeleton
// matching.
type candidate struct {
	pattern      string
	parts        []ppart
	fields       map[fieldType]skelField // fields present in the pattern
	distFields   map[fieldType]skelField // fields used for distance (skeleton key fields)
	countVariant bool                    // plural-count available format (yw, MMMMW)
	single       bool                    // synthesized single-field pattern
	empty        bool
}

func patternFields(parts []ppart) map[fieldType]skelField {
	m := map[fieldType]skelField{}
	for _, p := range parts {
		if p.literal {
			continue
		}
		typ := fieldTypeOf[p.field]
		if _, ok := m[typ]; !ok {
			m[typ] = skelField{char: p.field, len: p.count}
		}
	}
	return m
}

func makeCandidate(pattern string) (*candidate, error) {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return nil, err
	}
	f := patternFields(parts)
	return &candidate{pattern: pattern, parts: parts, fields: f, distFields: f}, nil
}

// singleFieldPatterns synthesizes one candidate per
// field type from the canonical append field patterns,
// mirroring the single-field patterns ICU builds from
// its append data.
func singleFieldCandidates() []*candidate {
	specs := []struct {
		typ  fieldType
		char byte
		len  int
	}{
		{typeEra, 'G', 1},
		{typeYear, 'y', 1},
		{typeQuarter, 'Q', 1},
		{typeMonth, 'L', 1},
		{typeWeekOfYear, 'w', 1},
		{typeWeekOfMonth, 'W', 1},
		{typeDay, 'd', 1},
		{typeDayOfYear, 'D', 1},
		{typeDayOfWeekInMonth, 'F', 1},
		{typeWeekday, 'c', 3},
		{typeDayPeriod, 'a', 1},
		{typeDayPeriod, 'b', 1},
		{typeDayPeriod, 'B', 1},
		{typeHour, 'H', 2},
		{typeMinute, 'm', 1},
		{typeSecond, 's', 1},
		{typeSecond, 'A', 1},
		{typeFractional, 'S', 1},
		{typeZone, 'z', 1},
		{typeZone, 'Z', 1},
		{typeZone, 'O', 1},
		{typeZone, 'v', 1},
		{typeZone, 'V', 1},
		{typeZone, 'X', 1},
		{typeZone, 'x', 1},
	}
	var out []*candidate
	for _, s := range specs {
		pat := strings.Repeat(string(s.char), s.len)
		c, err := makeCandidate(pat)
		if err != nil {
			continue
		}
		c.single = true
		out = append(out, c)
	}
	return out
}

type skelEngine struct {
	loc        locale.Locale
	sd         *cldrdata.SkeletonData
	candidates []*candidate
	// singlePatterns holds the available-format pattern
	// for a lone field (keys y, M, d, E), used to build
	// append field patterns.
	singlePatterns map[fieldType]*candidate
	// monthTextualPattern is the MMM available format,
	// used for textual month appends.
	monthTextualPattern *candidate
}

var skelEngines = func() map[string]*skelEngine {
	m := map[string]*skelEngine{}
	for _, tag := range locale.Supported() {
		loc := locale.MustParse(tag)
		sd := cldrdata.Skeletons[tag]
		e := &skelEngine{loc: loc, sd: &sd}
		// Available formats in sorted skeleton-key order.
		keys := make([]string, 0, len(sd.AvailableFormats))
		for k := range sd.AvailableFormats {
			keys = append(keys, k)
		}
		// Candidates are ordered by skeleton key length,
		// then lexicographically; the first candidate
		// wins distance ties.
		sort.Slice(keys, func(i, j int) bool {
			if len(keys[i]) != len(keys[j]) {
				return len(keys[i]) < len(keys[j])
			}
			return keys[i] < keys[j]
		})
		seenCount := map[string]bool{}
		for _, k := range keys {
			if strings.Contains(k, "-alt-") {
				continue
			}
			c, err := makeCandidate(sd.AvailableFormats[k])
			if err != nil {
				continue
			}
			if i := strings.Index(k, "-count-"); i >= 0 {
				base := k[:i]
				if seenCount[base] {
					continue
				}
				seenCount[base] = true
				c.countVariant = true
				// Count-variant candidates compete with
				// their pattern fields (week-year Y for yw).
			} else if kf, err := parseSkeletonFields(k); err == nil {
				// Distance fields take chars from the
				// pattern and lengths from the skeleton
				// key, mirroring ICU PatternInfo.
				df := map[fieldType]skelField{}
				for typ, pf := range c.fields {
					df[typ] = pf
					if kfld, ok := kf[typ]; ok {
						df[typ] = skelField{char: pf.char, len: kfld.len}
					}
				}
				for typ, kfld := range kf {
					if _, ok := df[typ]; !ok {
						df[typ] = kfld
					}
				}
				c.distFields = df
			}
			e.candidates = append(e.candidates, c)
		}
		// Standard date and time patterns.
		d := loc.Data()
		for _, pat := range append(append([]string{}, d.DateFormats[:]...), d.TimeFormats[:]...) {
			if c, err := makeCandidate(pat); err == nil {
				e.candidates = append(e.candidates, c)
			}
		}
		e.singlePatterns = map[fieldType]*candidate{}
		for _, k := range keys {
			typ, ok := map[string]fieldType{"y": typeYear, "M": typeMonth, "d": typeDay, "E": typeWeekday}[k]
			if !ok {
				continue
			}
			if c, err := makeCandidate(sd.AvailableFormats[k]); err == nil {
				e.singlePatterns[typ] = c
			}
		}
		if pat, ok := sd.AvailableFormats["MMM"]; ok {
			if c, err := makeCandidate(pat); err == nil {
				e.monthTextualPattern = c
			}
		}
		e.candidates = append(e.candidates, singleFieldCandidates()...)
		e.candidates = append(e.candidates, &candidate{pattern: "", fields: map[fieldType]skelField{}, empty: true})
		m[tag] = e
	}
	return m
}()

// Distance parameters, tuned against the ICU
// differential gate (internal/difftest-skeleton).
var missingDistance = [typeCount]int{
	typeEra:              950,
	typeYear:             1200,
	typeQuarter:          800,
	typeMonth:            750,
	typeWeekOfYear:       750,
	typeWeekOfMonth:      600,
	typeDay:              600,
	typeDayOfYear:        650,
	typeDayOfWeekInMonth: 550,
	typeWeekday:          1000,
	typeDayPeriod:        1100,
	typeHour:             1150,
	typeMinute:           1050,
	typeSecond:           1000,
	typeFractional:       1050,
	typeZone:             1150,
}

var extraDistance = [typeCount]int{
	typeEra:              150,
	typeYear:             1500,
	typeQuarter:          1100,
	typeMonth:            1300,
	typeWeekOfYear:       1050,
	typeWeekOfMonth:      900,
	typeDay:              1100,
	typeDayOfYear:        950,
	typeDayOfWeekInMonth: 950,
	typeWeekday:          30,
	typeDayPeriod:        1400,
	typeHour:             1450,
	typeMinute:           1200,
	typeSecond:           1300,
	typeFractional:       1350,
	typeZone:             1450,
}

const (
	lengthUnit          = 10
	lengthCross         = 100
	fractionalSatisfied = 10
)

// substitutionDistance returns the distance for using
// pattern field char pc where the skeleton asks for
// sc, within one field type.
func substitutionDistance(typ fieldType, pc, sc byte) int {
	if pc == sc {
		return 0
	}
	pair := string([]byte{pc, sc})
	switch typ {
	case typeYear:
		switch pair {
		case "yY", "Yy":
			return 60
		case "yu", "uy":
			return 30
		case "yU", "Uy":
			return 40
		case "yr", "ry":
			return 50
		}
		return 60
	case typeQuarter:
		return 30
	case typeMonth:
		return 20
	case typeWeekday:
		switch pair {
		case "Ec", "cE":
			return 300
		case "Ee", "eE":
			return 100
		case "ec", "ce":
			return 50
		}
		return 100
	case typeDayPeriod:
		switch pair {
		case "ab", "ba":
			return 20
		case "aB", "Ba":
			return 80
		case "bB", "Bb":
			return 80
		}
		return 80
	case typeHour:
		switch pair {
		case "hK", "Kh":
			return 20
		case "Hk", "kH":
			return 20
		case "hH", "Hh":
			return 100
		case "Kk", "kK":
			return 100
		case "hk", "kh":
			return 120
		case "HK", "KH":
			return 120
		}
		return 100
	case typeDay:
		return 500 // d <-> g
	case typeSecond:
		return 50 // s <-> A
	}
	return 100
}

// lengthClass reports the length class of a field:
// 0 numeric, 1 textual. Year length 2 is its own
// class (2).
func lengthClass(typ fieldType, char byte, length int) int {
	switch typ {
	case typeYear:
		if length == 2 {
			return 2
		}
		return 0
	case typeMonth, typeQuarter, typeDay:
		if length <= 2 {
			return 0
		}
		return 1
	case typeWeekday:
		if char == 'E' {
			return 1
		}
		if length <= 2 {
			return 0
		}
		return 1
	case typeEra, typeDayPeriod:
		return 1
	}
	return 0
}

func effectiveLength(typ fieldType, char byte, length int) int {
	if typ == typeWeekday && char == 'E' && length < 3 {
		return 3
	}
	return length
}

// lengthDistance returns the distance between a pattern
// field length and a skeleton field length.
func lengthDistance(typ fieldType, pf, sf skelField) int {
	switch typ {
	case typeHour, typeMinute, typeSecond, typeFractional:
		return 0
	}
	pl := effectiveLength(typ, pf.char, pf.len)
	sl := effectiveLength(typ, sf.char, sf.len)
	if pl == sl {
		return 0
	}
	d := pl - sl
	if d < 0 {
		d = -d
	}
	if lengthClass(typ, pf.char, pf.len) != lengthClass(typ, sf.char, sf.len) {
		base := lengthCross
		if typ == typeDay {
			base = 300
		}
		return base + d*lengthUnit
	}
	return d * lengthUnit
}

// distance scores a candidate against skeleton fields.
func (e *skelEngine) distance(c *candidate, skel map[fieldType]skelField) int {
	dist := 0
	_, hasFrac := skel[typeFractional]
	patSecond, hasPatSecond := c.fields[typeSecond]
	skelSecond, hasSkelSecond := skel[typeSecond]
	fracSatisfied := hasFrac && hasPatSecond && patSecond.char == 's' && (!hasSkelSecond || skelSecond.char == 's')
	for typ := fieldType(0); typ < typeCount; typ++ {
		pf, hasP := c.distFields[typ]
		sf, hasS := skel[typ]
		switch {
		case hasP && hasS:
			if typ == typeZone && pf.char != sf.char {
				dist += missingDistance[typ] + extraDistance[typ]
				continue
			}
			dist += substitutionDistance(typ, pf.char, sf.char)
			dist += lengthDistance(typ, pf, sf)
		case hasS && !hasP:
			if typ == typeFractional && fracSatisfied {
				dist += fractionalSatisfied
				continue
			}
			dist += missingDistance[typ]
		case hasP && !hasS:
			if typ == typeSecond && fracSatisfied {
				continue // s field kept to carry fractional seconds
			}
			if typ == typeDayPeriod {
				if hf, ok := skel[typeHour]; ok && (hf.char == 'h' || hf.char == 'K') {
					// Day period required by 12-hour field;
					// the plain am/pm form is preferred.
					if pf.char != 'a' {
						dist += 30
					}
					continue
				}
			}
			dist += extraDistance[typ]
		}
	}
	return dist
}

// bestCandidate returns the lowest-distance candidate
// for one skeleton part.
func (e *skelEngine) bestCandidate(skel map[fieldType]skelField) *candidate {
	var best *candidate
	bestDist := int(^uint(0) >> 1)
	for _, c := range e.candidates {
		d := e.distance(c, skel)
		if d < bestDist {
			bestDist = d
			best = c
		}
	}
	return best
}

// adjustedField computes the output field for a pattern
// field whose type the skeleton requests.
func adjustedField(typ fieldType, pf, sf skelField, sfAll *skeletonFields) skelField {
	switch typ {
	case typeEra:
		return skelField{'G', sf.len}
	case typeYear:
		char := byte('y')
		if sf.char == 'Y' || pf.char == 'Y' {
			char = 'Y'
		}
		return skelField{char, sf.len}
	case typeQuarter:
		return skelField{sf.char, crossAdjustedLen(typ, pf, sf)}
	case typeMonth:
		return skelField{pf.char, crossAdjustedLen(typ, pf, sf)}
	case typeDay:
		return skelField{sf.char, crossAdjustedLen(typ, pf, sf)}
	case typeWeekday:
		return adjustedWeekday(pf, sf)
	case typeDayPeriod:
		return skelField{sf.char, sf.len}
	case typeHour:
		length := pf.len
		if sfAll.fromJ && (pf.char == 'h' || pf.char == 'K') {
			length = 2
		}
		return skelField{pf.char, length}
	case typeMinute:
		return skelField{pf.char, pf.len}
	case typeSecond:
		if sf.char == 'A' {
			return skelField{'A', pf.len}
		}
		return skelField{'s', pf.len}
	case typeFractional:
		return skelField{'S', sf.len}
	case typeZone:
		return skelField{pf.char, sf.len}
	default:
		return skelField{pf.char, sf.len}
	}
}

func crossAdjustedLen(typ fieldType, pf, sf skelField) int {
	pc := lengthClass(typ, pf.char, pf.len)
	sc := lengthClass(typ, sf.char, sf.len)
	if pc != sc {
		return pf.len
	}
	if pc == 0 {
		return max(pf.len, sf.len)
	}
	return sf.len
}

func adjustedWeekday(pf, sf skelField) skelField {
	numeric := (sf.char == 'e' || sf.char == 'c') && sf.len <= 2
	if numeric {
		if pf.char == 'E' {
			return skelField{'e', sf.len}
		}
		return skelField{pf.char, sf.len}
	}
	length := sf.len
	if length < 3 {
		length = 3
	}
	return skelField{pf.char, length}
}

// appendFieldPattern returns the field pattern used
// when a missing field is appended.
func appendFieldPattern(typ fieldType, sf skelField) string {
	switch typ {
	case typeEra:
		return strings.Repeat("G", sf.len)
	case typeYear:
		char := byte('y')
		if sf.char == 'Y' {
			char = 'Y'
		}
		return strings.Repeat(string(char), sf.len)
	case typeQuarter:
		return strings.Repeat(string(sf.char), sf.len)
	case typeMonth:
		return strings.Repeat("L", sf.len)
	case typeWeekOfYear:
		return strings.Repeat("w", sf.len)
	case typeWeekOfMonth:
		return strings.Repeat("W", sf.len)
	case typeDay:
		length := sf.len
		if length > 2 {
			length = 1
		}
		return strings.Repeat(string(sf.char), length)
	case typeDayOfYear:
		return strings.Repeat("D", sf.len)
	case typeDayOfWeekInMonth:
		return strings.Repeat("F", sf.len)
	case typeWeekday:
		return strings.Repeat("c", adjustedWeekday(skelField{'c', 3}, sf).len)
	case typeDayPeriod:
		return strings.Repeat(string(sf.char), sf.len)
	case typeHour:
		length := sf.len
		if length > 2 {
			length = 2
		}
		return strings.Repeat(string(sf.char), length)
	case typeMinute:
		return "m"
	case typeSecond:
		return string(sf.char)
	case typeFractional:
		return strings.Repeat("S", sf.len)
	case typeZone:
		return strings.Repeat(string(sf.char), sf.len)
	}
	return ""
}

// fieldDisplayName returns the CLDR display name used
// for appendItems {2} substitution.
func (e *skelEngine) fieldDisplayName(typ fieldType) string {
	names := e.sd.FieldNames
	switch typ {
	case typeEra:
		return names["era"]
	case typeYear:
		return names["year"]
	case typeQuarter:
		return names["quarter"]
	case typeMonth:
		return names["month"]
	case typeWeekOfYear:
		return names["week"]
	case typeWeekOfMonth:
		if n := names["weekOfMonth"]; n != "" {
			return n
		}
		return names["week"]
	case typeDay:
		return names["day"]
	case typeDayOfYear:
		return names["dayOfYear"]
	case typeDayOfWeekInMonth:
		if n := names["weekdayOfMonth"]; n != "" {
			return n
		}
		return names["weekday"]
	case typeWeekday:
		return names["weekday"]
	case typeDayPeriod:
		if n := names["dayperiod"]; n != "" {
			return n
		}
		return "AM/PM"
	case typeHour:
		return names["hour"]
	case typeMinute:
		return names["minute"]
	case typeSecond:
		return names["second"]
	case typeFractional:
		return "F14"
	case typeZone:
		return names["zone"]
	}
	return ""
}

// appendItemName maps a field type to its appendItems
// key, or "" when ICU falls back to the bracketed
// append format.
func appendItemName(typ fieldType, timePart bool) string {
	switch typ {
	case typeEra:
		return "Era"
	case typeYear:
		return "Year"
	case typeQuarter:
		return "Quarter"
	case typeMonth:
		return "Month"
	case typeWeekOfYear:
		return "Week"
	case typeDay:
		return "Day"
	case typeWeekday:
		if timePart {
			return "Time-Day-Of-Week"
		}
		return "Day-Of-Week"
	case typeHour:
		return "Hour"
	case typeMinute:
		return "Minute"
	case typeSecond:
		return "Second"
	case typeZone:
		return "Timezone"
	}
	return ""
}

func separatorOnly(lit string) bool {
	for _, r := range lit {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// removeMarkedFields removes the marked field parts
// and an adjacent separator-only literal for each:
// the following literal when separator-only, else the
// preceding one; a preceding literal containing "("
// is removed together with a following separator.
func removeMarkedFields(parts []ppart, remove map[int]bool) []ppart {
	for i := range remove {
		next, prev := i+1, i-1
		nextSep := next < len(parts) && parts[next].literal && separatorOnly(parts[next].lit)
		prevSep := prev >= 0 && parts[prev].literal && separatorOnly(parts[prev].lit)
		switch {
		case nextSep && prevSep && strings.Contains(parts[prev].lit, "("):
			remove[next] = true
			remove[prev] = true
		case nextSep:
			remove[next] = true
		case prevSep:
			remove[prev] = true
		}
	}
	out := parts[:0]
	for i, p := range parts {
		if !remove[i] {
			out = append(out, p)
		}
	}
	return out
}

// adjustCandidate adjusts a candidate pattern to the
// skeleton: field chars and lengths are adjusted,
// fields the skeleton does not request are removed,
// fractional seconds are inserted after the seconds
// field, and missing fields are appended.
func (e *skelEngine) adjustCandidate(c *candidate, sf *skeletonFields, skel map[fieldType]skelField, timePart bool) string {
	parts := append([]ppart(nil), c.parts...)
	_, hasFrac := skel[typeFractional]
	patSecond, hasPatSecond := c.fields[typeSecond]
	skelSecond, hasSkelSecond := skel[typeSecond]
	fracSatisfied := hasFrac && hasPatSecond && patSecond.char == 's' && (!hasSkelSecond || skelSecond.char == 's')

	// Adjust pattern fields the skeleton requests, and
	// mark fields it does not request for removal.
	remove := map[int]bool{}
	for i, p := range parts {
		if p.literal {
			continue
		}
		typ := fieldTypeOf[p.field]
		sfld, ok := skel[typ]
		if !ok {
			if typ == typeSecond && fracSatisfied && p.field == 's' {
				continue // kept to carry fractional seconds
			}
			if typ == typeDayPeriod && sf.hourIs12 && !sf.fromJ {
				continue // required by 12-hour field
			}
			remove[i] = true
			continue
		}
		if typ == typeDayPeriod && sf.fromJ {
			remove[i] = true
			continue
		}
		if c.single {
			pat := appendFieldPattern(typ, sfld)
			parts[i] = ppart{field: pat[0], count: len(pat)}
			continue
		}
		adj := adjustedField(typ, skelField{p.field, p.count}, sfld, sf)
		parts[i] = ppart{field: adj.char, count: adj.len}
	}
	if len(remove) > 0 {
		parts = removeMarkedFields(parts, remove)
	}
	pattern := renderParts(parts)
	// Insert fractional seconds after the seconds field.
	fracInserted := false
	if hasFrac && fracSatisfied {
		for i, p := range parts {
			if !p.literal && p.field == 's' {
				ins := []ppart{{literal: true, lit: ".", raw: "."}, {field: 'S', count: skel[typeFractional].len}}
				parts = append(parts[:i+1], append(ins, parts[i+1:]...)...)
				fracInserted = true
				break
			}
		}
		if fracInserted {
			pattern = renderParts(parts)
		}
	}
	// Append missing fields in field-type order.
	for typ := fieldType(0); typ < typeCount; typ++ {
		sfld, ok := skel[typ]
		if !ok {
			continue
		}
		if _, present := c.fields[typ]; present {
			continue
		}
		if typ == typeFractional && fracInserted {
			continue
		}
		pattern = e.appendField(pattern, typ, sfld, sf, timePart)
	}
	return pattern
}

// appendField appends one missing field to a pattern
// using the locale appendItems format, or ICU's
// bracketed fallback format when no append item
// exists for the field.
// appendPatternFor returns the field pattern used for
// {1} when appending a missing field: the locale
// single-field pattern for the type (year, month, day,
// weekday) adjusted to the skeleton field, or the
// canonical field pattern.
func (e *skelEngine) appendPatternFor(typ fieldType, sf skelField, sfAll *skeletonFields) string {
	if typ == typeMonth && sf.len >= 3 && e.monthTextualPattern != nil {
		parts := append([]ppart(nil), e.monthTextualPattern.parts...)
		for i, p := range parts {
			if p.literal || fieldTypeOf[p.field] != typ {
				continue
			}
			parts[i] = ppart{field: p.field, count: sf.len}
		}
		return renderParts(parts)
	}
	if c, ok := e.singlePatterns[typ]; ok {
		parts := append([]ppart(nil), c.parts...)
		for i, p := range parts {
			if p.literal || fieldTypeOf[p.field] != typ {
				continue
			}
			adj := adjustedField(typ, skelField{p.field, p.count}, sf, sfAll)
			parts[i] = ppart{field: adj.char, count: adj.len}
		}
		return renderParts(parts)
	}
	return appendFieldPattern(typ, sf)
}

func (e *skelEngine) appendField(pattern string, typ fieldType, sf skelField, sfAll *skeletonFields, timePart bool) string {
	fieldPat := e.appendPatternFor(typ, sf, sfAll)
	if pattern == "" {
		return fieldPat
	}
	name := "'" + strings.ReplaceAll(e.fieldDisplayName(typ), "'", "''") + "'"
	if item := appendItemName(typ, timePart); item != "" {
		if format, ok := e.sd.AppendItems[item]; ok {
			out := strings.Replace(format, "{2}", name, 1)
			out = strings.Replace(out, "{1}", fieldPat, 1)
			out = strings.Replace(out, "{0}", pattern, 1)
			return out
		}
	}
	return pattern + " \u251c" + name + ": " + fieldPat + "\u2524"
}

// matchPart returns the best pattern for one skeleton
// part (date or time fields).
func (e *skelEngine) matchPart(sf *skeletonFields, skel map[fieldType]skelField, timePart bool) (string, error) {
	if len(skel) == 0 {
		return "", nil
	}
	best := e.bestCandidate(skel)
	if best.countVariant {
		return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
	}
	return e.adjustCandidate(best, sf, skel, timePart), nil
}

func isDateType(typ fieldType) bool {
	switch typ {
	case typeEra, typeYear, typeQuarter, typeMonth, typeWeekOfYear,
		typeWeekOfMonth, typeDay, typeDayOfYear, typeDayOfWeekInMonth:
		return true
	}
	return false
}

// combineLength selects the date-time combining style
// from the date skeleton: wide month and wide weekday
// select full, wide month long, abbreviated month
// medium, otherwise short.
func combineLength(dateSkel map[fieldType]skelField) Style {
	monthLen := 0
	if mf, ok := dateSkel[typeMonth]; ok {
		monthLen = mf.len
	}
	weekdayLen := 0
	if wf, ok := dateSkel[typeWeekday]; ok {
		if wf.char == 'E' {
			weekdayLen = max(3, wf.len)
		} else if wf.len >= 3 {
			weekdayLen = wf.len
		}
	}
	switch {
	case monthLen >= 4 && weekdayLen >= 4:
		return Full
	case monthLen >= 4:
		return Long
	case monthLen == 3:
		return Medium
	default:
		return Short
	}
}

// BestPattern returns the best LDML pattern for a
// skeleton in the locale, following the UTS #35
// skeleton matching algorithm: the skeleton is split
// into date and time parts, each part is matched
// against the locale available formats by field
// distance, missing fields are appended with the
// locale append items, and date and time patterns are
// combined with the locale date-time combining
// pattern.
//
// Skeleton fields are the LDML symbols G, y, Y, u, U,
// r, Q, q, M, L, w, W, d, D, F, g, E, e, c, a, b, B,
// h, H, K, k, m, s, S, A, z, Z, O, v, V, X, and x,
// plus j, J, and C, which resolve against the locale
// hour cycle. Invalid or conflicting skeletons return
// a *SkeletonError.
func BestPattern(loc locale.Locale, skeleton string) (string, error) {
	if !loc.Valid() {
		return "", fmt.Errorf("datetime: invalid locale")
	}
	e := skelEngines[loc.Tag()]
	sf, err := parseSkeleton(skeleton, e.sd)
	if err != nil {
		return "", err
	}
	if len(sf.fields) == 0 {
		return "", nil
	}
	dateSkel := map[fieldType]skelField{}
	timeSkel := map[fieldType]skelField{}
	hasDate := false
	for typ := range sf.fields {
		if isDateType(typ) {
			hasDate = true
		}
	}
	for typ, f := range sf.fields {
		if isDateType(typ) || (typ == typeWeekday && hasDate) {
			dateSkel[typ] = f
		} else {
			timeSkel[typ] = f
		}
	}
	datePattern, err := e.matchPart(sf, dateSkel, false)
	if err != nil {
		return "", err
	}
	timePattern, err := e.matchPart(sf, timeSkel, true)
	if err != nil {
		return "", err
	}
	if datePattern == "" {
		return timePattern, nil
	}
	if timePattern == "" {
		return datePattern, nil
	}
	style := combineLength(dateSkel)
	var combining string
	if style == Full || style == Long {
		combining = loc.Data().AtTimeFmt[style]
	} else {
		combining = loc.Data().DateTimeFmt[style]
	}
	out := strings.Replace(combining, "{1}", datePattern, 1)
	out = strings.Replace(out, "{0}", timePattern, 1)
	return out, nil
}

// CompileSkeleton returns a Formatter for the best
// pattern for a skeleton in the locale. It is
// equivalent to BestPattern followed by Compile.
func CompileSkeleton(loc locale.Locale, skeleton string) (*Formatter, error) {
	pattern, err := BestPattern(loc, skeleton)
	if err != nil {
		return nil, err
	}
	return Compile(loc, pattern)
}
