// Command gen regenerates the CLDR data tables in
// internal/cldrdata from the official Unicode CLDR JSON
// release. It is run by maintainers via go generate and is
// not part of the library's public API.
//
// Usage:
//
//	go run ./internal/gen -cldr /path/to/cldr-json -xml /path/to/cldr-common -out internal/cldrdata
//
// The -cldr directory is the root of an extracted
// cldr-<version>-json-full.zip release, containing the
// cldr-dates-full, cldr-core, and cldr-numbers-full
// packages. The -xml directory is the common directory
// of an extracted cldr-common-<version>.zip release; it
// supplies the root exemplar cities and the BCP 47 time
// zone short IDs, which the JSON packages do not carry.
// CLDR locale inheritance (parentLocales plus
// subtag truncation, ending at root) is resolved here, at
// generation time, so the emitted tables are complete per
// supported locale and the runtime performs plain lookups.
package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// cldrVersion is the CLDR release the tables are generated
// from. It must match the downloaded release.
const cldrVersion = "49.0.0"

// supportedLocales are the locales cldrfmt carries data
// for, in BCP 47 form.
var supportedLocales = []string{
	"en-US", "en-GB", "vi-VN", "de-DE", "fr-FR",
	"es-ES", "it-IT", "pt-BR", "ru-RU", "uk-UA",
	"pl-PL", "nl-NL", "sv-SE", "ja-JP", "ko-KR",
	"zh-CN", "zh-TW", "ar-EG", "hi-IN", "th-TH",
	"id-ID", "ms-MY", "fil-PH", "bn-BD", "ur-PK",
	"fa-IR", "tr-TR", "el-GR", "cs-CZ", "da-DK",
	"fi-FI", "nb-NO", "hu-HU", "ro-RO", "bg-BG",
	"hr-HR", "sk-SK", "sl-SI", "lt-LT", "lv-LV",
	"et-EE", "sr-RS", "he-IL", "sw-KE", "am-ET",
	"ne-NP", "si-LK", "km-KH", "lo-LA", "my-MM",
	"ka-GE", "az-AZ", "kk-KZ", "uz-UZ", "mn-MN",
	"ta-IN", "te-IN", "kn-IN", "ml-IN", "mr-IN",
	"pa-IN", "gu-IN", "or-IN", "as-IN",
}

