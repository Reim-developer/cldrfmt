package datetime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// ErrParse reports a datetime parse failure.
var ErrParse = errors.New("datetime: parse error")

// ParseError describes a parse failure at a byte offset
// in the input.
type ParseError struct {
	Pos    int // byte offset of the failure within the input
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("datetime: parse error at offset %d: %s", e.Pos, e.Reason)
}

// Is reports whether target is ErrParse.
func (e *ParseError) Is(target error) bool { return target == ErrParse }

// Parse parses value with the compiled pattern and
// returns the resulting time in UTC. The semantics
// mirror ICU SimpleDateFormat parsing: fields are
// resolved leniently, unset fields take the defaults
// of 1970-01-01 00:00:00, two-digit years use the
// ICU 80/20 pivot window, and text after the last
// pattern item is ignored. The calendar is the
// proleptic Gregorian calendar; ICU's hybrid
// Julian/Gregorian cutover before 1582-10-15 is not
// reproduced.
func (f *Formatter) Parse(value string) (time.Time, error) {
	return f.ParseIn(value, time.UTC)
}

// ParseIn parses value with the compiled pattern,
// interpreting local fields without an explicit zone
// in loc. The returned time carries the parsed zone
// when the pattern supplies one, and loc otherwise.
func (f *Formatter) ParseIn(value string, loc *time.Location) (time.Time, error) {
	t, _, err := f.ParsePrefix(value, loc)
	return t, err
}

// ParsePrefix parses a prefix of value and returns the
// time and the number of input bytes consumed. A
// ParseError carries the byte offset of the failure.
func (f *Formatter) ParsePrefix(value string, loc *time.Location) (time.Time, int, error) {
	if loc == nil {
		loc = time.UTC
	}
	p := &parser{f: f, d: f.loc.Data(), cd: f.cd, cal: f.cal, input: value, loc: loc}
	return p.run()
}

// ParseDate parses value with the locale's CLDR
// standard date format for the style, in UTC.
func ParseDate(loc locale.Locale, style Style, value string) (time.Time, error) {
	f, err := standard(loc, 0, style)
	if err != nil {
		return time.Time{}, err
	}
	return f.Parse(value)
}

// ParseTime parses value with the locale's CLDR
// standard time format for the style, in UTC.
func ParseTime(loc locale.Locale, style Style, value string) (time.Time, error) {
	f, err := standard(loc, 1, style)
	if err != nil {
		return time.Time{}, err
	}
	return f.Parse(value)
}

// ParseDateTime parses value with the locale's CLDR
// standard date and time formats combined by the
// atTime combining pattern, in UTC.
func ParseDateTime(loc locale.Locale, dateStyle, timeStyle Style, value string) (time.Time, error) {
	dateF, err := standard(loc, 0, dateStyle)
	if err != nil {
		return time.Time{}, err
	}
	timeF, err := standard(loc, 1, timeStyle)
	if err != nil {
		return time.Time{}, err
	}
	combined := strings.Replace(loc.CalendarData().AtTimeFmt[dateStyle], "{1}", dateF.pattern, 1)
	combined = strings.Replace(combined, "{0}", timeF.pattern, 1)
	f, err := Compile(loc, combined)
	if err != nil {
		return time.Time{}, err
	}
	return f.Parse(value)
}

// pfield is one parsed calendar field with the order
// in which it was set; resolution follows ICU
// Calendar stamp semantics.
type pfield struct {
	v     int64
	set   bool
	stamp int
}

type parser struct {
	f     *Formatter
	d     *cldrdata.Locale
	cd    *cldrdata.CalendarData
	cal   *calEngine
	input string
	loc   *time.Location

	stamp int

	// monthKind records how the month field was set
	// (numeric, name, or quarter); Hebrew month
	// resolution depends on it. monthLeap records a
	// Chinese leap-month marker.
	monthKind monthKind
	monthLeap bool

	era         pfield // 0 = BC, 1 = AD
	yoe         pfield // year of era (y, U)
	yoePivot    bool
	yoeYY       int64
	weekYear    pfield
	wyPivot     bool
	wyYY        int64
	extYear     pfield // u, r
	month       pfield // 0-based
	day         pfield
	dayOfYear   pfield
	weekOfYear  pfield
	weekOfMonth pfield
	dowInMonth  pfield
	weekday     pfield // Sunday = 0

	hod    pfield
	hour   pfield
	ampm   pfield // 0 = AM, 1 = PM
	minute pfield
	second pfield
	millis pfield

	millisInDay pfield
	julianDay   pfield

	zoneSet    bool
	zoneFixed  bool
	zoneOffset int
	zoneID     string
	zoneDST    bool // specific-name daylight flag
	zoneNamed  bool // specific name: offset from name

	dayPeriodSet bool
	dayPeriodMid float64
}

func (p *parser) set(f *pfield, v int64) {
	p.stamp++
	f.v = v
	f.set = true
	f.stamp = p.stamp
}

func (p *parser) run() (time.Time, int, error) {
	parts := p.f.parts
	pos := 0
	runStart := -1
	firstCount := 0
	runPos := 0
	var snap parser
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if part.kind == partLiteral {
			runStart = -1
			np, ok := p.matchLiteral(part.literal, pos, i)
			if !ok {
				return time.Time{}, 0, &ParseError{Pos: np, Reason: "literal mismatch"}
			}
			pos = np
			continue
		}
		numeric := isNumericParseField(part.field, part.count)
		if runStart < 0 && numeric && i+1 < len(parts) &&
			parts[i+1].kind == partField && isNumericParseField(parts[i+1].field, parts[i+1].count) {
			runStart = i
			firstCount = part.count
			runPos = pos
			snap = *p
		}
		if runStart >= 0 {
			count := part.count
			if i == runStart {
				count = firstCount
			}
			np, perr := p.parseField(part, count, true, pos)
			if perr != nil {
				firstCount--
				if firstCount == 0 {
					return time.Time{}, 0, perr
				}
				*p = snap
				pos = runPos
				i = runStart - 1
				continue
			}
			pos = np
			continue
		}
		np, perr := p.parseField(part, part.count, false, pos)
		if perr != nil {
			if part.field == 'G' {
				// An unmatched era is optional while
				// input remains, unless a field follows
				// it directly; at end of input the era
				// is required, as in ICU.
				if np >= len(p.input) {
					return time.Time{}, 0, perr
				}
				if i+1 < len(parts) && parts[i+1].kind == partField {
					return time.Time{}, 0, perr
				}
				if i+1 < len(parts) && isAllWhitespace(parts[i+1].literal) {
					i++
				}
				continue
			}
			return time.Time{}, 0, perr
		}
		pos = np
	}
	// A trailing period after a final text field is
	// consumed, as in ICU.
	if pos < len(p.input) && p.input[pos] == '.' && len(parts) > 0 {
		last := parts[len(parts)-1]
		if last.kind == partField && !isNumericParseField(last.field, last.count) {
			pos++
		}
	}
	t, ok := p.resolve()
	if !ok {
		return time.Time{}, 0, &ParseError{Pos: pos, Reason: "date out of supported range"}
	}
	return t, pos, nil
}

// isNumericField reports whether the field parses as a
// number at the given count, mirroring ICU
// SimpleDateFormat.isNumeric.
func isNumericParseField(c byte, count int) bool {
	if strings.IndexByte("ADdFgHhKkmrSsuWwYy", c) >= 0 {
		return true
	}
	return count <= 2 && strings.IndexByte("ceLMQq", c) >= 0
}

func isDateField(c byte) bool {
	return strings.IndexByte("GyYMLdDEecQqwWFgUur", c) >= 0
}

func isAllWhitespace(s string) bool {
	for _, r := range s {
		if !isSpaceRune(r) {
			return false
		}
	}
	return len(s) > 0
}

func isSpaceRune(r rune) bool { return unicode.IsSpace(r) }

func isPatternSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85:
		return true
	}
	return false
}

func (p *parser) skipSpace(pos int) int {
	for pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[pos:])
		if !isSpaceRune(r) {
			break
		}
		pos += size
	}
	return pos
}

