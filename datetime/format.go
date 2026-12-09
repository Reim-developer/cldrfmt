package datetime

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

// Style selects a CLDR standard format style.
type Style int

// CLDR standard styles, widest first.
const (
	Full Style = iota
	Long
	Medium
	Short
)

func (s Style) valid() bool { return s >= Full && s <= Short }

// Format formats t with the compiled pattern. The
// calendar fields and zone offset are taken from t as
// given, including its location.
func (f *Formatter) Format(t time.Time) string {
	return string(f.appendFormat(make([]byte, 0, 64), t))
}

// AppendFormat appends the formatted time to dst.
func (f *Formatter) AppendFormat(dst []byte, t time.Time) []byte {
	return f.appendFormat(dst, t)
}

// formatContext carries the state shared by field
// handlers while formatting one time value.
type formatContext struct {
	f   *Formatter
	d   *cldrdata.Locale
	t   time.Time
	buf []byte

	year      int
	month     time.Month
	day       int
	hour      int
	min       int
	sec       int
	era       int
	yearOfEra int
	weekday   int // Sunday = 0
}

func (c *formatContext) write(s string) {
	c.buf = append(c.buf, s...)
}

func (c *formatContext) writeNumber(v, count int, year bool) {
	c.buf = c.f.appendNumber(c.buf, v, count, year)
}

// fieldHandler renders one LDML field of the given count
// into the context buffer.
type fieldHandler func(c *formatContext, count int)

// numericField describes a numeric field whose rendering
// differs only in value extraction and year handling.
type numericField struct {
	value func(c *formatContext) int
	year  bool
}

func numericHandler(nf numericField) fieldHandler {
	return func(c *formatContext, count int) {
		c.writeNumber(nf.value(c), count, nf.year)
	}
}

func handleEra(c *formatContext, count int) {
	switch {
	case count >= 5:
		c.write(c.d.ErasNarrow[c.era])
	case count == 4:
		c.write(c.d.ErasNames[c.era])
	default:
		c.write(c.d.ErasAbbr[c.era])
	}
}

func handleWeekYear(c *formatContext, count int) {
	// The week year is rendered as an extended year:
	// week year 0 renders as 0, unlike the year-of-era
	// field y.
	wy := weekYear(c.year, c.month, c.day, c.d.FirstDay, c.d.MinDays)
	if wy < 0 {
		c.write(c.f.minusSign())
		c.writeNumber(-wy, count, true)
		return
	}
	c.writeNumber(wy, count, true)
}

func monthHandler(standalone bool) fieldHandler {
	return func(c *formatContext, count int) {
		switch {
		case count >= 5:
			c.write(monthName(c.d, standalone, 2, int(c.month)-1))
		case count == 4:
			c.write(monthName(c.d, standalone, 0, int(c.month)-1))
		case count == 3:
			c.write(monthName(c.d, standalone, 1, int(c.month)-1))
		default:
			c.writeNumber(int(c.month), count, false)
		}
	}
}

func handleDayName(c *formatContext, count int) {
	c.write(dayName(c.d, false, dayWidth(count), c.weekday))
}

func handleLocalWeekday(c *formatContext, count int) {
	if count <= 2 {
		c.writeNumber(localWeekday(c.weekday, c.d.FirstDay), count, false)
		return
	}
	c.write(dayName(c.d, false, dayWidth(count), c.weekday))
}

func handleStandaloneWeekday(c *formatContext, count int) {
	if count <= 2 {
		// The numeric standalone weekday is not
		// zero-padded, unlike other numeric fields.
		c.writeNumber(localWeekday(c.weekday, c.d.FirstDay), 1, false)
		return
	}
	c.write(dayName(c.d, true, dayWidth(count), c.weekday))
}

func handleAmPm(c *formatContext, count int) {
	pm := 0
	if c.hour >= 12 {
		pm = 1
	}
	switch {
	case count >= 5:
		c.write(c.d.DayPeriods[2][pm])
	case count == 4:
		c.write(c.d.DayPeriods[0][pm])
	default:
		c.write(c.d.DayPeriods[1][pm])
	}
}

