// Command difftest-units runs the unit, list, and
// duration differential gates against ICU4J. It
// generates cases, asks the Java oracle (Oracle.java)
// for the reference output, and compares byte for
// byte. Each section reports its identity rate; the
// gate passes when every section reaches 99.5%.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Reim-developer/cldrfmt/duration"
	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/list"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

type testCase struct {
	section string
	oracle  string // full oracle input line
	want    func() string
	desc    string
}

type divergence struct {
	section, desc, got, want string
}

func main() {
	java := flag.String("java", "java", "java binary")
	jar := flag.String("jar", "", "path to icu4j.jar")
	out := flag.String("out", "", "write all divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "-jar is required")
		os.Exit(2)
	}
	cases := buildCases()
	fmt.Fprintf(os.Stderr, "cases: %d\n", len(cases))
	results := runOracle(*java, *jar, cases)
	if len(results) != len(cases) {
		fmt.Fprintf(os.Stderr, "oracle returned %d lines for %d cases\n", len(results), len(cases))
		os.Exit(2)
	}
	totals := map[string]int{}
	same := map[string]int{}
	var divs []divergence
	for i, c := range cases {
		totals[c.section]++
		got := c.want()
		want := results[i]
		if got == want {
			same[c.section]++
		} else {
			divs = append(divs, divergence{c.section, c.desc, got, want})
		}
	}
	sections := make([]string, 0, len(totals))
	for s := range totals {
		sections = append(sections, s)
	}
	sort.Strings(sections)
	pass := true
	for _, s := range sections {
		rate := 100 * float64(same[s]) / float64(totals[s])
		fmt.Printf("%-16s %8d/%8d  %8.4f%%\n", s, same[s], totals[s], rate)
		if rate < 99.5 {
			pass = false
		}
	}
	// Print a bounded sample of divergences per
	// section, grouped by oracle output shape.
	bySection := map[string][]divergence{}
	for _, d := range divs {
		bySection[d.section] = append(bySection[d.section], d)
	}
	for _, s := range sections {
		ds := bySection[s]
		if len(ds) == 0 {
			continue
		}
		fmt.Printf("\n== %s: %d divergences, sample:\n", s, len(ds))
		for i, d := range ds {
			if i >= 25 {
				break
			}
			fmt.Printf("  %s\n    go:  %q\n    icu: %q\n", d.desc, d.got, d.want)
		}
	}
	if *out != "" {
		var b strings.Builder
		for _, d := range divs {
			fmt.Fprintf(&b, "%s\t%s\t%q\t%q\n", d.section, d.desc, d.got, d.want)
		}
		if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if pass {
		fmt.Println("\nGATE PASS")
	} else {
		fmt.Println("\nGATE FAIL")
		os.Exit(1)
	}
}

func runOracle(java, jar string, cases []testCase) []string {
	var input strings.Builder
	for _, c := range cases {
		input.WriteString(c.oracle)
		input.WriteByte('\n')
	}
	cmd := exec.Command(java, "-cp", jar+":internal/difftest-units", "Oracle")
	cmd.Stdin = strings.NewReader(input.String())
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "oracle failed: %v\n%s\n", err, stderr.String())
		os.Exit(2)
	}
	var results []string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "ERR:") {
			results = append(results, line)
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			results = append(results, "ERR:base64:"+line)
			continue
		}
		results = append(results, string(raw))
	}
	return results
}