func main() {
	cldrDir := flag.String("cldr", "", "path to extracted CLDR JSON release root")
	xmlDir := flag.String("xml", "", "path to extracted CLDR common XML directory")
	refZones := flag.String("refzones", "internal/gen/referencezones.json", "path to metazone reference zone table")
	outDir := flag.String("out", "internal/cldrdata", "output directory")
	flag.Parse()
	if *cldrDir == "" || *xmlDir == "" {
		fmt.Fprintln(os.Stderr, "gen: -cldr and -xml are required")
		os.Exit(2)
	}
	g := &generator{root: *cldrDir, xmlRoot: *xmlDir, refZonesPath: *refZones}
	if err := g.loadSupplemental(); err != nil {
		fatal(err)
	}
	locales := make([]*localeData, 0, len(supportedLocales))
	for _, tag := range supportedLocales {
		ld, err := g.buildLocale(tag)
		if err != nil {
			fatal(fmt.Errorf("%s: %w", tag, err))
		}
		locales = append(locales, ld)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}
	if err := g.writeData(filepath.Join(*outDir, "data.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeZones(filepath.Join(*outDir, "zones.go")); err != nil {
		fatal(err)
	}
	if err := g.writeLocales(filepath.Join(*outDir, "locales.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writePlural(filepath.Join(*outDir, "plural.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeNumbers(filepath.Join(*outDir, "numbers.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeRelative(filepath.Join(*outDir, "relativetime.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeSkeleton(filepath.Join(*outDir, "skeleton.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeCalendars(filepath.Join(*outDir, "calendars.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeUnits(filepath.Join(*outDir, "units.go"), locales); err != nil {
		fatal(err)
	}
	if err := g.writeLists(filepath.Join(*outDir, "lists.go"), locales); err != nil {
		fatal(err)
	}
	fmt.Printf("gen: wrote tables for %d locales from CLDR %s\n", len(locales), cldrVersion)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gen:", err)
	os.Exit(1)
}

type generator struct {
	root          string
	xmlRoot       string
	refZonesPath  string
	parents       map[string]string
	likelySubtags map[string]string
	weekFirstDay  map[string]string
	weekMinDays   map[string]string
	numberSystems map[string]map[string]any
	metazoneInfo  map[string]any
	xmlCache      map[string]*xmlLocaleFile
}

func (g *generator) readJSON(rel string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(g.root, rel))
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return v, nil
}

func (g *generator) loadSupplemental() error {
	pl, err := g.readJSON("cldr-core/supplemental/parentLocales.json")
	if err != nil {
		return err
	}
	g.parents = map[string]string{}
	for k, v := range dig(pl, "supplemental", "parentLocales", "parentLocale") {
		if s, ok := v.(string); ok {
			g.parents[k] = s
		}
	}
	ls, err := g.readJSON("cldr-core/supplemental/likelySubtags.json")
	if err != nil {
		return err
	}
	g.likelySubtags = map[string]string{}
	for k, v := range dig(ls, "supplemental", "likelySubtags") {
		if s, ok := v.(string); ok {
			g.likelySubtags[k] = s
		}
	}
	wd, err := g.readJSON("cldr-core/supplemental/weekData.json")
	if err != nil {
		return err
	}
	g.weekFirstDay = strMap(dig(wd, "supplemental", "weekData", "firstDay"))
	g.weekMinDays = strMap(dig(wd, "supplemental", "weekData", "minDays"))
	ns, err := g.readJSON("cldr-core/supplemental/numberingSystems.json")
	if err != nil {
		return err
	}
	g.numberSystems = map[string]map[string]any{}
	for k, v := range dig(ns, "supplemental", "numberingSystems") {
		if m, ok := v.(map[string]any); ok {
			g.numberSystems[k] = m
		}
	}
	mz, err := g.readJSON("cldr-core/supplemental/metaZones.json")
	if err != nil {
		return err
	}
	g.metazoneInfo = dig(mz, "supplemental", "metaZones", "metazoneInfo", "timezone")
	return nil
}

// chain returns the CLDR inheritance chain for a locale,
// most specific first, ending at root. It follows UTS #35
// locale inheritance: parentLocales overrides apply at
// every step; otherwise the parent is derived from the
// maximized form by dropping the region, then the script
// (so zh-TW inherits through zh-Hant, while en-GB still
// hits its en-001 parent override).
func (g *generator) chain(locale string) []string {
	var out []string
	seen := map[string]bool{}
	cur := locale
	for cur != "root" && cur != "und" && cur != "" && !seen[cur] {
		seen[cur] = true
		out = append(out, cur)
		if p, ok := g.parents[cur]; ok {
			cur = p
			continue
		}
		max := g.maximize(cur)
		next := ""
		if max != cur {
			if cand := dropRegion(max); cand != cur && !seen[cand] {
				next = cand
			}
		}
		if next == "" {
			next = truncateLast(cur)
		}
		cur = next
	}
	return append(out, "root")
}

// dropRegion removes the region subtag from a tag, if
// present.
func dropRegion(tag string) string {
	parts := strings.Split(tag, "-")
	var out []string
	for i, p := range parts {
		if i > 0 && (len(p) == 2 || len(p) == 3 && isAllDigits(p)) {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, "-")
}

// truncateLast removes the last subtag of a tag, or
// returns "root" for a bare language.
func truncateLast(tag string) string {
	if i := strings.LastIndex(tag, "-"); i > 0 {
		return tag[:i]
	}
	return "root"
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// maximize fills missing script and region subtags from
// CLDR likely subtags.
func (g *generator) maximize(locale string) string {
	parts := strings.Split(locale, "-")
	lang := parts[0]
	var script, region string
	for _, p := range parts[1:] {
		if len(p) == 4 {
			script = p
		} else if len(p) == 2 || len(p) == 3 {
			region = p
		}
	}
	keys := []string{}
	if script != "" && region != "" {
		keys = append(keys, locale)
	}
	if script != "" {
		keys = append(keys, lang+"-"+script)
	}
	if region != "" {
		keys = append(keys, lang+"-"+region)
	}
	keys = append(keys, lang)
	for _, k := range keys {
		if v, ok := g.likelySubtags[k]; ok {
			vp := strings.Split(v, "-")
			out := []string{lang}
			for _, p := range vp[1:] {
				if len(p) == 4 && script == "" {
					out = append(out, p)
				} else if len(p) == 4 {
					out = append(out, script)
				} else if region == "" {
					out = append(out, p)
				} else {
					out = append(out, region)
				}
			}
			return strings.Join(out, "-")
		}
	}
	return locale
}

// merged returns the deep-merged value of the given file
// subtree along the locale inheritance chain. get extracts
// the subtree from one locale's parsed file.
func (g *generator) merged(locale, pkg, file string, get func(map[string]any) map[string]any) map[string]any {
	merged := map[string]any{}
	chain := g.chain(locale)
	for i := len(chain) - 1; i >= 0; i-- {
		loc := chain[i]
		doc, err := g.readJSON(filepath.Join(pkg, "main", loc, file))
		if err != nil {
			continue // default-content locales have no file
		}
		sub := get(doc)
		if sub != nil {
			deepMerge(merged, sub)
		}
	}
	return merged
}

func deepMerge(dst, src map[string]any) {
	for k, v := range src {
		if vm, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				deepMerge(dm, vm)
				continue
			}
		}
		dst[k] = v
	}
}

func dig(m map[string]any, path ...string) map[string]any {
	cur := m
	for _, p := range path {
		next, ok := cur[p].(map[string]any)
		if !ok {
			return nil
		}
		cur = next
	}
	return cur
}

func strMap(m map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func str(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

// patternOf extracts a format pattern that may be a plain
// string or an object with a "_pattern" member.
func patternOf(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case map[string]any:
		return str(v, "_pattern")
	}
	return ""
}

type zoneNames struct {
	LongStd, LongDst, ShortStd, ShortDst string
	LongGen, ShortGen                    string
}

type metazoneNames struct {
	LongStd, LongDst, LongGen    string
	ShortStd, ShortDst, ShortGen string
}

type dayPeriodRule struct {
	Period int
	From   int // minutes since midnight
	Before int
	At     bool
}

type localeData struct {
	Tag            string
	Language       string
	Script         string
	Region         string
	MonthsFormat   [3][12]string // wide, abbreviated, narrow
	MonthsStand    [3][12]string
	QuartersFormat [3][4]string // wide, abbreviated, narrow
	QuartersStand  [3][4]string
	DaysFormat     [4][7]string // wide, abbreviated, short, narrow; Sunday first
	DaysStand      [4][7]string
	ErasAbbr       [2]string
	ErasNames      [2]string
	ErasNarrow     [2]string
	DayPeriods     [3][2]string // wide, abbreviated, narrow; am, pm
	// DayPeriodNames holds flexible day period names by
	// width (wide, abbreviated, narrow) and period index:
	// 0=am, 1=pm, 2=midnight, 3=noon, 4=morning1,
	// 5=morning2, 6=afternoon1, 7=afternoon2, 8=evening1,
	// 9=evening2, 10=night1, 11=night2.
	DayPeriodNames [3][12]string
	DayPeriodRules []dayPeriodRule
	DateFormats    [4]string // full, long, medium, short
	TimeFormats    [4]string
	DateTimeFmt    [4]string
	AtTimeFmt      [4]string
	HourFormat     string
	GmtFormat      string
	GmtZero        string
	RegionFormat   string
	FallbackFormat string
	// TerritoryNames maps ISO 3166 country codes to
	// their display names in this locale.
	TerritoryNames map[string]string
	Digits         string
	MinusSign      string
	FirstDay       int // 0 = Sunday
	MinDays        int
	Metazones      map[string]metazoneNames
	Zones          map[string]zoneNames
	// ExemplarCities holds per-zone exemplar city
	// overrides for this locale; zones absent here use
	// the root exemplar city or the ID-derived fallback.
	ExemplarCities map[string]string
}

var dayPeriodKeys = []string{
	"am", "pm", "midnight", "noon",
	"morning1", "morning2", "afternoon1", "afternoon2",
	"evening1", "evening2", "night1", "night2",
}

// dayPeriodRules resolves the CLDR flexible day period
// rules for a locale: the first chain locale with a rule
// set wins, falling back to the root ("und") rules.
func (g *generator) dayPeriodRules(tag string) []dayPeriodRule {
	doc, err := g.readJSON("cldr-core/supplemental/dayPeriods.json")
	if err != nil {
		return nil
	}
	sets := dig(doc, "supplemental", "dayPeriodRuleSet")
	var rules map[string]any
	candidates := []string{}
	for _, loc := range g.chain(tag) {
		candidates = append(candidates, loc)
		if i := strings.Index(loc, "-"); i > 0 {
			candidates = append(candidates, loc[:i])
		}
	}
	candidates = append(candidates, "und")
	for _, loc := range candidates {
		if r, ok := sets[loc].(map[string]any); ok {
			rules = r
			break
		}
	}
	var out []dayPeriodRule
	for name, v := range rules {
		pi := -1
		for i, pk := range dayPeriodKeys {
			if pk == name {
				pi = i
			}
		}
		if pi < 0 {
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if at := str(m, "_at"); at != "" {
			mins := parseDayMinutes(at)
			if name == "midnight" && mins == 0 {
				// ICU treats midnight at 00:00 as 24:00, so
				// it never matches an hour-of-day lookup.
				mins = 1440
			}
			out = append(out, dayPeriodRule{Period: pi, From: mins, Before: mins, At: true})
			continue
		}
		out = append(out, dayPeriodRule{
			Period: pi,
			From:   parseDayMinutes(str(m, "_from")),
			Before: parseDayMinutes(str(m, "_before")),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period < out[j].Period })
	return out
}

func parseDayMinutes(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	return h*60 + m
}

var monthKeys = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}
var quarterKeys = []string{"1", "2", "3", "4"}
var dayKeys = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
var widthKeys3 = []string{"wide", "abbreviated", "narrow"}
var widthKeys4 = []string{"wide", "abbreviated", "short", "narrow"}
var styleKeys = []string{"full", "long", "medium", "short"}

func (g *generator) buildLocale(tag string) (*localeData, error) {
	ld := &localeData{Tag: tag}
	parts := strings.Split(tag, "-")
	ld.Language = parts[0]
	for _, p := range parts[1:] {
		if len(p) == 4 {
			ld.Script = p
		} else if len(p) == 2 || len(p) == 3 {
			ld.Region = p
		}
	}

	greg := g.merged(tag, "cldr-dates-full", "ca-gregorian.json", func(doc map[string]any) map[string]any {
		main := dig(doc, "main")
		for _, v := range main {
			if lm, ok := v.(map[string]any); ok {
				return dig(lm, "dates", "calendars", "gregorian")
			}
		}
		return nil
	})
	if greg == nil {
		return nil, fmt.Errorf("no gregorian data")
	}
	months := dig(greg, "months")
	for wi, w := range widthKeys3 {
		fm := dig(months, "format", w)
		sm := dig(months, "stand-alone", w)
		for mi, mk := range monthKeys {
			ld.MonthsFormat[wi][mi] = str(fm, mk)
			ld.MonthsStand[wi][mi] = str(sm, mk)
		}
	}
	quarters := dig(greg, "quarters")
	for wi, w := range widthKeys3 {
		fq := dig(quarters, "format", w)
		sq := dig(quarters, "stand-alone", w)
		for qi, qk := range quarterKeys {
			ld.QuartersFormat[wi][qi] = str(fq, qk)
			ld.QuartersStand[wi][qi] = str(sq, qk)
		}
	}
	days := dig(greg, "days")
	for wi, w := range widthKeys4 {
		fd := dig(days, "format", w)
		sd := dig(days, "stand-alone", w)
		for di, dk := range dayKeys {
			ld.DaysFormat[wi][di] = str(fd, dk)
			ld.DaysStand[wi][di] = str(sd, dk)
		}
	}
	eras := dig(greg, "eras")
	for i, k := range []string{"0", "1"} {
		ld.ErasAbbr[i] = str(dig(eras, "eraAbbr"), k)
		ld.ErasNames[i] = str(dig(eras, "eraNames"), k)
		ld.ErasNarrow[i] = str(dig(eras, "eraNarrow"), k)
	}
	dp := dig(greg, "dayPeriods", "format")
	for wi, w := range widthKeys3 {
		ld.DayPeriods[wi][0] = str(dig(dp, w), "am")
		ld.DayPeriods[wi][1] = str(dig(dp, w), "pm")
		for pi, pk := range dayPeriodKeys {
			ld.DayPeriodNames[wi][pi] = str(dig(dp, w), pk)
		}
	}
	ld.DayPeriodRules = g.dayPeriodRules(tag)
	for si, sk := range styleKeys {
		ld.DateFormats[si] = patternOf(dig(greg, "dateFormats"), sk)
		ld.TimeFormats[si] = patternOf(dig(greg, "timeFormats"), sk)
		ld.DateTimeFmt[si] = patternOf(dig(greg, "dateTimeFormats"), sk)
		ld.AtTimeFmt[si] = patternOf(dig(greg, "dateTimeFormats-atTime", "standard"), sk)
		if ld.AtTimeFmt[si] == "" {
			ld.AtTimeFmt[si] = ld.DateTimeFmt[si]
		}
	}

	tzn := g.merged(tag, "cldr-dates-full", "timeZoneNames.json", func(doc map[string]any) map[string]any {
		main := dig(doc, "main")
		for _, v := range main {
			if lm, ok := v.(map[string]any); ok {
				return dig(lm, "dates", "timeZoneNames")
			}
		}
		return nil
	})
	ld.HourFormat = str(tzn, "hourFormat")
	ld.GmtFormat = str(tzn, "gmtFormat")
	ld.GmtZero = str(tzn, "gmtZeroFormat")
	if ld.GmtZero == "" {
		ld.GmtZero = "GMT"
	}
	ld.RegionFormat = str(tzn, "regionFormat")
	if ld.RegionFormat == "" {
		ld.RegionFormat = "{0} Time"
	}
	ld.FallbackFormat = str(tzn, "fallbackFormat")
	if ld.FallbackFormat == "" {
		ld.FallbackFormat = "{1} ({0})"
	}
	ld.TerritoryNames = g.territoryNames(tag)
	// Metazone and zone names inherit as a unit: the most
	// specific locale defining a metazone (or zone) provides
	// all of its names, and less specific locales do not
	// fill in missing lengths. This matches CLDR/ICU time
	// zone name fallback (for example, en-GB takes
	// America_Pacific from en-001, which defines no short
	// names, so short format falls back to localized GMT).
	ld.Metazones = map[string]metazoneNames{}
	ld.Zones = map[string]zoneNames{}
	ld.ExemplarCities = map[string]string{}
	for _, loc := range g.chain(tag) {
		doc, err := g.readJSON(filepath.Join("cldr-dates-full", "main", loc, "timeZoneNames.json"))
		if err != nil {
			continue
		}
		main := dig(doc, "main")
		var ltz map[string]any
		for _, v := range main {
			if lm, ok := v.(map[string]any); ok {
				ltz = dig(lm, "dates", "timeZoneNames")
			}
		}
		for name, v := range dig(ltz, "metazone") {
			if _, seen := ld.Metazones[name]; seen {
				continue
			}
			m, ok := v.(map[string]any)
			if !ok {
				continue
			}
			ld.Metazones[name] = metazoneNames{
				LongStd:  str(dig(m, "long"), "standard"),
				LongDst:  str(dig(m, "long"), "daylight"),
				LongGen:  str(dig(m, "long"), "generic"),
				ShortStd: str(dig(m, "short"), "standard"),
				ShortDst: str(dig(m, "short"), "daylight"),
				ShortGen: str(dig(m, "short"), "generic"),
			}
		}
		zones := map[string]zoneNames{}
		collectZones(dig(ltz, "zone"), "", zones)
		for name, zn := range zones {
			if _, seen := ld.Zones[name]; !seen {
				ld.Zones[name] = zn
			}
		}
		// Exemplar cities inherit per zone: the most
		// specific locale defining a city for a zone wins.
		cities := map[string]string{}
		collectExemplarCities(dig(ltz, "zone"), "", cities)
		for name, city := range cities {
			if _, seen := ld.ExemplarCities[name]; !seen {
				ld.ExemplarCities[name] = city
			}
		}
	}

	nums := g.merged(tag, "cldr-numbers-full", "numbers.json", func(doc map[string]any) map[string]any {
		main := dig(doc, "main")
		for _, v := range main {
			if lm, ok := v.(map[string]any); ok {
				return dig(lm, "numbers")
			}
		}
		return nil
	})
	sys := str(nums, "defaultNumberingSystem")
	if sys == "" {
		sys = "latn"
	}
	ld.Digits = str(g.numberSystems[sys], "_digits")
	if len([]rune(ld.Digits)) != 10 {
		return nil, fmt.Errorf("numbering system %s: digits %q", sys, ld.Digits)
	}
	// The number minus sign is the first rune of the CLDR
	// minusSign string for the default numbering system
	// (for example U+061C for Arabic-Indic digits).
	minus := str(dig(nums, "symbols-numberSystem-"+sys), "minusSign")
	if minus == "" {
		minus = str(dig(nums, "symbols-numberSystem-latn"), "minusSign")
	}
	ld.MinusSign = "-"
	if r := []rune(minus); len(r) > 0 {
		ld.MinusSign = string(r[0])
	}

	terr := ld.Region
	if terr == "" {
		terr = "001"
	}
	ld.FirstDay = dayIndex(weekVal(g.weekFirstDay, terr, "mon"))
	ld.MinDays, _ = strconv.Atoi(weekVal(g.weekMinDays, terr, "1"))
	return ld, nil
}

func weekVal(m map[string]string, terr, def string) string {
	if v, ok := m[terr]; ok {
		return v
	}
	if v, ok := m["001"]; ok {
		return v
	}
	return def
}

func dayIndex(d string) int {
	for i, k := range dayKeys {
		if k == d {
			return i
		}
	}
	return 1
}

// collectZones walks the CLDR zone tree and records zones
// carrying specific long or short names.
func collectZones(node map[string]any, path string, out map[string]zoneNames) {
	if node == nil {
		return
	}
	if _, isZone := node["_type"]; isZone || node["long"] != nil || node["short"] != nil {
		zn := zoneNames{
			LongStd:  str(dig(node, "long"), "standard"),
			LongDst:  str(dig(node, "long"), "daylight"),
			ShortStd: str(dig(node, "short"), "standard"),
			ShortDst: str(dig(node, "short"), "daylight"),
			LongGen:  str(dig(node, "long"), "generic"),
			ShortGen: str(dig(node, "short"), "generic"),
		}
		if zn != (zoneNames{}) {
			out[path] = zn
		}
	}
	for k, v := range node {
		if strings.HasPrefix(k, "_") {
			continue
		}
		if child, ok := v.(map[string]any); ok {
			p := k
			if path != "" {
				p = path + "/" + k
			}
			collectZones(child, p, out)
		}
	}
}

// collectExemplarCities walks the CLDR zone tree and
// records exemplarCity values by zone path.
func collectExemplarCities(node map[string]any, path string, out map[string]string) {
	if node == nil {
		return
	}
	if city := str(node, "exemplarCity"); city != "" && path != "" {
		out[path] = city
	}
	for k, v := range node {
		if strings.HasPrefix(k, "_") {
			continue
		}
		if child, ok := v.(map[string]any); ok {
			p := k
			if path != "" {
				p = path + "/" + k
			}
			collectExemplarCities(child, p, out)
		}
	}
}

// --- output ---

const genHeader = "// Code generated by internal/gen from Unicode CLDR %s. DO NOT EDIT.\n\n"

func q(s string) string { return strconv.Quote(s) }

func writeFile(path, content string) error {
	formatted, err := format.Source([]byte(content))
	if err != nil {
		return fmt.Errorf("format %s: %w", path, err)
	}
	return os.WriteFile(path, formatted, 0o644)
}

func (g *generator) writeData(path string, locales []*localeData) error {
	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	fmt.Fprintf(&b, "// CLDRVersion is the Unicode CLDR release the embedded\n// tables were generated from.\nconst CLDRVersion = %s\n\n", q(cldrVersion))
	b.WriteString(`// Locale holds the resolved CLDR data for one supported
// locale. Width indexes are 0=wide, 1=abbreviated,
// 2=narrow (days add 2=short, 3=narrow). Style indexes
// are 0=full, 1=long, 2=medium, 3=short.
type Locale struct {
	Tag          string
	Language     string
	Script       string
	Region       string
	MonthsFormat [3][12]string
	MonthsStand  [3][12]string
	QuartersFormat [3][4]string
	QuartersStand  [3][4]string
	DaysFormat   [4][7]string
	DaysStand    [4][7]string
	ErasAbbr     [2]string
	ErasNames    [2]string
	ErasNarrow   [2]string
	DayPeriods   [3][2]string
	// DayPeriodNames holds flexible day period names by
	// width (wide, abbreviated, narrow) and period index:
	// 0=am, 1=pm, 2=midnight, 3=noon, 4=morning1,
	// 5=morning2, 6=afternoon1, 7=afternoon2, 8=evening1,
	// 9=evening2, 10=night1, 11=night2.
	DayPeriodNames [3][12]string
	DayPeriodRules []DayPeriodRule
	DateFormats    [4]string
	TimeFormats    [4]string
	DateTimeFmt    [4]string
	AtTimeFmt      [4]string
	HourFormat   string
	GmtFormat    string
	GmtZero      string
	// RegionFormat is the CLDR location format pattern
	// ("{0} Time" in English); FallbackFormat combines
	// a zone name with a location ("{1} ({0})").
	RegionFormat   string
	FallbackFormat string
	// TerritoryNames maps ISO 3166 country codes to
	// their display names in this locale.
	TerritoryNames map[string]string
	Digits       string
	MinusSign    string
	FirstDay     int
	MinDays      int
	Metazones    map[string]MetazoneNames
	Zones        map[string]ZoneNames
	// ExemplarCities holds per-zone exemplar city
	// overrides for this locale; zones absent here use
	// RootExemplarCities or the ID-derived fallback.
	ExemplarCities map[string]string
}

// DayPeriodRule is one CLDR flexible day period rule.
// Range rules cover [From, Before) minutes since
// midnight and may wrap past midnight (From > Before).
// At rules match a single minute.
type DayPeriodRule struct {
	Period int
	From   int
	Before int
	At     bool
}

// ZoneNames holds zone-specific time zone names. Empty
// fields mean CLDR carries no such name.
type ZoneNames struct {
	LongStd, LongDst, ShortStd, ShortDst string
	LongGen, ShortGen                    string
}

// MetazoneNames holds metazone time zone names.
type MetazoneNames struct {
	LongStd, LongDst, LongGen    string
	ShortStd, ShortDst, ShortGen string
}

`)
	b.WriteString("// Locales maps each supported BCP 47 tag to its data.\nvar Locales = map[string]*Locale{\n")
	for _, ld := range locales {
		fmt.Fprintf(&b, "\t%s: {\n", q(ld.Tag))
		fmt.Fprintf(&b, "\t\tTag: %s, Language: %s, Script: %s, Region: %s,\n", q(ld.Tag), q(ld.Language), q(ld.Script), q(ld.Region))
		fmt.Fprintf(&b, "\t\tMonthsFormat: %s,\n", arr3x12(ld.MonthsFormat))
		fmt.Fprintf(&b, "\t\tMonthsStand: %s,\n", arr3x12(ld.MonthsStand))
		fmt.Fprintf(&b, "\t\tQuartersFormat: %s,\n", arr3x4(ld.QuartersFormat))
		fmt.Fprintf(&b, "\t\tQuartersStand: %s,\n", arr3x4(ld.QuartersStand))
		fmt.Fprintf(&b, "\t\tDaysFormat: %s,\n", arr4x7(ld.DaysFormat))
		fmt.Fprintf(&b, "\t\tDaysStand: %s,\n", arr4x7(ld.DaysStand))
		fmt.Fprintf(&b, "\t\tErasAbbr: %s, ErasNames: %s, ErasNarrow: %s,\n", arr2(ld.ErasAbbr), arr2(ld.ErasNames), arr2(ld.ErasNarrow))
		fmt.Fprintf(&b, "\t\tDayPeriods: %s,\n", arr3x2(ld.DayPeriods))
		fmt.Fprintf(&b, "\t\tDayPeriodNames: %s,\n", arr3x12(ld.DayPeriodNames))
		b.WriteString("\t\tDayPeriodRules: []DayPeriodRule{")
		for i, r := range ld.DayPeriodRules {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{%d, %d, %d, %v}", r.Period, r.From, r.Before, r.At)
		}
		b.WriteString("},\n")
		fmt.Fprintf(&b, "\t\tDateFormats: %s,\n", arr4(ld.DateFormats))
		fmt.Fprintf(&b, "\t\tTimeFormats: %s,\n", arr4(ld.TimeFormats))
		fmt.Fprintf(&b, "\t\tDateTimeFmt: %s,\n", arr4(ld.DateTimeFmt))
		fmt.Fprintf(&b, "\t\tAtTimeFmt: %s,\n", arr4(ld.AtTimeFmt))
		fmt.Fprintf(&b, "\t\tHourFormat: %s, GmtFormat: %s, GmtZero: %s,\n", q(ld.HourFormat), q(ld.GmtFormat), q(ld.GmtZero))
		fmt.Fprintf(&b, "\t\tRegionFormat: %s, FallbackFormat: %s,\n", q(ld.RegionFormat), q(ld.FallbackFormat))
		b.WriteString("\t\tTerritoryNames: map[string]string{\n")
		for _, c := range sortedKeys(ld.TerritoryNames) {
			fmt.Fprintf(&b, "\t\t\t%s: %s,\n", q(c), q(ld.TerritoryNames[c]))
		}
		b.WriteString("\t\t},\n")
		fmt.Fprintf(&b, "\t\tDigits: %s, MinusSign: %s, FirstDay: %d, MinDays: %d,\n", q(ld.Digits), q(ld.MinusSign), ld.FirstDay, ld.MinDays)
		b.WriteString("\t\tMetazones: map[string]MetazoneNames{\n")
		for _, name := range sortedKeys(ld.Metazones) {
			m := ld.Metazones[name]
			fmt.Fprintf(&b, "\t\t\t%s: {%s, %s, %s, %s, %s, %s},\n", q(name), q(m.LongStd), q(m.LongDst), q(m.LongGen), q(m.ShortStd), q(m.ShortDst), q(m.ShortGen))
		}
		b.WriteString("\t\t},\n")
		b.WriteString("\t\tZones: map[string]ZoneNames{\n")
		for _, name := range sortedKeys(ld.Zones) {
			z := ld.Zones[name]
			fmt.Fprintf(&b, "\t\t\t%s: {%s, %s, %s, %s, %s, %s},\n", q(name), q(z.LongStd), q(z.LongDst), q(z.ShortStd), q(z.ShortDst), q(z.LongGen), q(z.ShortGen))
		}
		b.WriteString("\t\t},\n")
		if len(ld.ExemplarCities) > 0 {
			b.WriteString("\t\tExemplarCities: map[string]string{\n")
			for _, name := range sortedKeys(ld.ExemplarCities) {
				fmt.Fprintf(&b, "\t\t\t%s: %s,\n", q(name), q(ld.ExemplarCities[name]))
			}
			b.WriteString("\t\t},\n")
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

func arr2(a [2]string) string { return fmt.Sprintf("[2]string{%s, %s}", q(a[0]), q(a[1])) }
func arr4(a [4]string) string {
	return fmt.Sprintf("[4]string{%s, %s, %s, %s}", q(a[0]), q(a[1]), q(a[2]), q(a[3]))
}
func arr3x12(a [3][12]string) string {
	var rows []string
	for _, r := range a {
		var cells []string
		for _, c := range r {
			cells = append(cells, q(c))
		}
		rows = append(rows, "{"+strings.Join(cells, ", ")+"}")
	}
	return "[3][12]string{" + strings.Join(rows, ", ") + "}"
}
func arr3x4(a [3][4]string) string {
	var rows []string
	for _, r := range a {
		var cells []string
		for _, c := range r {
			cells = append(cells, q(c))
		}
		rows = append(rows, "{"+strings.Join(cells, ", ")+"}")
	}
	return "[3][4]string{" + strings.Join(rows, ", ") + "}"
}
func arr4x7(a [4][7]string) string {
	var rows []string
	for _, r := range a {
		var cells []string
		for _, c := range r {
			cells = append(cells, q(c))
		}
		rows = append(rows, "{"+strings.Join(cells, ", ")+"}")
	}
	return "[4][7]string{" + strings.Join(rows, ", ") + "}"
}
func arr3x2(a [3][2]string) string {
	var rows []string
	for _, r := range a {
		rows = append(rows, fmt.Sprintf("{%s, %s}", q(r[0]), q(r[1])))
	}
	return "[3][2]string{" + strings.Join(rows, ", ") + "}"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// writeZones emits the zone-to-metazone mapping.
func (g *generator) writeZones(path string) error {
	type period struct {
		mzone     string
		from      int64 // unix seconds
		to        int64
		stdOffset int // seconds east of UTC
		dstOffset int
		// offsetsKnown reports whether CLDR carries
		// explicit standard/daylight offsets for the
		// period.
		offsetsKnown bool
	}
	zones := map[string][]period{}
	var walk func(node map[string]any, p string)
	walk = func(node map[string]any, p string) {
		for k, v := range node {
			np := k
			if p != "" {
				np = p + "/" + k
			}
			switch vv := v.(type) {
			case map[string]any:
				walk(vv, np)
			case []any:
				var ps []period
				for _, item := range vv {
					im, ok := item.(map[string]any)
					if !ok {
						continue
					}
					um := dig(im, "usesMetazone")
					pr := period{mzone: str(um, "_mzone"), from: -1 << 62, to: 1<<62 - 1}
					if f := str(um, "_from"); f != "" {
						pr.from = parseCLDRTime(f)
					}
					if t := str(um, "_to"); t != "" {
						pr.to = parseCLDRTime(t)
					}
					if s := str(um, "_stdOffset"); s != "" {
						pr.stdOffset = parseGMTOffset(s)
						pr.offsetsKnown = true
					}
					pr.dstOffset = pr.stdOffset
					if d := str(um, "_dstOffset"); d != "" {
						pr.dstOffset = parseGMTOffset(d)
					}
					ps = append(ps, pr)
				}
				sort.Slice(ps, func(i, j int) bool { return ps[i].from < ps[j].from })
				zones[np] = ps
			}
		}
	}
	walk(g.metazoneInfo, "")

	// The keys collected so far are the CLDR canonical
	// zone set. Canonical zone resolution (used for
	// exemplar cities and zone name lookups) maps
	// alternate zone names onto this set: BCP 47 type
	// groups first, then CLDR zone aliases. POSIX
	// zones and SystemV zones are canonical in their
	// own right and are never alias-resolved.
	canonicalSet := map[string]bool{}
	for z := range zones {
		canonicalSet[z] = true
	}
	shortIDs, bcp47Groups, bcp47Regions, err := g.zoneShortIDs()
	if err != nil {
		return err
	}

	// Add alias entries so that zone names used by Go's
	// time package resolve to CLDR metazone mappings:
	// CLDR deprecated zone aliases, and IANA canonical
	// names that differ from the CLDR key (Asia/Kathmandu
	// is keyed Asia/Katmandu in CLDR metazone data).
	aliases := map[string]string{}
	if doc, err := g.readJSON("cldr-core/supplemental/aliases.json"); err == nil {
		za := dig(doc, "supplemental", "metadata", "alias", "zoneAlias")
		var addAliases func(node map[string]any, p string)
		addAliases = func(node map[string]any, p string) {
			for k, v := range node {
				np := k
				if p != "" {
					np = p + "/" + k
				}
				m, ok := v.(map[string]any)
				if !ok {
					continue
				}
				if rep := str(m, "_replacement"); rep != "" {
					aliases[np] = rep
					// POSIX and SystemV zones carry no CLDR
					// metazone mapping in ICU: their specific
					// and generic names fall back to the
					// localized GMT format, so no period entry
					// is emitted for them.
					posix := np == "EST5EDT" || np == "CST6CDT" || np == "MST7MDT" || np == "PST8PDT"
					if ps, ok := zones[rep]; ok && !posix && !strings.HasPrefix(np, "SystemV/") {
						if _, seen := zones[np]; !seen {
							zones[np] = ps
						}
					}
					continue
				}
				addAliases(m, np)
			}
		}
		addAliases(za, "")
	}
	if ps, ok := zones["Asia/Katmandu"]; ok {
		if _, seen := zones["Asia/Kathmandu"]; !seen {
			zones["Asia/Kathmandu"] = ps
		}
	}
	aliases["Asia/Kathmandu"] = "Asia/Katmandu"

	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// MetazonePeriod records that a time zone used a
// metazone during [From, To) in Unix seconds (UTC).
// StdOffset and DstOffset are the period's standard
// and daylight UTC offsets in seconds; they are equal
// when the period has no daylight saving.
// OffsetsKnown reports whether CLDR carries explicit
// offsets for the period.
type MetazonePeriod struct {
	Metazone     string
	From         int64
	To           int64
	StdOffset    int
	DstOffset    int
	OffsetsKnown bool
}

// ZoneMetazones maps IANA time zone names to their
// metazone periods, sorted by From.
var ZoneMetazones = map[string][]MetazonePeriod{
`)
	for _, z := range sortedKeys(zones) {
		var cells []string
		for _, p := range zones[z] {
			cells = append(cells, fmt.Sprintf("{%s, %d, %d, %d, %d, %t}", q(p.mzone), p.from, p.to, p.stdOffset, p.dstOffset, p.offsetsKnown))
		}
		fmt.Fprintf(&b, "\t%s: {%s},\n", q(z), strings.Join(cells, ", "))
	}
	b.WriteString("}\n\n")

	rootCities, err := g.rootExemplarCities()
	if err != nil {
		return err
	}
	b.WriteString(`// RootExemplarCities maps time zone names to the CLDR
// root exemplar city, for zones whose exemplar city is
// not the ID-derived city name. Per-locale overrides
// live in Locale.ExemplarCities.
var RootExemplarCities = map[string]string{
`)
	for _, z := range sortedKeys(rootCities) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(z), q(rootCities[z]))
	}
	b.WriteString("}\n\n")

	b.WriteString(`// ZoneShortIDs maps time zone names to their BCP 47
// short time zone IDs (the LDML V count-1 form).
var ZoneShortIDs = map[string]string{
`)
	for _, z := range sortedKeys(shortIDs) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(z), q(shortIDs[z]))
	}
	b.WriteString("}\n\n")

	b.WriteString(`// ZoneAliases maps deprecated or alternate time zone
// names to the CLDR zone name whose data applies.
var ZoneAliases = map[string]string{
`)
	for _, z := range sortedKeys(aliases) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(z), q(aliases[z]))
	}
	b.WriteString("}\n\n")

	// Canonical zone resolution: identity for canonical
	// zones, POSIX zones, and SystemV zones; BCP 47
	// group membership next; CLDR aliases last.
	posixZones := map[string]bool{"EST5EDT": true, "CST6CDT": true, "MST7MDT": true, "PST8PDT": true}
	var canonicalOf func(z string, seen map[string]bool) string
	canonicalOf = func(z string, seen map[string]bool) string {
		if canonicalSet[z] || posixZones[z] || strings.HasPrefix(z, "SystemV/") {
			return z
		}
		for _, m := range bcp47Groups[z] {
			if canonicalSet[m] {
				return m
			}
		}
		if rep, ok := aliases[z]; ok && !seen[z] {
			seen[z] = true
			return canonicalOf(rep, seen)
		}
		return z
	}
	candidates := map[string]bool{}
	for z := range aliases {
		candidates[z] = true
	}
	for z := range bcp47Groups {
		candidates[z] = true
	}
	for z := range shortIDs {
		candidates[z] = true
	}
	b.WriteString(`// ZoneCanonical maps alternate time zone names to
// the CLDR canonical zone name. Names absent from
// this map are their own canonical form.
var ZoneCanonical = map[string]string{
`)
	for _, z := range sortedKeys(candidates) {
		if c := canonicalOf(z, map[string]bool{}); c != z {
			fmt.Fprintf(&b, "\t%s: %s,\n", q(z), q(c))
		}
	}
	b.WriteString("}\n\n")
	b.WriteString(`// CanonicalZones is the CLDR canonical zone set:
// zones carrying metazone mappings in CLDR data.
var CanonicalZones = map[string]bool{
`)
	for _, z := range sortedKeys(canonicalSet) {
		fmt.Fprintf(&b, "\t%s: true,\n", q(z))
	}
	b.WriteString("}\n\n")

	// Zone countries: BCP 47 region attribute where
	// present, else the country code prefix of the
	// BCP 47 short ID. The three short IDs gazastrp,
	// hebron, and jeruslm do not carry their country
	// code as a prefix.
	countries := map[string]string{}
	for z := range canonicalSet {
		if r, ok := bcp47Regions[z]; ok {
			countries[z] = r
			continue
		}
		sid := shortIDs[z]
		switch sid {
		case "gazastrp", "hebron":
			countries[z] = "PS"
		case "jeruslm":
			countries[z] = "IL"
		case "", "utc", "gmt", "unk":
		default:
			if len(sid) >= 2 && sid[0] >= 'a' && sid[0] <= 'z' && sid[1] >= 'a' && sid[1] <= 'z' &&
				!(len(sid) >= 4 && sid[2] >= 'a' && sid[2] <= 'z' && sid[3] >= '0' && sid[3] <= '9') {
				countries[z] = strings.ToUpper(sid[:2])
			}
		}
	}
	b.WriteString(`// ZoneCountries maps canonical zone names to their
// ISO 3166 country codes. Zones without a country
// (such as Etc/GMT) are absent.
var ZoneCountries = map[string]string{
`)
	for _, z := range sortedKeys(countries) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(z), q(countries[z]))
	}
	b.WriteString("}\n\n")

	pzDoc, err := g.readJSON("cldr-core/supplemental/primaryZones.json")
	if err != nil {
		return err
	}
	primaryZones := map[string]string{}
	for c, v := range dig(pzDoc, "supplemental", "primaryZones") {
		if s, ok := v.(string); ok {
			primaryZones[c] = s
		}
	}
	b.WriteString(`// PrimaryZones maps country codes to their CLDR
// primary zone, for countries where CLDR designates
// one. A country with a single canonical zone treats
// that zone as primary without an entry here.
var PrimaryZones = map[string]string{
`)
	for _, c := range sortedKeys(primaryZones) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(c), q(primaryZones[c]))
	}
	b.WriteString("}\n\n")

	// Metazone reference zones are tzdata facts that
	// CLDR does not publish; the table is probed from
	// ICU4J TimeZoneNames.getReferenceZoneID (see
	// referencezones.json).
	refData, err := os.ReadFile(g.refZonesPath)
	if err != nil {
		return err
	}
	var refTable struct {
		World    map[string]string `json:"world"`
		ByRegion map[string]string `json:"byRegion"`
	}
	if err := json.Unmarshal(refData, &refTable); err != nil {
		return err
	}
	b.WriteString(`// ReferenceZonesWorld maps metazone IDs to their
// world (region 001) reference zones.
var ReferenceZonesWorld = map[string]string{
`)
	for _, mz := range sortedKeys(refTable.World) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(mz), q(refTable.World[mz]))
	}
	b.WriteString("}\n\n")
	b.WriteString(`// ReferenceZonesByRegion maps "metazone|region"
// keys to reference zones that differ from the world
// reference zone for the metazone.
var ReferenceZonesByRegion = map[string]string{
`)
	for _, k := range sortedKeys(refTable.ByRegion) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(k), q(refTable.ByRegion[k]))
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

// territoryNames resolves ISO 3166 territory display
// names for the locale from the XML release, walking
// the inheritance chain most specific first and
// falling back to English names.
func (g *generator) territoryNames(tag string) map[string]string {
	out := map[string]string{}
	collect := func(loc string) {
		name := strings.ReplaceAll(loc, "-", "_") + ".xml"
		f, err := os.Open(filepath.Join(g.xmlRoot, "main", name))
		if err != nil {
			return
		}
		defer f.Close()
		dec := xml.NewDecoder(f)
		var capture string
		var text strings.Builder
		for {
			tok, err := dec.Token()
			if err != nil {
				return
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "territory" {
					typ, alt := "", false
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "type":
							typ = a.Value
						case "alt":
							alt = true
						}
					}
					if !alt && typ != "" {
						if v, seen := out[typ]; !seen || v == "" {
							capture = typ
							text.Reset()
						}
					}
				}
			case xml.CharData:
				if capture != "" {
					text.Write(t)
				}
			case xml.EndElement:
				if t.Name.Local == "territory" && capture != "" {
					// Empty territory elements mark
					// inheritance; only a non-empty name
					// resolves the territory.
					if s := text.String(); s != "" {
						out[capture] = s
					}
					capture = ""
				}
			}
		}
	}
	for _, loc := range g.chain(tag) {
		collect(loc)
	}
	collect("en")
	return out
}

// rootExemplarCities parses the exemplarCity values of
// the CLDR root locale from the XML release. The JSON
// packages do not carry root locale data.
func (g *generator) rootExemplarCities() (map[string]string, error) {
	f, err := os.Open(filepath.Join(g.xmlRoot, "main", "root.xml"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	dec := xml.NewDecoder(f)
	var zoneStack []string
	var capture *string
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "zone":
				typ := ""
				for _, a := range t.Attr {
					if a.Name.Local == "type" {
						typ = a.Value
					}
				}
				zoneStack = append(zoneStack, typ)
			case "exemplarCity":
				alt := false
				for _, a := range t.Attr {
					if a.Name.Local == "alt" {
						alt = true
					}
				}
				if !alt && len(zoneStack) > 0 {
					zone := zoneStack[len(zoneStack)-1]
					capture = &zone
					text.Reset()
				}
			}
		case xml.CharData:
			if capture != nil {
				text.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "zone":
				zoneStack = zoneStack[:len(zoneStack)-1]
			case "exemplarCity":
				if capture != nil {
					out[*capture] = text.String()
					capture = nil
				}
			}
		}
	}
	return out, nil
}

// zoneShortIDs parses the BCP 47 tz keyword types from
// the XML release and maps each alias zone name to its
// short ID. It also returns, per zone name, the alias
// list of its BCP 47 type (the type's zone group).
// Deprecated types without aliases are skipped; a type
// with a preferred replacement keeps its own name for
// its aliases.
func (g *generator) zoneShortIDs() (map[string]string, map[string][]string, map[string]string, error) {
	f, err := os.Open(filepath.Join(g.xmlRoot, "bcp47", "timezone.xml"))
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()
	out := map[string]string{}
	groups := map[string][]string{}
	regions := map[string]string{}
	dec := xml.NewDecoder(f)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "type" {
			continue
		}
		var name, alias, region string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "name":
				name = a.Value
			case "alias":
				alias = a.Value
			case "region":
				region = a.Value
			}
		}
		members := strings.Fields(alias)
		for _, z := range members {
			out[z] = name
			groups[z] = members
			if region != "" {
				regions[z] = region
			}
		}
	}
	return out, groups, regions, nil
}

func parseCLDRTime(s string) int64 {
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// parseGMTOffset parses a CLDR metazone offset such as
// "+05:45" or "-04" into seconds east of UTC.
func parseGMTOffset(s string) int {
	if s == "" {
		return 0
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-")
	parts := strings.Split(s, ":")
	h, _ := strconv.Atoi(parts[0])
	m := 0
	if len(parts) > 1 {
		m, _ = strconv.Atoi(parts[1])
	}
	return sign * (h*3600 + m*60)
}

// writeLocales emits the likely-subtag subset needed to
// maximize tags in supported languages.
func (g *generator) writeLocales(path string, locales []*localeData) error {
	langs := map[string]bool{}
	for _, ld := range locales {
		langs[ld.Language] = true
	}
	subset := map[string]string{}
	for k, v := range g.likelySubtags {
		lang := k
		if i := strings.Index(k, "-"); i > 0 {
			lang = k[:i]
		}
		if langs[lang] || k == "und" {
			subset[strings.ReplaceAll(k, "-", "_")] = strings.ReplaceAll(v, "-", "_")
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString("// LikelySubtags maps partial tags (underscore form)\n// to maximized tags, for supported languages.\nvar LikelySubtags = map[string]string{\n")
	for _, k := range sortedKeys(subset) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(k), q(subset[k]))
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}
