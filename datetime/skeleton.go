package datetime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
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
	cDayPeriod byte // day-period char for C expansion
	order      []fieldType
	hourIs12   bool // resolved hour field is a 12-hour field
	original   string
	rawOffsets map[fieldType]int
}

// candidateOrder returns available-format keys in
// candidate order: skeleton key length, then
// lexicographic; the first candidate wins distance
// ties.
func candidateOrder(formats map[string]string) []string {
	keys := make([]string, 0, len(formats))
	for k := range formats {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
	return keys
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
func parseSkeleton(skeleton string, sd *cldrdata.SkeletonData, cDayPeriod byte) (*skeletonFields, error) {
	sf := &skeletonFields{
		fields:     map[fieldType]skelField{},
		original:   skeleton,
		rawOffsets: map[fieldType]int{},
		cDayPeriod: cDayPeriod,
	}
	if sd != nil && len(sd.PreferredHour) > 0 {
		sf.preferred = sd.PreferredHour[0]
	} else {
		sf.preferred = 'H'
	}
	// Transform j, J, and C runs against the locale hour
	// cycle, mirroring ICU: j and C expand to the
	// preferred hour field with a day-period field when
	// the cycle is 12-hour (C uses the flexible day
	// period in locales whose am/pm names are the
	// unlocalized "am"/"pm"); J expands to H and
	// suppresses the day period.
	var tb strings.Builder
	i := 0
	for i < len(skeleton) {
		c := skeleton[i]
		if c == '\'' {
			start := i
			if i+1 < len(skeleton) && skeleton[i+1] == '\'' {
				i += 2
				tb.WriteString(skeleton[start:i])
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
			tb.WriteString(skeleton[start:i])
			continue
		}
		if !isASCIILetter(c) {
			tb.WriteByte(c)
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
		n := i - start
		switch c {
		case 'j', 'C':
			if sf.preferred == 'h' || sf.preferred == 'K' {
				dp := byte('a')
				if c == 'C' {
					dp = sf.cDayPeriod
				}
				tb.WriteByte(dp)
			}
			for ; n > 0; n-- {
				tb.WriteByte(sf.preferred)
			}
		case 'J':
			sf.fromJ = true
			for ; n > 0; n-- {
				tb.WriteByte('H')
			}
		default:
			tb.WriteString(skeleton[start:i])
		}
	}
	transformed := tb.String()
	// Parse the transformed skeleton into field runs.
	// Runs of the same char merge; a second run of one
	// field type conflicts.
	i = 0
	for i < len(transformed) {
		c := transformed[i]
		if c == '\'' {
			if i+1 < len(transformed) && transformed[i+1] == '\'' {
				i += 2
				continue
			}
			i++
			for i < len(transformed) {
				if transformed[i] == '\'' {
					if i+1 < len(transformed) && transformed[i+1] == '\'' {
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
		start := i
		for i < len(transformed) && transformed[i] == c {
			i++
		}
		typ := fieldTypeOf[c]
		if prev, ok := sf.fields[typ]; ok {
			return nil, &SkeletonError{Skeleton: skeleton, Offset: start, Msg: fmt.Sprintf("conflicting fields %q, %q", rune(prev.char), rune(c))}
		}
		sf.fields[typ] = skelField{char: c, len: i - start}
		sf.rawOffsets[typ] = start
		sf.order = append(sf.order, typ)
	}
	if sf.fromJ {
		delete(sf.fields, typeDayPeriod)
		if hf, ok := sf.fields[typeHour]; ok {
			_ = hf
			sf.fields[typeHour] = skelField{char: sf.preferred, len: 2}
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
	keyFields    map[fieldType]skelField // skeleton key fields, for length adjustment
	distFields   map[fieldType]skelField // fields used for distance (pattern fields)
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
	return &candidate{pattern: pattern, parts: parts, fields: f, keyFields: f, distFields: f}, nil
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
		{typeQuarter, 'Q', 1},
		{typeWeekOfYear, 'w', 1},
		{typeWeekOfMonth, 'W', 1},
		{typeDayOfYear, 'D', 1},
		{typeDayOfWeekInMonth, 'F', 1},
		{typeDayPeriod, 'a', 1},
		{typeDayPeriod, 'b', 1},
		{typeDayPeriod, 'B', 1},
		{typeMinute, 'm', 1},
		{typeSecond, 's', 1},
		{typeSecond, 'A', 1},
		{typeFractional, 'S', 1},
		{typeZone, 'z', 1},
		{typeZone, 'Z', 1},
		{typeZone, 'O', 1},
		{typeZone, 'V', 1},
		{typeZone, 'X', 1},
		{typeZone, 'x', 1},
	}
	var out []*candidate
	for _, sp := range specs {
		pat := strings.Repeat(string(sp.char), sp.len)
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
	// buddhist marks locales whose default calendar is
	// Buddhist (th-TH); their year length adjustment
	// keeps the pattern length for 3-4 digit requests
	// without an era field.
	buddhist bool
	// decimalSep is the locale decimal separator used
	// before fractional seconds.
	decimalSep string
}

var skelEngines = func() map[string]*skelEngine {
	m := map[string]*skelEngine{}
	for _, tag := range locale.Supported() {
		loc := locale.MustParse(tag)
		sd := cldrdata.Skeletons[tag]
		e := &skelEngine{loc: loc, sd: &sd, buddhist: loc.Tag() == "th-TH", decimalSep: "."}
		if nd, ok := cldrdata.Numbers[loc.Tag()]; ok && nd.Symbols.Decimal != "" {
			e.decimalSep = nd.Symbols.Decimal
		}
		// Available formats in sorted skeleton-key order.
		// Candidates are ordered by skeleton key length,
		// then lexicographically; the first candidate
		// wins distance ties.
		keys := candidateOrder(sd.AvailableFormats)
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
				if kf, err := parseSkeletonFields(base); err == nil {
					c.keyFields = kf
				}
			} else if kf, err := parseSkeletonFields(k); err == nil {
				c.keyFields = kf
				// Distance fields take characters from the
				// pattern and lengths from the skeleton key,
				// except weekday length, which follows the
				// pattern.
				df := map[fieldType]skelField{}
				for typ, pf := range c.fields {
					df[typ] = pf
					if kf2, ok := kf[typ]; ok && typ != typeWeekday {
						df[typ] = skelField{pf.char, kf2.len}
					}
				}
				c.distFields = df
			}
			e.candidates = append(e.candidates, c)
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
	typeEra:              1200,
	typeYear:             1200,
	typeQuarter:          1100,
	typeMonth:            750,
	typeWeekOfYear:       750,
	typeWeekOfMonth:      605,
	typeDay:              580,
	typeDayOfYear:        650,
	typeDayOfWeekInMonth: 350,
	typeWeekday:          450,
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
	textualLengthUnit   = 70
	weekdayLengthUnit   = 70
	monthTextualUnit    = 30
	lengthCross         = 100
	dayLengthCross      = 540
	monthLengthCross    = 500
	monthLengthCross12  = 100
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
			return 80
		case "Ee", "eE":
			return 20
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

// lengthClass reports the length class of a field
// length for distance and adjustment: month and
// quarter distinguish 1, 2, and textual lengths; day
// distinguishes 1 from padded lengths; year length 2
// is its own class; era distinguishes abbreviated,
// wide, and narrow; weekday distinguishes numeric from
// textual.
func lengthClass(typ fieldType, char byte, length int) int {
	switch typ {
	case typeYear:
		if length == 2 {
			return 1
		}
		return 0
	case typeMonth, typeQuarter:
		switch {
		case length <= 1:
			return 0
		case length == 2:
			return 1
		default:
			return 2
		}
	case typeDay:
		switch {
		case length <= 1:
			return 0
		case length == 2:
			return 1
		default:
			return 2
		}
	case typeWeekday:
		if char == 'E' || length >= 3 {
			return 1
		}
		return 0
	case typeEra:
		switch {
		case length <= 3:
			return 0
		case length == 4:
			return 1
		default:
			return 2
		}
	case typeDayPeriod:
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
	d := pl - sl
	if d < 0 {
		d = -d
	}
	pc := lengthClass(typ, pf.char, pf.len)
	sc := lengthClass(typ, sf.char, sf.len)
	if pc == sc {
		if typ == typeWeekday && pc == 1 {
			return d * weekdayLengthUnit
		}
		if (typ == typeMonth || typ == typeQuarter) && pc == 2 {
			return d * monthTextualUnit
		}
		return d * lengthUnit
	}
	switch typ {
	case typeMonth, typeQuarter:
		if pc <= 1 && sc <= 1 {
			return lengthUnit // 1 <-> 2 numeric lengths
		}
		if pc <= 1 && sc == 2 {
			// A numeric pattern month satisfies a textual
			// request at small distance (CJK numeric
			// month patterns).
			return monthLengthCross12 + d*lengthUnit
		}
		return monthLengthCross + d*lengthUnit
	case typeDay:
		if pf.len <= 2 && sf.len <= 2 {
			return 0
		}
		if pf.len >= 3 && sf.len >= 3 {
			return d * lengthUnit
		}
		return dayLengthCross + d*lengthUnit
	case typeEra:
		cd := pc - sc
		if cd < 0 {
			cd = -cd
		}
		return lengthCross + cd*textualLengthUnit + d*lengthUnit
	}
	return lengthCross + d*lengthUnit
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
			if typ == typeMonth && sf.len <= 2 {
				if pat, ok := c.fields[typ]; ok && pat.len < pf.len {
					pf = pat
				}
			}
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
// field whose type the skeleton requests. setNumeric
// requests that numeric month, day, and quarter lengths
// take the skeleton lengths (see adjustCandidate).
func (e *skelEngine) adjustedField(typ fieldType, pf, sf skelField, sfAll *skeletonFields, keyLen int, dayMonthTrigger bool) skelField {
	monthSkelLen := 0
	if mf, ok := sfAll.fields[typeMonth]; ok {
		monthSkelLen = mf.len
	}
	switch typ {
	case typeEra:
		if lengthClass(typ, 'G', sf.len) >= lengthClass(typ, 'G', pf.len) {
			return skelField{'G', sf.len}
		}
		return skelField{'G', pf.len}
	case typeYear:
		char := byte('y')
		if sf.char == 'Y' || pf.char == 'Y' {
			char = 'Y'
		}
		length := sf.len
		if e.buddhist && (sf.len == 3 || sf.len == 4) {
			if _, hasEra := sfAll.fields[typeEra]; !hasEra {
				length = pf.len
			}
		}
		return skelField{char, length}
	case typeQuarter:
		return skelField{sf.char, numericAdjustedLen(typ, pf, sf, keyLen, dayMonthTrigger, monthSkelLen)}
	case typeMonth:
		length := numericAdjustedLen(typ, pf, sf, keyLen, dayMonthTrigger, monthSkelLen)
		if pf.len < sf.len && pf.len != keyLen && sf.len <= 2 {
			length = sf.len
		}
		if pf.char != sf.char && pf.len <= 2 && sf.len <= 2 && keyLen == sf.len && dayMonthTrigger {
			length = sf.len
		}
		if dayMonthTrigger && pf.len <= 2 && sf.len <= 2 && keyLen == sf.len {
			length = sf.len
		}
		return skelField{pf.char, length}
	case typeDay:
		return skelField{sf.char, numericAdjustedLen(typ, pf, sf, keyLen, dayMonthTrigger, monthSkelLen)}
	case typeWeekday:
		return adjustedWeekday(pf, sf)
	case typeDayPeriod:
		return skelField{sf.char, sf.len}
	case typeHour:
		return skelField{pf.char, pf.len}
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

// numericAdjustedLen adjusts a month, day, or quarter
// length. Textual skeleton lengths set the length,
// except that a numeric month pattern keeps its length
// (ja "M月" against MMM). Textual pattern lengths are
// kept against numeric requests. Numeric lengths take
// the skeleton length when the candidate skeleton
// length differs from the requested length; a day
// length of 1 is kept against requests of 3 or more,
// and a day length follows the skeleton when the
// month skeleton length differs in a year pattern.
func numericAdjustedLen(typ fieldType, pf, sf skelField, keyLen int, dayMonthTrigger bool, monthSkelLen int) int {
	pc := lengthClass(typ, pf.char, pf.len)
	sc := lengthClass(typ, sf.char, sf.len)
	textual := (typ == typeDay && sc == 2) || (typ != typeDay && sc == 2)
	patTextual := (typ == typeDay && pc == 2) || (typ != typeDay && pc == 2)
	switch {
	case textual:
		if typ == typeMonth && pf.char == 'M' && pf.len < 3 {
			return pf.len
		}
		if typ == typeQuarter && pf.len < 3 {
			return pf.len
		}
		if typ == typeDay {
			switch {
			case pf.len >= 3:
				return sf.len
			case pf.len == 2 && pf.len != keyLen && monthSkelLen == 2:
				return sf.len
			case pf.len == 2:
				return 2
			case keyLen == 1 && monthSkelLen == 2:
				return sf.len
			default:
				return 1
			}
		}
		return sf.len
	case patTextual:
		return pf.len
	}
	if typ == typeDay {
		switch {
		case sf.len > pf.len && pf.len != keyLen:
			return sf.len
		case sf.len < pf.len && pf.len == keyLen:
			return sf.len
		case sf.len == 2 && pf.len == 1:
			return 2
		case dayMonthTrigger:
			return sf.len
		default:
			return pf.len
		}
	}
	if keyLen != sf.len {
		return sf.len
	}
	return pf.len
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

func hasLetter(lit string) bool {
	for _, r := range lit {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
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

	// Numeric month, day, and quarter lengths take the
	// skeleton lengths when the candidate skeleton
	// length for the field differs from the requested
	// length (see numericAdjustedLen).
	monthKeyDiffers := false
	if df, ok := c.keyFields[typeMonth]; ok {
		if sfld, ok := skel[typeMonth]; ok && (df.len != sfld.len || df.char != sfld.char) {
			monthKeyDiffers = true
		}
	}
	_, candidateHasYear := c.fields[typeYear]
	dayGroupSet := false
	if df, ok := c.keyFields[typeDay]; ok {
		if sfld, ok := skel[typeDay]; ok && df.len != sfld.len && sfld.len == 2 {
			if pf, ok := c.fields[typeDay]; ok && pf.len >= 2 {
				dayGroupSet = true
			}
		}
	}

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
				// Required by the 12-hour field; the
				// skeleton requests no day period, so
				// the plain am/pm form is used.
				parts[i] = ppart{field: 'a', count: p.count}
				continue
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
		keyLen := p.count
		if df, ok := c.keyFields[typ]; ok {
			keyLen = df.len
		}
		trigger := monthKeyDiffers && candidateHasYear
		if typ == typeMonth && dayGroupSet {
			trigger = true
		}
		adj := e.adjustedField(typ, skelField{p.field, p.count}, sfld, sf, keyLen, trigger)
		if typ == typeHour && sf.fromJ {
			adj.char = sf.preferred
			if (sf.preferred == 'h' || sf.preferred == 'K') && adj.len < 2 {
				// J pads the hour to two digits unless
				// a letter literal follows it directly
				// (ko "h시", ja "H時").
				followedByLetter := i+1 < len(parts) && parts[i+1].literal && hasLetter(parts[i+1].lit)
				if !followedByLetter {
					adj.len = 2
				}
			}
		}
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
				ins := []ppart{{literal: true, lit: e.decimalSep, raw: e.decimalSep}, {field: 'S', count: skel[typeFractional].len}}
				parts = append(parts[:i+1], append(ins, parts[i+1:]...)...)
				fracInserted = true
				break
			}
		}
		if fracInserted {
			pattern = renderParts(parts)
		}
	}
	// Append missing fields in skeleton order.
	for _, typ := range sf.order {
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
	if wf, ok := skel[typeWeekday]; ok && (wf.char == 'e' || wf.char == 'c') && wf.len >= 3 {
		pattern = stripWeekdayParens(pattern)
	}
	return pattern
}

// stripWeekdayParens removes parentheses directly
// surrounding a weekday field run, which ICU drops
// when the skeleton weekday is an e or c field of
// textual length.
func stripWeekdayParens(pattern string) string {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return pattern
	}
	for i, p := range parts {
		if p.literal || fieldTypeOf[p.field] != typeWeekday {
			continue
		}
		if i > 0 && parts[i-1].literal && (parts[i-1].lit == "(" || parts[i-1].lit == "（") &&
			i+1 < len(parts) && parts[i+1].literal && (parts[i+1].lit == ")" || parts[i+1].lit == "）") {
			parts = append(parts[:i-1], parts[i:]...)
			parts = append(parts[:i], parts[i+1:]...)
		}
		break
	}
	return renderParts(parts)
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
			length := sf.len
			if p.field != 'L' {
				length = p.count
			}
			parts[i] = ppart{field: p.field, count: length}
		}
		return renderParts(parts)
	}
	if c, ok := e.singlePatterns[typ]; ok {
		parts := append([]ppart(nil), c.parts...)
		for i, p := range parts {
			if p.literal || fieldTypeOf[p.field] != typ {
				continue
			}
			adj := e.adjustedField(typ, skelField{p.field, p.count}, sf, sfAll, p.count, true)
			if typ == typeMonth && p.count <= 2 && sf.len <= 2 && adj.len < p.count {
				adj.len = p.count
			}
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

// candidateMissesField reports whether a candidate
// pattern lacks a field type the skeleton requests.
// Fractional seconds count as present when the pattern
// seconds field can carry them.
func (e *skelEngine) candidateMissesField(c *candidate, skel map[fieldType]skelField) bool {
	patSecond, hasPatSecond := c.fields[typeSecond]
	skelSecond, hasSkelSecond := skel[typeSecond]
	fracSatisfied := hasPatSecond && patSecond.char == 's' && (!hasSkelSecond || skelSecond.char == 's')
	for typ := range skel {
		if _, ok := c.fields[typ]; ok {
			continue
		}
		if typ == typeFractional && fracSatisfied {
			continue
		}
		return true
	}
	return false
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
	key := loc.Tag() + "\x00" + skeleton
	if v, ok := bestPatternCache.Load(key); ok {
		r := v.(bestPatternResult)
		return r.pattern, r.err
	}
	pattern, err := bestPatternUncached(loc, skeleton)
	bestPatternCache.Store(key, bestPatternResult{pattern, err})
	return pattern, err
}

type bestPatternResult struct {
	pattern string
	err     error
}

// bestPatternCache memoizes BestPattern results; the
// matching computation is deterministic per locale and
// skeleton, and results are immutable.
var bestPatternCache sync.Map

func bestPatternUncached(loc locale.Locale, skeleton string) (string, error) {
	e := skelEngines[loc.Tag()]
	cDayPeriod := byte('a')
	if dp := loc.Data().DayPeriods[0]; dp[0] == "am" && dp[1] == "pm" {
		cDayPeriod = 'B'
	}
	if hp, ok := e.sd.AvailableFormats["h"]; ok {
		if parts, err := parsePatternParts(hp); err == nil {
			for _, p := range parts {
				if !p.literal && fieldTypeOf[p.field] == typeDayPeriod && p.field == 'B' {
					cDayPeriod = 'B'
				}
			}
		}
	}
	sf, err := parseSkeleton(skeleton, e.sd, cDayPeriod)
	if err != nil {
		return "", err
	}
	if len(sf.fields) == 0 {
		return "", nil
	}
	// A candidate covering every skeleton field type is
	// used whole; otherwise the skeleton splits into
	// date and time parts (weekday to the date part)
	// and the patterns combine.
	best := e.bestCandidate(sf.fields)
	if !e.candidateMissesField(best, sf.fields) {
		if best.countVariant {
			return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
		}
		return e.adjustCandidate(best, sf, sf.fields, false), nil
	}
	dateSkel := map[fieldType]skelField{}
	timeSkel := map[fieldType]skelField{}
	for typ, f := range sf.fields {
		if isDateType(typ) || typ == typeWeekday {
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
// Formatters are cached per locale and skeleton and
// are safe for concurrent use.
func CompileSkeleton(loc locale.Locale, skeleton string) (*Formatter, error) {
	if !loc.Valid() {
		return nil, fmt.Errorf("datetime: invalid locale")
	}
	key := loc.Tag() + "\x00" + skeleton
	if v, ok := skeletonFormatterCache.Load(key); ok {
		r := v.(skeletonFormatterResult)
		return r.formatter, r.err
	}
	pattern, err := BestPattern(loc, skeleton)
	var f *Formatter
	if err == nil {
		f, err = Compile(loc, pattern)
	}
	skeletonFormatterCache.Store(key, skeletonFormatterResult{f, err})
	return f, err
}

type skeletonFormatterResult struct {
	formatter *Formatter
	err       error
}

var skeletonFormatterCache sync.Map
