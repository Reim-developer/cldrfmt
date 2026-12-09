package datetime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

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
		if _, ok := fields[fieldTypeOf[c]]; !ok {
			fields[fieldTypeOf[c]] = skelField{char: c, len: j - i}
		}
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
			// ICU admits the related-year and cyclic-year
			// combination: r with U or y keeps the first
			// field and ignores the second.
			if (prev.char == 'r' && (c == 'U' || c == 'y')) || ((prev.char == 'U' || prev.char == 'y') && c == 'r') {
				continue
			}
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
// matching. Its matcher fields are the fields ICU
// builds a DateTimeMatcher from: the available-format
// key fields for available formats, and the pattern
// fields for standard and canonical patterns.
type candidate struct {
	pattern       string
	parts         []ppart
	fields        map[fieldType]skelField // fields present in the pattern
	matcherFields map[fieldType]skelField // matcher fields, with implied fields applied
	specified     bool                    // skeleton was specified (available format)
	countVariant  bool                    // plural-count available format (yw, MMMMW)
	base          string                  // ICU base pattern of the matcher
	sig           string                  // matcher field signature
	replaced      bool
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

// matcherFieldsOf applies the ICU DateTimeMatcher
// field implications to raw fields: a fractional
// second with a minute field implies a seconds field,
// a 12-hour field implies an am/pm day period, and a
// 24-hour field clears the day period. The second
// result reports whether the day period was added by
// implication.
func matcherFieldsOf(raw map[fieldType]skelField) (map[fieldType]skelField, bool) {
	out := make(map[fieldType]skelField, len(raw)+2)
	for typ, f := range raw {
		out[typ] = f
	}
	if _, hasMin := out[typeMinute]; hasMin {
		if _, hasFrac := out[typeFractional]; hasFrac {
			if _, hasSec := out[typeSecond]; !hasSec {
				out[typeSecond] = skelField{'s', 1}
			}
		}
	}
	addedDP := false
	if hf, ok := out[typeHour]; ok {
		if hf.char == 'h' || hf.char == 'K' {
			if _, hasDP := out[typeDayPeriod]; !hasDP {
				out[typeDayPeriod] = skelField{'a', 1}
				addedDP = true
			}
		} else {
			delete(out, typeDayPeriod)
		}
	}
	return out, addedDP
}

// baseFieldLen returns the length of a field in an ICU
// base pattern: the default length of the field's type
// entry, reduced to 1 for the G, E, z, v, and Q symbols.
func baseFieldLen(f skelField) int {
	switch f.char {
	case 'G', 'E', 'z', 'v', 'Q':
		return 1
	case 'U', 'a', 'b', 'B':
		if f.len <= 3 {
			return 1
		}
		if f.len == 4 {
			return 4
		}
		return 5
	case 'q', 'M', 'L':
		if f.len <= 2 {
			return 1
		}
		if f.len == 3 {
			return 3
		}
		if f.len == 4 {
			return 4
		}
		return 5
	case 'c', 'e':
		if f.len <= 2 {
			return 1
		}
		if f.len == 3 {
			return 3
		}
		if f.len == 4 {
			return 4
		}
		if f.len == 5 {
			return 5
		}
		return 6
	case 'd':
		if f.len <= 2 {
			return 1
		}
		return 3
	case 'Z':
		if f.len <= 3 {
			return 1
		}
		if f.len == 4 {
			return 4
		}
		return 5
	case 'O':
		if f.len == 1 {
			return 1
		}
		return 4
	case 'V':
		if f.len <= 4 {
			return f.len
		}
		return 4
	case 'X', 'x':
		if f.len == 1 {
			return 1
		}
		if f.len == 2 {
			return 2
		}
		return 4
	}
	return 1
}

// typeByICUIndex maps an ICU SkeletonFields index to
// its field type.
var typeByICUIndex = func() [16]fieldType {
	var out [16]fieldType
	for typ := fieldType(0); typ < typeCount; typ++ {
		out[icuFieldIndex[typ]] = typ
	}
	return out
}()

// basePatternOf renders the ICU base pattern of matcher
// fields: each field at its base length in ICU field
// index order, omitting a day period added by
// implication.
func basePatternOf(fields map[fieldType]skelField, addedDP bool) string {
	var b strings.Builder
	for idx := 0; idx < 16; idx++ {
		if idx == icuFieldIndex[typeDayPeriod] && addedDP {
			continue
		}
		if f, ok := fields[typeByICUIndex[idx]]; ok {
			b.WriteString(strings.Repeat(string(f.char), baseFieldLen(f)))
		}
	}
	return b.String()
}

func makeCandidate(pattern string, keyFields map[fieldType]skelField, specified bool) (*candidate, error) {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return nil, err
	}
	mf, addedDP := matcherFieldsOf(keyFields)
	return &candidate{
		pattern:       pattern,
		parts:         parts,
		fields:        patternFields(parts),
		matcherFields: mf,
		specified:     specified,
		base:          basePatternOf(mf, addedDP),
		sig:           keySignature(mf),
	}, nil
}

