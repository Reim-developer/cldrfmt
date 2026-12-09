// Command difftest-relativetime runs the ICU
// differential gate for the relativetime package: it
// formats relative time spans with cldrfmt and with
// ICU4J RelativeDateTimeFormatter across every supported
// locale, style, and unit, in the auto, numeric,
// directional, and absolute forms, and compares the
// results byte for byte.
//
// Usage:
//
//	go run ./internal/difftest-relativetime -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is at least 99.5% byte-identical results with
// every divergence classified; the implementation aims
// for full agreement.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

type testCase struct {
	locale  string
	style   relativetime.Style
	form    string // A, N, DN, DL, ABS, WD
	unit    relativetime.Unit
	weekday relativetime.Weekday // WD form only
	arg     string               // quantity literal, or direction name for ABS and WD
}

var unitNames = [...]string{
	"YEAR", "QUARTER", "MONTH", "WEEK",
	"DAY", "HOUR", "MINUTE", "SECOND",
}

var styleNames = [...]string{"LONG", "SHORT", "NARROW"}

var directionNames = [...]string{
	"LAST_2", "LAST", "THIS", "NEXT", "NEXT_2", "PLAIN",
}

var weekdayNames = [...]string{
	"SUNDAY", "MONDAY", "TUESDAY", "WEDNESDAY",
	"THURSDAY", "FRIDAY", "SATURDAY",
}

func generateCases() []testCase {
	core := []string{
		"-1", "0", "1", "2", "3", "5", "11", "21", "100",
		"1000", "1.5", "0.5", "2.25", "1000000",
	}
	extra := []string{
		"-2", "-0.0", "-1.5", "-0.5", "-21", "-1000",
		"0.0001", "0.001", "0.0049", "0.005", "0.01", "0.1",
		"0.4", "0.4999", "0.9", "0.995", "0.9999", "1.0004",
		"1.001", "1.0049", "1.005", "1.0051", "1.1", "1.4999",
		"1.9999", "2.0001", "2.5", "3.5", "11.5", "21.5",
		"100.5", "999.9999", "999.9995", "10000", "100000",
		"1000001", "1234567.891", "0.0625", "0.1875",
		"1.23456", "2.675", "1e15", "1e21",
		"1234567890123456789", "5e-324", "4.9e-324", "1e-7",
		"0.30000000000000004", "NaN", "Infinity", "-Infinity",
		"999999999999999872", "999999999999999999",
		"123456789012345678901234567890", "1000000000000000001",
		"999999999999999999999", "1e18", "1e19", "1e20", "2e21",
		"1.5e21", "5e21", "9e18", "123456789012345678",
		"9007199254740993", "3.5", "10.5", "99.5", "2.9999999999999996",
		"1.7976931348623157e308", "2.2250738585072014e-308",
	}
	quantities := append(append([]string{}, core...), extra...)
	quantities = append(quantities, randomQuantities()...)

	var cases []testCase
	styles := []relativetime.Style{
		relativetime.Long, relativetime.Short, relativetime.Narrow,
	}
	units := []relativetime.Unit{
		relativetime.Year, relativetime.Quarter, relativetime.Month,
		relativetime.Week, relativetime.Day, relativetime.Hour,
		relativetime.Minute, relativetime.Second,
	}
	for _, loc := range locale.Supported() {
		for _, style := range styles {
			for _, unit := range units {
				for _, q := range quantities {
					for _, form := range []string{"A", "N", "DN", "DL"} {
						cases = append(cases, testCase{locale: loc, style: style, form: form, unit: unit, arg: q})
					}
				}
				// Absolute forms: ICU AbsoluteUnit has no
				// SECOND (it exposes NOW instead), so the
				// absolute gate covers the other seven
				// units; Second absolute forms are covered
				// by unit tests.
				if unit == relativetime.Second {
					continue
				}
				for _, dir := range directionNames {
					cases = append(cases, testCase{locale: loc, style: style, form: "ABS", unit: unit, arg: dir})
				}
			}
			// Weekday absolute forms: ICU AbsoluteUnit
			// SUNDAY through SATURDAY.
			for wd := relativetime.Sunday; wd <= relativetime.Saturday; wd++ {
				for _, dir := range directionNames {
					cases = append(cases, testCase{locale: loc, style: style, form: "WD", weekday: wd, arg: dir})
				}
			}
		}
	}
	return cases
}

