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

// candidateOrder returns available-format keys in ICU
// candidate order: descending lexicographic (char,
// length) per ICU field index over the key fields;
// absent fields sort last.
func candidateOrder(formats map[string]string) []string {
	keys := make([]string, 0, len(formats))
	for k := range formats {
		keys = append(keys, k)
	}
	fields := map[string]map[fieldType]skelField{}
	for _, k := range keys {
		kf, err := parseSkeletonFields(k)
		if err != nil {
			kf = map[fieldType]skelField{}
		}
		fields[k] = kf
	}
	sort.Slice(keys, func(i, j int) bool {
		return icuKeyLess(fields[keys[i]], fields[keys[j]])
	})
	return keys
}

// icuFieldIndex maps a fieldType to its ICU
// SkeletonFields index.
var icuFieldIndex = [typeCount]int{
	typeEra:              0,
	typeYear:             1,
	typeQuarter:          2,
	typeMonth:            3,
	typeWeekOfYear:       4,
	typeWeekOfMonth:      5,
	typeDay:              7,
	typeDayOfYear:        8,
	typeDayOfWeekInMonth: 9,
	typeWeekday:          6,
	typeDayPeriod:        10,
	typeHour:             11,
	typeMinute:           12,
	typeSecond:           13,
	typeFractional:       14,
	typeZone:             15,
}