// matchLiteral matches one pattern literal at pos,
// mirroring ICU matchLiteral: pattern whitespace
// matches any run of input whitespace (including
// none for space and period), a period in the input
// after a text field is skipped, and a partially
// matched literal still matches.
func (p *parser) matchLiteral(lit string, pos int, partIdx int) (int, bool) {
	litRunes := []rune(lit)
	start := pos
	li := 0
	for li < len(litRunes) && pos < len(p.input) {
		pc := litRunes[li]
		tc, size := utf8.DecodeRuneInString(p.input[pos:])
		if isSpaceRune(pc) && isSpaceRune(tc) {
			for li+1 < len(litRunes) && isSpaceRune(litRunes[li+1]) {
				li++
			}
			for pos+size < len(p.input) {
				nr, ns := utf8.DecodeRuneInString(p.input[pos+size:])
				if !isSpaceRune(nr) {
					break
				}
				size += ns
			}
			li++
			pos += size
			continue
		}
		if pc == tc {
			li++
			pos += size
			continue
		}
		if tc == '.' && pos == start && partIdx > 0 {
			prev := p.f.parts[partIdx-1]
			if prev.kind == partField && !isNumericParseField(prev.field, prev.count) {
				pos += size
				continue
			}
		}
		if pc == ' ' || pc == '.' {
			li++
			continue
		}
		if pos == start {
			break
		}
		li++
	}
	if li == len(litRunes) {
		return pos, true
	}
	// A literal between a date field and a time field
	// matches input whitespace alone.
	parts := p.f.parts
	if partIdx > 0 && partIdx+1 < len(parts) {
		prev, next := parts[partIdx-1], parts[partIdx+1]
		if prev.kind == partField && next.kind == partField &&
			isDateField(prev.field) != isDateField(next.field) {
			np := start
			for np < len(p.input) {
				r, size := utf8.DecodeRuneInString(p.input[np:])
				if !isPatternSpace(r) {
					break
				}
				np += size
			}
			if np > start {
				return np, true
			}
		}
	}
	return pos, false
}

// digitValue returns the value of a decimal digit
// rune, or -1.
func digitValue(r rune) int {
	if r >= '0' && r <= '9' {
		return int(r - '0')
	}
	if !unicode.IsDigit(r) {
		return -1
	}
	for _, rg := range unicode.Nd.R16 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) / int(rg.Stride) % 10
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) / int(rg.Stride) % 10
		}
	}
	return -1
}

// parseNumber parses an integer at pos. In obeyCount
// mode exactly count digits are consumed (further
// digits are truncated away); otherwise an optional
// minus sign and all consecutive digits are consumed.
// The value wraps to int32 as ICU Number.intValue
// does, saturating when the digit string overflows
// int64.
func (p *parser) parseNumber(pos int, obey bool, count int) (value int32, digits int, newPos int, ok bool) {
	start := pos
	neg := false
	if obey {
		if utf8.RuneCountInString(p.input[pos:]) < count {
			return 0, 0, pos, false
		}
	} else {
		// ICU number parsing skips bidi marks (LRM,
		// RLM) ahead of a number; an Arabic letter
		// mark (U+061C) ahead of digits acts as a
		// minus sign in ICU's Arabic number parsing.
		for pos < len(p.input) {
			r, size := utf8.DecodeRuneInString(p.input[pos:])
			if r != '\u200e' && r != '\u200f' && r != '\u061c' {
				break
			}
			if r == '\u061c' {
				neg = true
			}
			pos += size
		}
		if np, ok := p.parseSign(pos); ok {
			neg = true
			pos = np
		}
	}
	if !obey && p.f.numOverride != "" {
		var v, np int
		var ok bool
		if p.f.numOverride == "hanidec" {
			v, np, ok = hanidecParse(p.input, pos)
		} else {
			v, np, ok = hebrParse(p.input, pos)
		}
		if ok {
			if neg {
				v = -v
			}
			return int32(v), utf8.RuneCountInString(p.input[pos:np]), np, true
		}
	}
	var iv int64
	var fv float64
	overflow := false
	consumed := 0 // bytes of the first count digits in obey mode
	for pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[pos:])
		dv := digitValue(r)
		if dv < 0 {
			break
		}
		digits++
		if !overflow {
			if iv > (1<<63-1-9)/10 {
				overflow = true
				fv = float64(iv)
			} else {
				iv = iv*10 + int64(dv)
			}
		}
		if overflow {
			fv = fv*10 + float64(dv)
		}
		pos += size
		if obey && digits == count {
			consumed = pos
		}
	}
	if digits == 0 {
		return 0, 0, start, false
	}
	if obey {
		f := float64(iv)
		if overflow {
			f = fv
		}
		for i := count; i < digits; i++ {
			f /= 10
		}
		return int32FromDouble(f), count, consumed, true
	}
	if overflow {
		v := int32FromDouble(fv)
		if neg {
			v = -v
		}
		return v, digits, pos, true
	}
	v := int32(iv)
	if neg {
		v = -v
	}
	return v, digits, pos, true
}

// parseSign consumes a locale minus sign at pos: the
// ASCII hyphen where the locale minus sign is the
// hyphen, otherwise U+2212 with an optional bidi
// control prefix, as ICU DateNumberFormat accepts.
// U+2212 is accepted in every locale, as ICU accepts
// it as a minus equivalent.
func (p *parser) parseSign(pos int) (int, bool) {
	if p.d.MinusSign == "-" {
		if pos < len(p.input) && p.input[pos] == '-' {
			return pos + 1, true
		}
		if strings.HasPrefix(p.input[pos:], "−") {
			return pos + len("−"), true
		}
		return pos, false
	}
	np := pos
	matched := false
	if p.d.MinusSign != "" && strings.HasPrefix(p.input[np:], p.d.MinusSign) {
		np += len(p.d.MinusSign)
		matched = true
	}
	for np < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[np:])
		if r == 0x061C || r == 0x200E || r == 0x200F {
			np += size
			continue
		}
		break
	}
	if np < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[np:])
		if r == 0x2212 {
			return np + size, true
		}
	}
	if matched {
		return np, true
	}
	return pos, false
}

func int32FromDouble(f float64) int32 {
	if f != f {
		return 0
	}
	if f >= 2147483647 {
		return 2147483647
	}
	if f <= -2147483648 {
		return -2147483648
	}
	return int32(f)
}

