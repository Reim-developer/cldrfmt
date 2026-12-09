package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// --- plural rules ---

var pluralCategories = []string{"zero", "one", "two", "few", "many", "other"}

// pluralRuleSet resolves the CLDR plural rules for a locale
// from a supplemental plurals map: exact locale key
// (underscore form), then language, then root.
func pluralRuleSet(rules map[string]any, tag, lang string) map[string]string {
	underscore := strings.ReplaceAll(tag, "-", "_")
	for _, key := range []string{underscore, lang, "root"} {
		if v, ok := rules[key].(map[string]any); ok {
			out := map[string]string{}
			for _, cat := range pluralCategories {
				if s := str(v, "pluralRule-count-"+cat); s != "" {
					out[cat] = s
				}
			}
			return out
		}
	}
	return map[string]string{}
}

func (g *generator) writePlural(path string, locales []*localeData) error {
	cardDoc, err := g.readJSON("cldr-core/supplemental/plurals.json")
	if err != nil {
		return err
	}
	ordDoc, err := g.readJSON("cldr-core/supplemental/ordinals.json")
	if err != nil {
		return err
	}
	cardinal := dig(cardDoc, "supplemental", "plurals-type-cardinal")
	ordinal := dig(ordDoc, "supplemental", "plurals-type-ordinal")

	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// PluralRules holds the resolved CLDR plural rule
// strings for one locale, keyed by category. Rule
// strings retain their @integer and @decimal sample
// sections; the plural package parses the rule
// expression preceding the samples.
type PluralRules struct {
	Cardinal map[string]string
	Ordinal  map[string]string
}

// Plurals maps each supported BCP 47 tag to its plural
// rules.
var Plurals = map[string]PluralRules{
`)
	writeRuleMap := func(m map[string]string) string {
		var cells []string
		for _, cat := range pluralCategories {
			if s, ok := m[cat]; ok {
				cells = append(cells, fmt.Sprintf("%s: %s", q(cat), q(s)))
			}
		}
		return "map[string]string{" + strings.Join(cells, ", ") + "}"
	}
	for _, ld := range locales {
		fmt.Fprintf(&b, "\t%s: {\n\t\tCardinal: %s,\n\t\tOrdinal: %s,\n\t},\n",
			q(ld.Tag),
			writeRuleMap(pluralRuleSet(cardinal, ld.Tag, ld.Language)),
			writeRuleMap(pluralRuleSet(ordinal, ld.Tag, ld.Language)))
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

// --- numbers ---

type currencyInfo struct {
	Symbol string
	Narrow string
	Name   string
	Plural map[string]string
}

func (g *generator) writeNumbers(path string, locales []*localeData) error {
	cdDoc, err := g.readJSON("cldr-core/supplemental/currencyData.json")
	if err != nil {
		return err
	}
	fractions := dig(cdDoc, "supplemental", "currencyData", "fractions")
	regions := dig(cdDoc, "supplemental", "currencyData", "region")

	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// NumberSymbols holds the CLDR number symbols for a
// locale's default numbering system.
type NumberSymbols struct {
	Decimal       string
	Group         string
	Percent       string
	Plus          string
	Minus         string
	Exponential   string
	PerMille      string
	Infinity      string
	NaN           string
	CurrencyGroup string
	CurrencyDec   string
}

// CompactPatterns maps a decimal magnitude ("1000",
// "10000", ...) to plural-category patterns.
type CompactPatterns map[string]map[string]string

// CurrencyInfo holds CLDR currency display data for one
// locale.
type CurrencyInfo struct {
	Symbol string
	Narrow string
	Name   string
	Plural map[string]string
}

// CurrencySpacing holds the CLDR currency spacing
// rules: when the currency symbol matches CurrencyMatch
// (a UnicodeSet pattern) and the adjacent digit side
// matches SurroundingMatch, InsertBetween is inserted
// between the symbol and the number.
type CurrencySpacing struct {
	BeforeCurrencyMatch    string
	BeforeSurroundingMatch string
	BeforeInsert           string
	AfterCurrencyMatch     string
	AfterSurroundingMatch  string
	AfterInsert            string
}

// NumberData holds the resolved CLDR number formatting
// data for one locale.
type NumberData struct {
	Symbols            NumberSymbols
	DecimalPattern     string
	PercentPattern     string
	CurrencyPattern    string
	AccountingPattern  string
	ScientificPattern  string
	CompactShort       CompactPatterns
	CompactLong        CompactPatterns
	CurrencyCompact    CompactPatterns
	MinGroupingDigits  int
	DefaultCurrency    string
	CurrencySpacing    CurrencySpacing
	Currencies         map[string]CurrencyInfo
}

// CurrencyFraction holds the fraction digits and cash
// rounding increment for a currency.
type CurrencyFraction struct {
	Digits   int
	Rounding string
}

// CurrencyFractions maps ISO 4217 codes to their CLDR
// fraction data. Codes absent from the map use two
// fraction digits and no rounding increment.
var CurrencyFractions = map[string]CurrencyFraction{
`)
	for _, code := range sortedKeys(fractions) {
		f := fractions[code].(map[string]any)
		digits, _ := strconv.Atoi(str(f, "_digits"))
		fmt.Fprintf(&b, "\t%s: {%d, %s},\n", q(code), digits, q(str(f, "_rounding")))
	}
	b.WriteString("}\n\n// Numbers maps each supported BCP 47 tag to its number\n// data.\nvar Numbers = map[string]*NumberData{\n")

	for _, ld := range locales {
		nums := g.merged(ld.Tag, "cldr-numbers-full", "numbers.json", func(doc map[string]any) map[string]any {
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
		sym := dig(nums, "symbols-numberSystem-"+sys)
		dec := dig(nums, "decimalFormats-numberSystem-"+sys)
		pct := dig(nums, "percentFormats-numberSystem-"+sys)
		cur := dig(nums, "currencyFormats-numberSystem-"+sys)
		sci := dig(nums, "scientificFormats-numberSystem-"+sys)
		minGroup := 1
		if v := str(nums, "minimumGroupingDigits"); v != "" {
			minGroup, _ = strconv.Atoi(v)
		}

		curs := g.merged(ld.Tag, "cldr-numbers-full", "currencies.json", func(doc map[string]any) map[string]any {
			main := dig(doc, "main")
			for _, v := range main {
				if lm, ok := v.(map[string]any); ok {
					return dig(lm, "numbers", "currencies")
				}
			}
			return nil
		})

		defCur := ""
		if list, ok := regions[ld.Region].([]any); ok {
			for _, item := range list {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				for code, v := range m {
					vm, _ := v.(map[string]any)
					if str(vm, "_to") == "" && str(vm, "_tender") != "false" {
						defCur = code
					}
				}
				if defCur != "" {
					break
				}
			}
		}

		fmt.Fprintf(&b, "\t%s: {\n", q(ld.Tag))
		fmt.Fprintf(&b, "\t\tSymbols: NumberSymbols{Decimal: %s, Group: %s, Percent: %s, Plus: %s, Minus: %s, Exponential: %s, PerMille: %s, Infinity: %s, NaN: %s, CurrencyGroup: %s, CurrencyDec: %s},\n",
			q(str(sym, "decimal")), q(str(sym, "group")), q(str(sym, "percentSign")),
			q(str(sym, "plusSign")), q(str(sym, "minusSign")), q(str(sym, "exponential")),
			q(str(sym, "perMille")), q(str(sym, "infinity")), q(str(sym, "nan")),
			q(str(sym, "currencyGroup")), q(str(sym, "currencyDecimal")))
		fmt.Fprintf(&b, "\t\tDecimalPattern: %s, PercentPattern: %s, CurrencyPattern: %s, AccountingPattern: %s, ScientificPattern: %s,\n",
			q(patternOf(dec, "standard")), q(patternOf(pct, "standard")),
			q(patternOf(cur, "standard")), q(patternOf(cur, "accounting")),
			q(patternOf(sci, "standard")))
		fmt.Fprintf(&b, "\t\tCompactShort: %s,\n", compactLiteral(dig(dec, "short", "decimalFormat")))
		fmt.Fprintf(&b, "\t\tCompactLong: %s,\n", compactLiteral(dig(dec, "long", "decimalFormat")))
		// Currency compact patterns may exist only
		// under the latn numbering system (ar carries
		// them there while its default system is arab);
		// fall back to the latn table.
		curShort := dig(cur, "short", "standard")
		if len(curShort) == 0 && sys != "latn" {
			curShort = dig(nums, "currencyFormats-numberSystem-latn", "short", "standard")
		}
		fmt.Fprintf(&b, "\t\tCurrencyCompact: %s,\n", compactLiteral(curShort))
		fmt.Fprintf(&b, "\t\tMinGroupingDigits: %d, DefaultCurrency: %s,\n", minGroup, q(defCur))
		spacing := dig(cur, "currencySpacing")
		fmt.Fprintf(&b, "\t\tCurrencySpacing: CurrencySpacing{BeforeCurrencyMatch: %s, BeforeSurroundingMatch: %s, BeforeInsert: %s, AfterCurrencyMatch: %s, AfterSurroundingMatch: %s, AfterInsert: %s},\n",
			q(str(dig(spacing, "beforeCurrency"), "currencyMatch")),
			q(str(dig(spacing, "beforeCurrency"), "surroundingMatch")),
			q(str(dig(spacing, "beforeCurrency"), "insertBetween")),
			q(str(dig(spacing, "afterCurrency"), "currencyMatch")),
			q(str(dig(spacing, "afterCurrency"), "surroundingMatch")),
			q(str(dig(spacing, "afterCurrency"), "insertBetween")))
		b.WriteString("\t\tCurrencies: map[string]CurrencyInfo{\n")
		for _, code := range sortedKeys(curs) {
			m, ok := curs[code].(map[string]any)
			if !ok {
				continue
			}
			ci := currencyInfo{Symbol: str(m, "symbol"), Narrow: str(m, "symbol-alt-narrow"), Name: str(m, "displayName")}
			var pluralCells []string
			for _, cat := range pluralCategories {
				if s := str(m, "displayName-count-"+cat); s != "" {
					pluralCells = append(pluralCells, fmt.Sprintf("%s: %s", q(cat), q(s)))
				}
			}
			plural := "nil"
			if len(pluralCells) > 0 {
				plural = "map[string]string{" + strings.Join(pluralCells, ", ") + "}"
			}
			fmt.Fprintf(&b, "\t\t\t%s: {Symbol: %s, Narrow: %s, Name: %s, Plural: %s},\n",
				q(code), q(ci.Symbol), q(ci.Narrow), q(ci.Name), plural)
		}
		b.WriteString("\t\t},\n\t},\n")
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

func compactLiteral(m map[string]any) string {
	if len(m) == 0 {
		return "nil"
	}
	byMag := map[string]map[string]string{}
	for k, v := range m {
		s, _ := v.(string)
		i := strings.Index(k, "-count-")
		if i < 0 {
			continue
		}
		mag, cat := k[:i], k[i+len("-count-"):]
		if byMag[mag] == nil {
			byMag[mag] = map[string]string{}
		}
		byMag[mag][cat] = s
	}
	mags := make([]string, 0, len(byMag))
	for mag := range byMag {
		mags = append(mags, mag)
	}
	sort.Slice(mags, func(i, j int) bool {
		return len(mags[i]) < len(mags[j]) || (len(mags[i]) == len(mags[j]) && mags[i] < mags[j])
	})
	var rows []string
	for _, mag := range mags {
		var cells []string
		// The exact-count key "1" (CLDR count-1, for
		// example French "mille") precedes the plural
		// categories. Currency compact patterns also
		// carry alphaNextToNumber variants, keyed with
		// an "-alpha" suffix.
		for _, cat := range append([]string{"1"}, pluralCategories...) {
			if s, ok := byMag[mag][cat]; ok {
				cells = append(cells, fmt.Sprintf("%s: %s", q(cat), q(s)))
			}
			if s, ok := byMag[mag][cat+"-alt-alphaNextToNumber"]; ok {
				cells = append(cells, fmt.Sprintf("%s: %s", q(cat+"-alpha"), q(s)))
			}
		}
		rows = append(rows, fmt.Sprintf("%s: {%s}", q(mag), strings.Join(cells, ", ")))
	}
	return "CompactPatterns{" + strings.Join(rows, ", ") + "}"
}

// --- relative time ---

var relativeUnits = []string{"year", "quarter", "month", "week", "day", "hour", "minute", "second"}
var relativeStyles = []string{"", "-short", "-narrow"}

func (g *generator) writeRelative(path string, locales []*localeData) error {
	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	b.WriteString(`// RelativeUnit holds CLDR relative time data for one
// unit at one style. Style indexes are 0=long,
// 1=short, 2=narrow. Unit indexes follow
// RelativeUnitNames.
type RelativeUnit struct {
	DisplayName string
	Relative    map[int]string
	Future      map[string]string
	Past        map[string]string
}

// RelativeUnitNames lists the relative time units in
// index order.
var RelativeUnitNames = []string{"year", "quarter", "month", "week", "day", "hour", "minute", "second"}

// RelativeTimes maps each supported BCP 47 tag to its
// relative time units by style and unit.
var RelativeTimes = map[string][3][8]RelativeUnit{
`)
	unitLiteral := func(f map[string]any) string {
		var relCells []string
		for _, n := range []int{-2, -1, 0, 1, 2} {
			if s := str(f, fmt.Sprintf("relative-type-%d", n)); s != "" {
				relCells = append(relCells, fmt.Sprintf("%d: %s", n, q(s)))
			}
		}
		rel := "nil"
		if len(relCells) > 0 {
			rel = "map[int]string{" + strings.Join(relCells, ", ") + "}"
		}
		patMap := func(dir string) string {
			m := dig(f, "relativeTime-type-"+dir)
			var cells []string
			for _, cat := range pluralCategories {
				if s := str(m, "relativeTimePattern-count-"+cat); s != "" {
					cells = append(cells, fmt.Sprintf("%s: %s", q(cat), q(s)))
				}
			}
			if len(cells) == 0 {
				return "nil"
			}
			return "map[string]string{" + strings.Join(cells, ", ") + "}"
		}
		return fmt.Sprintf("{DisplayName: %s, Relative: %s, Future: %s, Past: %s}",
			q(str(f, "displayName")), rel, patMap("future"), patMap("past"))
	}
	fieldsOf := func(tag string) map[string]any {
		return g.merged(tag, "cldr-dates-full", "dateFields.json", func(doc map[string]any) map[string]any {
			main := dig(doc, "main")
			for _, v := range main {
				if lm, ok := v.(map[string]any); ok {
					return dig(lm, "dates", "fields")
				}
			}
			return nil
		})
	}
	for _, ld := range locales {
		fields := fieldsOf(ld.Tag)
		fmt.Fprintf(&b, "\t%s: {\n", q(ld.Tag))
		for _, style := range relativeStyles {
			b.WriteString("\t\t{\n")
			for _, unit := range relativeUnits {
				fmt.Fprintf(&b, "\t\t\t%s,\n", unitLiteral(dig(fields, unit+style)))
			}
			b.WriteString("\t\t},\n")
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n\n")
	b.WriteString(`// RelativeWeekdays maps each supported BCP 47 tag to
// its weekday relative forms by style and weekday
// (Sunday first). Weekday fields carry relative forms
// for -1, 0, and 1 and numeric patterns.
var RelativeWeekdays = map[string][3][7]RelativeUnit{
`)
	for _, ld := range locales {
		fields := fieldsOf(ld.Tag)
		fmt.Fprintf(&b, "\t%s: {\n", q(ld.Tag))
		for _, style := range relativeStyles {
			b.WriteString("\t\t{\n")
			for _, wd := range dayKeys {
				fmt.Fprintf(&b, "\t\t\t%s,\n", unitLiteral(dig(fields, wd+style)))
			}
			b.WriteString("\t\t},\n")
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

// --- skeleton matching data ---

func (g *generator) writeSkeleton(path string, locales []*localeData) error {
	var b strings.Builder
	fmt.Fprintf(&b, genHeader, cldrVersion)
	b.WriteString("package cldrdata\n\n")
	tdDoc, err := g.readJSON("cldr-core/supplemental/timeData.json")
	if err != nil {
		return err
	}
	timeData := dig(tdDoc, "supplemental", "timeData")

	b.WriteString(`// SkeletonData holds the CLDR data used by skeleton
// matching (UTS #35, Part 4, Section 5): the
// availableFormats skeleton-to-pattern table, the
// appendItems field-append patterns, field display
// names (for appendItems "{2}" substitution, keyed by
// CLDR dateFields field name), and the locale's hour
// cycle preferences (PreferredHour is the preferred
// hour field symbol, AllowedHours the space-separated
// allowed hour cycle codes from CLDR timeData).
type SkeletonData struct {
	AvailableFormats map[string]string
	AppendItems      map[string]string
	FieldNames       map[string]string
	PreferredHour    string
	AllowedHours     string
}

// Skeletons maps each supported BCP 47 tag to its
// skeleton data.
var Skeletons = map[string]SkeletonData{
`)
	for _, ld := range locales {
		greg := g.merged(ld.Tag, "cldr-dates-full", "ca-gregorian.json", func(doc map[string]any) map[string]any {
			main := dig(doc, "main")
			for _, v := range main {
				if lm, ok := v.(map[string]any); ok {
					return dig(lm, "dates", "calendars", "gregorian")
				}
			}
			return nil
		})
		dtf := dig(greg, "dateTimeFormats")
		avail := map[string]string{}
		for k, v := range dig(dtf, "availableFormats") {
			switch vv := v.(type) {
			case string:
				avail[k] = vv
			case map[string]any:
				avail[k] = str(vv, "_pattern")
			}
		}
		appendItems := map[string]string{}
		for k, v := range dig(dtf, "appendItems") {
			if s, ok := v.(string); ok {
				appendItems[k] = s
			}
		}
		strMapLiteral := func(m map[string]string) string {
			var cells []string
			for _, k := range sortedKeys(m) {
				cells = append(cells, fmt.Sprintf("%s: %s", q(k), q(m[k])))
			}
			return "map[string]string{" + strings.Join(cells, ", ") + "}"
		}
		fields := g.merged(ld.Tag, "cldr-dates-full", "dateFields.json", func(doc map[string]any) map[string]any {
			main := dig(doc, "main")
			for _, v := range main {
				if lm, ok := v.(map[string]any); ok {
					return dig(lm, "dates", "fields")
				}
			}
			return nil
		})
		fieldNames := map[string]string{}
		for _, fname := range []string{"era", "year", "quarter", "month", "week", "weekOfMonth", "day", "weekday", "weekdayOfMonth", "dayOfYear", "dayperiod", "hour", "minute", "second", "zone"} {
			if s := str(dig(fields, fname), "displayName"); s != "" {
				fieldNames[fname] = s
			}
		}
		terr := ld.Region
		if terr == "" {
			terr = "001"
		}
		td := dig(timeData, terr)
		if td == nil {
			td = dig(timeData, "001")
		}
		allowed := str(td, "_allowed")
		// ICU's allowed hour formats expand a plain
		// 12-hour cycle into the flexible day-period
		// form ahead of the plain form when the locale
		// carries localized flexible day-period names
		// (a morning name of its own, not the root
		// one) and a flexible day-period hour format.
		if _, hasBh := avail["Bh"]; hasBh && !strings.Contains(allowed, "hB") {
			morning := str(dig(greg, "dayPeriods", "format", "wide"), "morning1")
			if morning != "" && morning != "in the morning" {
				toks := strings.Fields(allowed)
				for i, tok := range toks {
					if tok == "h" {
						toks[i] = "hB h"
						break
					}
				}
				allowed = strings.Join(toks, " ")
			}
		}
		fmt.Fprintf(&b, "\t%s: {\n\t\tAvailableFormats: %s,\n\t\tAppendItems: %s,\n\t\tFieldNames: %s,\n\t\tPreferredHour: %s, AllowedHours: %s,\n\t},\n",
			q(ld.Tag), strMapLiteral(avail), strMapLiteral(appendItems), strMapLiteral(fieldNames),
			q(str(td, "_preferred")), q(allowed))
	}
	b.WriteString("}\n")
	return writeFile(path, b.String())
}

var _ = filepath.Join