// icuKeyLess reports whether key fields a precede b in
// ICU TreeMap order (descending char, then descending
// length, per ICU field index).
func icuKeyLess(a, b map[fieldType]skelField) bool {
	for idx := 0; idx < 16; idx++ {
		var af, bf skelField
		for typ := fieldType(0); typ < typeCount; typ++ {
			if icuFieldIndex[typ] != idx {
				continue
			}
			af = a[typ]
			bf = b[typ]
		}
		if af.char != bf.char {
			return af.char > bf.char
		}
		if af.len != bf.len {
			return af.len > bf.len
		}
	}
	return false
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
// firstAllowedHour returns the first allowed hour
// format of the locale (for example "hB"), or "" when
// the locale carries none.
func firstAllowedHour(sd *cldrdata.SkeletonData) string {
	if sd == nil {
		return ""
	}
	allowed := sd.AllowedHours
	for i := 0; i < len(allowed); i++ {
		if allowed[i] == ' ' {
			return allowed[:i]
		}
	}
	return allowed
}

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
			extra := n - 1
			hourLen := 1 + (extra & 1)
			dpLen := 1
			if extra >= 2 {
				dpLen = 3 + (extra >> 1)
			}
			hourChar := sf.preferred
			dpChar := byte('a')
			if c == 'C' {
				if tok := firstAllowedHour(sd); tok != "" {
					hourChar = tok[0]
					if last := tok[len(tok)-1]; last == 'b' || last == 'B' {
						dpChar = last
					}
				}
			}
			if hourChar == 'H' || hourChar == 'k' {
				dpLen = 0
			}
			for ; dpLen > 0; dpLen-- {
				tb.WriteByte(dpChar)
			}
			for ; hourLen > 0; hourLen-- {
				tb.WriteByte(hourChar)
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
	keyFields    map[fieldType]skelField // skeleton key fields, for distance and length adjustment
	countVariant bool                    // plural-count available format (yw, MMMMW)
	single       bool                    // synthesized single-field pattern
	standard     bool                    // standard date/time pattern (skeleton not specified)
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
	return &candidate{pattern: pattern, parts: parts, fields: f, keyFields: f}, nil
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

var skelEngineCache sync.Map // string -> *skelEngine

// skelEngineFor returns the skeleton engine for the
// locale's selected calendar, building it on first use.
func skelEngineFor(loc locale.Locale) *skelEngine {
	key := loc.Tag() + "|" + loc.Calendar()
	if v, ok := skelEngineCache.Load(key); ok {
		return v.(*skelEngine)
	}
	e := buildSkelEngine(loc)
	actual, _ := skelEngineCache.LoadOrStore(key, e)
	return actual.(*skelEngine)
}

func buildSkelEngine(loc locale.Locale) *skelEngine {
	{
		base := cldrdata.Skeletons[loc.Data().Tag]
		cd := loc.CalendarData()
		sd := cldrdata.SkeletonData{
			AvailableFormats: cd.AvailableFormats,
			AppendItems:      cd.AppendItems,
			FieldNames:       base.FieldNames,
			PreferredHour:    base.PreferredHour,
			AllowedHours:     base.AllowedHours,
		}
		e := &skelEngine{loc: loc, sd: &sd, buddhist: loc.Calendar() == "buddhist", decimalSep: "."}
		if nd, ok := cldrdata.Numbers[loc.Tag()]; ok && nd.Symbols.Decimal != "" {
			e.decimalSep = nd.Symbols.Decimal
		}
		// Available formats in ICU candidate order.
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
			}
			e.candidates = append(e.candidates, c)
		}
		// Standard date, time, and combined patterns
		// compete as candidates whose skeleton was not
		// specified, as in ICU. A standard pattern
		// whose field signature duplicates an available
		// format key is skipped.
		seenSig := map[string]bool{}
		for _, c := range e.candidates {
			seenSig[keySignature(c.keyFields)] = true
		}
		var standardPatterns []string
		for i := 0; i < 4; i++ {
			standardPatterns = append(standardPatterns, cd.DateFormats[i], cd.TimeFormats[i])
		}
		for _, pat := range standardPatterns {
			if pat == "" {
				continue
			}
			c, err := makeCandidate(pat)
			if err != nil {
				continue
			}
			if seenSig[keySignature(c.keyFields)] {
				continue
			}
			seenSig[keySignature(c.keyFields)] = true
			c.standard = true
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
		// Canonical single-field patterns compete as
		// candidates whose skeleton was not specified,
		// as in ICU, when no available or standard
		// candidate carries the same field signature.
		for _, pat := range []string{"G", "y", "Q", "M", "w", "W", "E", "d", "D", "F", "a", "H", "m", "s", "S", "v"} {
			c, err := makeCandidate(pat)
			if err != nil {
				continue
			}
			if seenSig[keySignature(c.keyFields)] {
				continue
			}
			seenSig[keySignature(c.keyFields)] = true
			c.standard = true
			e.candidates = append(e.candidates, c)
		}
		e.candidates = append(e.candidates, &candidate{pattern: "", fields: map[fieldType]skelField{}, keyFields: map[fieldType]skelField{}, empty: true})
		// Global ICU candidate order across available,
		// standard, and single-field candidates; the
		// empty candidate stays last.
		sort.SliceStable(e.candidates, func(i, j int) bool {
			if e.candidates[i].empty != e.candidates[j].empty {
				return e.candidates[j].empty
			}
			return icuKeyLess(e.candidates[i].keyFields, e.candidates[j].keyFields)
		})
		return e
	}
}

// keySignature renders key fields as a comparable
// signature in ICU field index order.
func keySignature(kf map[fieldType]skelField) string {
	var b strings.Builder
	for idx := 0; idx < 16; idx++ {
		for typ := fieldType(0); typ < typeCount; typ++ {
			if icuFieldIndex[typ] != idx {
				continue
			}
			if f, ok := kf[typ]; ok {
				b.WriteByte(f.char)
				b.WriteByte(byte('0' + f.len))
			}
		}
	}
	return b.String()
}

// fieldTypeValues holds the ICU SkeletonFields type
// value for each field symbol at lengths 1 through 6.
// Numeric fields are positive (256 + length + symbol
// delta); textual fields are negative with an
// effective length per symbol class. Distance between
// two fields of one type is the absolute difference of
// their type values.
var fieldTypeValues = map[byte][6]int{
	'G': {-259, -259, -259, -260, -257, -257},
	'y': {257, 258, 259, 260, 261, 262},
	'Y': {273, 274, 275, 276, 277, 278},
	'u': {289, 290, 291, 292, 293, 294},
	'U': {-259, -259, -259, -260, -257, -257},
	'r': {305, 306, 307, 308, 309, 310},
	'Q': {257, 258, -259, -260, -257, -257},
	'q': {273, 274, -275, -276, -273, -273},
	'M': {257, 258, -259, -260, -257, -257},
	'L': {273, 274, -275, -276, -273, -273},
	'w': {257, 258, 259, 260, 261, 262},
	'W': {257, 258, 259, 260, 261, 262},
	'E': {-259, -259, -259, -260, -257, -258},
	'e': {273, 274, -275, -276, -273, -274},
	'c': {289, 290, -291, -292, -289, -290},
	'd': {257, 258, -259, -259, -259, -259},
	'g': {273, 274, 275, 276, 277, 278},
	'D': {257, 258, 259, 260, 261, 262},
	'F': {257, 258, 259, 260, 261, 262},
	'a': {-259, -259, -259, -260, -257, -257},
	'b': {-275, -275, -275, -276, -273, -273},
	'B': {-307, -307, -307, -308, -305, -305},
	'h': {257, 258, 259, 260, 261, 262},
	'H': {417, 418, 419, 420, 421, 422},
	'K': {273, 274, 275, 276, 277, 278},
	'k': {433, 434, 435, 436, 437, 438},
	'm': {257, 258, 259, 260, 261, 262},
	's': {257, 258, 259, 260, 261, 262},
	'A': {273, 274, 275, 276, 277, 278},
	'S': {257, 258, 259, 260, 261, 262},
	'z': {-259, -259, -259, -260, -260, -260},
	'Z': {-273, -273, -273, -276, -275, -275},
	'O': {-275, -276, -276, -276, -276, -276},
	'v': {-291, -292, -292, -292, -292, -292},
	'V': {-275, -276, -277, -278, -278, -278},
	'X': {-273, -275, -276, -276, -276, -276},
	'x': {-273, -275, -276, -276, -276, -276},
}

// typeValue returns the ICU type value of a field.
// Numeric lengths beyond 6 extend the numeric formula;
// textual lengths clamp at the length-6 value.
func typeValue(f skelField) int {
	t, ok := fieldTypeValues[f.char]
	if !ok {
		return 0
	}
	if f.len <= 6 {
		return t[f.len-1]
	}
	if t[5] > 0 {
		return t[5] + (f.len - 6)
	}
	return t[5]
}

func isNumericField(f skelField) bool { return typeValue(f) > 0 }

// effectiveFields returns skeleton or candidate key
// fields with ICU implied fields applied: a fractional
// second implies a seconds field, and a 12-hour field
// implies an am/pm day period.
func effectiveFields(fields map[fieldType]skelField, implyDayPeriod, implySecond bool) map[fieldType]skelField {
	out := make(map[fieldType]skelField, len(fields)+2)
	for typ, f := range fields {
		out[typ] = f
	}
	if implySecond {
		if _, hasFrac := out[typeFractional]; hasFrac {
			if _, hasSec := out[typeSecond]; !hasSec {
				if _, hasMin := out[typeMinute]; hasMin {
					out[typeSecond] = skelField{'s', 1}
				}
			}
		}
	}
	if implyDayPeriod {
		if hf, ok := out[typeHour]; ok && (hf.char == 'h' || hf.char == 'K') {
			if _, hasDP := out[typeDayPeriod]; !hasDP {
				out[typeDayPeriod] = skelField{'a', 1}
			}
		}
	}
	return out
}

// distance scores a candidate against skeleton fields
// with the ICU DateTimeMatcher distance: per field
// type, the absolute type-value difference when both
// sides carry the field, 4096 when the candidate lacks
// a requested field, and 65536 when the candidate
// carries an unrequested field. The second and third
// results are the missing- and extra-field masks.
func (e *skelEngine) distance(c *candidate, sf *skeletonFields, skel map[fieldType]skelField) (int, int, int) {
	effSkel := effectiveFields(skel, sf == nil || !sf.fromJ, true)
	effKey := effectiveFields(c.keyFields, true, false)
	dist := 0
	missing := 0
	extra := 0
	for typ := fieldType(0); typ < typeCount; typ++ {
		kf, hasK := effKey[typ]
		sfld, hasS := effSkel[typ]
		switch {
		case hasK && hasS:
			d := typeValue(sfld) - typeValue(kf)
			if d < 0 {
				d = -d
			}
			dist += d
		case hasS:
			dist += 4096
			missing |= 1 << icuFieldIndex[typ]
		case hasK:
			dist += 65536
			extra |= 1 << icuFieldIndex[typ]
		}
	}
	return dist, missing, extra
}

// yearLengthCompatible reports whether a candidate
// year length can serve the skeleton year: when both
// years are numeric, length 2 must match length 2.
func yearLengthCompatible(c *candidate, skel map[fieldType]skelField) bool {
	sf, hasS := skel[typeYear]
	kf, hasK := c.keyFields[typeYear]
	if !hasS || !hasK {
		return true
	}
	if !isNumericField(sf) || !isNumericField(kf) {
		return true
	}
	return (kf.len == 2) == (sf.len == 2)
}

// bestCandidate returns the lowest-distance candidate
// for one skeleton part, iterating in ICU candidate
// order. A later candidate replaces the best only on
// a strictly smaller distance, or on an equal distance
// with a larger missing-field mask. The second and
// third results are the best candidate missing- and
// extra-field masks.
func (e *skelEngine) bestCandidate(sf *skeletonFields, skel map[fieldType]skelField) (*candidate, int, int) {
	var best *candidate
	bestDist := int(^uint(0) >> 1)
	bestMissing := -1
	bestExtra := 0
	for _, c := range e.candidates {
		if !yearLengthCompatible(c, skel) {
			continue
		}
		d, missing, extra := e.distance(c, sf, skel)
		if d < bestDist || (d == bestDist && missing > bestMissing) {
			bestDist = d
			bestMissing = missing
			bestExtra = extra
			best = c
			if d == 0 {
				break
			}
		}
	}
	return best, bestMissing, bestExtra
}

// adjustedField computes the output field for a pattern
// field whose type the skeleton requests, following
// ICU adjustFieldTypes: hour, minute, and second
// lengths always keep the pattern length; month, hour,
// and weekday keep the pattern char; year keeps the
// pattern char, upgraded to Y for a Y request; other
// types take the request char. Lengths keep the
// pattern length when the candidate key length equals
// the request length, and take the request length
// otherwise. Standard
// candidates (skeleton not specified) take the request
// length outside hour, minute, and second. Weekday
// c/e requests take the request length, and an E
// pattern char becomes e below length 3.
func (e *skelEngine) adjustedField(typ fieldType, pf, sf skelField, sfAll *skeletonFields, keyLen int, standard bool) skelField {
	char := sf.char
	switch typ {
	case typeMonth, typeHour, typeWeekday:
		char = pf.char
	case typeYear:
		char = pf.char
		if sf.char == 'Y' && pf.char == 'y' {
			char = 'Y'
		}
	}
	length := pf.len
	switch {
	case typ == typeHour || typ == typeMinute || typ == typeSecond:
		length = pf.len
	case typ == typeWeekday && (sf.char == 'c' || sf.char == 'e') && sf.len <= 2:
		if char == 'E' {
			char = 'e'
		}
		length = sf.len
	case standard:
		length = sf.len
	case keyLen == sf.len || isNumericField(pf) != isNumericField(sf):
		length = pf.len
	default:
		length = sf.len
	}
	if typ == typeWeekday && sf.char == 'E' && length < 3 {
		length = 3
	}
	if typ == typeYear && e.buddhist && (sf.len == 3 || sf.len == 4) {
		if _, hasEra := sfAll.fields[typeEra]; !hasEra {
			length = pf.len
		}
	}
	return skelField{char, length}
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
		length := sf.len
		if sf.char != 'c' && sf.char != 'e' && length < 3 {
			length = 3
		}
		return strings.Repeat("c", length)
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
		adj := e.adjustedField(typ, skelField{p.field, p.count}, sfld, sf, keyLen, c.standard)
		if typ == typeHour && sf.fromJ {
			adj.char = sf.preferred
		}
		parts[i] = ppart{field: adj.char, count: adj.len}
	}
	if len(remove) > 0 {
		parts = removeMarkedFields(parts, remove)
	}
	pattern := renderParts(parts)
	return pattern
}

