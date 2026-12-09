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
	var b strings.Builder
	f.appendTo(&b, t)
	return b.String()
}

// AppendFormat appends the formatted time to dst.
func (f *Formatter) AppendFormat(dst []byte, t time.Time) []byte {
	var b strings.Builder
	f.appendTo(&b, t)
	return append(dst, b.String()...)
}

func (f *Formatter) appendTo(b *strings.Builder, t time.Time) {
	d := f.loc.Data()
	year, month, day := t.Date()
	hour, min, sec := t.Clock()
	era := 1
	yearOfEra := year
	if year <= 0 {
		era = 0
		yearOfEra = 1 - year
	}
	weekday := int(t.Weekday()) // Sunday = 0

	for _, p := range f.parts {
		if p.kind == partLiteral {
			b.WriteString(p.literal)
			continue
		}
		switch p.field {
		case 'G':
			switch {
			case p.count >= 5:
				b.WriteString(d.ErasNarrow[era])
			case p.count == 4:
				b.WriteString(d.ErasNames[era])
			default:
				b.WriteString(d.ErasAbbr[era])
			}
		case 'y':
			b.WriteString(f.number(yearOfEra, p.count, true))
		case 'Y':
			wy := weekYear(year, month, day, d.FirstDay, d.MinDays)
			if wy <= 0 {
				wy = 1 - wy
			}
			b.WriteString(f.number(wy, p.count, true))
		case 'M', 'L':
			standalone := p.field == 'L'
			switch {
			case p.count >= 5:
				b.WriteString(monthName(d, standalone, 2, int(month)-1))
			case p.count == 4:
				b.WriteString(monthName(d, standalone, 0, int(month)-1))
			case p.count == 3:
				b.WriteString(monthName(d, standalone, 1, int(month)-1))
			default:
				b.WriteString(f.number(int(month), p.count, false))
			}
		case 'd':
			b.WriteString(f.number(day, p.count, false))
		case 'D':
			b.WriteString(f.number(t.YearDay(), p.count, false))
		case 'E':
			b.WriteString(dayName(d, false, dayWidth(p.count), weekday))
		case 'e':
			if p.count <= 2 {
				b.WriteString(f.number(localWeekday(weekday, d.FirstDay), p.count, false))
			} else {
				b.WriteString(dayName(d, false, dayWidth(p.count), weekday))
			}
		case 'c':
			if p.count <= 2 {
				b.WriteString(f.number(localWeekday(weekday, d.FirstDay), p.count, false))
			} else {
				b.WriteString(dayName(d, true, dayWidth(p.count), weekday))
			}
		case 'a':
			pm := 0
			if hour >= 12 {
				pm = 1
			}
			switch {
			case p.count >= 5:
				b.WriteString(d.DayPeriods[2][pm])
			case p.count == 4:
				b.WriteString(d.DayPeriods[0][pm])
			default:
				b.WriteString(d.DayPeriods[1][pm])
			}
		case 'h':
			b.WriteString(f.number((hour+11)%12+1, p.count, false))
		case 'H':
			b.WriteString(f.number(hour, p.count, false))
		case 'K':
			b.WriteString(f.number(hour%12, p.count, false))
		case 'k':
			h := hour
			if h == 0 {
				h = 24
			}
			b.WriteString(f.number(h, p.count, false))
		case 'm':
			b.WriteString(f.number(min, p.count, false))
		case 's':
			b.WriteString(f.number(sec, p.count, false))
		case 'S':
			b.WriteString(f.fraction(t.Nanosecond(), p.count))
		case 'z':
			b.WriteString(f.zoneSpecificName(t, p.count >= 4))
		case 'Z':
			b.WriteString(f.zoneZ(t, p.count))
		case 'X':
			b.WriteString(zoneISO(t, p.count, true))
		case 'x':
			b.WriteString(zoneISO(t, p.count, false))
		}
	}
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

// number renders a non-negative integer zero-padded to
// count digits (count 1 means no padding), using the
// locale's digits. For year fields (year=true), count 2
// renders the two-digit year.
func (f *Formatter) number(v, count int, year bool) string {
	if year && count == 2 {
		v %= 100
	}
	s := strconv.Itoa(v)
	if len(s) < count {
		s = strings.Repeat("0", count-len(s)) + s
	}
	return f.digits(s)
}

// fraction renders count fractional-second digits from a
// nanosecond value, truncating toward zero.
func (f *Formatter) fraction(ns, count int) string {
	s := fmt.Sprintf("%09d", ns)
	if count <= 9 {
		return f.digits(s[:count])
	}
	return f.digits(s + strings.Repeat("0", count-9))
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

// zoneSpecificName renders the z field: the specific
// non-location name for the zone at t, falling back to
// the localized GMT format.
func (f *Formatter) zoneSpecificName(t time.Time, long bool) string {
	d := f.loc.Data()
	name := t.Location().String()
	if name == "UTC" {
		name = "Etc/UTC"
	}
	dst := t.IsDST()
	if zn, ok := d.Zones[name]; ok {
		if s := pickZoneName(zn.LongStd, zn.LongDst, zn.ShortStd, zn.ShortDst, long, dst); s != "" {
			return s
		}
	}
	if periods, ok := cldrdata.ZoneMetazones[name]; ok {
		unix := t.Unix()
		for _, p := range periods {
			if unix >= p.From && unix < p.To {
				if mz, ok := d.Metazones[p.Metazone]; ok {
					if s := pickZoneName(mz.LongStd, mz.LongDst, mz.ShortStd, mz.ShortDst, long, dst); s != "" {
						return s
					}
				}
				break
			}
		}
	}
	return f.localizedGMT(t)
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
// for example "GMT-08:00".
func (f *Formatter) localizedGMT(t time.Time) string {
	d := f.loc.Data()
	_, off := t.Zone()
	if off == 0 {
		return d.GmtZero
	}
	return strings.Replace(d.GmtFormat, "{0}", f.gmtOffset(off), 1)
}

// gmtOffset renders an offset with the locale hour format,
// for example "+08:00" from "+HH:mm;-HH:mm".
func (f *Formatter) gmtOffset(off int) string {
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
	var b strings.Builder
	for i := 0; i < len(pat); {
		c := pat[i]
		if c == 'H' || c == 'm' {
			j := i
			for j < len(pat) && pat[j] == c {
				j++
			}
			v := h
			if c == 'm' {
				v = m
			}
			sv := strconv.Itoa(v)
			if j-i >= 2 && len(sv) < 2 {
				sv = "0" + sv
			}
			b.WriteString(f.digits(sv))
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	if s != 0 {
		b.WriteString(f.digits(fmt.Sprintf(":%02d", s)))
	}
	return b.String()
}

// zoneZ renders the Z field.
func (f *Formatter) zoneZ(t time.Time, count int) string {
	switch {
	case count == 4:
		return f.localizedGMT(t)
	case count >= 5:
		return isoOffset(t, 5, false)
	default:
		return isoOffset(t, 2, false)
	}
}

// zoneISO renders the X (utcZ=true) and x fields.
func zoneISO(t time.Time, count int, utcZ bool) string {
	if count > 5 {
		count = 5
	}
	return isoOffset(t, count, utcZ)
}

// isoOffset renders an ISO 8601 offset at the given
// precision: 1=±HH, 2=±HHmm, 3=±HH:mm, 4=±HHmm[ss],
// 5=±HH:mm[:ss]. When utcZ is true, a zero offset renders
// as "Z". Digits are always ASCII, per ISO 8601.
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
		return fmt.Sprintf("%s%02d:%02d", sign, h, m)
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
// locale's combining pattern for the date style.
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
	combining := loc.Data().DateTimeFmt[dateStyle]
	out := strings.Replace(combining, "{1}", date, 1)
	out = strings.Replace(out, "{0}", tim, 1)
	return out, nil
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
