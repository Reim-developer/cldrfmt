package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// --- CLDR XML calendar data ---
//
// Non-Gregorian calendar data exists only in the CLDR XML
// distribution (the JSON packages carry gregorian and
// generic only). This file parses common/main/*.xml along
// each locale's inheritance chain, merges the calendars
// subtree, resolves CLDR aliases, and emits per-calendar
// data for every supported locale.

type xmlNode struct {
	name     string
	attrs    map[string]string
	text     string
	children []*xmlNode
	parent   *xmlNode
}

func (n *xmlNode) attr(key string) string {
	if n == nil {
		return ""
	}
	return n.attrs[key]
}

// child returns the first child element with the given
// name whose type attribute equals typ (typ "" matches
// any). For dateTimeFormat, a missing type attribute
// counts as "standard".
func (n *xmlNode) child(name, typ string) *xmlNode {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name != name || c.attr("alt") != "" {
			continue
		}
		if typ == "" {
			return c
		}
		ct := c.attr("type")
		if ct == typ || (name == "dateTimeFormat" && typ == "standard" && ct == "") {
			return c
		}
	}
	return nil
}

func (n *xmlNode) aliasPath() string {
	if n == nil {
		return ""
	}
	for _, c := range n.children {
		if c.name == "alias" {
			return c.attr("path")
		}
	}
	return ""
}

// resolve follows an alias child, if present, to its
// target node.
func (n *xmlNode) resolve() *xmlNode {
	for n != nil {
		p := n.aliasPath()
		if p == "" {
			return n
		}
		n = n.resolvePath(p)
	}
	return nil
}

func (n *xmlNode) resolvePath(path string) *xmlNode {
	cur := n
	for _, seg := range strings.Split(path, "/") {
		if cur == nil {
			return nil
		}
		if seg == ".." {
			cur = cur.parent
			continue
		}
		name := seg
		typ := ""
		if i := strings.Index(seg, "[@type='"); i >= 0 {
			name = seg[:i]
			typ = strings.TrimSuffix(seg[i+len("[@type='"):], "']")
		}
		cur = cur.child(name, typ)
	}
	return cur
}

func (n *xmlNode) textOf() string {
	n = n.resolve()
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.text)
}

func (n *xmlNode) setParents() {
	for _, c := range n.children {
		c.parent = n
		c.setParents()
	}
}

func parseXMLTree(path string) (*xmlNode, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	var stack []*xmlNode
	var root *xmlNode
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				n.parent = parent
				parent.children = append(parent.children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("empty XML: %s", path)
	}
	return root, nil
}

func nodeKey(n *xmlNode) string {
	return strings.Join([]string{
		n.name, n.attr("type"), n.attr("yeartype"), n.attr("alt"),
		n.attr("id"), n.attr("request"), n.attr("count"),
	}, "|")
}

// mergeXML merges src (more specific) into dst (less
// specific) following CLDR inheritance: elements merge
// recursively by identity, leaf text is overridden, and
// an alias element replaces the whole subtree it
// annotates.
func mergeXML(dst, src *xmlNode) {
	if src.aliasPath() != "" {
		dst.children = src.children
		dst.text = ""
		return
	}
	if dst.aliasPath() != "" {
		dst.children = src.children
		dst.text = src.text
		return
	}
	if t := strings.TrimSpace(src.text); t != "" {
		dst.text = src.text
	}
	index := map[string]*xmlNode{}
	for _, c := range dst.children {
		index[nodeKey(c)] = c
	}
	for _, sc := range src.children {
		k := nodeKey(sc)
		if dc, ok := index[k]; ok {
			mergeXML(dc, sc)
		} else {
			dst.children = append(dst.children, sc)
			index[k] = sc
		}
	}
}

