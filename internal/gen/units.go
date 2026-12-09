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
// Inheritance is resolved per element following ICU
// data loading: for units, the requested width along
// the locale chain (excluding root, whose long and
// narrow tables alias short), then short along the
// full chain; for list patterns, per-type candidate
// orders documented at listPart.

var unitWidths = []string{"long", "short", "narrow"}

// unitCandidate is one (locale, width) pair tried
// during unit data resolution.
type unitCandidate struct {
	loc, width string
}

// unitCandidates lists the resolution candidates for
// a requested width along the locale chain, in order.
// The order matches ICU MeasureFormat data loading:
// the requested width is tried along the chain
// excluding root (root defines only short data, with
// long and narrow as aliases of it), then short is
// tried along the full chain. Short therefore never
// falls back to long or narrow, and a parent locale's
// long pattern beats a child locale's short pattern.
func (g *generator) unitCandidates(tag, width string) []unitCandidate {
	chain := g.chain(tag)
	var out []unitCandidate
	if width != "short" {
		for _, loc := range chain[:len(chain)-1] {
			out = append(out, unitCandidate{loc, width})
		}
	}
	for _, loc := range chain {
		out = append(out, unitCandidate{loc, "short"})
	}
	return out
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
	Count  string `xml:"count,attr"`
	Case   string `xml:"case,attr"`
	Alt    string `xml:"alt,attr"`
	Gender string `xml:"gender,attr"`
	Text   string `xml:",chardata"`
}

type xmlPerPattern struct {
	Alt  string `xml:"alt,attr"`
	Text string `xml:",chardata"`
}

type xmlUnit struct {
	Type        string           `xml:"type,attr"`
	Alias       *xmlAlias        `xml:"alias"`
	Gender      []string         `xml:"gender"`
	DisplayName []xmlDisplayName `xml:"displayName"`
	Patterns    []xmlUnitPattern `xml:"unitPattern"`
	PerPattern  []xmlPerPattern  `xml:"perUnitPattern"`
}

type xmlCompoundPattern struct {
	Count  string `xml:"count,attr"`
	Gender string `xml:"gender,attr"`
	Text   string `xml:",chardata"`
}