// parseField parses one field at pos.
func (p *parser) parseField(part part, count int, obey bool, pos int) (int, *ParseError) {
	itemStart := pos
	pos = p.skipSpace(pos)
	if pos >= len(p.input) {
		return pos, &ParseError{Pos: itemStart, Reason: "unexpected end of input"}
	}
	start := pos
	field := part.field
	if isNumericParseField(field, count) {
		if field == 'y' && p.f.japaneseGannen && strings.HasPrefix(p.input[pos:], "元") {
			p.setNumeric(field, count, 1, 1)
			return pos + len("元"), nil
		}
		if (field == 'M' || field == 'L') && p.cal.kind == kindChinese {
			if np, ok := p.parseChineseNumericMonth(field, count, obey, pos); ok {
				return np, nil
			}
		}
		v, digits, np, ok := p.parseNumber(pos, obey, count)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected number"}
		}
		p.setNumeric(field, count, v, digits)
		return np, nil
	}
	switch field {
	case 'G':
		if len(p.cd.ErasAbbr) == 0 && len(p.cd.ErasNames) == 0 && len(p.cd.ErasNarrow) == 0 {
			// Calendars without era names (Chinese)
			// parse the era as a decimal number.
			v, _, np, ok := p.parseNumber(pos, false, 0)
			if !ok {
				return pos, &ParseError{Pos: start, Reason: "expected era number"}
			}
			p.set(&p.era, int64(v))
			return np, nil
		}
		// Era names parse across widths: ICU symbol
		// sets fall back to the abbreviated names
		// where a width is undefined.
		c, np, ok := p.matchCandidates(eraCands(p.cd.ErasAbbr, p.cd.ErasNames, p.cd.ErasNarrow), pos)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected era name"}
		}
		p.set(&p.era, int64(c.idx))
		return np, nil
	case 'M', 'L':
		if field == 'L' {
			// Standalone month text fields accept a
			// leading number first (ICU
			// PARSE_ALLOW_NUMERIC for L).
			if p.cal.kind == kindChinese {
				if np, ok := p.parseChineseNumericMonth(field, count, false, pos); ok {
					return np, nil
				}
			}
			if v, digits, np, ok := p.parseNumber(pos, false, 0); ok {
				p.setNumeric(field, count, v, digits)
				return np, nil
			}
		}
		c, np, ok := p.matchCandidates(p.monthCandidates(field), pos)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected month name"}
		}
		p.set(&p.month, int64(c.aux))
		p.monthKind = monthText
		p.monthLeap = c.leap
		return np, nil
	case 'E':
		idx, np, ok := p.matchWeekday(p.cd.DaysFormat, pos)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected weekday name"}
		}
		p.set(&p.weekday, int64(idx))
		return np, nil
	case 'e', 'c':
		days := p.cd.DaysFormat
		if field == 'c' {
			days = p.cd.DaysStand
		}
		if idx, np, ok := p.matchWeekday(days, pos); ok {
			p.set(&p.weekday, int64(idx))
			return np, nil
		}
		v, digits, np, ok := p.parseNumber(pos, false, 0)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected weekday name"}
		}
		_ = digits
		p.setNumeric(field, count, v, digits)
		return np, nil
	case 'Q', 'q':
		quarters := p.cd.QuartersFormat
		if field == 'q' {
			quarters = p.cd.QuartersStand
		}
		for _, w := range [3]int{0, 1, 2} {
			if c, np, ok := p.matchCandidates(candsOf(quarters[w][:]), pos); ok {
				p.set(&p.month, int64(c.idx*3))
				p.monthKind = monthQuarter
				p.monthLeap = false
				return np, nil
			}
		}
		v, digits, np, ok := p.parseNumber(pos, false, 0)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected quarter name"}
		}
		p.setNumeric(field, count, v, digits)
		return np, nil
	case 'a':
		if idx, np, ok := p.matchAmPm(pos); ok {
			p.set(&p.ampm, int64(idx))
			return np, nil
		}
		return pos, &ParseError{Pos: start, Reason: "expected AM/PM marker"}
	case 'b':
		if idx, np, ok := p.matchAmPm(pos); ok {
			p.set(&p.ampm, int64(idx))
			return np, nil
		}
		if np, ok := p.matchDayPeriod(pos, []int{2, 3}); ok {
			return np, nil
		}
		return pos, &ParseError{Pos: start, Reason: "expected day period name"}
	case 'B':
		if np, ok := p.matchDayPeriod(pos, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11}); ok {
			return np, nil
		}
		return pos, &ParseError{Pos: start, Reason: "expected day period name"}
	case 'U':
		if p.cal.kind == kindChinese {
			if c, np, ok := p.matchCandidates(p.cyclicCandidates(), pos); ok {
				p.set(&p.yoe, int64(c.idx+1))
				p.yoePivot = false
				return np, nil
			}
		}
		v, digits, np, ok := p.parseNumber(pos, false, 0)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "expected number"}
		}
		p.setNumeric(field, count, v, digits)
		return np, nil
	case 'z', 'Z', 'X', 'x', 'O', 'v', 'V':
		np, ok := p.parseZone(field, count, pos)
		if !ok {
			return pos, &ParseError{Pos: start, Reason: "unknown time zone"}
		}
		return np, nil
	}
	return pos, &ParseError{Pos: start, Reason: "unsupported field"}
}

func (p *parser) setNumeric(field byte, count int, v int32, digits int) {
	if p.f.numOverride == "hebr" && v > 0 && v < 1000 {
		switch field {
		case 'y', 'Y', 'u', 'r':
			// Hebrew years render modulo 1000; a
			// parsed numeral below 1000 is in the
			// current millennium.
			v += 5000
		}
	}
	switch field {
	case 'y':
		p.set(&p.yoe, int64(v))
		p.yoePivot = p.cal.pivot && count == 2 && digits == 2
		p.yoeYY = int64(v)
	case 'Y':
		p.set(&p.weekYear, int64(v))
		p.wyPivot = p.cal.pivot && count == 2 && digits == 2
		p.wyYY = int64(v)
	case 'U':
		p.set(&p.yoe, int64(v))
		p.yoePivot = false
	case 'u':
		p.set(&p.extYear, int64(v))
	case 'r':
		p.set(&p.extYear, int64(p.cal.relatedToExt(int(v))))
	case 'M', 'L':
		p.set(&p.month, int64(v)-1)
		p.monthKind = monthNumeric
		p.monthLeap = false
	case 'Q', 'q':
		p.set(&p.month, (int64(v)-1)*3)
		p.monthKind = monthQuarter
		p.monthLeap = false
	case 'd':
		p.set(&p.day, int64(v))
	case 'D':
		p.set(&p.dayOfYear, int64(v))
	case 'w':
		p.set(&p.weekOfYear, int64(v))
	case 'W':
		p.set(&p.weekOfMonth, int64(v))
	case 'F':
		p.set(&p.dowInMonth, int64(v))
	case 'e', 'c':
		p.set(&p.weekday, int64(mod7(p.f.firstDay+int(v)-1)))
	case 'H':
		p.set(&p.hod, int64(v))
	case 'k':
		if v == 24 {
			v = 0
		}
		p.set(&p.hod, int64(v))
	case 'h':
		if v == 12 {
			v = 0
		}
		p.set(&p.hour, int64(v))
	case 'K':
		p.set(&p.hour, int64(v))
	case 'm':
		p.set(&p.minute, int64(v))
	case 's':
		p.set(&p.second, int64(v))
	case 'S':
		p.set(&p.millis, int64(scaleFraction(v, digits)))
	case 'A':
		p.set(&p.millisInDay, int64(v))
	case 'g':
		p.set(&p.julianDay, int64(v))
	}
}

func mod7(v int) int {
	v %= 7
	if v < 0 {
		v += 7
	}
	return v
}

func scaleFraction(v int32, digits int) int32 {
	if digits < 3 {
		for i := digits; i < 3; i++ {
			v *= 10
		}
		return v
	}
	for i := 3; i < digits; i++ {
		v /= 10
	}
	return v
}

type cand struct {
	idx  int
	s    string
	aux  int  // MONTH value for month candidates
	leap bool // Chinese leap-month candidate
}

func candsOf(arr []string) []cand {
	out := make([]cand, 0, len(arr))
	for i, s := range arr {
		if s != "" {
			out = append(out, cand{idx: i, s: s})
		}
	}
	return out
}