// mergedCalendars returns the merged <calendars> subtree
// for a locale along its inheritance chain. With
// includeRoot false, the root locale is excluded, so
// callers can tell locale-defined data from root data.
func (g *generator) mergedCalendars(tag string, includeRoot bool) (*xmlNode, error) {
	chain := g.chain(tag)
	if !includeRoot {
		chain = chain[:len(chain)-1]
	}
	var merged *xmlNode
	for i := len(chain) - 1; i >= 0; i-- {
		loc := chain[i]
		name := strings.ReplaceAll(loc, "-", "_") + ".xml"
		root, err := parseXMLTree(filepath.Join(g.xmlRoot, "main", name))
		if err != nil {
			continue // default-content locales have no file
		}
		cals := root.child("dates", "").child("calendars", "")
		if cals == nil {
			continue
		}
		if merged == nil {
			merged = cals
			continue
		}
		mergeXML(merged, cals)
	}
	if merged == nil {
		return nil, fmt.Errorf("no calendar data for %s", tag)
	}
	merged.setParents()
	return merged, nil
}

// calendarData is the generator's per-calendar record; it
// mirrors cldrdata.CalendarData.
type calendarData struct {
	MonthsFormat     [3][]string
	MonthsStand      [3][]string
	MonthsLeapFormat [3][]string
	MonthsLeapStand  [3][]string
	MonthPatternLeap [2][3]string
	QuartersFormat   [3][4]string
	QuartersStand    [3][4]string
	DaysFormat       [4][7]string
	DaysStand        [4][7]string
	ErasAbbr         map[int]string
	ErasNames        map[int]string
	ErasNarrow       map[int]string
	DayPeriods       [3][2]string
	DayPeriodNames   [3][12]string
	DateFormats      [4]string
	TimeFormats      [4]string
	DateTimeFmt      [4]string
	AtTimeFmt        [4]string
	CyclicYears      [3][]string
	AvailableFormats map[string]string
	AppendItems      map[string]string
}

var xmlWidthKeys3 = []string{"wide", "abbreviated", "narrow"}
var xmlWidthKeys4 = []string{"wide", "abbreviated", "short", "narrow"}
var xmlDayKeys = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// extractMonths reads one month context (format or
// stand-alone) into per-width name slices. Month keys
// are 1-based; the slice length is the largest key.
// Leap-year variants (yeartype="leap") go to leap.
func extractMonths(cal *xmlNode, context string) (names, leap [3][]string) {
	ctx := cal.child("months", "").resolve().child("monthContext", context).resolve()
	for wi, w := range xmlWidthKeys3 {
		width := ctx.child("monthWidth", w).resolve()
		if width == nil {
			continue
		}
		maxKey := 0
		byKey := map[int]string{}
		leapByKey := map[int]string{}
		for _, m := range width.children {
			if m.name != "month" || m.attr("alt") != "" {
				continue
			}
			k, err := strconv.Atoi(m.attr("type"))
			if err != nil {
				continue
			}
			if k > maxKey {
				maxKey = k
			}
			if m.attr("yeartype") == "leap" {
				leapByKey[k] = m.textOf()
			} else {
				byKey[k] = m.textOf()
			}
		}
		names[wi] = make([]string, maxKey)
		for k := 1; k <= maxKey; k++ {
			names[wi][k-1] = byKey[k]
		}
		if len(leapByKey) > 0 {
			leap[wi] = make([]string, maxKey)
			for k, v := range leapByKey {
				leap[wi][k-1] = v
			}
		}
	}
	return names, leap
}

