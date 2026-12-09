package datetime

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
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
	// proleptic Gregorian year number. Unlike the year
	// of era, a two-digit count does not truncate:
	// uu renders year 999 as "999". Negative years
	// carry the locale minus sign.
	if c.year < 0 {
		c.write(c.f.minusSign())
		c.writeNumber(-c.year, count, false)
		return
	}
	c.writeNumber(c.year, count, false)
}

// handleCyclicYear renders the U field. Cyclic year
// names belong to calendars with cyclic years (such as
// the Chinese calendar); for the Gregorian calendar the
// field renders the year of era numerically, with the
// two-digit truncation of the y field.
func handleCyclicYear(c *formatContext, count int) {
	c.writeNumber(c.yearOfEra, count, true)
}

func quarterHandler(standalone bool) fieldHandler {
	return func(c *formatContext, count int) {
		q := (int(c.month)-1)/3 + 1
		if count <= 2 {
			c.writeNumber(q, count, false)
			return
		}
		names := c.d.QuartersFormat
		if standalone {
			names = c.d.QuartersStand
		}
		width := 0 // wide
		switch {
		case count == 3:
			width = 1 // abbreviated
		case count >= 5:
			width = 2 // narrow
		}
		c.write(names[width][q-1])
	}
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
	// The v field defines counts 1 (short generic) and
	// 4 (long generic); other counts render the string
	// "null", matching ICU.
	switch count {
	case 1:
		c.write(c.f.zoneGenericName(c.t, false))
	case 4:
		c.write(c.f.zoneGenericName(c.t, true))
	default:
		c.write("null")
	}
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

// canonicalZone resolves a zone name to its CLDR
// canonical zone name.
func canonicalZone(name string) string {
	if c, ok := cldrdata.ZoneCanonical[name]; ok {
		return c
	}
	return name
}

// zoneDataName returns the zone name used for CLDR data
// lookups: the location name with UTC mapped to its
// CLDR key.
func zoneDataName(t time.Time) string {
	name := t.Location().String()
	if name == "UTC" {
		return "Etc/UTC"
	}
	return name
}

// zoneGenericName renders the v and V count-4 fields:
// the generic name for the zone at t. The generic
// non-location name applies first; where none applies,
// the generic location name (exemplar city or country
// in the locale region format) applies; the localized
// GMT format is the final fallback.
func (f *Formatter) zoneGenericName(t time.Time, long bool) string {
	if s, ok := f.genericNonLocationName(t, long); ok {
		return s
	}
	if s, ok := f.locationName(t); ok {
		return s
	}
	return f.localizedGMT(t, long)
}

// genericNonLocationName returns the generic
// non-location name for the zone at t, following the
// ICU generic name algorithm: a zone generic name
// wins outright; otherwise the metazone generic name
// applies subject to two rules. A zone with no
// daylight saving in effect or in prospect (no
// savings at t or within 184 days either side) uses
// its standard specific name in place of the generic
// name, unless the two are equal ignoring case. A
// metazone generic name whose reference zone for the
// locale region differs from the zone applies only
// when the zone and the reference zone share raw and
// daylight offsets at t; otherwise the name is
// disambiguated with the zone location through the
// fallback format.
func (f *Formatter) genericNonLocationName(t time.Time, long bool) (string, bool) {
	d := f.loc.Data()
	name := zoneDataName(t)
	canon := canonicalZone(name)
	if zn, ok := zoneNamesFor(d, name); ok {
		if s := genericOf(zn.LongGen, zn.ShortGen, long); s != "" {
			return s, true
		}
	}
	p, ok := metazonePeriodAt(name, t)
	if !ok {
		return "", false
	}
	mzGeneric := ""
	if mz, ok := d.Metazones[p.Metazone]; ok {
		mzGeneric = genericOf(mz.LongGen, mz.ShortGen, long)
	}
	if noDaylightSaving(name, t) {
		if std := f.specificStandardName(t, long); std != "" && !strings.EqualFold(std, mzGeneric) {
			return std, true
		}
	}
	if mzGeneric == "" {
		return "", false
	}
	ref := referenceZone(p.Metazone, f.localeRegion())
	if ref == "" || ref == canon {
		return mzGeneric, true
	}
	_, off := t.Zone()
	zoneRaw := rawOffset(name, t)
	zoneSavings := off - zoneRaw
	refLoc := loadLocation(ref)
	if refLoc == nil {
		return mzGeneric, true
	}
	refT := t.Add(time.Duration(off) * time.Second).In(refLoc)
	_, refOff := refT.Zone()
	refRaw := rawOffset(ref, refT)
	if zoneRaw == refRaw && zoneSavings == refOff-refRaw {
		return mzGeneric, true
	}
	return f.partialLocationName(t, canon, p.Metazone, mzGeneric), true
}

// partialLocationName disambiguates a metazone generic
// name with the zone location through the fallback
// format: the country name when the zone is the
// reference zone for its metazone in its country, the
// exemplar city otherwise.
func (f *Formatter) partialLocationName(t time.Time, canon, mzID, mzGeneric string) string {
	loc := ""
	if country := cldrdata.ZoneCountries[canon]; country != "" && referenceZone(mzID, country) == canon {
		loc = f.territoryName(country)
	} else {
		loc = f.exemplarCity(t)
	}
	s := strings.Replace(f.loc.Data().FallbackFormat, "{0}", loc, 1)
	return strings.Replace(s, "{1}", mzGeneric, 1)
}

// locationName returns the generic location name: the
// country name for a country's primary zone, the
// exemplar city otherwise, in the locale region
// format. Zones without a country have no location
// name.
func (f *Formatter) locationName(t time.Time) (string, bool) {
	canon := canonicalZone(zoneDataName(t))
	country := cldrdata.ZoneCountries[canon]
	if country == "" {
		return "", false
	}
	loc := f.exemplarCity(t)
	if isPrimaryZone(canon, country) {
		loc = f.territoryName(country)
	}
	return strings.Replace(f.loc.Data().RegionFormat, "{0}", loc, 1), true
}

// territoryName returns the locale display name of a
// country code.
func (f *Formatter) territoryName(country string) string {
	if s, ok := f.loc.Data().TerritoryNames[country]; ok && s != "" {
		return s
	}
	return country
}

// isPrimaryZone reports whether the zone is its
// country's primary zone: the CLDR-designated primary
// zone, or the country's only canonical zone.
func isPrimaryZone(canon, country string) bool {
	if cldrdata.PrimaryZones[country] == canon {
		return true
	}
	return countryZoneCounts[country] == 1
}

var countryZoneCounts = func() map[string]int {
	m := map[string]int{}
	for _, c := range cldrdata.ZoneCountries {
		m[c]++
	}
	return m
}()

// referenceZone returns the reference zone for a
// metazone in a region, falling back to the world
// reference zone.
func referenceZone(mzID, region string) string {
	if z, ok := cldrdata.ReferenceZonesByRegion[mzID+"|"+region]; ok {
		return z
	}
	return cldrdata.ReferenceZonesWorld[mzID]
}

// localeRegion returns the region subtag of the
// Formatter's locale (for example "US" for en-US), or
// "001" when the tag carries no region.
func (f *Formatter) localeRegion() string {
	region := "001"
	for _, part := range strings.Split(f.loc.Tag(), "-") {
		if len(part) == 2 && part[0] >= 'A' && part[0] <= 'Z' && part[1] >= 'A' && part[1] <= 'Z' {
			region = part
		} else if len(part) == 3 && part[0] >= '0' && part[0] <= '9' {
			region = part
		}
	}
	return region
}

// rawOffset returns the zone's standard (raw) UTC
// offset at t. Where CLDR carries explicit metazone
// period offsets, the period standard offset is the
// raw offset. Otherwise the raw offset is the minimum
// offset in effect during the year containing t,
// which is the standard offset for zones whose
// daylight offset exceeds the standard offset.
func rawOffset(name string, t time.Time) int {
	if p, ok := periodAt(name, t.Unix()); ok && p.OffsetsKnown {
		return p.StdOffset
	}
	return minOffsetInYear(t)
}

var minOffsetCache sync.Map // string -> int, keyed by zone name and year

// minOffsetInYear returns the minimum UTC offset in
// effect in t's zone during the calendar year
// containing t, sampled monthly.
func minOffsetInYear(t time.Time) int {
	key := t.Location().String() + "|" + strconv.Itoa(t.Year())
	if v, ok := minOffsetCache.Load(key); ok {
		return v.(int)
	}
	loc := t.Location()
	_, min := t.Zone()
	for m := time.January; m <= time.December; m++ {
		u := time.Date(t.Year(), m, 15, 12, 0, 0, 0, loc)
		if _, off := u.Zone(); off < min {
			min = off
		}
	}
	minOffsetCache.Store(key, min)
	return min
}

// noDaylightSaving reports whether the zone has no
// daylight saving at t or within 184 days either
// side: the daylight savings (offset minus raw
// offset) is zero throughout the window.
func noDaylightSaving(name string, t time.Time) bool {
	loc := t.Location()
	const window = 184 * 24 * time.Hour
	start := t.Add(-window)
	end := t.Add(window)
	for u := start; !u.After(end); u = u.Add(6 * time.Hour) {
		_, off := u.In(loc).Zone()
		if off != rawOffset(name, u) {
			return false
		}
	}
	return true
}

var locationCache sync.Map // string -> *time.Location

// loadLocation loads a zone by name, caching results.
// It returns nil for names Go cannot load.
func loadLocation(name string) *time.Location {
	if v, ok := locationCache.Load(name); ok {
		return v.(*time.Location)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	locationCache.Store(name, loc)
	return loc
}

func genericOf(longGen, shortGen string, long bool) string {
	if long {
		return longGen
	}
	return shortGen
}

// zoneIDName renders the V field: 1 = BCP 47 short
// zone ID, 2 = zone ID as given, 3 = exemplar city,
// 4 = long generic name. Counts of 5 and above render
// the string "null", matching ICU.
func (f *Formatter) zoneIDName(t time.Time, count int) string {
	name := t.Location().String()
	switch {
	case count == 1:
		if id, ok := cldrdata.ZoneShortIDs[name]; ok {
			return id
		}
		if id, ok := cldrdata.ZoneShortIDs[canonicalZone(name)]; ok {
			return id
		}
		return "unk"
	case count == 2:
		if name != "" {
			return name
		}
		return customZoneID(t)
	case count == 3:
		return f.exemplarCity(t)
	case count == 4:
		if s, ok := f.locationName(t); ok {
			return s
		}
		return f.localizedGMT(t, true)
	default:
		return "null"
	}
}

// customZoneID renders the GMT-offset zone ID of a
// fixed-offset zone with no name, in the form
// GMT+07:00.
func customZoneID(t time.Time) string {
	_, off := t.Zone()
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("GMT%s%02d:%02d", sign, off/3600, off%3600/60)
}

// exemplarCity renders the V count-3 form: the CLDR
// exemplar city for the zone, resolved through the
// locale override, the root exemplar city, and the
// canonical zone. Zones without exemplar data derive
// the city from the canonical zone ID; zones with no
// canonical form render the localized unknown-location
// name.
func (f *Formatter) exemplarCity(t time.Time) string {
	d := f.loc.Data()
	name := zoneDataName(t)
	canon := canonicalZone(name)
	for _, cand := range [2]string{name, canon} {
		if city, ok := d.ExemplarCities[cand]; ok {
			return city
		}
	}
	for _, cand := range [2]string{name, canon} {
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
	if s, ok := d.ExemplarCities["Etc/Unknown"]; ok {
		return s
	}
	if s, ok := cldrdata.RootExemplarCities["Etc/Unknown"]; ok {
		return s
	}
	return "Unknown Location"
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
	'U': handleCyclicYear,
	'Q': quarterHandler(false),
	'q': quarterHandler(true),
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

// metazonePeriodAt returns the metazone period for
// the zone at t. Metazone names apply only for dates
// from the Unix epoch through the end of year 9999
// (9999-12-31T23:59:00Z), matching ICU metazone
// mapping coverage.
func metazonePeriodAt(name string, t time.Time) (cldrdata.MetazonePeriod, bool) {
	unix := t.Unix()
	if unix < 0 || unix >= 253402300740 {
		return cldrdata.MetazonePeriod{}, false
	}
	return periodAt(name, unix)
}

// periodAt returns the metazone period containing the
// Unix time, without the epoch range limit. Alternate
// zone names resolve through the canonical zone.
func periodAt(name string, unix int64) (cldrdata.MetazonePeriod, bool) {
	for _, p := range cldrdata.ZoneMetazones[name] {
		if unix >= p.From && unix < p.To {
			return p, true
		}
	}
	if canon := canonicalZone(name); canon != name {
		for _, p := range cldrdata.ZoneMetazones[canon] {
			if unix >= p.From && unix < p.To {
				return p, true
			}
		}
	}
	return cldrdata.MetazonePeriod{}, false
}

// daylightSaving reports whether t falls in its zone's
// daylight saving period in the sense used for
// standard/daylight name selection: the daylight
// savings (offset minus raw offset) is nonzero. The
// raw offset comes from the CLDR metazone period
// offsets where CLDR carries them, which encode the
// classic model for negative-DST zones (Dublin's
// daylight offset is +01:00, Irish Standard Time in
// summer); this is independent of the host tzdata
// IsDST encoding, which disagrees across Go tzdata
// releases for those zones. Where no period covers t,
// negative-DST zones resolve by offset and other zones
// by the tzdata IsDST flag.
func daylightSaving(t time.Time, zone string) bool {
	_, off := t.Zone()
	if _, ok := periodAt(zone, t.Unix()); ok {
		return off != rawOffset(zone, t)
	}
	if std, ok := negativeDSTStandardOffsets[zone]; ok {
		return off == std
	}
	return t.IsDST()
}

// zoneNamesFor returns the zone-specific names for a
// zone name, resolving through the canonical zone.
func zoneNamesFor(d *cldrdata.Locale, name string) (cldrdata.ZoneNames, bool) {
	if zn, ok := d.Zones[name]; ok {
		return zn, true
	}
	zn, ok := d.Zones[canonicalZone(name)]
	return zn, ok
}

// zoneSpecificName renders the z field: the specific
// non-location name for the zone at t (zone-specific
// name, else metazone specific name), falling back to
// the localized GMT format.
func (f *Formatter) zoneSpecificName(t time.Time, long bool) string {
	d := f.loc.Data()
	name := zoneDataName(t)
	dst := daylightSaving(t, name)
	if zn, ok := zoneNamesFor(d, name); ok {
		if s := pickZoneName(zn.LongStd, zn.LongDst, zn.ShortStd, zn.ShortDst, long, dst); s != "" {
			return s
		}
	}
	if p, ok := metazonePeriodAt(name, t); ok {
		if mz, ok := d.Metazones[p.Metazone]; ok {
			if s := f.metazoneSpecificName(p.Metazone, mz, long, dst); s != "" {
				return s
			}
		}
	}
	return f.localizedGMT(t, long)
}

// metazoneSpecificName returns a metazone specific
// name. A metazone long specific name equal to the
// GMT metazone's corresponding long name does not
// count as a specific name (ICU does not store such
// names; the Irish and British metazones' long
// standard names are the examples), so the localized
// GMT format applies instead. Short names are exempt:
// the British metazone's short standard name "GMT" in
// en-GB is a stored specific name. The GMT
// metazone's own names are exempt.
func (f *Formatter) metazoneSpecificName(mzID string, mz cldrdata.MetazoneNames, long, dst bool) string {
	s := pickZoneName(mz.LongStd, mz.LongDst, mz.ShortStd, mz.ShortDst, long, dst)
	if s == "" || mzID == "GMT" || !long {
		return s
	}
	if gmt, ok := f.loc.Data().Metazones["GMT"]; ok {
		if s == pickZoneName(gmt.LongStd, gmt.LongDst, gmt.ShortStd, gmt.ShortDst, long, dst) {
			return ""
		}
	}
	return s
}

// specificStandardName returns the standard specific
// name (zone-specific, else metazone) for the zone at
// t, or "" if none exists.
func (f *Formatter) specificStandardName(t time.Time, long bool) string {
	d := f.loc.Data()
	name := zoneDataName(t)
	if zn, ok := zoneNamesFor(d, name); ok {
		if s := pickZoneName(zn.LongStd, zn.LongDst, zn.ShortStd, zn.ShortDst, long, false); s != "" {
			return s
		}
	}
	if p, ok := metazonePeriodAt(name, t); ok {
		if mz, ok := d.Metazones[p.Metazone]; ok {
			return f.metazoneSpecificName(p.Metazone, mz, long, false)
		}
	}
	return ""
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
	// The suffix is the literal text after the minute
	// field of the hour-format pattern; some locales
	// carry a bidi mark there (he negative offsets end
	// with U+200E).
	suffix := ""
	if mi := strings.LastIndex(pat, "m"); mi >= 0 {
		suffix = pat[mi+1:]
	}
	var b strings.Builder
	b.WriteString(sign)
	b.WriteString(f.digits(hour))
	if long || m != 0 || s != 0 {
		b.WriteString(sep)
		b.WriteString(f.digits(fmt.Sprintf("%02d", m)))
		if s != 0 {
			b.WriteString(sep)
			b.WriteString(f.digits(fmt.Sprintf("%02d", s)))
		}
		// The hour-format suffix applies only when the
		// minute field renders; the short form with
		// zero minutes drops it with the field.
		b.WriteString(suffix)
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
