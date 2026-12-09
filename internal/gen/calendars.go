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
func fillFromGregorian(cd, cdLocale, greg, gregLocale *calendarData, rootSynth, rootGregAF map[string]string, cal string) {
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
	cd.AvailableFormats = mergeAvailableFormats(cd, cdLocale, greg, gregLocale, rootSynth, rootGregAF, cal)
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


// mergeAvailableFormats resolves a calendar's
// available formats following ICU's data build and
// resource fallback: the locale's calendar formats
// win; below them sit the locale's Gregorian formats
// delivered through the Gregorian fallback, the root
// calendar formats synthesized from the root
// Gregorian formats, and the root Gregorian formats.
// A locale whose chain defines no calendar formats
// takes formats synthesized from its Gregorian
// formats.
func mergeAvailableFormats(cd, cdLocale, greg, gregLocale *calendarData, rootSynth, rootGregAF map[string]string, cal string) map[string]string {
	out := map[string]string{}
	apply := func(m map[string]string) {
		for k, v := range m {
			out[k] = v
		}
	}
	if len(cdLocale.AvailableFormats) == 0 {
		apply(rootSynth)
		apply(cd.AvailableFormats)
		apply(synthesizeAF(greg.AvailableFormats, cal))
		return out
	}
	// ICU resource fallback delivers the root Gregorian
	// formats first, then the root calendar formats
	// synthesized from them, then the locale's
	// Gregorian formats, and finally the locale's
	// calendar formats; the format sink keeps the
	// first format delivered for each skeleton, so
	// later layers here override earlier ones.
	// Gregorian plural-count formats are not delivered
	// through the Gregorian fallback, and a locale
	// Gregorian era format also delivers the matching
	// era-less year format.
	apply(blockedByCalendar(withoutCountVariants(rootGregAF), cdLocale.AvailableFormats, false))
	apply(rootSynth)
	apply(blockedByRootCalendar(blockedByCalendar(gregorianFallbackFormats(gregLocale.AvailableFormats), cdLocale.AvailableFormats, true), rootSynth))
	apply(cd.AvailableFormats)
	return out
}

// blockedByCalendar drops Gregorian formats the
// locale's calendar formats already cover: ICU's
// Gregorian fallback does not deliver a Gregorian
// format whose skeleton a locale calendar format
// covers (same field set, era included, with the
// same non-year field lengths for locale formats),
// unless the calendar format's pattern carries an
// era field the Gregorian pattern lacks.
func blockedByCalendar(m, calAF map[string]string, exact bool) map[string]string {
	type cover struct {
		skel string
		era  bool
	}
	var covers []cover
	for k, pat := range calAF {
		covers = append(covers, cover{skeletonSignature(k, exact), patternHasEra(pat)})
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		sig := skeletonSignature(k, exact)
		era := patternHasEra(v)
		blocked := false
		for _, c := range covers {
			if c.skel == sig && (!c.era || era) {
				blocked = true
				break
			}
		}
		if !blocked {
			out[k] = v
		}
	}
	return out
}

// blockedByRootCalendar drops locale Gregorian
// formats whose skeleton field set a root calendar
// format covers: ICU's resource fallback delivers
// the root calendar formats before the locale
// Gregorian formats, and the fallback does not
// deliver a Gregorian format for a covered field
// set. Era formats are exempt: the fallback
// delivers them ahead of the root calendar formats.
func blockedByRootCalendar(m, rootSynth map[string]string) map[string]string {
	covered := map[string]bool{}
	for _, pat := range rootSynth {
		covered[patternSignature(pat)] = true
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if covered[patternSignature(v)] && !skeletonHasEra(k) {
			continue
		}
		out[k] = v
	}
	return out
}

// patternSignature returns a pattern's field
// signature: its field letters with their lengths,
// in pattern order.
func patternSignature(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); {
		c := pattern[i]
		if c == '\'' {
			i++
			for i < len(pattern) && pattern[i] != '\'' {
				i++
			}
			i++
			continue
		}
		if _, ok := fieldTypeCode[c]; !ok {
			i++
			continue
		}
		j := i
		for j < len(pattern) && pattern[j] == c {
			j++
		}
		b.WriteByte(c)
		b.WriteByte(byte(j - i))
		i = j
	}
	return b.String()
}