func handleFlexibleDayPeriod(c *formatContext, count int) {
	c.write(c.f.dayPeriod(c.hour, count))
}

func handleFraction(c *formatContext, count int) {
	c.buf = c.f.appendFraction(c.buf, c.t.Nanosecond(), count)
}

func handleZoneSpecific(c *formatContext, count int) {
	c.write(c.f.zoneSpecificName(c.t, count >= 4))
}

func handleZoneZ(c *formatContext, count int) {
	c.write(c.f.zoneZ(c.t, count))
}

func isoHandler(utcZ bool) fieldHandler {
	return func(c *formatContext, count int) {
		c.write(zoneISO(c.t, count, utcZ))
	}
}

func handleExtendedYear(c *formatContext, count int) {
	// Extended year u and related year r render the
	// proleptic Gregorian year number; negative years
	// carry the locale minus sign.
	if c.year < 0 {
		c.write(c.f.minusSign())
		c.writeNumber(-c.year, count, true)
		return
	}
	c.writeNumber(c.year, count, true)
}

func handleQuarter(c *formatContext, count int) {
	c.writeNumber((int(c.month)-1)/3+1, count, false)
}

func handleWeekOfYear(c *formatContext, count int) {
	c.writeNumber(weekOfYear(c.year, c.month, c.day, c.d.FirstDay, c.d.MinDays), count, false)
}

func handleWeekOfMonth(c *formatContext, count int) {
	c.writeNumber(weekOfMonth(c.year, c.month, c.day, c.d.FirstDay), count, false)
}

func handleDayOfWeekInMonth(c *formatContext, count int) {
	c.writeNumber((c.day-1)/7+1, count, false)
}

func handleModifiedJulianDay(c *formatContext, count int) {
	c.writeNumber(modifiedJulianDay(c.year, c.month, c.day), count, false)
}

func handleMillisInDay(c *formatContext, count int) {
	ms := ((c.hour*60+c.min)*60+c.sec)*1000 + c.t.Nanosecond()/1e6
	c.writeNumber(ms, count, false)
}

func handleZoneGMT(c *formatContext, count int) {
	c.write(c.f.localizedGMT(c.t, count >= 4))
}

func handleZoneGeneric(c *formatContext, count int) {
	c.write(c.f.zoneGenericName(c.t, count >= 4))
}

func handleZoneID(c *formatContext, count int) {
	c.write(c.f.zoneIDName(c.t, count))
}

// weekOfYear returns the week number within the week
// year under the locale week rules.
func weekOfYear(year int, month time.Month, day, firstDay, minDays int) int {
	wy := weekYear(year, month, day, firstDay, minDays)
	start := startOfWeekYear(wy, firstDay, minDays)
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return int(date.Sub(start).Hours()/(24*7)) + 1
}

// weekOfMonth returns the week number within the month
// under the locale first-day rule.
func weekOfMonth(year int, month time.Month, day, firstDay int) int {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	offset := (int(first.Weekday()) - firstDay + 7) % 7
	return (day-1+offset)/7 + 1
}

// modifiedJulianDay returns the Modified Julian Day
// number (Julian day minus 2400000.5, integral part)
// for a Gregorian date.
func modifiedJulianDay(year int, month time.Month, day int) int {
	// Fliegel-Van Flandern Julian day number.
	a := (14 - int(month)) / 12
	y := year + 4800 - a
	m := int(month) + 12*a - 3
	jdn := day + (153*m+2)/5 + 365*y + y/4 - y/100 + y/400 - 32045
	return jdn - 2400001
}

// zoneGenericName renders the v field: the generic
// non-location name for the zone at t, falling back to
// the localized GMT format.
func (f *Formatter) zoneGenericName(t time.Time, long bool) string {
	d := f.loc.Data()
	name := t.Location().String()
	if name == "UTC" {
		name = "Etc/UTC"
	}
	if periods, ok := cldrdata.ZoneMetazones[name]; ok {
		unix := t.Unix()
		if unix >= 0 && unix < 253402300740 {
			for _, p := range periods {
				if unix >= p.From && unix < p.To {
					if mz, ok := d.Metazones[p.Metazone]; ok {
						gen := mz.ShortGen
						if long {
							gen = mz.LongGen
						}
						if gen != "" {
							return gen
						}
					}
					break
				}
			}
		}
	}
	return f.localizedGMT(t, long)
}

