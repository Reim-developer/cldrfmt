package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// --- units, list patterns, duration patterns (XML) ---
//
// The CLDR JSON packages in the release do not carry
// unit, list pattern, or duration pattern data, so
// these tables are generated from the XML release.
// Inheritance is resolved per element: the most
// specific locale in the chain defining an element
// wins; within a locale, narrower widths fall back to
// wider widths (narrow to short to long) before the
// parent locale is consulted, matching CLDR width
// inheritance for units.

var unitWidths = []string{"long", "short", "narrow"}

// widthFallback lists the widths consulted for a
// requested width, most specific first.
func widthFallback(width string) []string {
	switch width {
	case "narrow":
		return []string{"narrow", "short", "long"}
	case "short":
		return []string{"short", "long"}
	}
	return []string{"long"}
}

type xmlAlias struct {
	Path string `xml:"path,attr"`
}

type xmlDisplayName struct {
	Alt    string `xml:"alt,attr"`
	Gender string `xml:"gender,attr"`
	Text   string `xml:",chardata"`
}

type xmlUnitPattern struct {
	Count string `xml:"count,attr"`
	Case  string `xml:"case,attr"`
	Alt   string `xml:"alt,attr"`
	Text  string `xml:",chardata"`
}

type xmlPerPattern struct {
	Alt  string `xml:"alt,attr"`
	Text string `xml:",chardata"`
}

type xmlUnit struct {
	Type        string           `xml:"type,attr"`
	Alias       *xmlAlias        `xml:"alias"`
	DisplayName []xmlDisplayName `xml:"displayName"`
	Patterns    []xmlUnitPattern `xml:"unitPattern"`
	PerPattern  []xmlPerPattern  `xml:"perUnitPattern"`
}

type xmlCompoundPattern struct {
	Count string `xml:"count,attr"`
	Text  string `xml:",chardata"`
}

type xmlCompound struct {
	Type     string               `xml:"type,attr"`
	Patterns []xmlCompoundPattern `xml:"compoundUnitPattern"`
	Patterns1 []xmlCompoundPattern `xml:"compoundUnitPattern1"`
	Prefixes []xmlCompoundPattern `xml:"unitPrefixPattern"`
}

type xmlUnitLength struct {
	Type      string        `xml:"type,attr"`
	Alias     *xmlAlias     `xml:"alias"`
	Units     []xmlUnit     `xml:"unit"`
	Compounds []xmlCompound `xml:"compoundUnit"`
}

type xmlDurationUnit struct {
	Type    string `xml:"type,attr"`
	Pattern string `xml:"durationUnitPattern"`
}

type xmlUnits struct {
	Lengths   []xmlUnitLength   `xml:"unitLength"`
	Durations []xmlDurationUnit `xml:"durationUnit"`
}

type xmlListPart struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type xmlListPattern struct {
	Type  string        `xml:"type,attr"`
	Parts []xmlListPart `xml:"listPatternPart"`
}

type xmlListPatterns struct {
	Patterns []xmlListPattern `xml:"listPattern"`
}

type xmlLDML struct {
	Units        *xmlUnits        `xml:"units"`
	ListPatterns *xmlListPatterns `xml:"listPatterns"`
}

// xmlLocaleFile is the parsed unit/list data of one
// XML locale file.
type xmlLocaleFile struct {
	lengths   map[string]*xmlUnitLength
	units     map[string]map[string]*xmlUnit     // width -> unit id
	compounds map[string]map[string]*xmlCompound // width -> compound type
	durations map[string]string
	lists     map[string]map[string]string // pattern type -> part -> text
}