// eraCands builds era candidates from an era name map,
// keyed by era index.
func eraCands(maps ...map[int]string) []cand {
	var out []cand
	seen := map[cand]bool{}
	for _, names := range maps {
		keys := make([]int, 0, len(names))
		for k := range names {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		for _, k := range keys {
			c := cand{idx: k, s: names[k]}
			if names[k] != "" && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// monthCandidates builds month name candidates for the
// M or L field, mapping each name to its MONTH field
// value (Hebrew slots, Chinese leap variants).
func (p *parser) monthCandidates(field byte) []cand {
	var out []cand
	add := func(names []string, leapNames []string) {
		for keyIdx, name := range names {
			if name == "" {
				continue
			}
			out = append(out, cand{idx: keyIdx, s: name, aux: p.monthValueForKey(keyIdx, false)})
			if p.cal.kind == kindChinese {
				pre, suf := splitLeapPattern(p.cd.MonthPatternLeap[0][1])
				out = append(out, cand{idx: keyIdx, s: pre + name + suf, aux: keyIdx, leap: true})
			}
		}
		for keyIdx, name := range leapNames {
			if name != "" {
				out = append(out, cand{idx: keyIdx, s: name, aux: keyIdx, leap: true})
			}
		}
	}
	if field == 'M' {
		add(p.cd.MonthsFormat[0], p.cd.MonthsLeapFormat[0])
		add(p.cd.MonthsFormat[1], p.cd.MonthsLeapFormat[1])
	} else {
		add(p.cd.MonthsStand[0], p.cd.MonthsLeapStand[0])
		add(p.cd.MonthsStand[1], p.cd.MonthsLeapStand[1])
	}
	return out
}

// monthValueForKey maps a CLDR month key index to the
// MONTH field value. leapVariant marks the Hebrew
// leap-year name variant (Adar II, slot 13).
func (p *parser) monthValueForKey(keyIdx int, leapVariant bool) int {
	if p.cal.kind == kindHebrew && leapVariant {
		return 13
	}
	return keyIdx
}

// cyclicCandidates builds Chinese cyclic year name
// candidates from all widths.
func (p *parser) cyclicCandidates() []cand {
	var out []cand
	for w := 0; w < 3; w++ {
		out = append(out, candsOf(p.cd.CyclicYears[w])...)
	}
	return out
}

// parseChineseNumericMonth parses a numeric Chinese
// month with an optional leap-month pattern ("2bis",
// "闰2月"). It reports false when no number is present.
func (p *parser) parseChineseNumericMonth(field byte, count int, obey bool, pos int) (int, bool) {
	ctx := 0
	if field == 'L' {
		ctx = 1
	}
	pre, suf := splitLeapPattern(p.cd.MonthPatternLeap[ctx][1])
	if pre == "" && suf == "" {
		return pos, false
	}
	leap := false
	np := pos
	if pre != "" {
		if m, ok := p.matchFoldPrefix(pre, np); ok {
			np = m
			leap = true
		}
	}
	v, digits, np2, ok := p.parseNumber(np, obey, count)
	if !ok {
		return pos, false
	}
	np = np2
	if suf != "" {
		if m, ok := p.matchFoldPrefix(suf, np); ok {
			np = m
			leap = true
		} else if leap {
			return pos, false
		}
	}
	p.setNumeric(field, count, v, digits)
	p.monthLeap = leap
	return np, true
}

// matchCandidates returns the candidate with the
// longest case-insensitive prefix match at pos; ties
// keep the earliest candidate. A candidate ending in
// a period also matches without the period.
func (p *parser) matchCandidates(cands []cand, pos int) (cand, int, bool) {
	bestLen, bestPos := -1, pos
	var best cand
	for _, c := range cands {
		n, ok := p.regionMatch(c.s, pos)
		if !ok {
			continue
		}
		if n > bestLen {
			best, bestLen = c, n
			bestPos = pos + byteLenRunes(p.input[pos:], n)
		}
	}
	if bestLen < 0 {
		return cand{}, pos, false
	}
	return best, bestPos, true
}

func byteLenRunes(s string, n int) int {
	b := 0
	for i := 0; i < n && b < len(s); i++ {
		_, size := utf8.DecodeRuneInString(s[b:])
		b += size
	}
	return b
}

// regionMatch reports the rune length of the match of
// cand at pos, honoring the optional trailing period.
func (p *parser) regionMatch(cand string, pos int) (int, bool) {
	cr := []rune(cand)
	if p.prefixFold(cr, pos) {
		return len(cr), true
	}
	if len(cr) > 0 && cr[len(cr)-1] == '.' && p.prefixFold(cr[:len(cr)-1], pos) {
		return len(cr) - 1, true
	}
	return 0, false
}

func (p *parser) prefixFold(cr []rune, pos int) bool {
	for _, want := range cr {
		if pos >= len(p.input) {
			return false
		}
		r, size := utf8.DecodeRuneInString(p.input[pos:])
		if !foldEq(r, want) {
			return false
		}
		pos += size
	}
	return true
}

func foldEq(a, b rune) bool {
	if a == b {
		return true
	}
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
}

// matchWeekday tries the weekday name widths in ICU
// order (wide, abbreviated, short, narrow), returning
// the first width with a match.
func (p *parser) matchWeekday(days [4][7]string, pos int) (int, int, bool) {
	for w := 0; w < 4; w++ {
		if c, np, ok := p.matchCandidates(candsOf(days[w][:]), pos); ok {
			return c.idx, np, true
		}
	}
	return 0, pos, false
}

func (p *parser) matchAmPm(pos int) (int, int, bool) {
	// ICU parses am/pm markers from the abbreviated
	// and narrow name sets at every field count,
	// longest match winning.
	cands := candsOf(p.cd.DayPeriods[1][:])
	cands = append(cands, candsOf(p.cd.DayPeriods[2][:])...)
	if c, np, ok := p.matchCandidates(cands, pos); ok {
		return c.idx, np, true
	}
	return 0, pos, false
}

// matchDayPeriod matches a flexible day period name
// among the given period indexes, trying abbreviated,
// wide, then narrow names as ICU does.
func (p *parser) matchDayPeriod(pos int, periods []int) (int, bool) {
	for _, w := range [3]int{1, 0, 2} {
		var cands []cand
		for _, pi := range periods {
			if s := p.cd.DayPeriodNames[w][pi]; s != "" {
				cands = append(cands, cand{idx: pi, s: s})
			}
		}
		if c, np, ok := p.matchCandidates(cands, pos); ok {
			p.dayPeriodSet = true
			p.dayPeriodMid = p.dayPeriodMidpoint(c.idx)
			return np, true
		}
	}
	return pos, false
}

// dayPeriodMidpoint returns the ICU midpoint of a day
// period in hours.
func (p *parser) dayPeriodMidpoint(period int) float64 {
	for _, r := range p.d.DayPeriodRules {
		if r.Period != period {
			continue
		}
		if r.At {
			return float64(r.From%1440) / 60
		}
		end := r.Before
		if end <= r.From {
			end += 1440
		}
		mid := float64(r.From+end) / 2 / 60
		for mid >= 24 {
			mid -= 24
		}
		return mid
	}
	return 0
}

// Zone parsing.

type zoneNameEntry struct {
	name   string
	zoneID string
	dst    bool
}

type zoneIndexes struct {
	specificLong  []zoneNameEntry
	specificShort []zoneNameEntry
	genericLong   []zoneNameEntry
	genericShort  []zoneNameEntry
	exemplar      []zoneNameEntry
	location      []zoneNameEntry
	zoneIDs       []zoneNameEntry
	shortIDs      []zoneNameEntry
}

var zoneIndexCache sync.Map // locale tag -> *zoneIndexes

func (p *parser) indexes() *zoneIndexes {
	tag := p.f.loc.Tag()
	if v, ok := zoneIndexCache.Load(tag); ok {
		return v.(*zoneIndexes)
	}
	zi := buildZoneIndexes(p.f)
	zoneIndexCache.Store(tag, zi)
	return zi
}

func buildZoneIndexes(f *Formatter) *zoneIndexes {
	d := f.loc.Data()
	en := cldrdata.Locales["en-US"]
	zi := &zoneIndexes{}
	// Specific and generic zone names: root (en-US)
	// entries first, locale entries override per zone.
	type slot struct {
		zone string
		kind int // 0 longStd 1 longDst 2 shortStd 3 shortDst 4 longGen 5 shortGen
	}
	slots := map[slot]string{}
	addZones := func(zones map[string]cldrdata.ZoneNames) {
		for id, zn := range zones {
			slots[slot{id, 0}] = zn.LongStd
			slots[slot{id, 1}] = zn.LongDst
			slots[slot{id, 2}] = zn.ShortStd
			slots[slot{id, 3}] = zn.ShortDst
			slots[slot{id, 4}] = zn.LongGen
			slots[slot{id, 5}] = zn.ShortGen
		}
	}
	if en != nil {
		addZones(en.Zones)
	}
	addZones(d.Zones)
	for s, name := range slots {
		if name == "" {
			continue
		}
		switch s.kind {
		case 0:
			zi.specificLong = append(zi.specificLong, zoneNameEntry{name, s.zone, false})
		case 1:
			zi.specificLong = append(zi.specificLong, zoneNameEntry{name, s.zone, true})
		case 2:
			zi.specificShort = append(zi.specificShort, zoneNameEntry{name, s.zone, false})
		case 3:
			zi.specificShort = append(zi.specificShort, zoneNameEntry{name, s.zone, true})
		case 4:
			zi.genericLong = append(zi.genericLong, zoneNameEntry{name, s.zone, false})
		case 5:
			zi.genericShort = append(zi.genericShort, zoneNameEntry{name, s.zone, false})
		}
	}
	// Metazone names resolve to the reference zone
	// for the locale region.
	type mzSlot struct {
		mz   string
		kind int // 0 longStd 1 longDst 2 shortStd 3 shortDst 4 longGen 5 shortGen
	}
	mzSlots := map[mzSlot]string{}
	addMZ := func(mzs map[string]cldrdata.MetazoneNames) {
		for id, mz := range mzs {
			mzSlots[mzSlot{id, 0}] = mz.LongStd
			mzSlots[mzSlot{id, 1}] = mz.LongDst
			mzSlots[mzSlot{id, 2}] = mz.ShortStd
			mzSlots[mzSlot{id, 3}] = mz.ShortDst
			mzSlots[mzSlot{id, 4}] = mz.LongGen
			mzSlots[mzSlot{id, 5}] = mz.ShortGen
		}
	}
	if en != nil {
		addMZ(en.Metazones)
	}
	addMZ(d.Metazones)
	region := f.localeRegion()
	for s, name := range mzSlots {
		if name == "" {
			continue
		}
		ref := referenceZone(s.mz, region)
		if ref == "" {
			continue
		}
		switch s.kind {
		case 0:
			zi.specificLong = append(zi.specificLong, zoneNameEntry{name, ref, false})
		case 1:
			zi.specificLong = append(zi.specificLong, zoneNameEntry{name, ref, true})
		case 2:
			zi.specificShort = append(zi.specificShort, zoneNameEntry{name, ref, false})
		case 3:
			zi.specificShort = append(zi.specificShort, zoneNameEntry{name, ref, true})
		case 4:
			zi.genericLong = append(zi.genericLong, zoneNameEntry{name, ref, false})
		case 5:
			zi.genericShort = append(zi.genericShort, zoneNameEntry{name, ref, false})
		}
	}
	// Exemplar cities and location names per canonical
	// zone.
	zones := make([]string, 0, len(cldrdata.CanonicalZones))
	for z := range cldrdata.CanonicalZones {
		zones = append(zones, z)
	}
	sort.Strings(zones)
	for _, z := range zones {
		if city := exemplarCityForZone(d, z); city != "" {
			zi.exemplar = append(zi.exemplar, zoneNameEntry{city, z, false})
		}
		if loc := locationNameForZone(f, z); loc != "" {
			zi.location = append(zi.location, zoneNameEntry{loc, z, false})
		}
	}
	if unknown := unknownCityName(d); unknown != "" {
		zi.exemplar = append(zi.exemplar, zoneNameEntry{unknown, "Etc/Unknown", false})
	}
	// Zone IDs: canonical zones and aliases.
	idSet := map[string]string{}
	for z := range cldrdata.CanonicalZones {
		idSet[z] = z
	}
	for alias, canon := range cldrdata.ZoneCanonical {
		idSet[alias] = canon
	}
	idSet["GMT"] = "GMT"
	idSet["UTC"] = "UTC"
	for h := 1; h <= 14; h++ {
		idSet[fmt.Sprintf("Etc/GMT+%d", h)] = fmt.Sprintf("Etc/GMT+%d", h)
		idSet[fmt.Sprintf("Etc/GMT-%d", h)] = fmt.Sprintf("Etc/GMT-%d", h)
	}
	idSet["Etc/GMT0"] = "Etc/GMT0"
	idSet["Etc/UTC"] = "Etc/UTC"
	for id, canon := range idSet {
		zi.zoneIDs = append(zi.zoneIDs, zoneNameEntry{id, canon, false})
	}
	for zone, short := range cldrdata.ZoneShortIDs {
		zi.shortIDs = append(zi.shortIDs, zoneNameEntry{short, canonicalZone(zone), false})
	}
	sortZoneEntries(zi.specificLong)
	sortZoneEntries(zi.specificShort)
	sortZoneEntries(zi.genericLong)
	sortZoneEntries(zi.genericShort)
	sortZoneEntries(zi.exemplar)
	sortZoneEntries(zi.location)
	sortZoneEntries(zi.zoneIDs)
	sortZoneEntries(zi.shortIDs)
	return zi
}

func sortZoneEntries(es []zoneNameEntry) {
	sort.Slice(es, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(es[i].name), utf8.RuneCountInString(es[j].name)
		if li != lj {
			return li > lj
		}
		if es[i].zoneID != es[j].zoneID {
			return es[i].zoneID < es[j].zoneID
		}
		return es[i].name < es[j].name
	})
}

// exemplarCityForZone mirrors Formatter.exemplarCity
// for a zone name; it returns "" for zones whose
// exemplar city is the unknown-location fallback.
func exemplarCityForZone(d *cldrdata.Locale, zone string) string {
	canon := canonicalZone(zone)
	for _, cand := range [2]string{zone, canon} {
		if city, ok := d.ExemplarCities[cand]; ok {
			return city
		}
	}
	for _, cand := range [2]string{zone, canon} {
		if city, ok := cldrdata.RootExemplarCities[cand]; ok {
			return city
		}
	}
	if cldrdata.CanonicalZones[canon] && !strings.HasPrefix(canon, "Etc/") {
		city := canon
		if i := strings.LastIndex(city, "/"); i >= 0 {
			city = city[i+1:]
		}
		return strings.ReplaceAll(city, "_", " ")
	}
	return ""
}

func unknownCityName(d *cldrdata.Locale) string {
	if s, ok := d.ExemplarCities["Etc/Unknown"]; ok {
		return s
	}
	if s, ok := cldrdata.RootExemplarCities["Etc/Unknown"]; ok {
		return s
	}
	return "Unknown Location"
}

func locationNameForZone(f *Formatter, zone string) string {
	canon := canonicalZone(zone)
	country := cldrdata.ZoneCountries[canon]
	if country == "" {
		return ""
	}
	loc := exemplarCityForZone(f.loc.Data(), zone)
	if loc == "" {
		return ""
	}
	if isPrimaryZone(canon, country) {
		loc = f.territoryName(country)
	}
	return strings.Replace(f.loc.Data().RegionFormat, "{0}", loc, 1)
}

// matchZoneName finds the longest case-insensitive
// prefix match among entries (already sorted longest
// first).
func (p *parser) matchZoneName(entries []zoneNameEntry, pos int) (zoneNameEntry, int, bool) {
	for _, e := range entries {
		if n, ok := p.regionMatch(e.name, pos); ok {
			return e, pos + byteLenRunes(p.input[pos:], n), true
		}
	}
	return zoneNameEntry{}, pos, false
}

func (p *parser) parseZone(field byte, count int, pos int) (int, bool) {
	zi := p.indexes()
	long := count >= 4
	switch field {
	case 'z':
		if off, np, ok := p.parseGMTPrefix(pos); ok {
			p.setFixedZone(off)
			return np, true
		}
		entries := zi.specificShort
		if long {
			entries = zi.specificLong
		}
		if e, np, ok := p.matchZoneName(entries, pos); ok {
			p.setNamedZone(e.zoneID, e.dst)
			return np, true
		}
		return pos, false
	case 'Z':
		if count == 4 {
			if off, np, ok := p.parseGMTPrefix(pos); ok {
				p.setFixedZone(off)
				return np, true
			}
			return pos, false
		}
		return p.parseGenericOffset(pos)
	case 'X', 'x':
		if off, np, ok := p.parseISOOffset(pos); ok {
			p.setFixedZone(off)
			return np, true
		}
		return pos, false
	case 'O':
		if off, np, ok := p.parseGMTPrefix(pos); ok {
			p.setFixedZone(off)
			return np, true
		}
		return pos, false
	case 'v':
		if off, np, ok := p.parseGMTPrefix(pos); ok {
			p.setFixedZone(off)
			return np, true
		}
		generic := zi.genericShort
		specific := zi.specificShort
		if long {
			generic = zi.genericLong
			specific = zi.specificLong
		}
		// Generic parsing matches the longest name
		// across generic, location, and specific
		// names of the field width.
		bestNp := pos
		var best *zoneNameEntry
		bestNamed := false
		consider := func(entries []zoneNameEntry, named bool) {
			if e, np, ok := p.matchZoneName(entries, pos); ok && np > bestNp {
				ee := e
				best = &ee
				bestNp = np
				bestNamed = named
			}
		}
		consider(generic, false)
		consider(zi.location, false)
		consider(specific, true)
		if best != nil {
			if bestNamed {
				p.setNamedZone(best.zoneID, best.dst)
			} else {
				p.setZoneID(best.zoneID)
			}
			return bestNp, true
		}
		return pos, false
	case 'V':
		switch count {
		case 1:
			if e, np, ok := p.matchZoneName(zi.shortIDs, pos); ok {
				p.setZoneID(e.zoneID)
				return np, true
			}
		case 2:
			if e, np, ok := p.matchZoneName(zi.zoneIDs, pos); ok {
				p.setZoneID(e.zoneID)
				return np, true
			}
		case 3:
			if e, np, ok := p.matchZoneName(zi.exemplar, pos); ok {
				p.setZoneID(e.zoneID)
				return np, true
			}
		default:
			if e, np, ok := p.matchZoneName(zi.location, pos); ok {
				p.setZoneID(e.zoneID)
				return np, true
			}
			if off, np, ok := p.parseGMTPrefix(pos); ok {
				p.setFixedZone(off)
				return np, true
			}
		}
		return pos, false
	}
	return pos, false
}

func (p *parser) setFixedZone(off int) {
	p.zoneSet, p.zoneFixed, p.zoneNamed = true, true, false
	p.zoneOffset = off
	p.zoneID = ""
}

func (p *parser) setZoneID(id string) {
	p.zoneSet, p.zoneFixed, p.zoneNamed = true, false, false
	p.zoneID = id
}

func (p *parser) setNamedZone(id string, dst bool) {
	p.zoneSet, p.zoneFixed, p.zoneNamed = true, false, true
	p.zoneID = id
	p.zoneDST = dst
}

func (p *parser) parseGenericOffset(pos int) (int, bool) {
	if off, np, ok := p.parseGMTPrefix(pos); ok {
		p.setFixedZone(off)
		return np, true
	}
	if off, np, ok := p.parseISOOffset(pos); ok {
		p.setFixedZone(off)
		return np, true
	}
	return pos, false
}

// parseGMTPrefix parses a localized GMT offset: the
// locale GMT format (or GMT/UTC/UT) with an optional
// signed offset, or the locale GMT-zero string.
func (p *parser) parseGMTPrefix(pos int) (int, int, bool) {
	// Locale GMT format: prefix + offset + suffix.
	if i := strings.Index(p.d.GmtFormat, "{0}"); i >= 0 {
		prefix := p.d.GmtFormat[:i]
		suffix := p.d.GmtFormat[i+3:]
		if prefix != "" {
			if np, ok := p.matchFoldPrefix(prefix, pos); ok {
				if off, np2, ok := p.parseSignedOffset(np, true); ok {
					if suffix != "" {
						if np3, ok := p.matchFoldPrefix(suffix, np2); ok {
							np2 = np3
						}
					}
					return off, np2, true
				}
				return 0, p.consumeBareSign(np), true
			}
		} else if suffix != "" {
			// Offset-first GMT formats (for example
			// "{0} گرینویچ"): the signed offset comes
			// first, then the suffix.
			if off, np, ok := p.parseSignedOffset(pos, true); ok {
				if np2, ok := p.matchFoldPrefix(suffix, np); ok {
					return off, np2, true
				}
			}
		}
	}
	for _, pre := range []string{"UTC", "GMT", "UT"} {
		if np, ok := p.matchFoldPrefix(pre, pos); ok {
			if off, np2, ok := p.parseSignedOffset(np, true); ok {
				return off, np2, true
			}
			return 0, p.consumeBareSign(np), true
		}
	}
	if p.d.GmtZero != "" {
		if np, ok := p.matchFoldPrefix(p.d.GmtZero, pos); ok {
			return 0, np, true
		}
	}
	return 0, pos, false
}

// consumeBareSign consumes a sign rune at pos when
// present. ICU GMT parsing consumes the sign even
// when no offset digits follow (for example the
// hyphen in "UTC-yleisaika").
func (p *parser) consumeBareSign(pos int) int {
	if pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[pos:])
		if r == '+' || r == '-' || r == 0x2212 {
			return pos + size
		}
	}
	return pos
}

// matchFoldPrefix matches s at pos case-insensitively.
func (p *parser) matchFoldPrefix(s string, pos int) (int, bool) {
	if s == "" {
		return pos, true
	}
	if p.prefixFold([]rune(s), pos) {
		return pos + byteLenRunes(p.input[pos:], len([]rune(s))), true
	}
	return pos, false
}

// parseSignedOffset parses an optional-space signed
// offset after a GMT prefix. With gmt true the sign
// may be U+2212 and digits may be locale digits.
func (p *parser) parseSignedOffset(pos int, gmt bool) (int, int, bool) {
	np := pos
	for np < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[np:])
		if !isPatternSpace(r) && r != 0x200E && r != 0x200F && r != 0x061C {
			break
		}
		np += size
	}
	return p.parseOffsetDigits(np)
}