// zoneIDName renders the V field: 1 = short generic
// name, 2 = long time zone ID, 3 = exemplar city
// derived from the zone ID, 4 = long generic name.
func (f *Formatter) zoneIDName(t time.Time, count int) string {
	name := t.Location().String()
	if name == "UTC" {
		name = "Etc/UTC"
	}
	switch {
	case count == 2:
		return name
	case count == 3:
		city := name
		if i := strings.LastIndex(city, "/"); i >= 0 {
			city = city[i+1:]
		}
		return strings.ReplaceAll(city, "_", " ")
	case count >= 4:
		return f.zoneGenericName(t, true)
	default:
		return f.zoneGenericName(t, false)
	}
}

// fieldHandlers dispatches LDML field symbols to their
// handlers, indexed by field byte.
var fieldHandlers = [256]fieldHandler{
	'G': handleEra,
	'y': numericHandler(numericField{
		value: func(c *formatContext) int { return c.yearOfEra },
		year:  true,
	}),
	'Y': handleWeekYear,
	'M': monthHandler(false),
	'L': monthHandler(true),
	'd': numericHandler(numericField{
		value: func(c *formatContext) int { return c.day },
	}),
	'D': numericHandler(numericField{
		value: func(c *formatContext) int { return c.t.YearDay() },
	}),
	'E': handleDayName,
	'e': handleLocalWeekday,
	'c': handleStandaloneWeekday,
	'a': handleAmPm,
	'B': handleFlexibleDayPeriod,
	'h': numericHandler(numericField{
		value: func(c *formatContext) int { return (c.hour+11)%12 + 1 },
	}),
	'H': numericHandler(numericField{
		value: func(c *formatContext) int { return c.hour },
	}),
	'K': numericHandler(numericField{
		value: func(c *formatContext) int { return c.hour % 12 },
	}),
	'k': numericHandler(numericField{
		value: func(c *formatContext) int {
			if c.hour == 0 {
				return 24
			}
			return c.hour
		},
	}),
	'm': numericHandler(numericField{
		value: func(c *formatContext) int { return c.min },
	}),
	's': numericHandler(numericField{
		value: func(c *formatContext) int { return c.sec },
	}),
	'S': handleFraction,
	'z': handleZoneSpecific,
	'Z': handleZoneZ,
	'X': isoHandler(true),
	'x': isoHandler(false),
	'u': handleExtendedYear,
	'r': handleExtendedYear,
	'Q': handleQuarter,
	'q': handleQuarter,
	'w': handleWeekOfYear,
	'W': handleWeekOfMonth,
	'F': handleDayOfWeekInMonth,
	'g': handleModifiedJulianDay,
	'A': handleMillisInDay,
	'O': handleZoneGMT,
	'v': handleZoneGeneric,
	'V': handleZoneID,
	'b': handleFlexibleDayPeriod,
}

func (f *Formatter) appendFormat(dst []byte, t time.Time) []byte {
	c := formatContext{
		f:   f,
		d:   f.loc.Data(),
		t:   t,
		buf: dst,
		era: 1,
	}
	c.year, c.month, c.day = t.Date()
	c.hour, c.min, c.sec = t.Clock()
	c.yearOfEra = c.year
	if c.year <= 0 {
		c.era = 0
		c.yearOfEra = 1 - c.year
	}
	c.weekday = int(t.Weekday())

	for _, p := range f.parts {
		if p.kind == partLiteral {
			c.buf = append(c.buf, p.literal...)
			continue
		}
		if h := fieldHandlers[p.field]; h != nil {
			h(&c, p.count)
		}
	}
	return c.buf
}