// skeletonHasEra reports whether an available-format
// skeleton key uses the era field.
func skeletonHasEra(key string) bool {
	if i := strings.Index(key, "-count-"); i >= 0 {
		key = key[:i]
	}
	return strings.Contains(key, "G")
}

// skeletonSignature returns an available-format
// skeleton key's field signature: the sorted field
// type codes, each followed by its field length
// when exact is true (the year length is always
// excluded, as calendar formats carry four-digit
// year skeletons for the same fields).
func skeletonSignature(key string, exact bool) string {
	if i := strings.Index(key, "-count-"); i >= 0 {
		key = key[:i]
	}
	lengths := map[byte]int{}
	for i := 0; i < len(key); {
		c := key[i]
		t, ok := fieldTypeCode[c]
		if !ok {
			i++
			continue
		}
		j := i
		for j < len(key) && key[j] == c {
			j++
		}
		if _, seen := lengths[t]; !seen {
			lengths[t] = j - i
		}
		i = j
	}
	codes := make([]byte, 0, len(lengths))
	for t := range lengths {
		codes = append(codes, t)
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i] < codes[j] })
	var b strings.Builder
	for _, t := range codes {
		b.WriteByte(t)
		if exact && t != 1 {
			b.WriteByte(byte(lengths[t]))
		}
	}
	return b.String()
}

// patternHasEra reports whether a pattern uses the
// era field.
func patternHasEra(pattern string) bool {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			i++
			for i < len(pattern) && pattern[i] != '\'' {
				i++
			}
			continue
		}
		if pattern[i] == 'G' {
			return true
		}
	}
	return false
}

// fieldTypeCode maps an LDML field letter to a field
// type code for skeletonSignature.
var fieldTypeCode = map[byte]byte{
	'G': 0,
	'y': 1, 'Y': 1, 'u': 1, 'r': 1,
	'Q': 2, 'q': 2,
	'M': 3, 'L': 3,
	'w': 4,
	'W': 5,
	'E': 6, 'e': 6, 'c': 6,
	'd': 7,
	'D': 8,
	'F': 9,
	'a': 10, 'b': 10, 'B': 10,
	'h': 11, 'H': 11, 'K': 11, 'k': 11,
	'm': 12,
	's': 13,
	'S': 14, 'A': 14,
	'z': 15, 'Z': 15, 'X': 15, 'x': 15, 'V': 15, 'O': 15, 'v': 15,
	'U': 16,
}

// withoutCountVariants drops plural-count format
// variants from a format table.
func withoutCountVariants(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if !strings.Contains(k, "-count-") {
			out[k] = v
		}
	}
	return out
}

// gregorianFallbackFormats returns the locale
// Gregorian formats delivered through ICU's Gregorian
// fallback: plural-count variants are excluded, and
// when the locale defines an era year format but no
// plain year format, the era format also delivers
// its era-less form as the year format.
func gregorianFallbackFormats(m map[string]string) map[string]string {
	out := withoutCountVariants(m)
	if _, ok := out["y"]; !ok {
		if gy, ok := out["Gy"]; ok {
			if y := removeEraField(gy); y != "" {
				out["y"] = y
			}
		}
	}
	return out
}

// removeEraField removes the era field (and one
// adjacent space) from a pattern, returning "" when
// the pattern has no era field or nothing remains.
func removeEraField(pattern string) string {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			i++
			for i < len(pattern) && pattern[i] != '\'' {
				i++
			}
			continue
		}
		if pattern[i] != 'G' {
			continue
		}
		j := i
		for j < len(pattern) && pattern[j] == 'G' {
			j++
		}
		start, end := i, j
		if end < len(pattern) && pattern[end] == ' ' {
			end++
		} else if start > 0 && pattern[start-1] == ' ' {
			start--
		}
		out := strings.TrimSpace(pattern[:start] + pattern[end:])
		if out == "" {
			return ""
		}
		return out
	}
	return ""
}