func (g *generator) xmlFile(loc string) *xmlLocaleFile {
	if g.xmlCache == nil {
		g.xmlCache = map[string]*xmlLocaleFile{}
	}
	if f, ok := g.xmlCache[loc]; ok {
		return f
	}
	f := &xmlLocaleFile{
		lengths:   map[string]*xmlUnitLength{},
		units:     map[string]map[string]*xmlUnit{},
		compounds: map[string]map[string]*xmlCompound{},
		durations: map[string]string{},
		lists:     map[string]map[string]string{},
	}
	g.xmlCache[loc] = f
	name := strings.ReplaceAll(loc, "-", "_") + ".xml"
	data, err := os.ReadFile(filepath.Join(g.xmlRoot, "main", name))
	if err != nil {
		return f
	}
	var doc xmlLDML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return f
	}
	if doc.Units != nil {
		for i := range doc.Units.Lengths {
			ul := &doc.Units.Lengths[i]
			f.lengths[ul.Type] = ul
			f.units[ul.Type] = map[string]*xmlUnit{}
			for j := range ul.Units {
				u := &ul.Units[j]
				f.units[ul.Type][u.Type] = u
			}
			f.compounds[ul.Type] = map[string]*xmlCompound{}
			for j := range ul.Compounds {
				c := &ul.Compounds[j]
				f.compounds[ul.Type][c.Type] = c
			}
		}
		for _, d := range doc.Units.Durations {
			f.durations[d.Type] = d.Pattern
		}
	}
	if doc.ListPatterns != nil {
		for _, p := range doc.ListPatterns.Patterns {
			parts := map[string]string{}
			for _, part := range p.Parts {
				parts[part.Type] = part.Text
			}
			f.lists[p.Type] = parts
		}
	}
	return f
}

// aliasWidth extracts the target width from a
// unitLength alias path such as
// "../unitLength[@type='short']".
func aliasWidth(path string) string {
	i := strings.Index(path, "'")
	j := strings.LastIndex(path, "'")
	if i >= 0 && j > i {
		return path[i+1 : j]
	}
	return ""
}

// aliasUnit extracts the target unit id from a unit
// alias path such as "../unit[@type='duration-day']".
func aliasUnit(path string) string { return aliasWidth(path) }

// resolveUnitElement resolves one unit element along
// the locale chain. get extracts the element from a
// unit; the second result reports presence.
func (g *generator) resolveUnitElement(tag, width, unitID string, get func(*xmlUnit) (string, bool)) (string, bool) {
	for _, loc := range g.chain(tag) {
		f := g.xmlFile(loc)
		for _, w := range widthFallback(width) {
			u := unitID
			ww := w
			for depth := 0; depth < 8; depth++ {
				ul := f.lengths[ww]
				if ul == nil {
					break
				}
				if ul.Alias != nil {
					nw := aliasWidth(ul.Alias.Path)
					if nw == "" || nw == ww {
						break
					}
					ww = nw
					continue
				}
				unit := f.units[ww][u]
				if unit == nil {
					break
				}
				if unit.Alias != nil {
					nu := aliasUnit(unit.Alias.Path)
					if nu == "" || nu == u {
						break
					}
					u = nu
					continue
				}
				if v, ok := get(unit); ok {
					return v, true
				}
				break
			}
		}
	}
	return "", false
}

// resolveCompoundElement resolves one compound-unit
// pattern element along the locale chain.
func (g *generator) resolveCompoundElement(tag, width, ctype string, get func(*xmlCompound) (string, bool)) (string, bool) {
	for _, loc := range g.chain(tag) {
		f := g.xmlFile(loc)
		for _, w := range widthFallback(width) {
			ww := w
			for depth := 0; depth < 8; depth++ {
				ul := f.lengths[ww]
				if ul == nil {
					break
				}
				if ul.Alias != nil {
					nw := aliasWidth(ul.Alias.Path)
					if nw == "" || nw == ww {
						break
					}
					ww = nw
					continue
				}
				c := f.compounds[ww][ctype]
				if c == nil {
					break
				}
				if v, ok := get(c); ok {
					return v, true
				}
				break
			}
		}
	}
	return "", false
}

func unitDisplayName(u *xmlUnit) (string, bool) {
	for _, d := range u.DisplayName {
		if d.Alt == "" && d.Gender == "" {
			return d.Text, true
		}
	}
	return "", false
}

func unitPatternFor(count string) func(*xmlUnit) (string, bool) {
	return func(u *xmlUnit) (string, bool) {
		for _, p := range u.Patterns {
			if p.Count == count && p.Case == "" && p.Alt == "" {
				return p.Text, true
			}
		}
		return "", false
	}
}