// dayPeriod renders the B field: the locale's flexible
// day period for the hour. At-rules (such as noon) take
// precedence over range rules; ranges may wrap past
// midnight. When no rule matches, the am/pm period
// applies.
func (f *Formatter) dayPeriod(hour, count int) string {
	d := f.loc.Data()
	width := 1 // abbreviated
	switch {
	case count >= 5:
		width = 2 // narrow
	case count == 4:
		width = 0 // wide
	}
	minutes := hour * 60
	period := -1
	for _, r := range d.DayPeriodRules {
		if r.At && minutes == r.From {
			period = r.Period
			break
		}
	}
	if period < 0 {
		for _, r := range d.DayPeriodRules {
			if r.At {
				continue
			}
			if r.From <= r.Before {
				if minutes >= r.From && minutes < r.Before {
					period = r.Period
					break
				}
			} else if minutes >= r.From || minutes < r.Before {
				period = r.Period
				break
			}
		}
	}
	if period < 0 {
		period = 0
		if hour >= 12 {
			period = 1
		}
	}
	if name := d.DayPeriodNames[width][period]; name != "" {
		return name
	}
	// Fall back through widths, then to the am/pm name.
	for _, w := range []int{1, 0, 2} {
		if name := d.DayPeriodNames[w][period]; name != "" {
			return name
		}
	}
	pm := 0
	if hour >= 12 {
		pm = 1
	}
	return d.DayPeriods[1][pm]
}

func monthName(d *cldrdata.Locale, standalone bool, width, month int) string {
	if standalone {
		return d.MonthsStand[width][month]
	}
	return d.MonthsFormat[width][month]
}

// dayWidth maps a field count to a day-name width index:
// 0=wide, 1=abbreviated, 2=short, 3=narrow.
func dayWidth(count int) int {
	switch {
	case count >= 6:
		return 2
	case count == 5:
		return 3
	case count == 4:
		return 0
	default:
		return 1
	}
}

func dayName(d *cldrdata.Locale, standalone bool, width, weekday int) string {
	if standalone {
		return d.DaysStand[width][weekday]
	}
	return d.DaysFormat[width][weekday]
}

// localWeekday returns the 1-based weekday number within
// the locale's week, whose first day is firstDay
// (0 = Sunday).
func localWeekday(weekday, firstDay int) int {
	return (weekday-firstDay+7)%7 + 1
}

// appendNumber appends a non-negative integer
// zero-padded to count digits (count 1 means no
// padding), using the locale's digits. For year fields
// (year=true), count 2 renders the two-digit year.
func (f *Formatter) appendNumber(dst []byte, v, count int, year bool) []byte {
	if year && count == 2 {
		v %= 100
	}
	s := strconv.Itoa(v)
	for i := len(s); i < count; i++ {
		dst = f.appendDigits(dst, "0")
	}
	return f.appendDigits(dst, s)
}

// appendFraction appends count fractional-second digits
// from a nanosecond value, truncating toward zero.
func (f *Formatter) appendFraction(dst []byte, ns, count int) []byte {
	s := fmt.Sprintf("%09d", ns)
	if count <= 9 {
		return f.appendDigits(dst, s[:count])
	}
	return f.appendDigits(dst, s+strings.Repeat("0", count-9))
}

// appendDigits appends s with ASCII digits
// transliterated to the locale's numbering system
// digits.
func (f *Formatter) appendDigits(dst []byte, s string) []byte {
	d := f.loc.Data().Digits
	if d == "0123456789" {
		return append(dst, s...)
	}
	digits := []rune(d)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			dst = append(dst, string(digits[c-'0'])...)
		} else {
			dst = append(dst, c)
		}
	}
	return dst
}