// afKeyInfo summarizes an available-format skeleton key.
type afKeyInfo struct {
	hasYear, hasEra, hasWeekday, hasQuarter bool
	hasZone, hasMinute, hasSecond           bool
	monthLen                                int
	yearStart, yearEnd                      int
	eraStart, eraEnd                        int
	typeCount                               int
}

func afFieldType(c byte) int {
	switch {
	case c == 'G':
		return 0
	case strings.IndexByte("yYuUr", c) >= 0:
		return 1
	case c == 'Q' || c == 'q':
		return 2
	case c == 'M' || c == 'L':
		return 3
	case c == 'w':
		return 4
	case c == 'W':
		return 5
	case strings.IndexByte("Eec", c) >= 0:
		return 6
	case c == 'd' || c == 'g':
		return 7
	case c == 'D':
		return 8
	case c == 'F':
		return 9
	case strings.IndexByte("abB", c) >= 0:
		return 10
	case strings.IndexByte("hHKk", c) >= 0:
		return 11
	case c == 'm':
		return 12
	case c == 's' || c == 'A':
		return 13
	case c == 'S':
		return 14
	case strings.IndexByte("zZOvVXx", c) >= 0:
		return 15
	}
	return -1
}

func parseAFKey(key string) afKeyInfo {
	var info afKeyInfo
	info.yearStart, info.eraStart = -1, -1
	seen := map[int]bool{}
	for i := 0; i < len(key); {
		c := key[i]
		typ := afFieldType(c)
		if typ < 0 {
			i++
			continue
		}
		j := i
		for j < len(key) && key[j] == c {
			j++
		}
		if !seen[typ] {
			seen[typ] = true
			info.typeCount++
		}
		switch typ {
		case 0:
			info.hasEra = true
			info.eraStart, info.eraEnd = i, j
		case 1:
			info.hasYear = true
			info.yearStart, info.yearEnd = i, j
		case 2:
			info.hasQuarter = true
		case 3:
			info.monthLen = j - i
		case 6:
			info.hasWeekday = true
		case 12:
			info.hasMinute = true
		case 13:
			info.hasSecond = true
		case 15:
			info.hasZone = true
		}
		i = j
	}
	return info
}

// patternFieldRun finds the first run of a field type
// in a pattern, skipping quoted literals. It returns
// the run bounds, or -1 when absent.
func patternFieldRun(pattern string, typ int) (int, int) {
	for i := 0; i < len(pattern); {
		c := pattern[i]
		if c == '\'' {
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				i += 2
				continue
			}
			i++
			for i < len(pattern) && pattern[i] != '\'' {
				i++
			}
			i++
			continue
		}
		if afFieldType(c) == typ {
			j := i
			for j < len(pattern) && pattern[j] == c {
				j++
			}
			return i, j
		}
		i++
	}
	return -1, -1
}

// insertEra inserts an era field before the year field
// of a pattern.
func insertEra(pattern string) string {
	s, _ := patternFieldRun(pattern, 1)
	if s < 0 {
		return pattern
	}
	return pattern[:s] + "G " + pattern[s:]
}