func extractCalendar(cal *xmlNode, localeDP *xmlNode) *calendarData {
	cd := &calendarData{
		ErasAbbr:         map[int]string{},
		ErasNames:        map[int]string{},
		ErasNarrow:       map[int]string{},
		AvailableFormats: map[string]string{},
		AppendItems:      map[string]string{},
	}
	cd.MonthsFormat, cd.MonthsLeapFormat = extractMonths(cal, "format")
	cd.MonthsStand, cd.MonthsLeapStand = extractMonths(cal, "stand-alone")
	// Leap month patterns (Chinese), per context/width.
	for ci, ctxName := range []string{"format", "stand-alone"} {
		ctx := cal.child("monthPatterns", "").resolve().child("monthPatternContext", ctxName).resolve()
		for wi, w := range xmlWidthKeys3 {
			width := ctx.child("monthPatternWidth", w).resolve()
			cd.MonthPatternLeap[ci][wi] = width.child("monthPattern", "leap").textOf()
		}
	}
	quarters := cal.child("quarters", "").resolve()
	for wi, w := range xmlWidthKeys3 {
		fq := quarters.child("quarterContext", "format").resolve().child("quarterWidth", w).resolve()
		sq := quarters.child("quarterContext", "stand-alone").resolve().child("quarterWidth", w).resolve()
		for qi := 1; qi <= 4; qi++ {
			cd.QuartersFormat[wi][qi-1] = fq.child("quarter", strconv.Itoa(qi)).textOf()
			cd.QuartersStand[wi][qi-1] = sq.child("quarter", strconv.Itoa(qi)).textOf()
		}
	}
	days := cal.child("days", "").resolve()
	for wi, w := range xmlWidthKeys4 {
		fd := days.child("dayContext", "format").resolve().child("dayWidth", w).resolve()
		sd := days.child("dayContext", "stand-alone").resolve().child("dayWidth", w).resolve()
		for di, dk := range xmlDayKeys {
			cd.DaysFormat[wi][di] = fd.child("day", dk).textOf()
			cd.DaysStand[wi][di] = sd.child("day", dk).textOf()
		}
	}
	eras := cal.child("eras", "").resolve()
	eraInto := func(node *xmlNode, dst map[int]string) {
		node = node.resolve()
		if node == nil {
			return
		}
		for _, e := range node.children {
			if e.name != "era" || e.attr("alt") != "" {
				continue
			}
			if k, err := strconv.Atoi(e.attr("type")); err == nil {
				dst[k] = e.textOf()
			}
		}
	}
	eraInto(eras.child("eraAbbr", ""), cd.ErasAbbr)
	eraInto(eras.child("eraNames", ""), cd.ErasNames)
	eraInto(eras.child("eraNarrow", ""), cd.ErasNarrow)
	// Day periods come from the locale's Gregorian
	// calendar data; a calendar-specific dayPeriods
	// element overrides individual entries.
	extractDP := func(dp *xmlNode, fill bool) {
		ctx := dp.resolve().child("dayPeriodContext", "format").resolve()
		for wi, w := range xmlWidthKeys3 {
			width := ctx.child("dayPeriodWidth", w).resolve()
			set := func(dst *string, v string) {
				if !fill || *dst == "" {
					*dst = v
				}
			}
			set(&cd.DayPeriods[wi][0], width.child("dayPeriod", "am").textOf())
			set(&cd.DayPeriods[wi][1], width.child("dayPeriod", "pm").textOf())
			for pi, pk := range dayPeriodKeys {
				set(&cd.DayPeriodNames[wi][pi], width.child("dayPeriod", pk).textOf())
			}
		}
	}
	extractDP(localeDP, false)
	extractDP(cal.child("dayPeriods", ""), true)
	for si, sk := range styleKeys {
		cd.DateFormats[si] = cal.child("dateFormats", "").resolve().child("dateFormatLength", sk).resolve().
			child("dateFormat", "").resolve().child("pattern", "").textOf()
		cd.TimeFormats[si] = cal.child("timeFormats", "").resolve().child("timeFormatLength", sk).resolve().
			child("timeFormat", "").resolve().child("pattern", "").textOf()
		dtl := cal.child("dateTimeFormats", "").resolve().child("dateTimeFormatLength", sk).resolve()
		cd.DateTimeFmt[si] = dtl.child("dateTimeFormat", "standard").resolve().child("pattern", "").textOf()
		cd.AtTimeFmt[si] = dtl.child("dateTimeFormat", "atTime").resolve().child("pattern", "").textOf()
	}
	// Cyclic year names (Chinese).
	cyc := cal.child("cyclicNameSets", "").resolve().child("cyclicNameSet", "years").resolve().
		child("cyclicNameContext", "format").resolve()
	for wi, w := range xmlWidthKeys3 {
		width := cyc.child("cyclicNameWidth", w).resolve()
		if width == nil {
			continue
		}
		byKey := map[int]string{}
		maxKey := 0
		for _, cn := range width.children {
			if cn.name != "cyclicName" || cn.attr("alt") != "" {
				continue
			}
			if k, err := strconv.Atoi(cn.attr("type")); err == nil {
				byKey[k] = cn.textOf()
				if k > maxKey {
					maxKey = k
				}
			}
		}
		if maxKey > 0 {
			cd.CyclicYears[wi] = make([]string, maxKey)
			for k := 1; k <= maxKey; k++ {
				cd.CyclicYears[wi][k-1] = byKey[k]
			}
		}
	}
	// Skeleton data.
	avail := cal.child("dateTimeFormats", "").resolve().child("availableFormats", "").resolve()
	if avail != nil {
		for _, item := range avail.children {
			if item.name != "dateFormatItem" {
				continue
			}
			key := item.attr("id")
			if c := item.attr("count"); c != "" {
				key += "-count-" + c
			}
			if a := item.attr("alt"); a != "" {
				key += "-alt-" + a
			}
			cd.AvailableFormats[key] = item.textOf()
		}
	}
	app := cal.child("dateTimeFormats", "").resolve().child("appendItems", "").resolve()
	if app != nil {
		for _, item := range app.children {
			if item.name == "appendItem" {
				cd.AppendItems[item.attr("request")] = item.textOf()
			}
		}
	}
	return cd
}

