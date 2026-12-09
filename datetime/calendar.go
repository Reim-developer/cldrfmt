package datetime

import (
	"math/bits"
	"sort"
	"time"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
)

// This file is the calendar engine: it converts between
// absolute days (Julian day numbers) and calendar fields
// for every supported calendar, and supplies the
// resolution primitives the parser needs (era and
// year-of-era conversion, month normalization, week
// boundaries). Arithmetic calendars are computed from
// their defining rules; the Chinese, Islamic, and
// Umalqura calendars read generated tables
// (internal/cldrdata/caltables.go).

const jdnEpoch = 2440588 // JDN of 1970-01-01

// calFields holds the calendar fields of one absolute
// day, in ICU Calendar field terms.
type calFields struct {
	era      int
	year     int // YEAR field (year of era for era calendars)
	extYear  int // EXTENDED_YEAR
	month    int // MONTH, 0-based
	monthKey int // index into CalendarData month name slices
	// monthOrdinal is the 0-based ordinal of the month
	// within the year; Hebrew numeric months count
	// ordinals (the absent Adar I slot of a non-leap
	// year is skipped). For other calendars it equals
	// month.
	monthOrdinal  int
	leapMonth     bool
	leapYear      bool
	day           int
	dayOfYear     int
	jdn           int64
	newYearJDN    int64
	monthStartJDN int64
	relatedYear   int
}

type calKind int

const (
	kindGregorian calKind = iota // gregory, iso8601
	kindBuddhist
	kindJapanese
	kindROC
	kindPersian
	kindIslamicCivil // islamic-civil, islamic-tbla
	kindIslamicTable // islamic, islamic-rgsa
	kindUmalqura
	kindHebrew
	kindChinese
	kindCoptic
	kindEthiopic
	kindIndian
)

type calEngine struct {
	name string
	kind calKind
	// epochJDN is the JDN of extended year 1, month 1,
	// day 1 for epoch-based arithmetic calendars
	// (islamic-civil/tbla, coptic, ethiopic).
	epochJDN int64
	// pivot reports whether two-digit years pivot
	// (all calendars except japanese and chinese).
	pivot bool
}

var calEngines = map[string]*calEngine{
	"gregory":          {name: "gregory", kind: kindGregorian, pivot: true},
	"iso8601":          {name: "iso8601", kind: kindGregorian, pivot: true},
	"buddhist":         {name: "buddhist", kind: kindBuddhist, pivot: true},
	"japanese":         {name: "japanese", kind: kindJapanese},
	"roc":              {name: "roc", kind: kindROC, pivot: true},
	"persian":          {name: "persian", kind: kindPersian, pivot: true},
	"islamic":          {name: "islamic", kind: kindIslamicTable, pivot: true},
	"islamic-rgsa":     {name: "islamic-rgsa", kind: kindIslamicTable, pivot: true},
	"islamic-civil":    {name: "islamic-civil", kind: kindIslamicCivil, epochJDN: 1948440, pivot: true},
	"islamic-tbla":     {name: "islamic-tbla", kind: kindIslamicCivil, epochJDN: 1948439, pivot: true},
	"islamic-umalqura": {name: "islamic-umalqura", kind: kindUmalqura, pivot: true},
	"hebrew":           {name: "hebrew", kind: kindHebrew, pivot: true},
	"chinese":          {name: "chinese", kind: kindChinese},
	"coptic":           {name: "coptic", kind: kindCoptic, epochJDN: 1825030, pivot: true},
	"ethiopic":         {name: "ethiopic", kind: kindEthiopic, epochJDN: 1724221, pivot: true},
	"indian":           {name: "indian", kind: kindIndian, pivot: true},
}

func engineFor(calendar string) *calEngine {
	return calEngines[calendar]
}

// --- JDN conversions ---

func jdnOfTime(t time.Time) int64 {
	y, m, d := t.Date()
	return daysFromCivil(int64(y), int64(m), int64(d)) + jdnEpoch
}

func weekdayOfJDN(jdn int64) int {
	return int(mod7(int(jdn + 1)))
}

// civilFromDays converts days since 1970-01-01 to a
// proleptic Gregorian date (Howard Hinnant's algorithm).
func civilFromDays(z int64) (int, int, int) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if mp >= 10 {
		m = mp - 9
	}
	if m <= 2 {
		y++
	}
	return int(y), int(m), int(d)
}

func gregorianJDN(y, m, d int) int64 {
	return daysFromCivil(int64(y), int64(m), int64(d)) + jdnEpoch
}

func julianJDN(y, m, d int) int64 {
	a := int64((14 - m) / 12)
	yy := int64(y) + 4800 - a
	mm := int64(m) + 12*a - 3
	return int64(d) + (153*mm+2)/5 + 365*yy + yy/4 - 32083
}