// parseISOOffset parses Z or a signed ISO 8601 offset.
func (p *parser) parseISOOffset(pos int) (int, int, bool) {
	if pos < len(p.input) && (p.input[pos] == 'Z' || p.input[pos] == 'z') {
		return 0, pos + 1, true
	}
	return p.parseOffsetDigits(pos)
}

// parseOffsetDigits parses sign HH[:MM[:SS]] or
// sign HHMM[SS] with a one- or two-digit hour. The
// sign may be +, -, or U+2212; digits may be any
// decimal digits; the separator may be ':' or the
// locale hour-format separator.
func (p *parser) parseOffsetDigits(pos int) (int, int, bool) {
	if pos >= len(p.input) {
		return 0, pos, false
	}
	sign := 1
	r, size := utf8.DecodeRuneInString(p.input[pos:])
	switch r {
	case '+':
	case '-', 0x2212:
		sign = -1
	default:
		return 0, pos, false
	}
	pos += size
	hour, hd, hb := p.readDigitRunes(pos, 2)
	if hd == 0 {
		return 0, pos, false
	}
	pos += hb
	minute, second := 0, 0
	sepLen := p.offsetSepLen(pos)
	if sepLen > 0 {
		m, md, mb := p.readDigitRunes(pos+sepLen, 2)
		if md != 2 {
			return 0, pos, false
		}
		minute = m
		pos += sepLen + mb
		if sl := p.offsetSepLen(pos); sl > 0 {
			s, sd, sb := p.readDigitRunes(pos+sl, 2)
			if sd != 2 {
				return 0, pos, false
			}
			second = s
			pos += sl + sb
		}
	} else if pos < len(p.input) {
		if m, md, mb := p.readDigitRunes(pos, 2); md == 2 {
			minute = m
			pos += mb
			if s, sd, sb := p.readDigitRunes(pos, 2); sd == 2 {
				second = s
				pos += sb
			}
		}
	}
	// Consume trailing bidi marks from the hour-format
	// suffix.
	for pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[pos:])
		if r == 0x200E || r == 0x200F || r == 0x061C {
			pos += size
			continue
		}
		break
	}
	return sign * (hour*3600 + minute*60 + second), pos, true
}

