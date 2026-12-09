// Package locale parses and negotiates BCP 47 language tags
// against the locales for which cldrfmt carries CLDR data.
//
// A Locale value identifies one supported locale. Parsing
// follows RFC 5646; resolution to a supported locale follows
// the CLDR locale inheritance and likely-subtag rules
// (UTS #35, Part 1, Section 4).
package locale

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
)

// Errors returned by Parse.
var (
	// ErrInvalidTag reports a syntactically invalid tag.
	ErrInvalidTag = errors.New("locale: invalid language tag")
	// ErrUnsupportedLocale reports a well-formed tag whose
	// language cldrfmt carries no data for.
	ErrUnsupportedLocale = errors.New("locale: unsupported locale")
	// ErrUnsupportedCalendar reports a well-formed tag
	// whose -u-ca- calendar keyword names a calendar
	// cldrfmt does not support.
	ErrUnsupportedCalendar = errors.New("locale: unsupported calendar")
)

// calendars is the set of supported BCP 47 calendar
// names (the -u-ca- keyword values).
var calendars = map[string]bool{
	"gregory": true, "buddhist": true, "japanese": true,
	"roc": true, "persian": true, "islamic": true,
	"islamic-civil": true, "islamic-rgsa": true,
	"islamic-tbla": true, "islamic-umalqura": true,
	"hebrew": true, "chinese": true, "coptic": true,
	"ethiopic": true, "indian": true, "iso8601": true,
}

// Locale identifies one supported locale. The zero value is
// not a valid locale; obtain values from Parse.
type Locale struct {
	tag      string
	language string
	script   string
	region   string
	data     *cldrdata.Locale
	// calendar is the BCP 47 calendar name selected for
	// the locale: the -u-ca- keyword when the parsed tag
	// carried one, else the locale's CLDR default
	// calendar. calendarExplicit records the former so
	// Tag can round-trip the keyword.
	calendar         string
	calendarExplicit bool
	calData          *cldrdata.CalendarData
}

// Tag returns the BCP 47 tag of the resolved supported
// locale, for example "en-US". When the parsed tag
// carried a -u-ca- calendar keyword, Tag includes it in
// canonical form, for example "th-TH-u-ca-gregory".
func (l Locale) Tag() string {
	if l.calendarExplicit {
		return l.tag + "-u-ca-" + l.calendar
	}
	return l.tag
}

// String returns the BCP 47 tag of the locale.
func (l Locale) String() string { return l.Tag() }

// Calendar returns the BCP 47 name of the calendar
// selected for the locale, for example "gregory" or
// "buddhist".
func (l Locale) Calendar() string { return l.calendar }

// CalendarData returns the CLDR data for the locale's
// selected calendar. It is exported for the formatting
// packages in this module.
func (l Locale) CalendarData() *cldrdata.CalendarData { return l.calData }

// FirstDay returns the first day of the week for the
// locale and its selected calendar (0 = Sunday). The
// iso8601 calendar fixes Monday and a minimal-days
// value of 4, as in CLDR.
func (l Locale) FirstDay() int {
	if l.calendar == "iso8601" {
		return 1
	}
	return l.data.FirstDay
}

// MinDays returns the minimal number of days in the
// first week of a year for the locale and its selected
// calendar.
func (l Locale) MinDays() int {
	if l.calendar == "iso8601" {
		return 4
	}
	return l.data.MinDays
}

// Language returns the primary language subtag, for
// example "en".
func (l Locale) Language() string { return l.language }

// Script returns the script subtag of the resolved locale
// in title case, or "" when the locale carries no script
// subtag (for example "Hans" is implied by "zh-CN" but not
// part of its tag).
func (l Locale) Script() string { return l.script }

// Region returns the region subtag of the resolved locale,
// for example "US".
func (l Locale) Region() string { return l.region }

// Valid reports whether l is a resolved locale.
func (l Locale) Valid() bool { return l.data != nil }

// Data returns the resolved CLDR data for the locale. It
// is exported for the formatting packages in this module.
func (l Locale) Data() *cldrdata.Locale { return l.data }