func julianFromJDN(jdn int64) (int, int, int) {
	c := jdn + 32082
	d := floorDiv(4*c+3, 1461)
	e := c - floorDiv(1461*d, 4)
	m := floorDiv(5*e+2, 153)
	day := e - floorDiv(153*m+2, 5) + 1
	month := m + 3 - 12*floorDiv(m, 10)
	year := d - 4800 + floorDiv(m, 10)
	return int(year), int(month), int(day)
}

const gregorianCutoverJDN = 2299161 // 1582-10-15

// hybridJDN converts hybrid Julian/Gregorian fields to a
// JDN: dates before 1582-10-15 use Julian rules.
func hybridJDN(y, m, d int) int64 {
	if y > 1582 || (y == 1582 && (m > 10 || (m == 10 && d >= 15))) {
		return gregorianJDN(y, m, d)
	}
	return julianJDN(y, m, d)
}

func hybridFromJDN(jdn int64) (int, int, int) {
	if jdn >= gregorianCutoverJDN {
		return civilFromDays(jdn - jdnEpoch)
	}
	return julianFromJDN(jdn)
}

func gregorianLeap(y int) bool {
	return floorMod(int64(y), 4) == 0 && (floorMod(int64(y), 100) != 0 || floorMod(int64(y), 400) == 0)
}