func unitPerPattern(u *xmlUnit) (string, bool) {
	for _, p := range u.PerPattern {
		if p.Alt == "" {
			return p.Text, true
		}
	}
	return "", false
}

// unitCatalog returns the CLDR unit catalog: the union
// of unit ids in the long width across the root,
// English, and supported locale files.
func (g *generator) unitCatalog() []string {
	set := map[string]bool{}
	collect := func(loc string) {
		f := g.xmlFile(loc)
		for id := range f.units["long"] {
			set[id] = true
		}
	}
	collect("root")
	collect("en")
	for _, tag := range supportedLocales {
		collect(tag)
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

type resolvedUnit struct {
	displayName string
	patterns    map[string]string
	perPattern  string
}

type resolvedCompound struct {
	per       string
	power2    map[string]string
	power3    map[string]string
	power2Alt string // compoundUnitPattern (denominator form)
	power3Alt string
	times     string
	prefixes  map[string]string
}

func (g *generator) resolveUnit(tag, width, unitID string) resolvedUnit {
	ru := resolvedUnit{patterns: map[string]string{}}
	ru.displayName, _ = g.resolveUnitElement(tag, width, unitID, unitDisplayName)
	for _, cat := range pluralCategories {
		if p, ok := g.resolveUnitElement(tag, width, unitID, unitPatternFor(cat)); ok {
			ru.patterns[cat] = p
		}
	}
	ru.perPattern, _ = g.resolveUnitElement(tag, width, unitID, unitPerPattern)
	return ru
}

func compoundPattern1(count string) func(*xmlCompound) (string, bool) {
	return func(c *xmlCompound) (string, bool) {
		for _, p := range c.Patterns1 {
			if p.Count == count {
				return p.Text, true
			}
		}
		return "", false
	}
}

func compoundPatternPlain(c *xmlCompound) (string, bool) {
	for _, p := range c.Patterns {
		if p.Count == "" {
			return p.Text, true
		}
	}
	return "", false
}

func (g *generator) resolveCompound(tag, width string) resolvedCompound {
	rc := resolvedCompound{
		power2:   map[string]string{},
		power3:   map[string]string{},
		prefixes: map[string]string{},
	}
	rc.per, _ = g.resolveCompoundElement(tag, width, "per", compoundPatternPlain)
	rc.times, _ = g.resolveCompoundElement(tag, width, "times", compoundPatternPlain)
	for _, cat := range append([]string{""}, pluralCategories...) {
		if p, ok := g.resolveCompoundElement(tag, width, "power2", compoundPattern1(cat)); ok {
			rc.power2[cat] = p
		}
		if p, ok := g.resolveCompoundElement(tag, width, "power3", compoundPattern1(cat)); ok {
			rc.power3[cat] = p
		}
	}
	rc.power2Alt, _ = g.resolveCompoundElement(tag, width, "power2", compoundPatternPlain)
	rc.power3Alt, _ = g.resolveCompoundElement(tag, width, "power3", compoundPatternPlain)
	for _, loc := range g.chain(tag) {
		f := g.xmlFile(loc)
		for _, w := range widthFallback(width) {
			for ctype, c := range f.compounds[w] {
				if !strings.HasPrefix(ctype, "10p") && !strings.HasPrefix(ctype, "1024p") {
					continue
				}
				if _, seen := rc.prefixes[ctype]; seen {
					continue
				}
				for _, p := range c.Prefixes {
					rc.prefixes[ctype] = p.Text
				}
			}
		}
	}
	return rc
}

func (g *generator) resolveDurationPattern(tag, typ string) string {
	for _, loc := range g.chain(tag) {
		if p, ok := g.xmlFile(loc).durations[typ]; ok {
			return p
		}
	}
	return ""
}

func (g *generator) writeUnits(path string, locales []*localeData) error {
	catalog := g.unitCatalog()
	// Subtype uniqueness: the unit package resolves
	// ICU-style identifiers by subtype.
	subtypes := map[string]string{}
	for _, id := range catalog {
		sub := id[strings.Index(id, "-")+1:]
		if prev, dup := subtypes[sub]; dup {
			return fmt.Errorf("unit subtype %q shared by %s and %s", sub, prev, id)
		}
		subtypes[sub] = id
	}

	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// UnitPatterns holds the resolved CLDR patterns for
// one unit at one width. Patterns maps plural
// categories to unit patterns ("{0} meters");
// PerPattern is the per-unit pattern ("{0} per
// meter"), empty when CLDR carries none.
type UnitPatterns struct {
	DisplayName string
	Patterns    map[string]string
	PerPattern  string
}

// CompoundPatterns holds the CLDR compound-unit
// patterns for one width: the per pattern, the
// power2/power3 patterns by plural category (the
// "" key is the count-less pattern), the plain
// power patterns used in denominator position where
// CLDR carries them, the times pattern, and the
// SI/binary prefix patterns by compound type
// ("10p3" is kilo, "1024p1" is kibi).
type CompoundPatterns struct {
	Per       string
	Power2    map[string]string
	Power3    map[string]string
	Power2Alt string
	Power3Alt string
	Times     string
	Prefixes  map[string]string
}

// UnitData holds the resolved unit data for one
// locale. Width indexes are 0=long, 1=short,
// 2=narrow. DurationPatterns holds the CLDR
// durationUnit patterns ("hm", "hms", "ms").
type UnitData struct {
	Widths           [3]map[string]UnitPatterns
	Compound         [3]CompoundPatterns
	DurationPatterns map[string]string
}

// UnitCatalog lists the CLDR unit identifiers in the
// supported catalog, sorted.
var UnitCatalog = []string{
`)
	for _, id := range catalog {
		fmt.Fprintf(&b, "\t%s,\n", q(id))
	}
	b.WriteString("}\n\n")
	b.WriteString(`// UnitSubtypes maps ICU-style unit identifiers
// (the CLDR identifier without its category prefix)
// to CLDR identifiers.
var UnitSubtypes = map[string]string{
`)
	for _, sub := range sortedKeys(subtypes) {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(sub), q(subtypes[sub]))
	}
	b.WriteString("}\n\n")
	b.WriteString(`// Units maps each supported BCP 47 tag to its unit
// data. The per-locale tables live in the
// units_data_*.go files.
var Units = map[string]*UnitData{}
`)
	if err := writeFile(path, b.String()); err != nil {
		return err
	}

	patternMap := func(m map[string]string) string {
		if len(m) == 0 {
			return "nil"
		}
		var cells []string
		for _, cat := range append([]string{""}, pluralCategories...) {
			if s, ok := m[cat]; ok {
				cells = append(cells, fmt.Sprintf("%s: %s", q(cat), q(s)))
			}
		}
		return "map[string]string{" + strings.Join(cells, ", ") + "}"
	}

	// The per-locale tables are split across files:
	// one file with every locale exceeds the Go
	// compiler's memory budget on small machines.
	const groupSize = 8
	dir := filepath.Dir(path)
	for start := 0; start < len(locales); start += groupSize {
		end := min(start+groupSize, len(locales))
		var gb strings.Builder
		fmt.Fprintf(&gb, genHeader, cldrVersion)
		gb.WriteString("package cldrdata\n\nfunc init() {\n")
		for _, ld := range locales[start:end] {
			fmt.Fprintf(&gb, "\tUnits[%s] = &UnitData{\n", q(ld.Tag))
			gb.WriteString("\t\tWidths: [3]map[string]UnitPatterns{\n")
			for _, width := range unitWidths {
				gb.WriteString("\t\t\t{\n")
				for _, id := range catalog {
					ru := g.resolveUnit(ld.Tag, width, id)
					fmt.Fprintf(&gb, "\t\t\t\t%s: {DisplayName: %s, Patterns: %s, PerPattern: %s},\n",
						q(id), q(ru.displayName), patternMap(ru.patterns), q(ru.perPattern))
				}
				gb.WriteString("\t\t\t},\n")
			}
			gb.WriteString("\t\t},\n")
			gb.WriteString("\t\tCompound: [3]CompoundPatterns{\n")
			for _, width := range unitWidths {
				rc := g.resolveCompound(ld.Tag, width)
				var prefixCells []string
				for _, k := range sortedKeys(rc.prefixes) {
					prefixCells = append(prefixCells, fmt.Sprintf("%s: %s", q(k), q(rc.prefixes[k])))
				}
				prefixes := "nil"
				if len(prefixCells) > 0 {
					prefixes = "map[string]string{" + strings.Join(prefixCells, ", ") + "}"
				}
				fmt.Fprintf(&gb, "\t\t\t{Per: %s, Power2: %s, Power3: %s, Power2Alt: %s, Power3Alt: %s, Times: %s, Prefixes: %s},\n",
					q(rc.per), patternMap(rc.power2), patternMap(rc.power3),
					q(rc.power2Alt), q(rc.power3Alt), q(rc.times), prefixes)
			}
			gb.WriteString("\t\t},\n")
			fmt.Fprintf(&gb, "\t\tDurationPatterns: map[string]string{%s: %s, %s: %s, %s: %s},\n",
				q("hm"), q(g.resolveDurationPattern(ld.Tag, "hm")),
				q("hms"), q(g.resolveDurationPattern(ld.Tag, "hms")),
				q("ms"), q(g.resolveDurationPattern(ld.Tag, "ms")))
			gb.WriteString("\t}\n")
		}
		gb.WriteString("}\n")
		name := fmt.Sprintf("units_data_%d.go", start/groupSize)
		if err := writeFile(filepath.Join(dir, name), gb.String()); err != nil {
			return err
		}
	}
	return nil
}

// --- list patterns ---

// listTypeKeys maps (type, width) indexes to CLDR
// listPattern type keys. Type indexes are 0=and,
// 1=or, 2=units; width indexes 0=wide, 1=short,
// 2=narrow.
var listTypeKeys = [3][3]string{
	{"", "standard-short", "standard-narrow"},
	{"or", "or-short", "or-narrow"},
	{"unit", "unit-short", "unit-narrow"},
}

var listParts = []string{"start", "middle", "end", "2"}

// listPart resolves one list pattern part. Candidates
// are tried in order: the requested type at the
// requested width, then the requested type at
// fallback widths (short, then wide), then the
// standard (and) type at the same widths; each
// candidate is resolved along the locale chain.
func (g *generator) listPart(tag string, typ, width int, part string) string {
	widths := []int{width}
	for _, w := range []int{1, 0} {
		if w != width {
			widths = append(widths, w)
		}
	}
	types := []int{typ}
	if typ != 0 {
		types = append(types, 0)
	}
	for _, t := range types {
		for _, w := range widths {
			key := listTypeKeys[t][w]
			for _, loc := range g.chain(tag) {
				if parts, ok := g.xmlFile(loc).lists[key]; ok {
					if s, ok := parts[part]; ok {
						return s
					}
				}
			}
		}
	}
	return ""
}

func (g *generator) writeLists(path string, locales []*localeData) error {
	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// ListPattern holds one CLDR list pattern: the
// start, middle, and end parts for lists of three
// or more items, and the two part for lists of
// exactly two items. Each part is a pattern with
// {0} and {1} placeholders.
type ListPattern struct {
	Start  string
	Middle string
	End    string
	Two    string
}

// Lists maps each supported BCP 47 tag to its list
// patterns by type and width. Type indexes are
// 0=and, 1=or, 2=units; width indexes are 0=wide,
// 1=short, 2=narrow. Fallbacks are resolved.
var Lists = map[string][3][3]ListPattern{
`)
	for _, ld := range locales {
		fmt.Fprintf(&b, "\t%s: {\n", q(ld.Tag))
		for typ := 0; typ < 3; typ++ {
			b.WriteString("\t\t{\n")
			for width := 0; width < 3; width++ {
				fmt.Fprintf(&b, "\t\t\t{%s, %s, %s, %s},\n",
					q(g.listPart(ld.Tag, typ, width, "start")),
					q(g.listPart(ld.Tag, typ, width, "middle")),
					q(g.listPart(ld.Tag, typ, width, "end")),
					q(g.listPart(ld.Tag, typ, width, "2")))
			}
			b.WriteString("\t\t},\n")
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}