// Supported returns the BCP 47 tags of all locales
// cldrfmt carries data for, in sorted order.
func Supported() []string {
	tags := make([]string, 0, len(cldrdata.Locales))
	for tag := range cldrdata.Locales {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return tags
}

// Parse resolves a BCP 47 language tag to a supported
// locale. Underscores are accepted as subtag separators,
// and letter case is normalized. Variant subtags and
// extension subtags other than the Unicode calendar
// keyword are accepted and ignored for resolution. The
// -u-ca-<calendar> keyword selects the locale's
// calendar; a syntactically valid but unsupported
// calendar value returns ErrUnsupportedCalendar.
//
// Resolution maximizes the tag with CLDR likely subtags
// and then falls back through progressively less specific
// forms (language-script-region, language-script,
// language-region, language), preferring a supported
// locale with matching script and region. A tag whose
// language is not supported returns ErrUnsupportedLocale.
func Parse(tag string) (Locale, error) {
	p, err := parseTag(tag)
	if err != nil {
		return Locale{}, err
	}
	if p.calendar != "" && !calendars[p.calendar] {
		return Locale{}, fmt.Errorf("%w: %q", ErrUnsupportedCalendar, p.calendar)
	}
	max := maximize(p)
	if loc, ok := resolve(max); ok {
		return loc, nil
	}
	// Fall back on the unmaximized form as well: an explicit
	// region may match a supported locale even when
	// maximization points elsewhere.
	if loc, ok := resolve(p); ok {
		return loc, nil
	}
	return Locale{}, fmt.Errorf("%w: %q", ErrUnsupportedLocale, tag)
}

// MustParse is like Parse but panics on error. It is
// intended for tags known at compile time.
func MustParse(tag string) Locale {
	loc, err := Parse(tag)
	if err != nil {
		panic(err)
	}
	return loc
}

type parsedTag struct {
	language string
	script   string
	region   string
	// calendar is the canonicalized -u-ca- keyword
	// value, or "" when the tag carries none.
	calendar string
}

func parseTag(tag string) (parsedTag, error) {
	if tag == "" {
		return parsedTag{}, fmt.Errorf("%w: empty tag", ErrInvalidTag)
	}
	norm := strings.ReplaceAll(tag, "_", "-")
	parts := strings.Split(norm, "-")
	for _, p := range parts {
		if p == "" || len(p) > 8 || !isAlnum(p) {
			return parsedTag{}, fmt.Errorf("%w: %q", ErrInvalidTag, tag)
		}
	}
	lang := strings.ToLower(parts[0])
	if len(lang) < 2 || !isAlpha(lang) {
		return parsedTag{}, fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	out := parsedTag{language: lang}
	i := 1
	// Script: a single 4-letter subtag before any region,
	// variant, or extension.
	if i < len(parts) && len(parts[i]) == 4 && isAlpha(parts[i]) {
		out.script = title(parts[i])
		i++
	}
	// Region: 2 letters or 3 digits.
	if i < len(parts) && (len(parts[i]) == 2 && isAlpha(parts[i]) || len(parts[i]) == 3 && isDigit(parts[i])) {
		out.region = strings.ToUpper(parts[i])
		i++
	}
	// Variants: 5-8 alphanumerics, or 4 starting with a
	// digit. Accepted and ignored for resolution.
	for i < len(parts) && isVariant(parts[i]) {
		i++
	}
	// Extensions: singleton subtags each introduce an
	// extension; the Unicode extension ("u") may carry
	// the calendar keyword. Private use ("x") ends
	// extension parsing.
	for i < len(parts) {
		singleton := strings.ToLower(parts[i])
		if len(singleton) != 1 {
			break
		}
		i++
		if singleton == "x" {
			break
		}
		start := i
		for i < len(parts) && len(parts[i]) != 1 {
			i++
		}
		if singleton == "u" {
			cal, err := unicodeCalendar(parts[start:i])
			if err != nil {
				return parsedTag{}, err
			}
			if cal != "" && out.calendar == "" {
				out.calendar = cal
			}
		}
	}
	return out, nil
}

func isVariant(p string) bool {
	if len(p) >= 5 && len(p) <= 8 {
		return true
	}
	return len(p) == 4 && p[0] >= '0' && p[0] <= '9'
}

// unicodeCalendar extracts the -u-ca- keyword value from
// Unicode extension subtags, canonicalized ("gregorian"
// becomes "gregory"). It returns "" when the extension
// carries no calendar keyword.
func unicodeCalendar(subtags []string) (string, error) {
	for i := 0; i < len(subtags); i++ {
		if len(subtags[i]) != 2 || strings.ToLower(subtags[i]) != "ca" {
			continue
		}
		var value []string
		for j := i + 1; j < len(subtags) && len(subtags[j]) >= 3; j++ {
			value = append(value, strings.ToLower(subtags[j]))
		}
		if len(value) == 0 {
			return "", fmt.Errorf("%w: calendar keyword without value", ErrInvalidTag)
		}
		cal := strings.Join(value, "-")
		if cal == "gregorian" {
			cal = "gregory"
		}
		return cal, nil
	}
	return "", nil
}

func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return len(s) > 0
}

func isDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return len(s) > 0
}