// poolBuilder registers candidates under the ICU
// addPatternWithSkeleton conflict rules.
type poolBuilder struct {
	bySig  map[string]*candidate
	byBase map[string]*candidate
	list   []*candidate
}

func (p *poolBuilder) register(c *candidate, override bool) {
	if eb, ok := p.byBase[c.base]; ok {
		if eb.specified {
			if !(c.specified && override) {
				return
			}
		} else if !override {
			return
		}
	}
	if ex, ok := p.bySig[c.sig]; ok {
		if !(override && c.specified && !ex.specified) {
			return
		}
		ex.replaced = true
	}
	p.bySig[c.sig] = c
	p.byBase[c.base] = c
	p.list = append(p.list, c)
}

type skelEngine struct {
	loc        locale.Locale
	sd         *cldrdata.SkeletonData
	candidates []*candidate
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

// afBaseKey strips count and alt suffixes from an
// available-format key.
func afBaseKey(key string) string {
	if i := strings.Index(key, "-count-"); i >= 0 {
		return key[:i]
	}
	if i := strings.Index(key, "-alt-"); i >= 0 {
		return key[:i]
	}
	return key
}

func buildSkelEngine(loc locale.Locale) *skelEngine {
	base := cldrdata.Skeletons[loc.Data().Tag]
	cd := loc.CalendarData()
	sd := cldrdata.SkeletonData{
		AvailableFormats: cd.AvailableFormats,
		AppendItems:      cd.AppendItems,
		FieldNames:       base.FieldNames,
		PreferredHour:    base.PreferredHour,
		AllowedHours:     base.AllowedHours,
	}
	e := &skelEngine{loc: loc, sd: &sd, decimalSep: "."}
	if nd, ok := cldrdata.Numbers[loc.Tag()]; ok && nd.Symbols.Decimal != "" {
		e.decimalSep = nd.Symbols.Decimal
	}
	pool := &poolBuilder{bySig: map[string]*candidate{}, byBase: map[string]*candidate{}}
	// Canonical single-field patterns register first,
	// as in ICU.
	for _, pat := range []string{"G", "y", "Q", "M", "w", "W", "E", "d", "D", "F", "a", "H", "m", "s", "S", "v"} {
		kf, err := parseSkeletonFields(pat)
		if err != nil {
			continue
		}
		if c, err := makeCandidate(pat, kf, false); err == nil {
			pool.register(c, false)
		}
	}
	// Standard date and time patterns register next,
	// full to short.
	for i := 0; i < 4; i++ {
		if pat := cd.DateFormats[i]; pat != "" {
			if c, err := makeCandidate(pat, patternFieldsOf(pat), false); err == nil {
				pool.register(c, false)
			}
		}
	}
	for i := 0; i < 4; i++ {
		if pat := cd.TimeFormats[i]; pat != "" {
			if c, err := makeCandidate(pat, patternFieldsOf(pat), false); err == nil {
				pool.register(c, false)
			}
		}
	}
	// Available formats register last with override, in
	// ICU candidate order. Plural-count variants of one
	// key register once, as a count-variant candidate.
	keys := candidateOrder(sd.AvailableFormats)
	seenCount := map[string]bool{}
	for _, k := range keys {
		if strings.Contains(k, "-alt-") {
			continue
		}
		baseKey := afBaseKey(k)
		countVariant := strings.Contains(k, "-count-")
		if countVariant {
			if seenCount[baseKey] {
				continue
			}
			seenCount[baseKey] = true
		}
		kf, err := parseSkeletonFields(baseKey)
		if err != nil {
			continue
		}
		c, err := makeCandidate(sd.AvailableFormats[k], kf, true)
		if err != nil {
			continue
		}
		c.countVariant = countVariant
		pool.register(c, true)
	}
	for _, c := range pool.list {
		if !c.replaced {
			e.candidates = append(e.candidates, c)
		}
	}
	// ICU candidate order: TreeMap order over matcher
	// fields.
	sort.SliceStable(e.candidates, func(i, j int) bool {
		return icuKeyLess(e.candidates[i].matcherFields, e.candidates[j].matcherFields)
	})
	return e
}

// patternFieldsOf parses a pattern and returns its
// fields, for standard candidate matcher fields.
func patternFieldsOf(pattern string) map[fieldType]skelField {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return map[fieldType]skelField{}
	}
	return patternFields(parts)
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

// typeValOf returns the ICU type value of a field
// type in matcher fields, or 0 when absent.
func typeValOf(fields map[fieldType]skelField, typ fieldType) int {
	if f, ok := fields[typ]; ok {
		return typeValue(f)
	}
	return 0
}

// distance scores a candidate against skeleton matcher
// fields under a field mask, following ICU
// DateTimeMatcher.getDistance: per field type, the
// skeleton type value is forced to 0 outside the mask;
// equal values contribute 0, a zero skeleton value
// against a candidate field contributes 65536 (extra),
// a zero candidate value against a skeleton field
// contributes 4096 (missing), and otherwise the
// absolute type-value difference. The second and third
// results are the missing- and extra-field masks.
func distance(skel map[fieldType]skelField, c *candidate, mask int) (int, int, int) {
	dist := 0
	missing := 0
	extra := 0
	for idx := 0; idx < 16; idx++ {
		typ := typeByICUIndex[idx]
		sType := 0
		if mask&(1<<idx) != 0 {
			sType = typeValOf(skel, typ)
		}
		cType := typeValOf(c.matcherFields, typ)
		switch {
		case sType == cType:
		case sType == 0:
			dist += 65536
			extra |= 1 << idx
		case cType == 0:
			dist += 4096
			missing |= 1 << idx
		default:
			d := sType - cType
			if d < 0 {
				d = -d
			}
			dist += d
		}
	}
	return dist, missing, extra
}

// yearLengthCompatible reports whether a candidate can
// serve the skeleton year, following ICU
// yearLengthIsCompatible: when both years are numeric,
// a candidate year of length 2 requires a skeleton
// year of length 2.
func yearLengthCompatible(skel map[fieldType]skelField, c *candidate) bool {
	if typeValOf(skel, typeYear) <= 0 || typeValOf(c.matcherFields, typeYear) <= 0 {
		return true
	}
	if c.matcherFields[typeYear].len != 2 {
		return true
	}
	return skel[typeYear].len == 2
}

// bestRaw returns the best candidate for skeleton
// matcher fields under a field mask, following ICU
// getBestRaw: candidates iterate in ICU candidate
// order; a later candidate replaces the best only on a
// strictly smaller distance, or on an equal distance
// with a larger missing-field mask, and selection stops
// at distance zero. The second and third results are
// the best candidate missing- and extra-field masks.
func (e *skelEngine) bestRaw(skel map[fieldType]skelField, mask int) (*candidate, int, int) {
	var best *candidate
	bestDist := int(^uint(0) >> 1)
	bestMissing := -1 << 31
	missing := 0
	extra := 0
	for _, c := range e.candidates {
		if !yearLengthCompatible(skel, c) {
			continue
		}
		d, m, x := distance(skel, c, mask)
		if d < bestDist || (d == bestDist && m > bestMissing) {
			bestDist = d
			bestMissing = m
			missing = m
			extra = x
			best = c
			if d == 0 {
				break
			}
		}
	}
	return best, missing, extra
}

// adjustPattern adjusts a candidate pattern to the
// skeleton, following ICU adjustFieldTypes: literals
// pass through; a field whose type the skeleton does
// not request is kept as written; a requested field
// takes the skeleton length and character subject to
// the ICU exceptions (hour, minute, and second keep
// the pattern length; month, hour, and weekday keep
// the pattern character; year keeps the pattern
// character unless the skeleton requests Y; for
// available formats the pattern length is kept when
// the candidate key length equals the skeleton length
// or when the pattern and skeleton fields differ in
// numeric form, except for c and e weekday
// requests; hour characters map to the locale default
// hour style). When fixFractional is set, the seconds
// field gains the locale decimal separator and the
// skeleton fractional-second field.
func (e *skelEngine) adjustPattern(pattern string, c *candidate, sf *skeletonFields, skel map[fieldType]skelField, fixFractional bool) string {
	parts, err := parsePatternParts(pattern)
	if err != nil {
		return pattern
	}
	var b strings.Builder
	for _, part := range parts {
		if part.literal {
			b.WriteString(part.raw)
			continue
		}
		typ := fieldTypeOf[part.field]
		idx := icuFieldIndex[typ]
		if fixFractional && idx == icuFieldIndex[typeSecond] {
			b.WriteString(strings.Repeat(string(part.field), part.count))
			b.WriteString(e.decimalSep)
			if ff, ok := skel[typeFractional]; ok {
				b.WriteString(strings.Repeat(string(ff.char), ff.len))
			}
			continue
		}
		sfld, ok := skel[typ]
		if !ok {
			b.WriteString(strings.Repeat(string(part.field), part.count))
			continue
		}
		skelChar := sfld.char
		skelLen := sfld.len
		if skelChar == 'E' && skelLen < 3 {
			skelLen = 3
		}
		outLen := skelLen
		switch idx {
		case icuFieldIndex[typeHour], icuFieldIndex[typeMinute], icuFieldIndex[typeSecond]:
			outLen = part.count
		default:
			if c.specified && skelChar != 'c' && skelChar != 'e' {
				candLen := 0
				if cf, ok := c.matcherFields[typ]; ok {
					candLen = cf.len
				}
				patNumeric := typeValue(skelField{part.field, part.count}) > 0
				skelNumeric := typeValue(sfld) > 0
				if candLen == skelLen || patNumeric != skelNumeric {
					outLen = part.count
				}
			}
		}
		var outChar byte
		switch idx {
		case icuFieldIndex[typeHour], icuFieldIndex[typeMonth], icuFieldIndex[typeWeekday]:
			outChar = part.field
		case icuFieldIndex[typeYear]:
			if skelChar == 'Y' {
				outChar = 'Y'
			} else {
				outChar = part.field
			}
		default:
			outChar = skelChar
		}
		if outChar == 'E' && outLen < 3 {
			outChar = 'e'
		}
		if idx == icuFieldIndex[typeHour] {
			def := sf.preferred
			switch {
			case sf.fromJ || skelChar == def:
				outChar = def
			case skelChar == 'h' && def == 'K':
				outChar = 'K'
			case skelChar == 'H' && def == 'k':
				outChar = 'k'
			case skelChar == 'k' && def == 'H':
				outChar = 'H'
			case skelChar == 'K' && def == 'h':
				outChar = 'h'
			}
		}
		b.WriteString(strings.Repeat(string(outChar), outLen))
	}
	return b.String()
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
func appendItemName(typ fieldType) string {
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

// appendWithPattern appends a sub-pattern for one
// field type to a pattern using the locale appendItems
// format for the type, or the ICU default bracketed
// append format when the locale defines none.
func (e *skelEngine) appendWithPattern(pattern string, typ fieldType, fieldPat string) string {
	if pattern == "" {
		return fieldPat
	}
	name := "'" + strings.ReplaceAll(e.fieldDisplayName(typ), "'", "''") + "'"
	format := "{0} \u251c{2}: {1}\u2524"
	if item := appendItemName(typ); item != "" {
		if f, ok := e.sd.AppendItems[item]; ok {
			format = f
		}
	}
	return strings.NewReplacer("{0}", pattern, "{1}", fieldPat, "{2}", name).Replace(format)
}

// getBestAppending returns the best pattern for the
// skeleton field types in mask, following ICU
// getBestAppending: the best candidate under the mask
// is adjusted, then missing fields are matched under
// the missing-field mask and appended with the append
// format of the highest covered field type, until no
// field in the mask is missing. A missing fractional
// second whose seconds field is present is inserted
// after the seconds field instead.
func (e *skelEngine) getBestAppending(sf *skeletonFields, skel map[fieldType]skelField, mask int) (string, error) {
	if mask == 0 {
		return "", nil
	}
	best, missing, _ := e.bestRaw(skel, mask)
	if best == nil {
		return "", nil
	}
	if best.countVariant {
		return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
	}
	result := e.adjustPattern(best.pattern, best, sf, skel, false)
	for missing != 0 {
		if missing&24576 == 16384 && mask&24576 == 24576 {
			result = e.adjustPattern(result, best, sf, skel, true)
			missing &^= 16384
			continue
		}
		sub, subMissing, _ := e.bestRaw(skel, missing)
		if sub == nil {
			break
		}
		if sub.countVariant {
			return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
		}
		subPattern := e.adjustPattern(sub.pattern, sub, sf, skel, false)
		covered := missing &^ subMissing
		if covered == 0 {
			typ := highestFieldType(missing)
			subPattern = appendFieldPattern(typ, skel[typ])
			covered = 1 << icuFieldIndex[typ]
			subMissing = missing &^ covered
		}
		result = e.appendWithPattern(result, highestFieldType(covered), subPattern)
		missing = subMissing
	}
	return result, nil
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
	skel, _ := matcherFieldsOf(sf.fields)
	best, missing, extra := e.bestRaw(skel, -1)
	if best != nil && best.countVariant {
		return "", &SkeletonError{Skeleton: sf.original, Offset: 0, Msg: "week field combination matches a plural-count format"}
	}
	if best != nil && missing == 0 && extra == 0 {
		return e.adjustPattern(best.pattern, best, sf, skel, false), nil
	}
	fieldMask := 0
	for typ := range skel {
		fieldMask |= 1 << icuFieldIndex[typ]
	}
	datePattern, err := e.getBestAppending(sf, skel, fieldMask&1023)
	if err != nil {
		return "", err
	}
	timePattern, err := e.getBestAppending(sf, skel, fieldMask&64512)
	if err != nil {
		return "", err
	}
	if datePattern == "" {
		return timePattern, nil
	}
	if timePattern == "" {
		return datePattern, nil
	}
	// ICU selects the combining style from the canonical
	// skeleton: a wide month with a weekday is full, a
	// wide month alone is long, an abbreviated month is
	// medium, and anything else is short.
	style := Short
	if mf, ok := skel[typeMonth]; ok {
		switch mf.len {
		case 4:
			if _, hasWeekday := skel[typeWeekday]; hasWeekday {
				style = Full
			} else {
				style = Long
			}
		case 3:
			style = Medium
		}
	}
	combining := loc.CalendarData().AtTimeFmt[style]
	return strings.NewReplacer("{1}", datePattern, "{0}", timePattern).Replace(combining), nil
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