// supportedCalendars maps BCP 47 calendar names to CLDR
// calendar types.
var supportedCalendars = []struct{ bcp47, cldr string }{
	{"gregory", "gregorian"},
	{"buddhist", "buddhist"},
	{"japanese", "japanese"},
	{"roc", "roc"},
	{"persian", "persian"},
	{"islamic", "islamic"},
	{"islamic-civil", "islamic-civil"},
	{"islamic-rgsa", "islamic-rgsa"},
	{"islamic-tbla", "islamic-tbla"},
	{"islamic-umalqura", "islamic-umalqura"},
	{"hebrew", "hebrew"},
	{"chinese", "chinese"},
	{"coptic", "coptic"},
	{"ethiopic", "ethiopic"},
	{"indian", "indian"},
	{"iso8601", "iso8601"},
}

func (g *generator) defaultCalendars(locales []*localeData) (map[string]string, error) {
	doc, err := g.readJSON("cldr-core/supplemental/calendarPreferenceData.json")
	if err != nil {
		return nil, err
	}
	prefs := dig(doc, "supplemental", "calendarPreferenceData")
	cldrToBCP47 := map[string]string{}
	for _, sc := range supportedCalendars {
		cldrToBCP47[sc.cldr] = sc.bcp47
	}
	out := map[string]string{}
	for _, ld := range locales {
		terr := ld.Region
		if terr == "" {
			max := g.maximize(ld.Tag)
			parts := strings.Split(max, "-")
			terr = parts[len(parts)-1]
		}
		cal := "gregory"
		if arr, ok := prefs[terr].([]any); ok && len(arr) > 0 {
			if s, ok := arr[0].(string); ok {
				if b, ok := cldrToBCP47[s]; ok {
					cal = b
				}
			}
		}
		out[ld.Tag] = cal
	}
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// fillFromGregorian fills pattern entries the calendar
// does not define from the locale's Gregorian data,
// mirroring ICU's symbol fallback. The atTime combining
// pattern resolves per style through the locale's
// calendar atTime pattern, the locale's Gregorian
// atTime pattern, the locale's Gregorian standard
// combining pattern, and the locale's calendar
// standard combining pattern, then the same sequence
// at root resolution: ICU prefers the locale's
// Gregorian combining patterns over a calendar's
// standard combining pattern when the calendar defines
// no atTime pattern for the style.
func fillFromGregorian(cd, cdLocale, greg, gregLocale *calendarData) {
	// A calendar whose locale chain defines no
	// date-time combining patterns at all takes the
	// locale's Gregorian patterns, as in ICU; root
	// generic-calendar aliases do not count.
	localeHasDTF := false
	for si := 0; si < 4; si++ {
		if cdLocale.DateTimeFmt[si] != "" || cdLocale.AtTimeFmt[si] != "" {
			localeHasDTF = true
		}
	}
	if !localeHasDTF {
		for si := 0; si < 4; si++ {
			if gregLocale.DateTimeFmt[si] != "" {
				cd.DateTimeFmt[si] = gregLocale.DateTimeFmt[si]
			}
			cd.AtTimeFmt[si] = gregLocale.AtTimeFmt[si]
			if cd.AtTimeFmt[si] == "" {
				cd.AtTimeFmt[si] = gregLocale.DateTimeFmt[si]
			}
		}
	}
	for si := 0; si < 4; si++ {
		if cd.DateFormats[si] == "" {
			cd.DateFormats[si] = greg.DateFormats[si]
		}
		if cd.TimeFormats[si] == "" {
			cd.TimeFormats[si] = greg.TimeFormats[si]
		}
		if cd.DateTimeFmt[si] == "" {
			cd.DateTimeFmt[si] = greg.DateTimeFmt[si]
		}
		cd.AtTimeFmt[si] = firstNonEmpty(
			cdLocale.AtTimeFmt[si],
			gregLocale.AtTimeFmt[si],
			gregLocale.DateTimeFmt[si],
			cdLocale.DateTimeFmt[si],
			cd.AtTimeFmt[si],
			greg.AtTimeFmt[si],
			greg.DateTimeFmt[si],
			cd.DateTimeFmt[si],
		)
	}
	for k, v := range greg.AvailableFormats {
		if _, ok := cd.AvailableFormats[k]; !ok {
			cd.AvailableFormats[k] = v
		}
	}
	for k, v := range greg.AppendItems {
		if _, ok := cd.AppendItems[k]; !ok {
			cd.AppendItems[k] = v
		}
	}
	for wi := 0; wi < 3; wi++ {
		for qi := 0; qi < 4; qi++ {
			if cd.QuartersFormat[wi][qi] == "" {
				cd.QuartersFormat[wi][qi] = greg.QuartersFormat[wi][qi]
			}
			if cd.QuartersStand[wi][qi] == "" {
				cd.QuartersStand[wi][qi] = greg.QuartersStand[wi][qi]
			}
		}
	}
}

func (g *generator) writeCalendars(path string, locales []*localeData) error {
	defaults, err := g.defaultCalendars(locales)
	if err != nil {
		return err
	}
	var table []*calendarData
	intern := map[string]int{}
	localeCals := map[string]map[string]int{}
	for _, ld := range locales {
		cals, err := g.mergedCalendars(ld.Tag, true)
		if err != nil {
			return err
		}
		calsLocale, err := g.mergedCalendars(ld.Tag, false)
		if err != nil {
			return err
		}
		// Locale day periods live on the Gregorian
		// calendar element in CLDR; other calendars
		// inherit them.
		localeDP := cals.child("calendar", "gregorian").resolve().child("dayPeriods", "")
		// Gregorian era names backfill the Japanese
		// calendar's pre-Meiji eras 0 and 1, as in ICU.
		greg := extractCalendar(cals.child("calendar", "gregorian").resolve(), localeDP)
		gregLocale := extractCalendar(calsLocale.child("calendar", "gregorian").resolve(), localeDP)
		for si := 0; si < 4; si++ {
			if greg.AtTimeFmt[si] == "" {
				greg.AtTimeFmt[si] = greg.DateTimeFmt[si]
			}
		}
		m := map[string]int{}
		for _, sc := range supportedCalendars {
			node := cals.child("calendar", sc.cldr).resolve()
			if node == nil {
				return fmt.Errorf("%s: no %s calendar data", ld.Tag, sc.cldr)
			}
			cd := extractCalendar(node, localeDP)
			if sc.bcp47 == "iso8601" {
				// ICU's iso8601 calendar uses the
				// Gregorian symbols and patterns.
				gregCopy := *greg
				cd = &gregCopy
			} else if sc.bcp47 != "gregory" {
				// ICU falls back to the locale's
				// Gregorian symbols for elements the
				// locale's calendar does not define,
				// ahead of the root calendar data.
				cdLocale := extractCalendar(calsLocale.child("calendar", sc.cldr).resolve(), localeDP)
				fillFromGregorian(cd, cdLocale, greg, gregLocale)
			}
			if sc.bcp47 == "japanese" {
				for _, dst := range []struct {
					to   map[int]string
					from map[int]string
				}{{cd.ErasAbbr, greg.ErasAbbr}, {cd.ErasNames, greg.ErasNames}, {cd.ErasNarrow, greg.ErasNarrow}} {
					for _, k := range []int{0, 1} {
						if _, ok := dst.to[k]; !ok {
							dst.to[k] = dst.from[k]
						}
					}
				}
			}
			key := fmt.Sprintf("%#v", *cd)
			idx, ok := intern[key]
			if !ok {
				idx = len(table)
				intern[key] = idx
				table = append(table, cd)
			}
			m[sc.bcp47] = idx
		}
		localeCals[ld.Tag] = m
	}

	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString(`package cldrdata

// CalendarData holds the CLDR data for one calendar in
// one locale: month, quarter, day, era, and day-period
// names, the standard date/time patterns, cyclic year
// names, and the skeleton-matching tables. Width
// indexes are 0=wide, 1=abbreviated, 2=narrow (days add
// 2=short, 3=narrow). Style indexes are 0=full, 1=long,
// 2=medium, 3=short. Month slices are indexed by CLDR
// month key minus one.
type CalendarData struct {
	MonthsFormat [3][]string
	MonthsStand  [3][]string
	// MonthsLeapFormat and MonthsLeapStand hold
	// leap-year month name variants (Hebrew Adar II)
	// by width and month index; empty entries fall
	// back to the standard name.
	MonthsLeapFormat [3][]string
	MonthsLeapStand  [3][]string
	// MonthPatternLeap holds the leap-month pattern
	// (Chinese "{0}bis") by context (0=format,
	// 1=stand-alone) and width.
	MonthPatternLeap [2][3]string
	QuartersFormat   [3][4]string
	QuartersStand    [3][4]string
	DaysFormat       [4][7]string
	DaysStand        [4][7]string
	// ErasAbbr, ErasNames, and ErasNarrow map era
	// indexes to era names. A calendar with no era
	// names (Chinese) renders its era numerically.
	ErasAbbr   map[int]string
	ErasNames  map[int]string
	ErasNarrow map[int]string
	DayPeriods [3][2]string
	// DayPeriodNames holds flexible day period names
	// by width and period index (see Locale).
	DayPeriodNames [3][12]string
	DateFormats    [4]string
	TimeFormats    [4]string
	DateTimeFmt    [4]string
	AtTimeFmt      [4]string
	// CyclicYears holds cyclic year names by width
	// (wide, abbreviated, narrow); index 0 is year 1
	// of the cycle.
	CyclicYears [3][]string
	// AvailableFormats and AppendItems are the
	// skeleton-matching tables for this calendar.
	AvailableFormats map[string]string
	AppendItems      map[string]string
}

// CalendarDataTable holds the interned per-calendar
// data; LocaleCalendars indexes into it.
var CalendarDataTable = []*CalendarData{
`)
	for _, cd := range table {
		b.WriteString(emitCalendarData(cd))
	}
	b.WriteString("}\n\n")
	b.WriteString(`// LocaleCalendars maps each supported locale tag and
// BCP 47 calendar name to a CalendarDataTable index.
var LocaleCalendars = map[string]map[string]int{
`)
	for _, ld := range locales {
		m := localeCals[ld.Tag]
		names := make([]string, 0, len(m))
		for n := range m {
			names = append(names, n)
		}
		sort.Strings(names)
		var cells []string
		for _, n := range names {
			cells = append(cells, fmt.Sprintf("%s: %d", q(n), m[n]))
		}
		fmt.Fprintf(&b, "\t%s: {%s},\n", q(ld.Tag), strings.Join(cells, ", "))
	}
	b.WriteString("}\n\n")
	b.WriteString(`// DefaultCalendar maps each supported locale tag to
// its CLDR default calendar (BCP 47 name).
var DefaultCalendar = map[string]string{
`)
	for _, ld := range locales {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(ld.Tag), q(defaults[ld.Tag]))
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

func emitStringSlice(s []string) string {
	if s == nil {
		return "nil"
	}
	cells := make([]string, len(s))
	for i, v := range s {
		cells[i] = q(v)
	}
	return "{" + strings.Join(cells, ", ") + "}"
}

func emitEraMap(m map[int]string) string {
	if len(m) == 0 {
		return "nil"
	}
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	cells := make([]string, len(keys))
	for i, k := range keys {
		cells[i] = fmt.Sprintf("%d: %s", k, q(m[k]))
	}
	return "map[int]string{" + strings.Join(cells, ", ") + "}"
}

func emitStrMap(m map[string]string) string {
	if len(m) == 0 {
		return "nil"
	}
	cells := make([]string, 0, len(m))
	for _, k := range sortedKeys(m) {
		cells = append(cells, fmt.Sprintf("%s: %s", q(k), q(m[k])))
	}
	return "map[string]string{" + strings.Join(cells, ", ") + "}"
}

func emitCalendarData(cd *calendarData) string {
	var b strings.Builder
	b.WriteString("\t{\n")
	months := func(name string, m [3][]string) {
		fmt.Fprintf(&b, "\t\t%s: [3][]string{%s, %s, %s},\n", name,
			emitStringSlice(m[0]), emitStringSlice(m[1]), emitStringSlice(m[2]))
	}
	months("MonthsFormat", cd.MonthsFormat)
	months("MonthsStand", cd.MonthsStand)
	months("MonthsLeapFormat", cd.MonthsLeapFormat)
	months("MonthsLeapStand", cd.MonthsLeapStand)
	fmt.Fprintf(&b, "\t\tMonthPatternLeap: [2][3]string{%s, %s},\n",
		emitStringSlice(cd.MonthPatternLeap[0][:]), emitStringSlice(cd.MonthPatternLeap[1][:]))
	fmt.Fprintf(&b, "\t\tQuartersFormat: %s,\n", arr3x4(cd.QuartersFormat))
	fmt.Fprintf(&b, "\t\tQuartersStand: %s,\n", arr3x4(cd.QuartersStand))
	fmt.Fprintf(&b, "\t\tDaysFormat: %s,\n", arr4x7(cd.DaysFormat))
	fmt.Fprintf(&b, "\t\tDaysStand: %s,\n", arr4x7(cd.DaysStand))
	fmt.Fprintf(&b, "\t\tErasAbbr: %s,\n", emitEraMap(cd.ErasAbbr))
	fmt.Fprintf(&b, "\t\tErasNames: %s,\n", emitEraMap(cd.ErasNames))
	fmt.Fprintf(&b, "\t\tErasNarrow: %s,\n", emitEraMap(cd.ErasNarrow))
	fmt.Fprintf(&b, "\t\tDayPeriods: %s,\n", arr3x2(cd.DayPeriods))
	fmt.Fprintf(&b, "\t\tDayPeriodNames: %s,\n", arr3x12(cd.DayPeriodNames))
	fmt.Fprintf(&b, "\t\tDateFormats: %s,\n", arr4(cd.DateFormats))
	fmt.Fprintf(&b, "\t\tTimeFormats: %s,\n", arr4(cd.TimeFormats))
	fmt.Fprintf(&b, "\t\tDateTimeFmt: %s,\n", arr4(cd.DateTimeFmt))
	fmt.Fprintf(&b, "\t\tAtTimeFmt: %s,\n", arr4(cd.AtTimeFmt))
	months("CyclicYears", cd.CyclicYears)
	fmt.Fprintf(&b, "\t\tAvailableFormats: %s,\n", emitStrMap(cd.AvailableFormats))
	fmt.Fprintf(&b, "\t\tAppendItems: %s,\n", emitStrMap(cd.AppendItems))
	b.WriteString("\t},\n")
	return b.String()
}