func title(s string) string {
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// maximize fills missing script and region subtags from
// CLDR likely subtags, following UTS #35 lookup order.
func maximize(p parsedTag) parsedTag {
	keys := []string{}
	if p.script != "" && p.region != "" {
		keys = append(keys, p.language+"_"+p.script+"_"+p.region)
	}
	if p.script != "" {
		keys = append(keys, p.language+"_"+p.script)
	}
	if p.region != "" {
		keys = append(keys, p.language+"_"+p.region)
	}
	keys = append(keys, p.language)
	for _, k := range keys {
		if v, ok := cldrdata.LikelySubtags[k]; ok {
			m := parseMaximized(v)
			if p.script == "" {
				p.script = m.script
			}
			if p.region == "" {
				p.region = m.region
			}
			if p.language == "und" {
				p.language = m.language
			}
			return p
		}
	}
	return p
}

func parseMaximized(v string) parsedTag {
	parts := strings.Split(v, "_")
	out := parsedTag{language: strings.ToLower(parts[0])}
	for _, p := range parts[1:] {
		if len(p) == 4 {
			out.script = title(p)
		} else {
			out.region = strings.ToUpper(p)
		}
	}
	return out
}

// supportedMaximized holds each supported locale's
// maximized subtags, computed once.
var supportedMaximized = func() map[string]parsedTag {
	m := map[string]parsedTag{}
	for tag := range cldrdata.Locales {
		p, _ := parseTag(tag)
		m[tag] = maximize(p)
	}
	return m
}()

// resolve finds the best supported locale for a parsed
// (usually maximized) tag.
func resolve(p parsedTag) (Locale, bool) {
	// Exact tag.
	if loc, ok := lookup(p.language, p.script, p.region, true, p.calendar); ok {
		return loc, true
	}
	// Language + region.
	if loc, ok := lookup(p.language, "", p.region, false, p.calendar); ok {
		return loc, true
	}
	// Language + script (against maximized supported forms).
	if p.script != "" {
		for _, tag := range Supported() {
			sm := supportedMaximized[tag]
			if sm.language == p.language && sm.script == p.script {
				return makeLocale(tag, p.calendar), true
			}
		}
	}
	// Language only: prefer the supported locale whose
	// maximized region matches, else the first supported
	// locale for the language in sorted order.
	var first string
	for _, tag := range Supported() {
		sm := supportedMaximized[tag]
		if sm.language != p.language {
			continue
		}
		if first == "" {
			first = tag
		}
		if p.region != "" && sm.region == p.region {
			return makeLocale(tag, p.calendar), true
		}
	}
	if first != "" {
		return makeLocale(first, p.calendar), true
	}
	return Locale{}, false
}

func lookup(lang, script, region string, exactScript bool, calendar string) (Locale, bool) {
	for tag, d := range cldrdata.Locales {
		if d.Language != lang || d.Region != region {
			continue
		}
		if exactScript && script != "" && d.Script != "" && d.Script != script {
			continue
		}
		return makeLocale(tag, calendar), true
	}
	return Locale{}, false
}

func makeLocale(tag, calendar string) Locale {
	d := cldrdata.Locales[tag]
	explicit := calendar != ""
	if !explicit {
		calendar = cldrdata.DefaultCalendar[tag]
	}
	return Locale{
		tag:              tag,
		language:         d.Language,
		script:           d.Script,
		region:           d.Region,
		data:             d,
		calendar:         calendar,
		calendarExplicit: explicit,
		calData:          cldrdata.CalendarDataTable[cldrdata.LocaleCalendars[tag][calendar]],
	}
}