// offsetSepLen returns the byte length of the offset
// separator at pos (':' or the locale hour-format
// separator), or 0.
func (p *parser) offsetSepLen(pos int) int {
	if pos < len(p.input) && p.input[pos] == ':' {
		return 1
	}
	pat := p.d.HourFormat
	if i := strings.Index(pat, ";"); i >= 0 {
		pat = pat[:i]
	}
	hi := strings.Index(pat, "H")
	mi := strings.Index(pat, "m")
	if hi >= 0 && mi > hi {
		sep := strings.Trim(pat[hi:mi], "H")
		if sep != "" && sep != ":" && strings.HasPrefix(p.input[pos:], sep) {
			return len(sep)
		}
	}
	return 0
}

// readDigitRunes reads up to max decimal digits at
// pos, returning the value, digit count, and bytes
// consumed.
func (p *parser) readDigitRunes(pos int, max int) (int, int, int) {
	v, n, b := 0, 0, 0
	for n < max && pos+b < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[pos+b:])
		dv := digitValue(r)
		if dv < 0 {
			break
		}
		v = v*10 + dv
		n++
		b += size
	}
	return v, n, b
}

// Resolution.

// daysFromCivil returns days since 1970-01-01 for a
// proleptic Gregorian date with astronomical year
// numbering (Howard Hinnant's algorithm).
func daysFromCivil(y int64, m int64, d int64) int64 {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := m - 3
	if m <= 2 {
		mp = m + 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// weekdayOfDays returns the weekday (Sunday = 0) of a
// day count since 1970-01-01 (a Thursday).
func weekdayOfDays(days int64) int {
	return int(mod7(int(days + 4)))
}

// resolve converts the parsed fields to an instant,
// following ICU Calendar field-resolution semantics.
// The second result is false when the resolved date
// lies outside the supported range of a table calendar.
func (p *parser) resolve() (time.Time, bool) {
	p.applyDayPeriod()
	centuryStart := time.Now().In(p.loc).AddDate(-80, 0, 0)
	csJDN := jdnOfTime(centuryStart)
	nowJDN := jdnOfTime(time.Now().In(p.loc))
	startYear := int64(p.cal.fieldsFromJDN(csJDN).year)
	yoeVal, yoeBoundary := p.pivotYear(p.yoe, p.yoePivot, p.yoeYY, startYear)
	wyVal, wyBoundary := p.pivotYear(p.weekYear, p.wyPivot, p.wyYY, startYear)
	t, instant, ok := p.resolveWithYears(yoeVal, wyVal, nowJDN)
	if ok && (yoeBoundary || wyBoundary) && instant < centuryStart.UnixMilli() {
		if t2, _, ok2 := p.resolveWithYears(yoeVal+100, wyVal+100, nowJDN); ok2 {
			return t2, true
		}
	}
	return t, ok
}

// pivotYear applies the two-digit-year pivot in
// YEAR-field space: the window is the 100 years
// starting at startYear (the YEAR field 80 years ago).
func (p *parser) pivotYear(f pfield, pivot bool, yy int64, startYear int64) (int64, bool) {
	if !f.set {
		return 0, false
	}
	if !pivot {
		return f.v, false
	}
	y := floorDiv(startYear, 100)*100 + yy
	if y < startYear {
		y += 100
	}
	return y, yy == floorMod(startYear, 100)
}

func (p *parser) resolveWithYears(yoeVal, wyVal int64, nowJDN int64) (time.Time, int64, bool) {
	var ext int64
	eraUsed := -1
	if p.extYear.set && p.extYear.stamp >= p.yoe.stamp {
		ext = p.extYear.v
	} else if p.yoe.set {
		era := p.cal.defaultEra(nowJDN)
		if p.era.set {
			era = int(p.era.v)
		}
		eraUsed = era
		ext = int64(p.cal.extFromEraYoe(era, int(yoeVal)))
	} else if p.era.set && (p.cal.kind == kindJapanese || p.cal.kind == kindROC || p.cal.kind == kindChinese) {
		// An era without a year applies with year of
		// era 1 in the Japanese, ROC, and Chinese
		// calendars (Japanese era-start defaults then
		// apply); ICU ignores a lone era in the other
		// calendars, resolving the default year.
		eraUsed = int(p.era.v)
		yoeVal = 1
		ext = int64(p.cal.extFromEraYoe(eraUsed, 1))
	} else {
		ext = int64(p.cal.defaultExtYear())
	}
	if eraUsed < 0 && p.cal.kind == kindJapanese && p.extYear.set {
		// An extended year in the current era's span
		// resolves in that era; earlier extended
		// years resolve in the era of their first
		// day. Era-start month and day defaults
		// follow from the resulting year of era.
		cur := p.cal.defaultEra(nowJDN)
		for _, es := range japaneseEraStarts {
			if es.era == cur && ext >= int64(es.year) {
				eraUsed = cur
				yoeVal = ext - int64(es.year) + 1
			}
		}
		if eraUsed < 0 {
			f := p.cal.fieldsFromJDN(gregorianJDN(int(ext), 1, 1))
			eraUsed, yoeVal = f.era, int64(f.year)
		}
	}
	wy := ext
	if p.weekYear.set {
		wy = wyVal
	} else if !p.yoe.set && !p.extYear.set {
		// With no year field at all, ICU week
		// resolution uses week year 0.
		wy = 0
	}
	jdn := p.resolveJDN(ext, wy, eraUsed, yoeVal)
	if !p.cal.inRange(jdn) {
		return time.Time{}, 0, false
	}
	timeMs := p.resolveTimeMs()
	localMs := (jdn-jdnEpoch)*86400000 + timeMs
	t, instant := p.localToTime(localMs)
	return t, instant, true
}

// resolveJDN resolves the date fields to a Julian day
// number under ICU stamp precedence: Julian day, then
// day-of-year, then week-of-year, then week-of-month /
// day-of-week-in-month, then month and day.
func (p *parser) resolveJDN(ext, wy int64, eraUsed int, yoeVal int64) int64 {
	fwStamp := p.weekOfMonth.stamp
	if p.dowInMonth.stamp > fwStamp {
		fwStamp = p.dowInMonth.stamp
	}
	if p.julianDay.set && p.julianDay.stamp >= p.day.stamp &&
		p.julianDay.stamp >= p.dayOfYear.stamp && p.julianDay.stamp >= p.weekOfYear.stamp &&
		p.julianDay.stamp >= fwStamp && p.julianDay.stamp >= p.month.stamp {
		return p.julianDay.v
	}
	if p.dayOfYear.set && p.dayOfYear.stamp >= p.day.stamp &&
		p.dayOfYear.stamp >= p.weekOfYear.stamp && p.dayOfYear.stamp >= fwStamp {
		return p.cal.yearStartJDN(int(ext)) + p.dayOfYear.v - 1
	}
	if p.weekOfYear.set && p.weekOfYear.stamp >= p.dayOfYear.stamp &&
		p.weekOfYear.stamp >= fwStamp &&
		(!p.day.set || (p.weekOfYear.stamp > p.day.stamp && p.weekday.set)) {
		return p.weekPathJDN(wy)
	}
	if p.weekYear.set && !p.weekOfYear.set && !p.day.set && !p.month.set &&
		!p.dayOfYear.set && !p.weekOfMonth.set && !p.dowInMonth.set &&
		p.weekYear.stamp >= p.yoe.stamp && p.weekYear.stamp >= p.extYear.stamp &&
		p.cal.kind != kindChinese {
		// A week year without a week of year resolves
		// in week 0, the week before week 1. The
		// Chinese calendar ignores a lone week year.
		return p.weekPathJDN(wy)
	}
	monthVal, dayVal := p.monthDayDefaults(eraUsed, yoeVal, ext)
	_, monthStart, slotStart, anomaly := p.cal.resolveMonth(int(ext), monthVal, p.monthKind, p.monthLeap, p.monthOrder())
	if (p.dowInMonth.set || p.weekOfMonth.set) && fwStamp >= p.day.stamp {
		return p.monthWeekJDN(monthStart, slotStart, anomaly)
	}
	jdn := monthStart + dayVal - 1
	if p.weekday.set && !p.day.set {
		jdn = monthStart + int64(mod7(p.weekdayOrFirst()-weekdayOfJDN(monthStart)))
	}
	return jdn
}

// monthDayDefaults returns the MONTH and DAY_OF_MONTH
// values for month-based resolution, applying the
// Japanese era-start defaults: in the first year of an
// era, an unset month defaults to the era's start
// month, and an unset day in that month defaults to
// the era's start day.
// monthOrder reports the stamp order of the month
// field against the YEAR field. ICU's Hebrew month
// resolution compares against the YEAR stamp only: an
// extended year (u or r) leaves the month in slot
// terms.
func (p *parser) monthOrder() monthOrder {
	if !p.yoe.set {
		return orderNone
	}
	if p.month.stamp > p.yoe.stamp {
		return orderYearFirst
	}
	return orderMonthFirst
}

func (p *parser) monthDayDefaults(eraUsed int, yoeVal int64, ext int64) (int64, int64) {
	monthVal := int64(0)
	if p.month.set {
		monthVal = p.month.v
	}
	dayVal := int64(1)
	if p.day.set {
		dayVal = p.day.v
	}
	if p.cal.kind == kindJapanese && yoeVal == 1 && eraUsed >= 232 {
		for _, es := range japaneseEraStarts {
			if es.era != eraUsed {
				continue
			}
			if !p.month.set {
				monthVal = int64(es.month - 1)
			}
			if !p.day.set && monthVal == int64(es.month-1) {
				dayVal = int64(es.day)
			}
		}
	}
	return monthVal, dayVal
}

func (p *parser) weekdayOrFirst() int {
	if p.weekday.set {
		return int(p.weekday.v)
	}
	return p.f.firstDay
}

func (p *parser) monthWeekJDN(monthStart, slotStart int64, anomaly bool) int64 {
	wd := p.weekdayOrFirst()
	dowLocal := int64(mod7(wd - p.f.firstDay))
	if anomaly {
		// Hebrew numeric months from Adar I onward
		// resolve week-of-month and day-of-week-in-
		// month against the slot-model month start
		// with the week term dropped, matching ICU.
		offset := int64(mod7(weekdayOfJDN(slotStart) - p.f.firstDay))
		return slotStart + dowLocal - offset
	}
	if p.dowInMonth.set && p.dowInMonth.stamp >= p.weekOfMonth.stamp {
		return monthStart + int64(mod7(wd-weekdayOfJDN(monthStart))) + (p.dowInMonth.v-1)*7
	}
	if !p.weekOfMonth.set {
		// A weekday alone resolves as the first such
		// weekday of the month.
		return monthStart + int64(mod7(wd-weekdayOfJDN(monthStart)))
	}
	offset := int64(mod7(weekdayOfJDN(monthStart) - p.f.firstDay))
	start := monthStart - offset
	if 7-offset < int64(p.f.minDays) {
		start += 7
	}
	return start + (p.weekOfMonth.v-1)*7 + dowLocal
}

func (p *parser) weekPathJDN(wy int64) int64 {
	start := startOfWeekYearJDN(p.cal, int(wy), p.f.firstDay, p.f.minDays)
	wd := p.weekdayOrFirst()
	week := p.weekOfYear.v
	if !p.weekOfYear.set {
		week = 0
	}
	return start + (week-1)*7 + int64(mod7(wd-p.f.firstDay))
}

func (p *parser) resolveTimeMs() int64 {
	if p.millisInDay.set && p.millisInDay.stamp >= p.hod.stamp &&
		p.millisInDay.stamp >= p.hour.stamp && p.millisInDay.stamp >= p.ampm.stamp &&
		p.millisInDay.stamp >= p.minute.stamp && p.millisInDay.stamp >= p.second.stamp &&
		p.millisInDay.stamp >= p.millis.stamp {
		return p.millisInDay.v
	}
	var hod int64
	if p.hod.set && p.hod.stamp >= p.hour.stamp && p.hod.stamp >= p.ampm.stamp {
		hod = p.hod.v
	} else {
		if p.hour.set {
			hod = p.hour.v
		}
		if p.ampm.set && p.ampm.v == 1 {
			hod += 12
		}
	}
	var minute, second, millis int64
	if p.minute.set {
		minute = p.minute.v
	}
	if p.second.set {
		second = p.second.v
	}
	if p.millis.set {
		millis = p.millis.v
	}
	return hod*3600000 + minute*60000 + second*1000 + millis
}

// applyDayPeriod applies the ICU flexible day period
// adjustment after all fields are parsed.
func (p *parser) applyDayPeriod() {
	if !p.dayPeriodSet {
		return
	}
	mid := p.dayPeriodMid
	if !p.hour.set && !p.hod.set {
		p.set(&p.hod, int64(mid))
		minute := int64(0)
		if mid-float64(int64(mid)) > 0 {
			minute = 30
		}
		p.set(&p.minute, minute)
		return
	}
	var h int64
	if p.hod.set {
		h = p.hod.v
		if !p.hour.set {
			p.set(&p.hour, ((h%12)+12)%12)
		}
	} else {
		h = p.hour.v
		if h == 0 {
			h = 12
		}
	}
	if h == 0 || (h >= 13 && h <= 23) {
		p.set(&p.hod, h)
		return
	}
	hh := h
	if hh == 12 {
		hh = 0
	}
	minute := int64(0)
	if p.minute.set {
		minute = p.minute.v
	}
	diff := float64(hh) + float64(minute)/60 - mid
	if diff >= -6 && diff < 6 {
		p.set(&p.ampm, 0)
	} else {
		p.set(&p.ampm, 1)
	}
}

func (p *parser) localToTime(localMs int64) (time.Time, int64) {
	if !p.zoneSet {
		instant := localToInstant(p.loc, localMs)
		return time.UnixMilli(instant).In(p.loc), instant
	}
	if p.zoneFixed {
		instant := localMs - int64(p.zoneOffset)*1000
		return time.UnixMilli(instant).In(time.FixedZone("", p.zoneOffset)), instant
	}
	loc := loadLocation(p.zoneID)
	if p.zoneNamed {
		off := namedOffset(p.zoneID, localMs, p.zoneDST)
		instant := localMs - int64(off)*1000
		if loc == nil {
			loc = time.FixedZone("", off)
		}
		return time.UnixMilli(instant).In(loc), instant
	}
	if loc == nil {
		loc = time.UTC
	}
	instant := localToInstant(loc, localMs)
	return time.UnixMilli(instant).In(loc), instant
}

// localToInstant converts a local wall time (as
// milliseconds on a naive clock) to an instant in
// loc, following ICU Calendar: an ambiguous local
// time resolves to the standard-time occurrence and
// a nonexistent local time uses the offset in effect
// before the transition.
func localToInstant(loc *time.Location, localMs int64) int64 {
	offAt := func(ms int64) int {
		_, o := time.UnixMilli(ms).In(loc).Zone()
		return o
	}
	off1 := offAt(localMs - 48*3600*1000)
	off2 := offAt(localMs + 48*3600*1000)
	t1 := localMs - int64(off1)*1000
	t2 := localMs - int64(off2)*1000
	v1 := offAt(t1) == off1
	v2 := offAt(t2) == off2
	switch {
	case v1 && v2:
		if t2 > t1 {
			return t2
		}
		return t1
	case v1:
		return t1
	case v2:
		return t2
	}
	return t1
}

// namedOffset returns the offset named by a specific
// zone name: the zone's standard offset, plus its
// daylight savings for a daylight name.
func namedOffset(zoneID string, localMs int64, dst bool) int {
	loc := loadLocation(zoneID)
	if loc == nil {
		return 0
	}
	t := time.UnixMilli(localMs).UTC().In(loc)
	if pr, ok := periodAt(zoneID, localMs/1000); ok && pr.OffsetsKnown {
		if dst {
			return pr.DstOffset
		}
		return pr.StdOffset
	}
	raw := rawOffset(zoneID, t)
	if !dst {
		return raw
	}
	return raw + (maxOffsetInYear(t) - raw)
}

var maxOffsetCache sync.Map

func maxOffsetInYear(t time.Time) int {
	key := t.Location().String() + "|" + fmt.Sprint(t.Year())
	if v, ok := maxOffsetCache.Load(key); ok {
		return v.(int)
	}
	loc := t.Location()
	_, max := t.Zone()
	for m := time.January; m <= time.December; m++ {
		u := time.Date(t.Year(), m, 15, 12, 0, 0, 0, loc)
		if _, off := u.Zone(); off > max {
			max = off
		}
	}
	maxOffsetCache.Store(key, max)
	return max
}