func floorMod(a, b int64) int64 {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

// --- Japanese eras ---

var japaneseEraStarts = []struct {
	era   int
	year  int
	month int
	day   int
}{
	{232, 1868, 10, 23},
	{233, 1912, 7, 30},
	{234, 1926, 12, 25},
	{235, 1989, 1, 8},
	{236, 2019, 5, 1},
}

func japaneseEraStartJDN(era int) int64 {
	for _, e := range japaneseEraStarts {
		if e.era == era {
			return gregorianJDN(e.year, e.month, e.day)
		}
	}
	return 0
}

// --- Persian ---

const persianEpochJDN = 1948320

var persianNonLeap = map[int]bool{
	1502: true, 1601: true, 1634: true, 1667: true, 1700: true, 1733: true,
	1766: true, 1799: true, 1832: true, 1865: true, 1898: true, 1931: true,
	1964: true, 1997: true, 2030: true, 2059: true, 2063: true, 2096: true,
	2129: true, 2158: true, 2162: true, 2191: true, 2195: true, 2224: true,
	2228: true, 2257: true, 2261: true, 2290: true, 2294: true, 2323: true,
	2327: true, 2356: true, 2360: true, 2389: true, 2393: true, 2422: true,
	2426: true, 2455: true, 2459: true, 2488: true, 2492: true, 2521: true,
	2525: true, 2554: true, 2558: true, 2587: true, 2591: true, 2620: true,
	2624: true, 2653: true, 2657: true, 2686: true, 2690: true, 2719: true,
	2723: true, 2748: true, 2752: true, 2756: true, 2781: true, 2785: true,
	2789: true, 2818: true, 2822: true, 2847: true, 2851: true, 2855: true,
	2880: true, 2884: true, 2888: true, 2913: true, 2917: true, 2921: true,
	2946: true, 2950: true, 2954: true, 2979: true, 2983: true, 2987: true,
}

func persianLeap(y int) bool {
	if persianNonLeap[y] {
		return false
	}
	if persianNonLeap[y-1] {
		return true
	}
	return floorMod(int64(25*y+11), 33) < 8
}

// persianBaseLeaps counts base-rule leap years in [a, b).
func persianBaseLeaps(a, b int) int64 {
	if a >= b {
		return 0
	}
	n := int64(b - a)
	count := 8 * (n / 33)
	for i := a + int(n/33)*33; i < b; i++ {
		if floorMod(int64(25*i+11), 33) < 8 {
			count++
		}
	}
	return count
}

func persianDaysBefore(y int) int64 {
	if y >= 1 {
		days := 365*int64(y-1) + persianBaseLeaps(1, y)
		if persianNonLeap[y-1] {
			days--
		}
		return days
	}
	return -(365*int64(1-y) + persianBaseLeaps(y, 1))
}

func persianYearStart(y int) int64 {
	return persianEpochJDN + persianDaysBefore(y)
}

func persianMonthLengths(y int) []int {
	last := 29
	if persianLeap(y) {
		last = 30
	}
	return []int{31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, last}
}

// --- Islamic civil ---

func islamicCivilLeap(y int) bool {
	switch floorMod(int64(y), 30) {
	case 2, 5, 7, 10, 13, 16, 18, 21, 24, 26, 29:
		return true
	}
	return false
}

func islamicCivilDaysBefore(y int) int64 {
	// Leap years in [1, y): 11 per 30-year cycle.
	count := func(a, b int) int64 {
		if a >= b {
			return 0
		}
		n := int64(b - a)
		c := 11 * (n / 30)
		for i := a + int(n/30)*30; i < b; i++ {
			if islamicCivilLeap(i) {
				c++
			}
		}
		return c
	}
	if y >= 1 {
		return 354*int64(y-1) + count(1, y)
	}
	return -(354*int64(1-y) + count(y, 1))
}

func islamicCivilMonthLengths(y int) []int {
	out := make([]int, 12)
	for m := 0; m < 12; m++ {
		out[m] = 29
		if m%2 == 0 {
			out[m] = 30
		}
	}
	if islamicCivilLeap(y) {
		out[11] = 30
	}
	return out
}

// --- Table calendars ---

var chineseStarts = func() []int64 {
	out := make([]int64, len(cldrdata.ChineseYearDelta)+1)
	jdn := int64(cldrdata.ChineseBaseJDN)
	for i, d := range cldrdata.ChineseYearDelta {
		jdn += int64(d)
		out[i] = jdn
	}
	out[len(out)-1] = jdn + int64(chineseYearLength(cldrdata.ChineseMaxYear))
	return out
}()

func chineseYearLength(y int) int {
	packed := cldrdata.ChineseYearMonths[y-cldrdata.ChineseMinYear]
	n := 348 + bits.OnesCount32(packed&0xfff)
	if leapIdx := int(packed>>12&0xf) - 1; leapIdx >= 0 {
		n += 29
		if packed>>16&1 == 1 {
			n++
		}
	}
	return n
}

// chineseMonthLengths returns ordinal month lengths with
// the leap month inserted after its regular month.
func chineseMonthLengths(y int) []int {
	packed := cldrdata.ChineseYearMonths[y-cldrdata.ChineseMinYear]
	leapIdx := int(packed>>12&0xf) - 1
	out := make([]int, 0, 13)
	for m := 0; m < 12; m++ {
		l := 29
		if packed>>m&1 == 1 {
			l = 30
		}
		out = append(out, l)
		if m == leapIdx {
			ll := 29
			if packed>>16&1 == 1 {
				ll = 30
			}
			out = append(out, ll)
		}
	}
	return out
}

func chineseLeapIdx(y int) int {
	return int(cldrdata.ChineseYearMonths[y-cldrdata.ChineseMinYear]>>12&0xf) - 1
}

var islamicStarts = func() []int64 {
	out := make([]int64, len(cldrdata.IslamicYearMonths)+1)
	jdn := int64(cldrdata.IslamicBaseJDN)
	for i, mask := range cldrdata.IslamicYearMonths {
		out[i] = jdn
		jdn += int64(348 + bits.OnesCount16(mask))
	}
	out[len(out)-1] = jdn
	return out
}()

var umalquraStarts = func() []int64 {
	out := make([]int64, len(cldrdata.UmalquraYearMonths)+1)
	jdn := int64(cldrdata.UmalquraBaseJDN)
	for i, mask := range cldrdata.UmalquraYearMonths {
		out[i] = jdn
		jdn += int64(348 + bits.OnesCount16(mask))
	}
	out[len(out)-1] = jdn
	return out
}()

func maskMonthLengths(mask uint16) []int {
	out := make([]int, 12)
	for m := 0; m < 12; m++ {
		out[m] = 29
		if mask>>m&1 == 1 {
			out[m] = 30
		}
	}
	return out
}

// --- Hebrew ---

const hebrewEpochJDN = 347998

func hebrewLeap(y int) bool {
	return floorMod(int64(7*y+1), 19) < 7
}

// hebrewNewYear returns the JDN of 1 Tishri of year y.
func hebrewNewYear(y int) int64 {
	months := floorDiv(int64(235*y-234), 19)
	// Molad tohu is day 2 (Monday), 5 hours 204 parts
	// after the start of the Hebrew day (18:00).
	parts := 5604 + 765433*months
	day := floorDiv(parts, 25920)
	p := floorMod(parts, 25920)
	wd := floorMod(day+1, 7) // Sunday = 0; day 0 is Monday
	// The postponement rules: molad zaken (molad at or
	// after noon), GaTRaD (Tuesday molad at or after
	// 9h204p in a non-leap year), and BeTuTaKPaT
	// (Monday molad at or after 15h589p after a leap
	// year) postpone by one day; Lo ADU then keeps
	// Rosh Hashanah off Sunday, Wednesday, and Friday.
	delay := int64(0)
	if p >= 19440 || (wd == 2 && p >= 9924 && !hebrewLeap(y)) ||
		(wd == 1 && p >= 16789 && hebrewLeap(y-1)) {
		delay = 1
	}
	if wd2 := floorMod(day+delay+1, 7); wd2 == 0 || wd2 == 3 || wd2 == 5 {
		delay++
	}
	return hebrewEpochJDN + day + delay
}

func hebrewYearLength(y int) int {
	return int(hebrewNewYear(y+1) - hebrewNewYear(y))
}

// hebrewMonthLengths returns ordinal month lengths:
// Tishri..Elul with Adar I present only in leap years.
func hebrewMonthLengths(y int) []int {
	yl := hebrewYearLength(y)
	heshvan, kislev := 29, 30
	if yl == 355 || yl == 385 {
		heshvan = 30
	}
	if yl == 353 || yl == 383 {
		kislev = 29
	}
	out := []int{30, heshvan, kislev, 29, 30}
	if hebrewLeap(y) {
		out = append(out, 30, 29)
	} else {
		out = append(out, 29)
	}
	return append(out, 30, 29, 30, 29, 30, 29)
}

// --- Coptic / Ethiopic ---

func quadLeap(y int) bool { // coptic/ethiopic leap rule
	return floorMod(int64(y), 4) == 3
}

func quadDaysBefore(y int) int64 {
	count := func(a, b int) int64 {
		if a >= b {
			return 0
		}
		return floorDiv(int64(b-4), 4) - floorDiv(int64(a-4), 4)
	}
	if y >= 1 {
		return 365*int64(y-1) + count(1, y)
	}
	return -(365*int64(1-y) + count(y, 1))
}

func quadMonthLengths(y int) []int {
	out := make([]int, 13)
	for i := 0; i < 12; i++ {
		out[i] = 30
	}
	out[12] = 5
	if quadLeap(y) {
		out[12] = 6
	}
	return out
}

// --- Indian (Saka) ---

func indianYearStart(y int) int64 {
	gy := y + 78
	jdn := gregorianJDN(gy, 3, 22)
	if gregorianLeap(gy) {
		jdn--
	}
	return jdn
}

func indianMonthLengths(y int) []int {
	first := 30
	if gregorianLeap(y + 78) {
		first = 31
	}
	return []int{first, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 30}
}

// --- Engine queries ---

// yearStartJDN returns the JDN of the first day of
// extended year y.
func (e *calEngine) yearStartJDN(y int) int64 {
	switch e.kind {
	case kindGregorian, kindBuddhist, kindJapanese, kindROC:
		return gregorianJDN(y, 1, 1)
	case kindPersian:
		return persianYearStart(y)
	case kindIslamicCivil:
		return e.epochJDN + islamicCivilDaysBefore(y)
	case kindIslamicTable:
		if y >= cldrdata.IslamicMinYear && y <= cldrdata.IslamicMaxYear {
			return islamicStarts[y-cldrdata.IslamicMinYear]
		}
		return 1948440 + islamicCivilDaysBefore(y)
	case kindUmalqura:
		if y >= cldrdata.UmalquraMinYear && y <= cldrdata.UmalquraMaxYear {
			return umalquraStarts[y-cldrdata.UmalquraMinYear]
		}
		return 1948440 + islamicCivilDaysBefore(y)
	case kindHebrew:
		return hebrewNewYear(y)
	case kindChinese:
		if y >= cldrdata.ChineseMinYear && y <= cldrdata.ChineseMaxYear {
			return chineseStarts[y-cldrdata.ChineseMinYear]
		}
		if y < cldrdata.ChineseMinYear {
			return chineseStarts[0] - int64(cldrdata.ChineseMinYear-y)*365
		}
		return chineseStarts[len(chineseStarts)-1] + int64(y-cldrdata.ChineseMaxYear-1)*365
	case kindCoptic, kindEthiopic:
		return e.epochJDN + quadDaysBefore(y)
	case kindIndian:
		return indianYearStart(y)
	}
	return 0
}

// monthLengths returns the ordinal month lengths of
// extended year y.
func (e *calEngine) monthLengths(y int) []int {
	switch e.kind {
	case kindGregorian, kindBuddhist, kindJapanese, kindROC:
		out := make([]int, 12)
		for m := 1; m <= 12; m++ {
			out[m-1] = int(gregorianJDN(y, m+1, 1) - gregorianJDN(y, m, 1))
			if m == 12 {
				out[m-1] = int(gregorianJDN(y+1, 1, 1) - gregorianJDN(y, 12, 1))
			}
		}
		return out
	case kindPersian:
		return persianMonthLengths(y)
	case kindIslamicCivil:
		return islamicCivilMonthLengths(y)
	case kindIslamicTable:
		if y >= cldrdata.IslamicMinYear && y <= cldrdata.IslamicMaxYear {
			return maskMonthLengths(cldrdata.IslamicYearMonths[y-cldrdata.IslamicMinYear])
		}
		return islamicCivilMonthLengths(y)
	case kindUmalqura:
		if y >= cldrdata.UmalquraMinYear && y <= cldrdata.UmalquraMaxYear {
			return maskMonthLengths(cldrdata.UmalquraYearMonths[y-cldrdata.UmalquraMinYear])
		}
		return islamicCivilMonthLengths(y)
	case kindHebrew:
		return hebrewMonthLengths(y)
	case kindChinese:
		if y < cldrdata.ChineseMinYear {
			y = cldrdata.ChineseMinYear
		}
		if y > cldrdata.ChineseMaxYear {
			y = cldrdata.ChineseMaxYear
		}
		return chineseMonthLengths(y)
	case kindCoptic, kindEthiopic:
		return quadMonthLengths(y)
	case kindIndian:
		return indianMonthLengths(y)
	}
	return nil
}

func sumLengths(lengths []int, n int) int64 {
	var s int64
	for i := 0; i < n && i < len(lengths); i++ {
		s += int64(lengths[i])
	}
	return s
}

// fieldsFromJDN converts an absolute day to calendar
// fields.
func (e *calEngine) fieldsFromJDN(jdn int64) calFields {
	switch e.kind {
	case kindGregorian, kindBuddhist, kindJapanese, kindROC:
		gy, gm, gd := civilFromDays(jdn - jdnEpoch)
		f := calFields{
			extYear: gy, month: gm - 1, monthKey: gm - 1, day: gd,
			jdn: jdn, newYearJDN: gregorianJDN(gy, 1, 1),
			monthStartJDN: gregorianJDN(gy, gm, 1), relatedYear: gy,
		}
		f.monthOrdinal = f.month
		f.dayOfYear = int(jdn - f.newYearJDN + 1)
		switch e.kind {
		case kindGregorian:
			if gy > 0 {
				f.era, f.year = 1, gy
			} else {
				f.era, f.year = 0, 1-gy
			}
		case kindBuddhist:
			f.era, f.year = 0, gy+543
		case kindROC:
			if gy >= 1912 {
				f.era, f.year = 1, gy-1911
			} else {
				f.era, f.year = 0, 1912-gy
			}
		case kindJapanese:
			f.era, f.year = japaneseEraYear(jdn, gy)
		}
		return f
	case kindChinese:
		return e.chineseFields(jdn)
	case kindHebrew:
		return e.hebrewFields(jdn)
	default:
		return e.ordinalFields(jdn)
	}
}

func japaneseEraYear(jdn int64, gy int) (int, int) {
	for i := len(japaneseEraStarts) - 1; i >= 0; i-- {
		e := japaneseEraStarts[i]
		if jdn >= gregorianJDN(e.year, e.month, e.day) {
			return e.era, gy - e.year + 1
		}
	}
	if gy > 0 {
		return 1, gy
	}
	return 0, 1 - gy
}

func (e *calEngine) chineseFields(jdn int64) calFields {
	// Clamp into the table range for field computation;
	// extYear is extrapolated by whole 365-day years
	// beyond the edges (documented in docs/api.md).
	ext := 0
	clamped := jdn
	if jdn < chineseStarts[0] {
		clamped = chineseStarts[0]
		ext = cldrdata.ChineseMinYear - int((chineseStarts[0]-jdn+364)/365)
	} else if jdn >= chineseStarts[len(chineseStarts)-1] {
		clamped = chineseStarts[len(chineseStarts)-1] - 1
		ext = cldrdata.ChineseMaxYear + int((jdn-chineseStarts[len(chineseStarts)-1]+365)/365)
	}
	i := sort.Search(len(chineseStarts), func(i int) bool { return chineseStarts[i] > clamped }) - 1
	year := cldrdata.ChineseMinYear + i
	if ext == 0 {
		ext = year
	}
	lengths := chineseMonthLengths(year)
	rem := clamped - chineseStarts[i]
	ordinal := 0
	for ordinal < len(lengths) && rem >= int64(lengths[ordinal]) {
		rem -= int64(lengths[ordinal])
		ordinal++
	}
	leapIdx := chineseLeapIdx(year)
	month := ordinal
	leap := false
	if leapIdx >= 0 && ordinal > leapIdx {
		month = ordinal - 1
		leap = ordinal == leapIdx+1
	}
	return calFields{
		era:     int(floorDiv(int64(ext+2636), 60)) + 1,
		year:    int(floorMod(int64(ext+2636), 60)) + 1,
		extYear: ext, month: month, monthKey: month, monthOrdinal: month,
		leapMonth: leap, leapYear: leapIdx >= 0,
		day: int(rem) + 1, dayOfYear: int(clamped-chineseStarts[i]) + 1,
		jdn: jdn, newYearJDN: chineseStarts[i],
		monthStartJDN: clamped - rem, relatedYear: ext,
	}
}

func (e *calEngine) hebrewFields(jdn int64) calFields {
	y := int(floorDiv((jdn-hebrewEpochJDN)*19, 6940)) + 1
	for hebrewNewYear(y) > jdn {
		y--
	}
	for hebrewNewYear(y+1) <= jdn {
		y++
	}
	lengths := hebrewMonthLengths(y)
	rem := jdn - hebrewNewYear(y)
	ordinal := 0
	for ordinal < len(lengths) && rem >= int64(lengths[ordinal]) {
		rem -= int64(lengths[ordinal])
		ordinal++
	}
	slot := ordinal
	if !hebrewLeap(y) && ordinal >= 5 {
		slot = ordinal + 1
	}
	return calFields{
		era: 0, year: y, extYear: y, month: slot, monthKey: slot,
		monthOrdinal: ordinal,
		leapYear:     hebrewLeap(y),
		day:          int(rem) + 1, dayOfYear: int(jdn-hebrewNewYear(y)) + 1,
		jdn: jdn, newYearJDN: hebrewNewYear(y),
		monthStartJDN: jdn - rem, relatedYear: y - 3760,
	}
}

// ordinalFields handles calendars whose months are a
// simple ordinal sequence within the year.
// hybridExtYear returns the extended year of a JDN in
// the hybrid Julian/Gregorian calendar.
func hybridExtYear(jdn int64) int {
	y, _, _ := hybridFromJDN(jdn)
	return y
}

func (e *calEngine) ordinalFields(jdn int64) calFields {
	y := e.yearOfJDN(jdn)
	lengths := e.monthLengths(y)
	rem := jdn - e.yearStartJDN(y)
	month := 0
	for month < len(lengths) && rem >= int64(lengths[month]) {
		rem -= int64(lengths[month])
		month++
	}
	f := calFields{
		extYear: y, month: month, monthKey: month, monthOrdinal: month,
		day: int(rem) + 1, dayOfYear: int(jdn-e.yearStartJDN(y)) + 1,
		jdn: jdn, newYearJDN: e.yearStartJDN(y), monthStartJDN: jdn - rem,
	}
	switch e.kind {
	case kindPersian:
		f.era, f.year, f.relatedYear = 0, y, y+622
	case kindIslamicCivil, kindIslamicTable, kindUmalqura:
		f.era, f.year = 0, y
		f.relatedYear = islamicRelatedYear(y)
	case kindCoptic:
		if y >= 1 {
			f.era, f.year = 1, y
		} else {
			f.era, f.year = 0, 1-y
		}
		f.relatedYear = y + 284
	case kindEthiopic:
		if y >= 1 {
			f.era, f.year = 1, y
		} else {
			f.era, f.year = 0, y+5500
		}
		f.relatedYear = y + 8
	case kindIndian:
		f.era, f.year, f.relatedYear = 0, y, y+79
	}
	return f
}

func (e *calEngine) yearOfJDN(jdn int64) int {
	var y int
	switch e.kind {
	case kindPersian:
		y = int(floorDiv((jdn-persianEpochJDN)*33, 12053)) + 1
	case kindIslamicCivil:
		y = int(floorDiv((jdn-e.epochJDN)*30, 10631)) + 1
	case kindIslamicTable:
		if jdn >= islamicStarts[0] && jdn < islamicStarts[len(islamicStarts)-1] {
			i := sort.Search(len(islamicStarts), func(i int) bool { return islamicStarts[i] > jdn }) - 1
			return cldrdata.IslamicMinYear + i
		}
		y = int(floorDiv((jdn-1948440)*30, 10631)) + 1
	case kindUmalqura:
		if jdn >= umalquraStarts[0] && jdn < umalquraStarts[len(umalquraStarts)-1] {
			i := sort.Search(len(umalquraStarts), func(i int) bool { return umalquraStarts[i] > jdn }) - 1
			return cldrdata.UmalquraMinYear + i
		}
		y = int(floorDiv((jdn-1948440)*30, 10631)) + 1
	case kindCoptic, kindEthiopic:
		y = int(floorDiv((jdn-e.epochJDN)*4, 1461)) + 1
	case kindIndian:
		gy, _, _ := civilFromDays(jdn - jdnEpoch)
		y = gy - 78
	}
	for e.yearStartJDN(y) > jdn {
		y--
	}
	for e.yearStartJDN(y+1) <= jdn {
		y++
	}
	return y
}

// --- Week computations ---

func startOfWeekYearJDN(e *calEngine, extYear, firstDay, minDays int) int64 {
	ny := e.yearStartJDN(extYear)
	offset := int64(mod7(weekdayOfJDN(ny) - firstDay))
	start := ny - offset
	if 7-offset < int64(minDays) {
		start += 7
	}
	return start
}

func (f calFields) weekYearExt(e *calEngine, firstDay, minDays int) int {
	if f.jdn < startOfWeekYearJDN(e, f.extYear, firstDay, minDays) {
		return f.extYear - 1
	}
	if f.jdn >= startOfWeekYearJDN(e, f.extYear+1, firstDay, minDays) {
		return f.extYear + 1
	}
	return f.extYear
}

// weekYearField converts an extended week year to the
// YEAR-field value the Y field renders: the era year
// of the week year's first Gregorian day for the
// Gregorian-derived calendars, the cyclic year at the
// week year's start for Chinese, and the extended
// year itself where YEAR equals EXTENDED_YEAR.
func (e *calEngine) weekYearField(wyExt, firstDay, minDays int) int {
	switch e.kind {
	case kindBuddhist:
		return wyExt + 543
	case kindJapanese, kindROC:
		return e.fieldsFromJDN(gregorianJDN(wyExt, 1, 1)).year
	case kindChinese:
		return e.fieldsFromJDN(startOfWeekYearJDN(e, wyExt, firstDay, minDays)).year
	}
	return wyExt
}

func (f calFields) weekOfYear(e *calEngine, firstDay, minDays int) int {
	wy := f.weekYearExt(e, firstDay, minDays)
	return int((f.jdn-startOfWeekYearJDN(e, wy, firstDay, minDays))/7) + 1
}

func (f calFields) weekOfMonth(firstDay, minDays int) int {
	offset := mod7(weekdayOfJDN(f.monthStartJDN) - firstDay)
	// The first partial week counts as week 1 only
	// when it holds at least minDays days of the
	// month; otherwise its days are week 0.
	w := (f.day+offset-1)/7 + 1
	if 7-offset < minDays {
		w--
	}
	return w
}

// --- Parse resolution primitives ---

type monthKind int

const (
	monthNumeric monthKind = iota
	monthText
	monthQuarter
)

// defaultExtYear is the extended year used when no year
// field is set.
func (e *calEngine) defaultExtYear() int {
	switch e.kind {
	case kindGregorian, kindBuddhist, kindJapanese, kindROC:
		return 1970
	default:
		return 1
	}
}

// defaultEra is the era assumed for a year-of-era value
// without an era field. nowJDN is the parse-time
// instant (the Japanese default era is the current era).
func (e *calEngine) defaultEra(nowJDN int64) int {
	switch e.kind {
	case kindGregorian, kindROC, kindCoptic, kindEthiopic, kindChinese:
		return 1
	case kindJapanese:
		era, _ := japaneseEraYear(nowJDN, 0)
		return era
	default:
		return 0
	}
}

// extFromEraYoe converts an era and year-of-era (YEAR
// field value) to an extended year.
func (e *calEngine) extFromEraYoe(era, yoe int) int {
	switch e.kind {
	case kindGregorian:
		if era == 0 {
			return 1 - yoe
		}
		return yoe
	case kindBuddhist:
		return yoe - 543
	case kindJapanese:
		for _, es := range japaneseEraStarts {
			if es.era == era {
				return es.year + yoe - 1
			}
		}
		if era == 0 {
			return 1 - yoe
		}
		return yoe
	case kindROC:
		if era == 0 {
			return 1912 - yoe
		}
		return yoe + 1911
	case kindChinese:
		return yoe + 60*(era-1) - 2637
	case kindCoptic:
		if era == 0 {
			return 1 - yoe
		}
		return yoe
	case kindEthiopic:
		if era == 0 {
			return yoe - 5500
		}
		return yoe
	default: // persian, islamic family, hebrew, indian
		return yoe
	}
}

// islamicRelatedYear converts an Islamic year to its
// related Gregorian year using the arithmetic
// approximation of ICU's IslamicCalendar (67 Islamic
// years span 65 Gregorian years, with the extra years
// distributed at a fixed point in the cycle). The
// result is a function of the year number alone.
func islamicRelatedYear(y int) int {
	cyc := 0
	if y >= 1397 {
		q := (y - 1397) / 67
		r := (y - 1397) % 67
		cyc = 2 * q
		if r >= 33 {
			cyc++
		}
	} else {
		q := (y-1396)/67 - 1
		r := (-(y - 1396)) % 67
		cyc = 2 * q
		if r <= 33 {
			cyc++
		}
	}
	return y + 579 - cyc
}

// islamicYearFromRelated inverts islamicRelatedYear
// using ICU's firstIslamicStartYearFromGrego
// approximation (65 Gregorian years span 67 Islamic
// years).
func islamicYearFromRelated(g int) int {
	cyc := 0
	if g >= 1977 {
		q := (g - 1977) / 65
		r := (g - 1977) % 65
		cyc = 2 * q
		if r >= 32 {
			cyc++
		}
	} else {
		q := (g-1976)/65 - 1
		r := (-(g - 1976)) % 65
		cyc = 2 * q
		if r <= 32 {
			cyc++
		}
	}
	return g - 579 + cyc
}

// relatedToExt converts a related year (r field) to an
// extended year.
func (e *calEngine) relatedToExt(r int) int {
	switch e.kind {
	case kindHebrew:
		return r + 3760
	case kindPersian:
		return r - 622
	case kindCoptic:
		return r - 284
	case kindEthiopic:
		return r - 8
	case kindIndian:
		return r - 79
	case kindIslamicCivil, kindIslamicTable, kindUmalqura:
		return islamicYearFromRelated(r)
	default:
		return r
	}
}

// resolveMonth converts a MONTH field value within
// extended year extYear to the month's start JDN,
// rolling the year as the calendar requires. It also
// returns the slot-model month start used by the Hebrew
// numeric week-of-month resolution (equal to monthStart
// for other calendars) and whether the Hebrew numeric
// week anomaly applies.
// monthOrder records the stamp order of the month
// field against the year fields, which ICU's Hebrew
// month resolution depends on.
type monthOrder int

const (
	orderNone       monthOrder = iota // no year field set
	orderYearFirst                    // a year field precedes the month
	orderMonthFirst                   // the month precedes every year field
)

// gregorianDerived reports whether the calendar uses
// hybrid Julian/Gregorian fields.
func (e *calEngine) gregorianDerived() bool {
	switch e.kind {
	case kindGregorian, kindBuddhist, kindJapanese, kindROC:
		return true
	}
	return false
}

func (e *calEngine) resolveMonth(extYear int, monthVal int64, kind monthKind, leap bool, order monthOrder) (int, int64, int64, bool) {
	m := int(monthVal)
	switch e.kind {
	case kindChinese:
		total := int64(extYear)*12 + monthVal
		y := int(floorDiv(total, 12))
		mm := int(total - int64(y)*12)
		leapIdx := -1
		if y >= cldrdata.ChineseMinYear && y <= cldrdata.ChineseMaxYear {
			leapIdx = chineseLeapIdx(y)
		}
		ordinal := mm
		if leapIdx >= 0 && leapIdx < mm {
			ordinal++
		}
		if leap && (leapIdx < 0 || mm <= leapIdx) {
			ordinal++
		}
		start := e.yearStartJDN(y) + sumLengths(e.monthLengths(y), ordinal)
		return y, start, start, false
	case kindHebrew:
		return e.resolveHebrewMonth(extYear, m, kind, leap, order)
	case kindCoptic, kindEthiopic:
		total := int64(extYear)*13 + monthVal
		y := int(floorDiv(total, 13))
		mm := int(total - int64(y)*13)
		start := e.yearStartJDN(y) + sumLengths(e.monthLengths(y), mm)
		return y, start, start, false
	default:
		total := int64(extYear)*12 + monthVal
		y := int(floorDiv(total, 12))
		mm := int(total - int64(y)*12)
		start := e.yearStartJDN(y) + sumLengths(e.monthLengths(y), mm)
		return y, start, start, false
	}
}

func (e *calEngine) resolveHebrewMonth(extYear, m int, kind monthKind, leap bool, order monthOrder) (int, int64, int64, bool) {
	leapY := hebrewLeap(extYear)
	ordinal := m
	switch kind {
	case monthNumeric:
		// ICU resolves a numeric Hebrew month
		// against the year in stamp order: with no
		// year field the MONTH value is a slot in
		// the default year; a preceding year field
		// makes it an ordinal (with the Elul slot
		// rolling past a non-leap year end); a
		// following year field shifts Adar I of a
		// non-leap year to Nisan.
		switch order {
		case orderNone:
			if !leapY && m >= 6 {
				ordinal--
			}
		case orderYearFirst:
			if !leapY && m >= 12 {
				ordinal++
			}
		case orderMonthFirst:
			if !leapY && m == 5 {
				ordinal++
			}
		}
	case monthText:
		if leap {
			// A leap-variant name (Adar II) resolves
			// seven ordinals past its slot.
			ordinal = m + 7
		} else if !leapY && m >= 6 {
			ordinal--
		}
	default: // monthQuarter: m is a slot
		if !leapY && m >= 6 {
			ordinal--
		}
	}
	y, ord := extYear, ordinal
	for {
		months := 12
		if hebrewLeap(y) {
			months = 13
		}
		if ord >= months {
			ord -= months
			y++
			continue
		}
		if ord < 0 {
			y--
			if hebrewLeap(y) {
				ord += 13
			} else {
				ord += 12
			}
			continue
		}
		break
	}
	start := hebrewNewYear(y) + sumLengths(hebrewMonthLengths(y), ord)
	// Slot-model start for the numeric week anomaly:
	// the slot ordinal of the raw MONTH value.
	slotOrd := m
	if !leapY && m >= 6 {
		slotOrd--
	}
	if !leapY && m >= 13 {
		slotOrd++
	}
	sy, so := extYear, slotOrd
	for {
		months := 12
		if hebrewLeap(sy) {
			months = 13
		}
		if so >= months {
			so -= months
			sy++
			continue
		}
		if so < 0 {
			sy--
			if hebrewLeap(sy) {
				so += 13
			} else {
				so += 12
			}
			continue
		}
		break
	}
	slotStart := hebrewNewYear(sy) + sumLengths(hebrewMonthLengths(sy), so)
	anomaly := kind == monthNumeric && m >= 5
	return y, start, slotStart, anomaly
}

// inRange reports whether a resolved JDN is inside the
// supported range for table calendars. Arithmetic
// calendars accept every JDN.
func (e *calEngine) inRange(jdn int64) bool {
	switch e.kind {
	case kindChinese:
		return jdn >= chineseStarts[0] && jdn < chineseStarts[len(chineseStarts)-1]
	case kindIslamicTable:
		return jdn >= islamicStarts[0] && jdn < islamicStarts[len(islamicStarts)-1]
	case kindUmalqura:
		return jdn >= umalquraStarts[0] && jdn < umalquraStarts[len(umalquraStarts)-1]
	}
	return true
}