type xmlCompound struct {
	Type      string               `xml:"type,attr"`
	Patterns  []xmlCompoundPattern `xml:"compoundUnitPattern"`
	Patterns1 []xmlCompoundPattern `xml:"compoundUnitPattern1"`
	Prefixes  []xmlCompoundPattern `xml:"unitPrefixPattern"`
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
// unit; the second result reports presence. A unit
// alias restarts resolution for the target unit from
// the head of the chain, matching ICU resource alias
// semantics.
func (g *generator) resolveUnitElement(tag, width, unitID string, get func(*xmlUnit) (string, bool)) (string, bool) {
	return g.resolveUnitElementDepth(tag, width, unitID, get, 0)
}

func (g *generator) resolveUnitElementDepth(tag, width, unitID string, get func(*xmlUnit) (string, bool), depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	for _, cand := range g.unitCandidates(tag, width) {
		f := g.xmlFile(cand.loc)
		ww := cand.width
		for hop := 0; hop < 4; hop++ {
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
			unit := f.units[ww][unitID]
			if unit == nil {
				break
			}
			if unit.Alias != nil {
				nu := aliasUnit(unit.Alias.Path)
				if nu == "" || nu == unitID {
					break
				}
				return g.resolveUnitElementDepth(tag, width, nu, get, depth+1)
			}
			if v, ok := get(unit); ok {
				return v, true
			}
			break
		}
	}
	return "", false
}

// resolveCompoundElement resolves one compound-unit
// pattern element along the locale chain, with the
// same candidate order as unit elements.
func (g *generator) resolveCompoundElement(tag, width, ctype string, get func(*xmlCompound) (string, bool)) (string, bool) {
	for _, cand := range g.unitCandidates(tag, width) {
		f := g.xmlFile(cand.loc)
		ww := cand.width
		for hop := 0; hop < 4; hop++ {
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
			if p.Count == count && p.Case == "" && p.Alt == "" && p.Gender == "" {
				return p.Text, true
			}
		}
		return "", false
	}
}

func unitGender(u *xmlUnit) (string, bool) {
	for _, g := range u.Gender {
		if g != "" {
			return g, true
		}
	}
	return "", false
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
	gender      string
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
	// Gender is a property of the unit in the locale,
	// carried by the long-width data; resolve it there
	// regardless of the requested width.
	ru.gender, _ = g.resolveUnitElement(tag, "long", unitID, unitGender)
	return ru
}

// compoundGenders lists the grammatical genders for
// which gender-variant compound patterns are
// resolved.
var compoundGenders = []string{"masculine", "feminine", "neuter", "common", "animate", "inanimate"}

// genderKey keys a gender-variant pattern in a
// pattern map.
func genderKey(cat, gender string) string {
	if gender == "" {
		return cat
	}
	return cat + "\x00" + gender
}

func compoundPattern1(count, gender string) func(*xmlCompound) (string, bool) {
	return func(c *xmlCompound) (string, bool) {
		for _, p := range c.Patterns1 {
			if p.Count == count && p.Gender == gender {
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
		for _, gender := range append([]string{""}, compoundGenders...) {
			key := genderKey(cat, gender)
			if p, ok := g.resolveCompoundElement(tag, width, "power2", compoundPattern1(cat, gender)); ok {
				rc.power2[key] = p
			}
			if p, ok := g.resolveCompoundElement(tag, width, "power3", compoundPattern1(cat, gender)); ok {
				rc.power3[key] = p
			}
		}
	}
	rc.power2Alt, _ = g.resolveCompoundElement(tag, width, "power2", compoundPatternPlain)
	rc.power3Alt, _ = g.resolveCompoundElement(tag, width, "power3", compoundPatternPlain)
	for _, cand := range g.unitCandidates(tag, width) {
		f := g.xmlFile(cand.loc)
		for ctype, c := range f.compounds[cand.width] {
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

// derivations holds the CLDR grammatical derivation
// rules for compound units of one language: for each
// structure (times, per, power, prefix), the plural
// derivation of each component ("one" or "compound")
// and the component index the compound gender derives
// from ("0" or "1").
type derivations struct {
	TimesPlural0, TimesPlural1   string
	PerPlural0, PerPlural1       string
	PowerPlural0, PowerPlural1   string
	PrefixPlural0, PrefixPlural1 string
	TimesGender, PerGender       string
	PowerGender, PrefixGender    string
}

// loadDerivations reads the compound derivation rules
// from the CLDR grammaticalFeatures supplemental
// data, keyed by language with "und" as the default.
func (g *generator) loadDerivations() (map[string]derivations, error) {
	doc, err := g.readJSON("cldr-core/supplemental/grammaticalFeatures.json")
	if err != nil {
		return nil, err
	}
	sup, _ := doc["supplemental"].(map[string]any)
	data, _ := sup["grammaticalData"].(map[string]any)
	out := map[string]derivations{}
	for lang, raw := range data {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		plural := func(structure string, idx int) string {
			v, _ := entry["deriveComponent-feature-plural-structure-"+structure].(map[string]any)
			s, _ := v[fmt.Sprintf("_value%d", idx)].(string)
			return s
		}
		gender := func(structure string) string {
			s, _ := entry["deriveCompound-feature-gender-structure-"+structure].(string)
			return s
		}
		d := derivations{
			TimesPlural0: plural("times", 0), TimesPlural1: plural("times", 1),
			PerPlural0: plural("per", 0), PerPlural1: plural("per", 1),
			PowerPlural0: plural("power", 0), PowerPlural1: plural("power", 1),
			PrefixPlural0: plural("prefix", 0), PrefixPlural1: plural("prefix", 1),
			TimesGender: gender("times"), PerGender: gender("per"),
			PowerGender: gender("power"), PrefixGender: gender("prefix"),
		}
		if d.TimesPlural0 != "" {
			out[lang] = d
		}
	}
	return out, nil
}

func (g *generator) derivationsFor(tag string, all map[string]derivations) derivations {
	lang := tag
	if i := strings.Index(tag, "-"); i > 0 {
		lang = tag[:i]
	}
	if d, ok := all[lang]; ok {
		return d
	}
	return all["und"]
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
// meter"), empty when CLDR carries none. Gender is
// the unit's grammatical gender in the locale, empty
// when CLDR carries none.
type UnitPatterns struct {
	DisplayName string
	Patterns    map[string]string
	PerPattern  string
	Gender      string
}

// CompoundPatterns holds the CLDR compound-unit
// patterns for one width: the per pattern, the
// power2/power3 patterns by plural category (the
// "" key is the count-less pattern; a key of the
// form category+"\x00"+gender is the gender variant
// of that category), the plain power patterns used
// in denominator position where CLDR carries them,
// the times pattern, and the SI/binary prefix
// patterns by compound type ("10p3" is kilo,
// "1024p1" is kibi).
type CompoundPatterns struct {
	Per       string
	Power2    map[string]string
	Power3    map[string]string
	Power2Alt string
	Power3Alt string
	Times     string
	Prefixes  map[string]string
}

// Derivations holds the CLDR grammatical derivation
// rules for compound units: for each structure, the
// plural derivation of each component ("one" selects
// the one category, "compound" selects the
// compound's category) and the component index the
// compound gender derives from ("0" or "1").
type Derivations struct {
	TimesPlural0, TimesPlural1   string
	PerPlural0, PerPlural1       string
	PowerPlural0, PowerPlural1   string
	PrefixPlural0, PrefixPlural1 string
	TimesGender, PerGender       string
	PowerGender, PrefixGender    string
}

// UnitData holds the resolved unit data for one
// locale. Width indexes are 0=long, 1=short,
// 2=narrow. DurationPatterns holds the CLDR
// durationUnit patterns ("hm", "hms", "ms").
type UnitData struct {
	Widths           [3]map[string]UnitPatterns
	Compound         [3]CompoundPatterns
	DurationPatterns map[string]string
	Derivations      Derivations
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
			for _, gender := range append([]string{""}, compoundGenders...) {
				key := genderKey(cat, gender)
				if s, ok := m[key]; ok {
					cells = append(cells, fmt.Sprintf("%s: %s", q(key), q(s)))
				}
			}
		}
		return "map[string]string{" + strings.Join(cells, ", ") + "}"
	}

	allDerivations, err := g.loadDerivations()
	if err != nil {
		return err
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
					fmt.Fprintf(&gb, "\t\t\t\t%s: {DisplayName: %s, Patterns: %s, PerPattern: %s, Gender: %s},\n",
						q(id), q(ru.displayName), patternMap(ru.patterns), q(ru.perPattern), q(ru.gender))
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
			dv := g.derivationsFor(ld.Tag, allDerivations)
			fmt.Fprintf(&gb, "\t\tDerivations: Derivations{TimesPlural0: %s, TimesPlural1: %s, PerPlural0: %s, PerPlural1: %s, PowerPlural0: %s, PowerPlural1: %s, PrefixPlural0: %s, PrefixPlural1: %s, TimesGender: %s, PerGender: %s, PowerGender: %s, PrefixGender: %s},\n",
				q(dv.TimesPlural0), q(dv.TimesPlural1), q(dv.PerPlural0), q(dv.PerPlural1),
				q(dv.PowerPlural0), q(dv.PowerPlural1), q(dv.PrefixPlural0), q(dv.PrefixPlural1),
				q(dv.TimesGender), q(dv.PerGender), q(dv.PowerGender), q(dv.PrefixGender))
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

// listPart resolves one list pattern part. Candidate
// orders match ICU ListFormatter data loading. For
// the and and or types, candidates are the requested
// type at the requested width, then at fallback
// widths (short, then wide), then the and type at
// the same widths. For the units type, the order is
// units at the requested width, units short, and
// wide, and at the requested width, units wide, and
// short. Each candidate is resolved along the locale
// chain.
func (g *generator) listPart(tag string, typ, width int, part string) string {
	var candidates [][2]int
	if typ == 2 {
		candidates = [][2]int{{2, width}, {2, 1}, {0, 0}, {0, width}, {2, 0}, {0, 1}}
	} else {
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
				candidates = append(candidates, [2]int{t, w})
			}
		}
	}
	seen := map[[2]int]bool{}
	for _, c := range candidates {
		if seen[c] {
			continue
		}
		seen[c] = true
		key := listTypeKeys[c[0]][c[1]]
		for _, loc := range g.chain(tag) {
			if parts, ok := g.xmlFile(loc).lists[key]; ok {
				if s, ok := parts[part]; ok {
					return s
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