// randomQuantities returns deterministic pseudo-random
// decimal literals exercising quantity rounding,
// grouping, and plural selection beyond the fixed lists.
func randomQuantities() []string {
	rng := rand.New(rand.NewSource(20261209))
	var out []string
	for i := 0; i < 300; i++ {
		intLen := 1 + rng.Intn(12)
		fracLen := rng.Intn(9)
		var b strings.Builder
		if rng.Intn(3) == 0 {
			b.WriteByte('-')
		}
		for j := 0; j < intLen; j++ {
			b.WriteByte(byte('0' + rng.Intn(10)))
		}
		if fracLen > 0 {
			b.WriteByte('.')
			for j := 0; j < fracLen; j++ {
				b.WriteByte(byte('0' + rng.Intn(10)))
			}
		}
		out = append(out, b.String())
	}
	// Huge integers stress the DecimalQuantity operand
	// derivation (n as float64, i modulo 10^18).
	for i := 0; i < 100; i++ {
		intLen := 16 + rng.Intn(12)
		var b strings.Builder
		if rng.Intn(3) == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(byte('1' + rng.Intn(9)))
		for j := 1; j < intLen; j++ {
			b.WriteByte(byte('0' + rng.Intn(10)))
		}
		out = append(out, b.String())
	}
	// Near-integer quantities stress the auto absolute
	// rounding boundary.
	for i := 0; i < 100; i++ {
		base := rng.Intn(3)
		delta := rng.Intn(2000)
		out = append(out, fmt.Sprintf("%d.%04d", base, delta))
		out = append(out, fmt.Sprintf("-%d.%04d", base, delta))
	}
	return out
}

func runGo(c testCase) (string, error) {
	loc := locale.MustParse(c.locale)
	f, err := relativetime.New(loc, c.style)
	if err != nil {
		return "", err
	}
	if c.form == "WD" {
		dir := directionByName(c.arg)
		s, ok, err := f.FormatWeekday(dir, c.weekday)
		if err != nil {
			return "", err
		}
		if !ok {
			return "NULL", nil
		}
		return s, nil
	}
	if c.form == "ABS" {
		dir := directionByName(c.arg)
		s, ok, err := f.FormatAbsolute(dir, c.unit)
		if err != nil {
			return "", err
		}
		if !ok {
			return "NULL", nil
		}
		return s, nil
	}
	q, err := strconv.ParseFloat(c.arg, 64)
	if err != nil {
		return "", err
	}
	switch c.form {
	case "A":
		return f.Format(q, c.unit)
	case "N":
		return f.FormatNumeric(q, c.unit)
	case "DN":
		return f.FormatDirectional(q, relativetime.Next, c.unit)
	case "DL":
		return f.FormatDirectional(q, relativetime.Last, c.unit)
	}
	return "", fmt.Errorf("bad form %q", c.form)
}

func directionByName(name string) relativetime.Direction {
	switch name {
	case "LAST_2":
		return relativetime.Last2
	case "LAST":
		return relativetime.Last
	case "THIS":
		return relativetime.This
	case "NEXT":
		return relativetime.Next
	case "NEXT_2":
		return relativetime.Next2
	}
	return relativetime.Plain
}