func valueString(v float64) string {
	switch {
	case v != v:
		return "NaN"
	case v > 1e308:
		return "Inf"
	case v < -1e308:
		return "-Inf"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

var locales = locale.Supported()

func buildCases() []testCase {
	var cases []testCase
	cases = append(cases, unitCases()...)
	cases = append(cases, compoundCases()...)
	cases = append(cases, measuresCases()...)
	cases = append(cases, listCases()...)
	cases = append(cases, durationCases()...)
	cases = append(cases, digitalCases()...)
	return cases
}

func unitFormatters() map[string][3]*unit.Formatter {
	m := map[string][3]*unit.Formatter{}
	for _, tag := range locales {
		var fs [3]*unit.Formatter
		for w := 0; w < 3; w++ {
			f, err := unit.New(locale.MustParse(tag), unit.Width(w))
			if err != nil {
				panic(err)
			}
			fs[w] = f
		}
		m[tag] = fs
	}
	return m
}

func unitCases() []testCase {
	formatters := unitFormatters()
	var cases []testCase
	values := []float64{0, 1, 2, 1.5}
	for _, tag := range locales {
		fs := formatters[tag]
		for _, cid := range cldrdata.UnitCatalog {
			subtype := cid[strings.Index(cid, "-")+1:]
			if subtype == "generic" {
				// ICU MeasureUnit has no generic
				// temperature unit; forIdentifier
				// rejects it. Excluded from the gate.
				continue
			}
			u, err := unit.ParseUnit(cid)
			if err != nil {
				panic(err)
			}
			for w := 0; w < 3; w++ {
				for _, v := range values {
					f, v, u := fs[w], v, u
					cases = append(cases, testCase{
						section: "units",
						oracle:  fmt.Sprintf("U\t%s\t%d\t%s\t%s", tag, w, subtype, valueString(v)),
						want:    func() string { return f.Format(v, u) },
						desc:    fmt.Sprintf("%s w%d %s %v", tag, w, subtype, v),
					})
				}
			}
		}
	}
	// Wider value coverage on a locale subset.
	subset := []string{"en-US", "de-DE", "fr-FR", "es-ES", "ru-RU", "ar-EG", "fa-IR", "hi-IN", "ja-JP", "zh-CN", "vi-VN", "pl-PL", "uk-UA", "pt-BR", "it-IT", "nl-NL", "sv-SE", "ko-KR", "th-TH", "en-GB"}
	extra := []float64{5, 21, 100, -1, -2.5, 0.0005, 999999.999, 1e21, 1234.567}
	for _, tag := range subset {
		fs := formatters[tag]
		for _, cid := range cldrdata.UnitCatalog {
			subtype := cid[strings.Index(cid, "-")+1:]
			if subtype == "generic" {
				continue
			}
			u, err := unit.ParseUnit(cid)
			if err != nil {
				panic(err)
			}
			for _, v := range extra {
				f, v, u := fs[0], v, u
				cases = append(cases, testCase{
					section: "units",
					oracle:  fmt.Sprintf("U\t%s\t0\t%s\t%s", tag, subtype, valueString(v)),
					want:    func() string { return f.Format(v, u) },
					desc:    fmt.Sprintf("%s w0 %s %v", tag, subtype, v),
				})
			}
		}
	}
	// Non-finite values.
	for _, tag := range []string{"en-US", "de-DE", "ar-EG"} {
		fs := formatters[tag]
		for _, v := range []float64{nan(), inf(1), inf(-1)} {
			for _, u := range []unit.Unit{unit.Meter, unit.Percent, unit.Celsius} {
				f, v, u := fs[0], v, u
				cases = append(cases, testCase{
					section: "units",
					oracle:  fmt.Sprintf("U\t%s\t0\t%s\t%s", tag, u.Identifier(), valueString(v)),
					want:    func() string { return f.Format(v, u) },
					desc:    fmt.Sprintf("%s w0 %s %v", tag, u.Identifier(), v),
				})
			}
		}
	}
	return cases
}

func nan() float64 {
	f, _ := strconv.ParseFloat("NaN", 64)
	return f
}

func inf(sign int) float64 {
	f, _ := strconv.ParseFloat("Inf", 64)
	if sign < 0 {
		return -f
	}
	return f
}

// compoundSpec describes one compound unit for both
// sides: our identifier and the oracle build spec.
type compoundSpec struct {
	id     string
	oracle string
}

var compounds = []compoundSpec{
	{"gram-per-second-squared", "gram++1;second++2;0"},
	{"kilogram-per-square-meter", "kilogram++1;meter++2;0"},
	{"meter-second", "meter++1,second++1;;0"},
	{"kilosecond", "second+10p3+1;;0"},
	{"megameter", "meter+10p6+1;;0"},
	{"millisecond-per-meter", "second+10p-3+1;meter++1;0"},
	{"meter-per-second", "meter++1;second++1;0"},
	{"meter-per-second-squared", "meter++1;second++2;0"},
	{"square-kilometer-per-second", "meter+10p3+2;second++1;0"},
	{"liter-per-100-kilometer", "liter++1;meter+10p3+1;100"},
	{"mole-per-liter", "mole++1;liter++1;0"},
	{"watt-per-square-meter", "watt++1;meter++2;0"},
	{"newton-meter", "newton++1,meter++1;;0"},
	{"kilogram-meter-per-second", "kilogram++1,meter++1;second++1;0"},
	{"byte-per-second", "byte++1;second++1;0"},
	{"kilobyte-per-second", "byte+10p3+1;second++1;0"},
	{"gibibyte-per-second", "byte+1024p3+1;second++1;0"},
	{"cubic-meter-per-second", "meter++3;second++1;0"},
	{"gram-per-cubic-centimeter", "gram++1;meter+10p-2+3;0"},
	{"item-per-square-kilometer", "item++1;meter+10p3+2;0"},
	{"item-per-liter", "item++1;liter++1;0"},
	{"revolution-per-minute", "revolution++1;minute++1;0"},
	{"millimeter-per-hour", "meter+10p-3+1;hour++1;0"},
	{"kilometer-per-liter", "meter+10p3+1;liter++1;0"},
	{"square-meter-per-item", "meter++2;item++1;0"},
	{"microsecond-per-meter", "second+10p-6+1;meter++1;0"},
	{"second-per-meter", "second++1;meter++1;0"},
	{"gram-meter", "gram++1,meter++1;;0"},
	{"liter-per-item", "liter++1;item++1;0"},
	{"watt-hour-per-meter", "watt++1,hour++1;meter++1;0"},
}

func compoundCases() []testCase {
	formatters := unitFormatters()
	var cases []testCase
	values := []float64{1, 5, 1.5, 2}
	for _, tag := range locales {
		fs := formatters[tag]
		for _, cs := range compounds {
			u, err := unit.ParseUnit(cs.id)
			if err != nil {
				panic(fmt.Sprintf("ParseUnit(%q): %v", cs.id, err))
			}
			for w := 0; w < 3; w++ {
				for _, v := range values {
					f, v, u := fs[w], v, u
					cases = append(cases, testCase{
						section: "compounds",
						oracle:  fmt.Sprintf("C\t%s\t%d\t%s\t%s", tag, w, cs.oracle, valueString(v)),
						want:    func() string { return f.Format(v, u) },
						desc:    fmt.Sprintf("%s w%d %s %v", tag, w, cs.id, v),
					})
				}
			}
		}
	}
	return cases
}

func measuresCases() []testCase {
	formatters := unitFormatters()
	type combo struct {
		ms     []unit.Measure
		oracle string
	}
	combos := []combo{
		{[]unit.Measure{{Value: 2, Unit: unit.Hour}, {Value: 30, Unit: unit.Minute}}, "2:hour;30:minute"},
		{[]unit.Measure{{Value: 1.5, Unit: unit.Hour}, {Value: 30, Unit: unit.Minute}}, "1.5:hour;30:minute"},
		{[]unit.Measure{{Value: 0.5, Unit: unit.Hour}, {Value: 30, Unit: unit.Minute}}, "0.5:hour;30:minute"},
		{[]unit.Measure{{Value: 1, Unit: unit.Hour}, {Value: 30.5, Unit: unit.Minute}}, "1:hour;30.5:minute"},
		{[]unit.Measure{{Value: 1, Unit: unit.Hour}, {Value: 90, Unit: unit.Minute}}, "1:hour;90:minute"},
		{[]unit.Measure{{Value: -2, Unit: unit.Hour}, {Value: 30, Unit: unit.Minute}}, "-2:hour;30:minute"},
		{[]unit.Measure{{Value: 2, Unit: unit.Hour}, {Value: -30, Unit: unit.Minute}}, "2:hour;-30:minute"},
		{[]unit.Measure{{Value: 2, Unit: unit.Day}, {Value: 3, Unit: unit.Hour}, {Value: 4, Unit: unit.Minute}, {Value: 5, Unit: unit.Second}}, "2:day;3:hour;4:minute;5:second"},
		{[]unit.Measure{{Value: 1, Unit: unit.Foot}, {Value: 6, Unit: unit.Inch}}, "1:foot;6:inch"},
		{[]unit.Measure{{Value: 5, Unit: unit.Pound}, {Value: 3, Unit: unit.Ounce}}, "5:pound;3:ounce"},
		{[]unit.Measure{{Value: 1, Unit: unit.Year}, {Value: 2, Unit: unit.Month}, {Value: 3, Unit: unit.Day}}, "1:year;2:month;3:day"},
		{[]unit.Measure{{Value: 2.9, Unit: unit.Hour}, {Value: 59.9, Unit: unit.Minute}}, "2.9:hour;59.9:minute"},
		{[]unit.Measure{{Value: 0, Unit: unit.Hour}, {Value: 0, Unit: unit.Minute}}, "0:hour;0:minute"},
	}
	var cases []testCase
	for _, tag := range locales {
		fs := formatters[tag]
		for _, c := range combos {
			for w := 0; w < 3; w++ {
				f, ms := fs[w], c.ms
				cases = append(cases, testCase{
					section: "measures",
					oracle:  fmt.Sprintf("M\t%s\t%d\t%s", tag, w, c.oracle),
					want:    func() string { return f.FormatMeasures(ms...) },
					desc:    fmt.Sprintf("%s w%d %s", tag, w, c.oracle),
				})
			}
		}
	}
	return cases
}

func listCases() []testCase {
	itemSets := [][]string{
		{},
		{"a"},
		{"a", "b"},
		{"a", "b", "c"},
		{"a", "b", "c", "d"},
		{"a", "b", "c", "d", "e", "f"},
		{"", "b"},
		{"a", ""},
		{"one", "two", "three"},
		{"x", "y", "z", "w"},
		{"α", "β", "γ"},
		{"1", "2", "3", "4", "5"},
	}
	var cases []testCase
	for _, tag := range locales {
		loc := locale.MustParse(tag)
		for typ := 0; typ < 3; typ++ {
			for w := 0; w < 3; w++ {
				f, err := list.New(loc, list.Type(typ), list.Width(w))
				if err != nil {
					panic(err)
				}
				for _, items := range itemSets {
					f, items := f, items
					enc := base64.StdEncoding.EncodeToString([]byte(strings.Join(items, "\x01")))
					cases = append(cases, testCase{
						section: "lists",
						oracle:  fmt.Sprintf("L\t%s\t%d\t%d\t%s", tag, typ, w, enc),
						want:    func() string { return f.Format(items) },
						desc:    fmt.Sprintf("%s t%d w%d %q", tag, typ, w, items),
					})
				}
			}
		}
	}
	return cases
}

func durationCases() []testCase {
	durations := []time.Duration{
		0, time.Second, 61 * time.Second, 90 * time.Minute,
		2*time.Hour + 30*time.Minute + 15*time.Second,
		25 * time.Hour, 100 * time.Hour, 24 * time.Hour,
		1500 * time.Millisecond, 500 * time.Millisecond,
		1500 * time.Microsecond, 42 * time.Nanosecond,
		-90 * time.Minute, -time.Second, -500 * time.Millisecond,
		3*24*time.Hour + 4*time.Hour + 5*time.Minute + 6*time.Second,
		59 * time.Second, 60 * time.Second, 3599 * time.Second,
		86400 * time.Second, 90061 * time.Second,
		123456789 * time.Nanosecond, 999 * time.Millisecond,
		1001 * time.Millisecond, 7 * time.Minute,
		2*time.Hour + 500*time.Millisecond,
		-25*time.Hour - 2*time.Minute, 45 * time.Second,
		10*time.Minute + 10*time.Second, 1 * time.Hour,
		2 * time.Hour, 1000000 * time.Second,
		3 * time.Second, 123 * time.Millisecond,
		123456 * time.Microsecond, 1000 * time.Nanosecond,
		999999 * time.Nanosecond, 5 * time.Minute,
		-61 * time.Second, 3600 * time.Second,
	}
	fieldsCases := []struct {
		f      duration.Fields
		oracle string
	}{
		{duration.Fields{}, "0,0,0,0,0,0,0"},
		{duration.Fields{Years: 1, Months: 2, Days: 3}, "1,2,0,3,0,0,0"},
		{duration.Fields{Minutes: 90}, "0,0,0,0,0,90,0"},
		{duration.Fields{Seconds: 1.5}, "0,0,0,0,0,0,1.5"},
		{duration.Fields{Days: -1, Hours: -2}, "0,0,0,-1,-2,0,0"},
		{duration.Fields{Weeks: 2}, "0,0,2,0,0,0,0"},
		{duration.Fields{Years: 2, Months: 3, Weeks: 1, Days: 4, Hours: 5, Minutes: 6, Seconds: 7.25}, "2,3,1,4,5,6,7.25"},
		{duration.Fields{Hours: 1, Minutes: 1, Seconds: 1}, "0,0,0,0,1,1,1"},
		{duration.Fields{Seconds: -0.5}, "0,0,0,0,0,0,-0.5"},
		{duration.Fields{Days: 30}, "0,0,0,30,0,0,0"},
		{duration.Fields{Months: 1}, "0,1,0,0,0,0,0"},
		{duration.Fields{Hours: 25, Minutes: 61}, "0,0,0,0,25,61,0"},
		{duration.Fields{Seconds: 0.001}, "0,0,0,0,0,0,0.001"},
		{duration.Fields{Years: -1, Seconds: -1}, "-1,0,0,0,0,0,-1"},
		{duration.Fields{Weeks: 1, Days: 1}, "0,0,1,1,0,0,0"},
	}
	var cases []testCase
	for _, tag := range locales {
		f, err := duration.New(locale.MustParse(tag))
		if err != nil {
			panic(err)
		}
		for style := 0; style < 3; style++ {
			for _, d := range durations {
				f, d, style := f, d, duration.Style(style)
				cases = append(cases, testCase{
					section: "durations",
					oracle:  fmt.Sprintf("D\t%s\t%d\t%d", tag, style, int64(d)),
					want: func() string {
						s, err := f.Format(d, style)
						if err != nil {
							return "ERR:" + err.Error()
						}
						return s
					},
					desc: fmt.Sprintf("%s s%d %v", tag, style, d),
				})
			}
			for _, fc := range fieldsCases {
				f, fc, style := f, fc, duration.Style(style)
				cases = append(cases, testCase{
					section: "durations",
					oracle:  fmt.Sprintf("F\t%s\t%d\t%s", tag, style, fc.oracle),
					want: func() string {
						s, err := f.FormatFields(fc.f, style)
						if err != nil {
							return "ERR:" + err.Error()
						}
						return s
					},
					desc: fmt.Sprintf("%s s%d fields %s", tag, style, fc.oracle),
				})
			}
		}
	}
	return cases
}

func digitalCases() []testCase {
	durations := []time.Duration{
		0, time.Second, 61 * time.Second, 90 * time.Minute,
		2*time.Hour + 30*time.Minute + 15*time.Second,
		25 * time.Hour, 100 * time.Hour, 24 * time.Hour,
		1500 * time.Millisecond, 500 * time.Millisecond,
		-90 * time.Minute, -time.Second, -500 * time.Millisecond,
		3*24*time.Hour + 4*time.Hour + 5*time.Minute + 6*time.Second,
		59 * time.Second, 60 * time.Second, 3599 * time.Second,
		86400 * time.Second, 90061 * time.Second,
		123456789 * time.Nanosecond, 999 * time.Millisecond,
		1001 * time.Millisecond, 7 * time.Minute,
		2*time.Hour + 500*time.Millisecond,
		-25*time.Hour - 2*time.Minute, 45 * time.Second,
		10*time.Minute + 10*time.Second, 1 * time.Hour,
		2 * time.Hour, 1000000 * time.Second,
		3 * time.Second, 123 * time.Millisecond,
		123456 * time.Microsecond, 1000 * time.Nanosecond,
		999999 * time.Nanosecond, 5 * time.Minute,
		-61 * time.Second, 3600 * time.Second,
		120 * time.Second, 600 * time.Second, 6000 * time.Second,
		11*time.Hour + 11*time.Minute + 11*time.Second,
		100*time.Hour + 1*time.Second, 999*time.Hour + 59*time.Minute,
	}
	var cases []testCase
	for _, tag := range locales {
		f, err := duration.New(locale.MustParse(tag))
		if err != nil {
			panic(err)
		}
		patterns := cldrdata.Units[tag].DurationPatterns
		for _, d := range durations {
			f, d := f, d
			cases = append(cases, testCase{
				section: "digital",
				oracle:  fmt.Sprintf("G\t%s\t%s\t%s\t%d", tag, patterns["hms"], patterns["ms"], int64(d)),
				want:    func() string { return f.FormatDigital(d) },
				desc:    fmt.Sprintf("%s %v", tag, d),
			})
		}
	}
	return cases
}