// synthesizeAF derives a calendar's available formats
// from Gregorian available formats, following ICU's
// data build: plural-count and alt variants drop;
// wide-month era and weekday formats drop; zone formats
// with minutes or seconds drop; year formats gain an
// era (the Gregorian era counterpart's pattern when
// present) under a yyyy key. The Chinese calendar
// instead rewrites the year as the related year r,
// with the cyclic year U appended for wide months,
// quarters, and the bare year.
func synthesizeAF(src map[string]string, cal string) map[string]string {
	out := map[string]string{}
	chinese := cal == "chinese"
	for key, pat := range src {
		if strings.Contains(key, "-alt-") || strings.Contains(key, "-count-") {
			continue
		}
		info := parseAFKey(key)
		if info.monthLen >= 4 && (info.hasEra || info.hasWeekday) && !(info.hasYear && !info.hasEra) {
			continue
		}
		if info.hasZone && (info.hasMinute || info.hasSecond) {
			continue
		}
		if !info.hasYear {
			out[key] = pat
			continue
		}
		if chinese {
			if info.hasEra {
				if info.monthLen > 0 && info.monthLen <= 2 {
					continue
				}
				out[key] = chineseEraPattern(pat, info)
				continue
			}
			newKey := key[:info.yearStart] + "yyyy" + key[info.yearEnd:]
			out[newKey] = chineseYearPattern(pat, info)
			if key == "y" {
				out["y"] = out[newKey]
			}
			continue
		}
		if info.hasEra {
			out[key] = pat
			continue
		}
		rest := key[:info.yearStart] + key[info.yearEnd:]
		eraPat := ""
		if gp, ok := src["Gy"+rest]; ok {
			eraPat = gp
		} else {
			eraPat = insertEra(pat)
		}
		newKey := key[:info.yearStart] + "yyyy" + key[info.yearEnd:]
		out[newKey] = eraPat
		if key == "y" {
			out["y"] = eraPat
		}
	}
	return out
}

// chineseYearPattern rewrites a Gregorian year pattern
// for the Chinese calendar: the year field becomes r,
// with (U) appended for wide months, quarters, and the
// bare year.
func chineseYearPattern(pat string, info afKeyInfo) string {
	s, e := patternFieldRun(pat, 1)
	if s < 0 {
		return pat
	}
	repl := "r"
	if info.monthLen >= 4 || info.hasQuarter || info.typeCount == 1 {
		repl = "r(U)"
	}
	return pat[:s] + repl + pat[e:]
}

// chineseEraPattern rewrites a Gregorian era-year
// pattern for the Chinese calendar: the era field
// becomes r and the year field is dropped, or becomes
// (U) for wide months and quarters, or U when no other
// field is present.
func chineseEraPattern(pat string, info afKeyInfo) string {
	gs, ge := patternFieldRun(pat, 0)
	ys, ye := patternFieldRun(pat, 1)
	if gs < 0 || ys < 0 {
		return pat
	}
	out := pat[:gs] + "r" + pat[ge:]
	// Recompute the year run after the era replacement.
	ys, ye = patternFieldRun(out, 1)
	if ys < 0 {
		return out
	}
	wide := info.monthLen >= 4 || info.hasQuarter
	switch {
	case wide:
		// Attach (U) directly to the r field.
		out = out[:ys] + "(U)" + out[ye:]
		out = strings.Replace(out, "r (U)", "r(U)", 1)
		out = strings.Replace(out, "(U) r", "r(U)", 1)
	case info.typeCount == 2:
		out = out[:ys] + "U" + out[ye:]
	default:
		// Drop the year field and one adjacent space.
		if ye < len(out) && out[ye] == ' ' {
			out = out[:ys] + out[ye+1:]
		} else if ys > 0 && out[ys-1] == ' ' {
			out = out[:ys-1] + out[ye:]
		} else {
			out = out[:ys] + out[ye:]
		}
	}
	return out
}

func (g *generator) writeCalendars(path string, locales []*localeData) error {
	defaults, err := g.defaultCalendars(locales)
	if err != nil {
		return err
	}
	rootCals, err := g.mergedCalendars("root", true)
	if err != nil {
		return err
	}
	rootDP := rootCals.child("calendar", "gregorian").resolve().child("dayPeriods", "")
	rootGreg := extractCalendar(rootCals.child("calendar", "gregorian").resolve(), rootDP)
	rootSynth := map[string]map[string]string{}
	for _, sc := range supportedCalendars {
		rootSynth[sc.bcp47] = synthesizeAF(rootGreg.AvailableFormats, sc.bcp47)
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
				fillFromGregorian(cd, cdLocale, greg, gregLocale, rootSynth[sc.bcp47], rootGreg.AvailableFormats, sc.bcp47)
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