// skeleton strips digits and number separators so that
// a quantity-format divergence (same pattern, different
// quantity rendering) separates from a pattern or
// plural-category divergence.
func skeleton(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '.', ',', ' ', '\u00a0', '\u202f', '\u2009',
			'\u066b', '\u066c', '-', '\u2212', '\u061c':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func classify(c testCase, goOut, icuOut string) string {
	switch {
	case strings.HasPrefix(goOut, "GO-ERROR"):
		return "go-error"
	case strings.HasPrefix(icuOut, "THROWS:"):
		return "icu-throws"
	case isRelative2Gap(c, goOut):
		// The generated CLDR tables carry relative types
		// -1, 0, and 1 only; ICU also substitutes the
		// day forms for -2 and 2. These divergences are
		// a generated-data gap, not an implementation
		// divergence: the substitution logic is in place
		// and the cases pass once the generator emits
		// relative types -2 and 2.
		return "relative-2-data-gap"
	case c.form == "ABS" || c.form == "WD":
		if goOut == "NULL" || icuOut == "NULL" {
			return "absolute-existence"
		}
		// CLDR 49 changed the case of some narrow
		// weekday names (pl-PL narrow "p" for ICU's
		// CLDR 48 "P"); a case-only difference is
		// oracle skew, not an implementation
		// divergence.
		if c.form == "WD" && strings.EqualFold(goOut, icuOut) {
			return "weekday-case-skew"
		}
		return "absolute-form"
	case skeleton(goOut) == skeleton(icuOut):
		return "quantity-format"
	default:
		return "pattern-or-plural"
	}
}

// isRelative2Gap reports whether the case exercises a
// CLDR relative type -2 or 2 form that the generated
// data does not carry: an absolute LAST_2/NEXT_2 case
// the Go side reports absent, or an auto case whose
// quantity rounds to magnitude 2 at two decimal places
// for the day unit.
func isRelative2Gap(c testCase, goOut string) bool {
	if c.form == "ABS" {
		return (c.arg == "LAST_2" || c.arg == "NEXT_2") && goOut == "NULL"
	}
	if c.form != "A" || c.unit != relativetime.Day {
		return false
	}
	q, err := strconv.ParseFloat(c.arg, 64)
	if err != nil {
		return false
	}
	return math.Floor(math.Abs(q)*100+0.5) == 200
}

func codepoints(s string) string {
	var parts []string
	for _, r := range s {
		parts = append(parts, fmt.Sprintf("%04X", r))
	}
	return strings.Join(parts, " ")
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-relativetime: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-relativetime")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-relativetime/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		unit := unitNames[c.unit]
		form := c.form
		if form == "WD" {
			unit = weekdayNames[c.weekday]
			form = "ABS"
		}
		fmt.Fprintf(&in, "%s\t%s\t%s\t%s\t%s\n",
			c.locale, styleNames[c.style], form, unit, c.arg)
	}
	cmd := exec.Command(*javaBin, "-cp", tmp+string(os.PathListSeparator)+*jar, "Oracle")
	cmd.Stdin = &in
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		fatal(fmt.Errorf("oracle: %v\n%s", err, stderr.String()))
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	if len(lines) != len(cases) {
		fatal(fmt.Errorf("oracle returned %d lines for %d cases", len(lines), len(cases)))
	}

	var identical, goErr int
	type divergence struct {
		c      testCase
		goOut  string
		icuOut string
		class  string
	}
	var divs []divergence
	for i, c := range cases {
		goOut, err := runGo(c)
		if err != nil {
			goErr++
			goOut = "GO-ERROR: " + err.Error()
		}
		if goOut == lines[i] {
			identical++
			continue
		}
		divs = append(divs, divergence{c, goOut, lines[i], classify(c, goOut, lines[i])})
	}

	type sig struct{ locale, style, form, unit, class string }
	groups := map[sig][]divergence{}
	classCounts := map[string]int{}
	for _, d := range divs {
		classCounts[d.class]++
		unit := unitNames[d.c.unit]
		if d.c.form == "WD" {
			unit = weekdayNames[d.c.weekday]
		}
		s := sig{d.c.locale, styleNames[d.c.style], d.c.form, unit, d.class}
		groups[s] = append(groups[s], d)
	}
	sigs := make([]sig, 0, len(groups))
	for s := range groups {
		sigs = append(sigs, s)
	}
	sort.Slice(sigs, func(i, j int) bool {
		if len(groups[sigs[i]]) != len(groups[sigs[j]]) {
			return len(groups[sigs[i]]) > len(groups[sigs[j]])
		}
		return fmt.Sprint(sigs[i]) < fmt.Sprint(sigs[j])
	})

	var report strings.Builder
	for _, s := range sigs {
		g := groups[s]
		fmt.Fprintf(&report, "\n== %s %s %s %s [%s]: %d divergences\n",
			s.locale, s.style, s.form, s.unit, s.class, len(g))
		for _, d := range g[:min(5, len(g))] {
			fmt.Fprintf(&report, "  arg=%s go=%q icu=%q\n", d.c.arg, d.goOut, d.icuOut)
			fmt.Fprintf(&report, "    go-cp:  %s\n    icu-cp: %s\n",
				codepoints(d.goOut), codepoints(d.icuOut))
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pct := 100.0 * float64(identical) / float64(max(len(cases), 1))
	fmt.Printf("\ncases=%d identical=%d (%.4f%%) go-errors=%d divergences=%d classes=%v\n",
		len(cases), identical, pct, goErr, len(divs), classCounts)
	if pct >= 99.5 && goErr == 0 {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-relativetime:", err)
	os.Exit(2)
}