// insertFractional inserts a fractional-second field
// after the seconds field of a pattern.
func insertFractional(pattern string, length int, decimalSep string) string {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return pattern
	}
	for i, p := range parts {
		if !p.literal && p.field == 's' {
			ins := []ppart{{literal: true, lit: decimalSep, raw: decimalSep}, {field: 'S', count: length}}
			parts = append(parts[:i+1], append(ins, parts[i+1:]...)...)
			return renderParts(parts)
		}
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
			adj := e.adjustedField(typ, skelField{p.field, p.count}, sf, sfAll, p.count, false)
			parts[i] = ppart{field: adj.char, count: adj.len}
		}
		return renderParts(parts)
	}
	return appendFieldPattern(typ, sf)
}

// appendWithPattern appends a sub-pattern for one
// field type to a pattern using the locale appendItems
// format, or ICU's bracketed fallback format when no
// append item exists for the field.
func (e *skelEngine) appendWithPattern(pattern string, typ fieldType, fieldPat string, timePart bool) string {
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
// part (date or time fields), following ICU
// getBestAppending: the best candidate is adjusted,
// then missing fields are matched as a sub-skeleton
// and appended with the append format of the highest
// covered field, until no field is missing.
func (e *skelEngine) matchPart(sf *skeletonFields, skel map[fieldType]skelField, timePart bool) (string, error) {
	if len(skel) == 0 {
		return "", nil
	}
	best, missing, _ := e.bestCandidate(sf, skel)
	if best.countVariant {
		return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
	}
	pattern := e.adjustCandidate(best, sf, skel, timePart)
	fracBit := 1 << icuFieldIndex[typeFractional]
	secondBit := 1 << icuFieldIndex[typeSecond]
	for missing != 0 {
		if missing&fracBit != 0 && missing&secondBit == 0 {
			if inserted := insertFractional(pattern, skel[typeFractional].len, e.decimalSep); inserted != pattern {
				pattern = inserted
				missing &^= fracBit
				continue
			}
		}
		subSkel := map[fieldType]skelField{}
		for typ, f := range effectiveFields(skel, !sf.fromJ, true) {
			if missing&(1<<icuFieldIndex[typ]) != 0 {
				subSkel[typ] = f
			}
		}
		sub, subMissing, _ := e.bestCandidate(sf, subSkel)
		if sub.countVariant {
			return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
		}
		subPattern := e.adjustCandidate(sub, sf, skel, timePart)
		covered := missing &^ subMissing
		if covered == 0 {
			// The sub-candidate covered no missing
			// field; append the highest missing
			// field directly.
			typ := highestFieldType(missing)
			subPattern = e.appendPatternFor(typ, skel[typ], sf)
			covered = 1 << icuFieldIndex[typ]
			subMissing = missing &^ covered
		}
		pattern = e.appendWithPattern(pattern, highestFieldType(covered), subPattern, timePart)
		missing = subMissing
	}
	if wf, ok := skel[typeWeekday]; ok && (wf.char == 'e' || wf.char == 'c') && wf.len >= 3 {
		pattern = stripWeekdayParens(pattern)
	}
	return pattern, nil
}

// highestFieldType returns the field type with the
// highest ICU field index set in a field mask.
func highestFieldType(mask int) fieldType {
	best := typeEra
	for typ := fieldType(0); typ < typeCount; typ++ {
		if mask&(1<<icuFieldIndex[typ]) != 0 {
			best = typ
		}
	}
	return best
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
	key := loc.Tag() + "|" + loc.Calendar() + "\x00" + skeleton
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
	e := skelEngineFor(loc)
	cDayPeriod := byte('a')
	if dp := loc.CalendarData().DayPeriods[0]; dp[0] == "am" && dp[1] == "pm" {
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
	best, missing, extra := e.bestCandidate(sf, sf.fields)
	if missing == 0 && extra == 0 {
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
		combining = loc.CalendarData().AtTimeFmt[style]
	} else {
		combining = loc.CalendarData().DateTimeFmt[style]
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
	key := loc.Tag() + "|" + loc.Calendar() + "\x00" + skeleton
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