// digits transliterates ASCII digits to the locale's
// numbering system digits.
func (f *Formatter) digits(s string) string {
	d := f.loc.Data().Digits
	if d == "0123456789" {
		return s
	}
	digits := []rune(d)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			b.WriteRune(digits[c-'0'])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// weekYear returns the week-based year of a date under
// the locale's week rules (firstDay 0=Sunday, minDays
// the minimum days of the first week in the new year).
func weekYear(year int, month time.Month, day, firstDay, minDays int) int {
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if date.Before(startOfWeekYear(year, firstDay, minDays)) {
		return year - 1
	}
	if !date.Before(startOfWeekYear(year+1, firstDay, minDays)) {
		return year + 1
	}
	return year
}

func startOfWeekYear(year, firstDay, minDays int) time.Time {
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	wd := (int(jan1.Weekday()) - firstDay + 7) % 7
	start := jan1.AddDate(0, 0, -wd)
	if 7-wd < minDays {
		start = start.AddDate(0, 0, 7)
	}
	return start
}

// minusSign returns the locale's number minus sign.
func (f *Formatter) minusSign() string {
	if s := f.loc.Data().MinusSign; s != "" {
		return s
	}
	return "-"
}

// negativeDSTStandardOffsets lists zones whose tzdb
// standard time carries the larger UTC offset (negative
// daylight saving: the daylight period is the one with
// the smaller offset), with their standard offsets in
// seconds. Europe/Dublin observes Irish Standard Time
// (+01:00) as standard time and Greenwich Mean Time in
// winter as negative DST; Morocco (Africa/Casablanca,
// Africa/El_Aaiun) observes +01:00 as standard time and
// suspends it during Ramadan.
var negativeDSTStandardOffsets = map[string]int{
	"Africa/Casablanca": 3600,
	"Africa/El_Aaiun":   3600,
	"Europe/Dublin":     3600,
}

// daylightSaving reports whether t falls in its zone's
// daylight saving period in the sense used for
// standard/daylight name selection. ICU (and therefore
// CLDR name selection) normalizes negative-DST zones to
// the classic model: the larger-offset period is the
// daylight period (Irish Standard Time in summer), even
// though tzdb models the smaller-offset winter period
// as negative DST. Go tzdata encodings disagree on
// which period IsDST flags for these zones (the
// embedded tzdata of some Go releases follows tzdb,
// others the classic model), so IsDST alone inverted
// the Irish metazone name choice on CI. For
// negative-DST zones the period is therefore derived
// from the offset alone: daylight saving holds exactly
// when the offset equals the zone's larger (standard
// in tzdb terms) offset.
func daylightSaving(t time.Time, zone string) bool {
	if std, ok := negativeDSTStandardOffsets[zone]; ok {
		_, off := t.Zone()
		return off == std
	}
	return t.IsDST()
}

// zoneSpecificName renders the z field: the specific
// non-location name for the zone at t, falling back to
// the localized GMT format.
func (f *Formatter) zoneSpecificName(t time.Time, long bool) string {
	d := f.loc.Data()
	name := t.Location().String()
	if name == "UTC" {
		name = "Etc/UTC"
	}
	dst := daylightSaving(t, name)
	if zn, ok := d.Zones[name]; ok {
		if s := pickZoneName(zn.LongStd, zn.LongDst, zn.ShortStd, zn.ShortDst, long, dst); s != "" {
			return s
		}
	}
	if periods, ok := cldrdata.ZoneMetazones[name]; ok {
		unix := t.Unix()
		// Metazone specific names apply only for dates
		// from the Unix epoch through the end of year
		// 9999 (9999-12-31T23:59:00Z); outside that range
		// the localized GMT format applies. (Zone-specific
		// names above are not subject to this limit.)
		if unix >= 0 && unix < 253402300740 {
			for _, p := range periods {
				if unix >= p.From && unix < p.To {
					if mz, ok := d.Metazones[p.Metazone]; ok {
						if s := pickZoneName(mz.LongStd, mz.LongDst, mz.ShortStd, mz.ShortDst, long, dst); s != "" && s != gmtMetazoneName(d, long, dst) {
							return s
						}
					}
					break
				}
			}
		}
	}
	return f.localizedGMT(t, long)
}

// gmtMetazoneName returns the GMT metazone's specific
// name for the requested form. A metazone specific name
// equal to the GMT metazone's name (for example the
// Irish metazone's standard name) does not count as a
// specific name; the localized GMT format applies
// instead.
func gmtMetazoneName(d *cldrdata.Locale, long, dst bool) string {
	gmt, ok := d.Metazones["GMT"]
	if !ok {
		return ""
	}
	return pickZoneName(gmt.LongStd, gmt.LongDst, gmt.ShortStd, gmt.ShortDst, long, dst)
}

func pickZoneName(longStd, longDst, shortStd, shortDst string, long, dst bool) string {
	if long {
		if dst {
			return longDst
		}
		return longStd
	}
	if dst {
		return shortDst
	}
	return shortStd
}

// localizedGMT renders the CLDR localized GMT format,
// for example "GMT-08:00" (long) or "GMT-8" (short).
// The long form zero-pads the hour and always shows
// minutes; the short form does neither. Seconds appear
// in both forms when the offset has a seconds component.
func (f *Formatter) localizedGMT(t time.Time, long bool) string {
	d := f.loc.Data()
	_, off := t.Zone()
	return strings.Replace(d.GmtFormat, "{0}", f.gmtOffset(off, long), 1)
}

// gmtOffset renders an offset with the locale hour format,
// for example "+08:00" from "+HH:mm;-HH:mm".
func (f *Formatter) gmtOffset(off int, long bool) string {
	neg := off < 0
	if neg {
		off = -off
	}
	h, m, s := off/3600, (off%3600)/60, off%60
	parts := strings.Split(f.loc.Data().HourFormat, ";")
	pat := parts[0]
	if neg && len(parts) > 1 {
		pat = parts[1]
	}
	// The separator is the literal text between the hour
	// and minute fields of the hour format.
	sep := ":"
	if hi := strings.Index(pat, "H"); hi >= 0 {
		if mi := strings.Index(pat, "m"); mi > hi {
			sep = strings.Trim(pat[hi:mi], "H")
		}
	}
	sign := "+"
	if neg {
		sign = "-"
	}
	// The sign is the literal prefix of the hour-format
	// pattern before the hour field; some locales use a
	// typographic minus (U+2212) there.
	if hi := strings.Index(pat, "H"); hi > 0 {
		sign = pat[:hi]
	}
	hour := strconv.Itoa(h)
	if long && len(hour) < 2 {
		hour = "0" + hour
	}
	var b strings.Builder
	b.WriteString(sign)
	b.WriteString(f.digits(hour))
	if long || m != 0 || s != 0 {
		b.WriteString(sep)
		b.WriteString(f.digits(fmt.Sprintf("%02d", m)))
	}
	if s != 0 {
		b.WriteString(sep)
		b.WriteString(f.digits(fmt.Sprintf("%02d", s)))
	}
	return b.String()
}

// zoneZ renders the Z field.
func (f *Formatter) zoneZ(t time.Time, count int) string {
	switch {
	case count == 4:
		return f.localizedGMT(t, true)
	case count >= 5:
		return isoOffset(t, 5, true)
	default:
		return isoBasic(t)
	}
}

// zoneISO renders the X (utcZ=true) and x fields.
func zoneISO(t time.Time, count int, utcZ bool) string {
	if count > 5 {
		count = 5
	}
	return isoOffset(t, count, utcZ)
}

// isoBasic renders ±HHmm, with seconds appended when the
// offset has a seconds component (Z field, counts 1-3).
func isoBasic(t time.Time) string {
	_, off := t.Zone()
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	h, m, s := off/3600, (off%3600)/60, off%60
	if s == 0 {
		return fmt.Sprintf("%s%02d%02d", sign, h, m)
	}
	return fmt.Sprintf("%s%02d%02d%02d", sign, h, m, s)
}

// isoOffset renders an ISO 8601 offset at the given
// precision: 1=±HH (or ±HHmm when minutes are nonzero),
// 2=±HHmm, 3=±HH:mm, 4=±HHmm[ss], 5=±HH:mm[:ss]. When
// utcZ is true, a zero offset renders as "Z". Digits are
// always ASCII, per ISO 8601.
func isoOffset(t time.Time, count int, utcZ bool) string {
	_, off := t.Zone()
	if off == 0 && utcZ {
		return "Z"
	}
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	h, m, s := off/3600, (off%3600)/60, off%60
	switch count {
	case 1:
		if m == 0 && s == 0 {
			return fmt.Sprintf("%s%02d", sign, h)
		}
		return fmt.Sprintf("%s%02d%02d", sign, h, m)
	case 2:
		return fmt.Sprintf("%s%02d%02d", sign, h, m)
	case 3:
		return fmt.Sprintf("%s%02d:%02d", sign, h, m)
	case 4:
		if s == 0 {
			return fmt.Sprintf("%s%02d%02d", sign, h, m)
		}
		return fmt.Sprintf("%s%02d%02d%02d", sign, h, m, s)
	default: // 5
		if s == 0 {
			return fmt.Sprintf("%s%02d:%02d", sign, h, m)
		}
		return fmt.Sprintf("%s%02d:%02d:%02d", sign, h, m, s)
	}
}

// standard formatters, precompiled for every supported
// locale and style.
var standardFormatters = func() map[string][3][4]*Formatter {
	m := map[string][3][4]*Formatter{}
	for _, tag := range locale.Supported() {
		loc := locale.MustParse(tag)
		d := loc.Data()
		var kinds [3][4]*Formatter
		for s := 0; s < 4; s++ {
			var err error
			kinds[0][s], err = Compile(loc, d.DateFormats[s])
			if err != nil {
				panic(fmt.Sprintf("datetime: CLDR date pattern for %s: %v", tag, err))
			}
			kinds[1][s], err = Compile(loc, d.TimeFormats[s])
			if err != nil {
				panic(fmt.Sprintf("datetime: CLDR time pattern for %s: %v", tag, err))
			}
		}
		m[tag] = kinds
	}
	return m
}()

// FormatDate formats t with the locale's CLDR standard
// date format for the style.
func FormatDate(loc locale.Locale, style Style, t time.Time) (string, error) {
	f, err := standard(loc, 0, style)
	if err != nil {
		return "", err
	}
	return f.Format(t), nil
}

// FormatTime formats t with the locale's CLDR standard
// time format for the style.
func FormatTime(loc locale.Locale, style Style, t time.Time) (string, error) {
	f, err := standard(loc, 1, style)
	if err != nil {
		return "", err
	}
	return f.Format(t), nil
}

// FormatDateTime formats t with the locale's CLDR
// standard date and time formats, combined with the
// locale's atTime combining pattern for the date style
// (the combining form used when a date and time are
// presented as one date-time).
func FormatDateTime(loc locale.Locale, dateStyle, timeStyle Style, t time.Time) (string, error) {
	if !loc.Valid() {
		return "", fmt.Errorf("datetime: invalid locale")
	}
	date, err := FormatDate(loc, dateStyle, t)
	if err != nil {
		return "", err
	}
	tim, err := FormatTime(loc, timeStyle, t)
	if err != nil {
		return "", err
	}
	combining := unquoteCombining(loc.Data().AtTimeFmt[dateStyle])
	out := strings.Replace(combining, "{1}", date, 1)
	out = strings.Replace(out, "{0}", tim, 1)
	return out, nil
}

// unquoteCombining removes LDML quote delimiters from a
// date-time combining pattern, whose literal text (such
// as 'at') is quoted in CLDR data. Placeholders {0} and
// {1} are preserved.
func unquoteCombining(pattern string) string {
	var b strings.Builder
	b.Grow(len(pattern))
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				b.WriteByte('\'')
				i++
			}
			continue
		}
		b.WriteByte(pattern[i])
	}
	return b.String()
}

func standard(loc locale.Locale, kind int, style Style) (*Formatter, error) {
	if !loc.Valid() {
		return nil, fmt.Errorf("datetime: invalid locale")
	}
	if !style.valid() {
		return nil, fmt.Errorf("datetime: invalid style %d", int(style))
	}
	return standardFormatters[loc.Tag()][kind][style], nil
}
