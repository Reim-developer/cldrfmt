// Command difftest-number runs the ICU differential
// gate for the number package: it formats generated
// cases with cldrfmt and with ICU4J DecimalFormat /
// NumberFormatter, and compares the outputs byte for
// byte.
//
// Usage:
//
//	go run ./internal/difftest-number -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is at least 20,000 cases, at least 99.5%
// byte-identical, with every divergence classified.
// Known divergence classes (data gaps and oracle
// limitations) are reported separately; unclassified
// divergences fail the gate.
package main

import (
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

type testCase struct {
	locale    string
	kind      string // PAT, COMPACT_SHORT, COMPACT_LONG, COMPACT_CUR_SHORT, COMPACT_CUR_LONG, NARROW
	pattern   string
	currency  string
	valueKind byte // F, D, L
	value     string
	rounding  string
}

func generateCases() []testCase {
	var cases []testCase
	seen := map[string]bool{}
	add := func(c testCase) {
		key := fmt.Sprintf("%s|%s|%s|%s|%c|%s|%s", c.locale, c.kind, c.pattern, c.currency, c.valueKind, c.value, c.rounding)
		if seen[key] {
			return
		}
		seen[key] = true
		cases = append(cases, c)
	}
	pat := func(loc, pattern, currency string, values []string, kind byte) {
		for _, v := range values {
			add(testCase{loc, "PAT", pattern, currency, kind, v, ""})
		}
	}

	baseF := []string{"0", "-0.0", "1", "-1", "1.5", "2.5", "3.5", "0.125", "2.675", "1.005",
		"0.30000000000000004", "1234.5678", "-1234.5", "999.9", "1000", "9999", "999499",
		"999500", "999950", "1e6", "1e9", "1e12", "1e15", "1e18", "1e21", "5e-324", "1e-7",
		"0.0001", "123456789.123456789", "999999999999999", "NaN", "Infinity", "-Infinity",
		"0.5", "0.05", "12", "10000", "12345678.9", "0.001", "2.665"}
	baseD := []string{"0", "-0.00", "1.50", "123456789012345678901234567890.5", "0.0000001",
		"9999999999999999999999", "2.675", "-0.0001", "1e30", "5e-30", "0.125", "999.995",
		"1234.567", "-987654321.123456789", "1", "2", "5", "0.5", "1000000", "999950"}
	customPatterns := []string{"#,##0.00", "#.00", "#.##", "#", "000,000", "#,##,##0.00",
		"#,##0;(#,##0)", "+#,##0;-#,##0", "0.00%", "0.0‰", "*x#,##0", "'a'*x#,##0.00",
		"#,##0*x", "0.05", "#,##5", "¤#,##0.00", "¤¤#,##0.00", "¤¤¤#,##0.00",
		"¤#,##0.00;(¤#,##0.00)", "0.00E0", "##0.###E0", "#E0", "000E0", ".00E0", "5E0",
		"#,##0.###;(#,##0.###)", "0.000", "#,##0.0#",
		"@@@", "@@@#", "@@", "@", "#@@@", "@@@.##", "@@@.000", "@@@.0#", "#,@@@",
		"@@#", "@#", "##@@", "@@@E0", "@@@E00", "@@@E+0", "@@@%", "@@@;(@@@)",
		".##", ".00", "#,##0.00¤", "¤¤¤¤#,##0.00", "¤¤¤¤¤#,##0.00", "¤¤¤¤¤¤#,##0.00"}
	customValues := []string{"0", "1", "12.345", "-12.5", "1234.567", "999999", "0.5", "2.675", "9999", "0.001"}
	compactValues := []string{"0", "-0.0", "1", "999", "999.9", "1000", "1049", "1050", "1234",
		"2100", "2450", "9999", "99999", "999499", "999500", "999950", "998500", "1e6", "2e6",
		"1e9", "1e12", "1e15", "1e18", "-1234", "-999500", "0.001", "0.5", "1234567",
		"999999", "999999.9", "5e-324", "NaN", "Infinity", "1234.567", "1000000"}
	currencies := []string{"", "USD", "EUR", "JPY", "BHD", "CHF", "INR", "ZZZ", "XXX", "CLF"}
	currencyValues := []string{"0", "1", "1.5", "12.345", "-1234.5", "999.995", "1e6", "NaN", "Infinity", "1e12", "0.004", "2.675"}

	for _, loc := range locale.Supported() {
		data := cldrdata.Numbers[loc]
		pat(loc, data.DecimalPattern, "", baseF, 'F')
		pat(loc, data.DecimalPattern, "", baseD, 'D')
		pat(loc, data.PercentPattern, "", baseF[:20], 'F')
		pat(loc, data.ScientificPattern, "", []string{"0", "1", "12345", "999999", "9.999", "5e-324", "1e21", "0.001", "-12345", "Infinity"}, 'F')
		for _, cur := range currencies {
			pat(loc, data.CurrencyPattern, cur, currencyValues, 'F')
		}
		for _, cur := range []string{"", "USD", "JPY"} {
			pat(loc, data.AccountingPattern, cur, []string{"1", "-1", "1234.5", "-1234.5"}, 'F')
		}
		for _, p := range customPatterns {
			pat(loc, p, "", customValues, 'F')
		}
		for _, p := range []string{"¤#,##0", "¤¤¤#,##0.00"} {
			for _, cur := range []string{"USD", "JPY", "BHD"} {
				pat(loc, p, cur, []string{"1", "2", "5", "1234.5"}, 'F')
			}
		}
		for _, p := range []string{"0.0E0", "#0E0", "0.00E+00"} {
			pat(loc, p, "", customValues[:8], 'F')
		}
		for _, mode := range []string{"HALF_UP", "HALF_DOWN", "UP", "DOWN", "CEILING", "FLOOR"} {
			for _, p := range []string{"#.00", "#"} {
				for _, v := range []string{"0.125", "2.5", "-2.5", "1.005"} {
					add(testCase{loc, "PAT", p, "", 'F', v, mode})
				}
			}
		}
		// Deterministic generated values.
		state := uint64(88172645463325252)
		next := func() uint64 {
			state ^= state << 13
			state ^= state >> 7
			state ^= state << 17
			return state
		}
		for i := 0; i < 160; i++ {
			v := float64(int64(next()%2000000000)-1000000000) / float64(1+next()%997)
			add(testCase{loc, "PAT", data.DecimalPattern, "", 'F', strconv.FormatFloat(v, 'g', -1, 64), ""})
		}
		for i := 0; i < 60; i++ {
			v := fmt.Sprintf("%d.%06d", next()%100000000, next()%1000000)
			add(testCase{loc, "PAT", data.DecimalPattern, "", 'D', v, ""})
		}
		for _, kind := range []string{"COMPACT_SHORT", "COMPACT_LONG"} {
			for _, v := range compactValues {
				add(testCase{loc, kind, "", "", 'F', v, ""})
			}
			for e := 3; e <= 15; e++ {
				for _, m := range []string{"1", "1.5", "9.995"} {
					add(testCase{loc, kind, "", "", 'D', m + "e" + strconv.Itoa(e), ""})
				}
			}
			for _, v := range []string{"1234.567", "999950", "0.000123456", "1000000"} {
				add(testCase{loc, kind, "", "", 'D', v, ""})
			}
		}
		for _, cur := range []string{"", "USD", "EUR", "JPY"} {
			for _, v := range []string{"0", "5", "1234", "-1234", "999500", "1e6", "999999"} {
				add(testCase{loc, "COMPACT_CUR_SHORT", "", cur, 'F', v, ""})
			}
		}
		for _, cur := range []string{"", "USD"} {
			for _, v := range []string{"1234", "1e6"} {
				add(testCase{loc, "COMPACT_CUR_LONG", "", cur, 'F', v, ""})
			}
		}
		for _, cur := range []string{"USD", "EUR", "JPY", "BHD", "CHF"} {
			for _, v := range []string{"1", "1234.5"} {
				add(testCase{loc, "NARROW", "", cur, 'F', v, ""})
			}
		}
	}
	return cases
}

func roundingMode(name string) number.RoundingMode {
	switch name {
	case "HALF_UP":
		return number.HalfUp
	case "HALF_DOWN":
		return number.HalfDown
	case "UP":
		return number.Up
	case "DOWN":
		return number.Down
	case "CEILING":
		return number.Ceiling
	case "FLOOR":
		return number.Floor
	default:
		return number.HalfEven
	}
}

func formatGo(c testCase) (string, error) {
	loc := locale.MustParse(c.locale)
	var f *number.Formatter
	var err error
	switch c.kind {
	case "PAT":
		var opts []number.Option
		if c.currency != "" {
			opts = append(opts, number.WithCurrency(c.currency))
		}
		if c.rounding != "" {
			opts = append(opts, number.WithRoundingMode(roundingMode(c.rounding)))
		}
		f, err = number.Compile(loc, c.pattern, opts...)
	case "COMPACT_SHORT":
		f, err = number.NewCompact(loc, number.CompactShort)
	case "COMPACT_LONG":
		f, err = number.NewCompact(loc, number.CompactLong)
	case "COMPACT_CUR_SHORT":
		f, err = number.NewCompactCurrency(loc, number.CompactShort, c.currency)
	case "COMPACT_CUR_LONG":
		f, err = number.NewCompactCurrency(loc, number.CompactLong, c.currency)
	case "NARROW":
		// The narrow currency symbol is the ¤ count 5
		// form; count 4 renders U+FFFD in ICU.
		pattern := strings.Replace(cldrdata.Numbers[c.locale].CurrencyPattern, "¤", "¤¤¤¤¤", 1)
		f, err = number.Compile(loc, pattern, number.WithCurrency(c.currency))
	default:
		return "", fmt.Errorf("unknown kind %s", c.kind)
	}
	if err != nil {
		return "", err
	}
	switch c.valueKind {
	case 'F':
		v, err := strconv.ParseFloat(c.value, 64)
		if err != nil {
			return "", err
		}
		return f.Format(v), nil
	case 'D':
		return f.FormatDecimal(c.value)
	default:
		v, err := strconv.ParseInt(c.value, 10, 64)
		if err != nil {
			return "", err
		}
		return f.FormatInt(v), nil
	}
}

// classify assigns a divergence to a known class, or
// "" when unclassified (an implementation bug until
// proven otherwise).
func classify(c testCase, goOut, icuOut string) string {
	if strings.HasPrefix(icuOut, "!") {
		return "oracle-error"
	}
	// fr-FR compact long 1000: CLDR carries an exact
	// count-1 pattern "mille" that the generated data
	// dropped (generator gap, reported to the parent).
	if c.locale == "fr-FR" && c.kind == "COMPACT_LONG" && icuOut == "mille" {
		return "fr-count1-data-gap"
	}
	return ""
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-number: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-number")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-number/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		fmt.Fprintf(&in, "%s\t%s\t%s\t%s\t%c\t%s\t%s\t%d\n",
			c.locale, c.kind, base64.StdEncoding.EncodeToString([]byte(c.pattern)),
			c.currency, c.valueKind, c.value, c.rounding,
			cldrdata.Numbers[c.locale].MinGroupingDigits)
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
		c     testCase
		goOut string
		icu   string
		class string
	}
	var divs []divergence
	for i, c := range cases {
		icu := lines[i]
		if !strings.HasPrefix(icu, "!") {
			raw, err := base64.StdEncoding.DecodeString(icu)
			if err != nil {
				fatal(fmt.Errorf("oracle line %d: %v", i, err))
			}
			icu = string(raw)
		}
		goOut, err := formatGo(c)
		if err != nil {
			goErr++
			divs = append(divs, divergence{c, "GO-ERROR: " + err.Error(), icu, classify(c, "", icu)})
			continue
		}
		if goOut == icu {
			identical++
			continue
		}
		divs = append(divs, divergence{c, goOut, icu, classify(c, goOut, icu)})
	}

	type sig struct{ locale, kind, pattern, currency, class string }
	groups := map[sig][]divergence{}
	classCounts := map[string]int{}
	unclassified := 0
	for _, d := range divs {
		class := d.class
		if class == "" {
			class = "unclassified"
			unclassified++
		}
		classCounts[class]++
		s := sig{d.c.locale, d.c.kind, d.c.pattern, d.c.currency, class}
		groups[s] = append(groups[s], d)
	}
	sigs := make([]sig, 0, len(groups))
	for s := range groups {
		sigs = append(sigs, s)
	}
	sort.Slice(sigs, func(i, j int) bool { return len(groups[sigs[i]]) > len(groups[sigs[j]]) })

	var report strings.Builder
	for _, s := range sigs {
		g := groups[s]
		fmt.Fprintf(&report, "\n== %s %s pattern=%q currency=%q class=%s: %d divergences\n", s.locale, s.kind, s.pattern, s.currency, s.class, len(g))
		for _, d := range g[:min(6, len(g))] {
			fmt.Fprintf(&report, "  %c %s rounding=%s go=%q icu=%q\n", d.c.valueKind, d.c.value, d.c.rounding, d.goOut, d.icu)
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pct := 100.0 * float64(identical) / float64(max(len(cases), 1))
	fmt.Printf("\ncases=%d identical=%d (%.4f%%) go-errors=%d divergences=%d unclassified=%d\n",
		len(cases), identical, pct, goErr, len(divs), unclassified)
	classes := make([]string, 0, len(classCounts))
	for class := range classCounts {
		classes = append(classes, class)
	}
	sort.Strings(classes)
	for _, class := range classes {
		fmt.Printf("class %s: %d\n", class, classCounts[class])
	}
	if len(cases) >= 20000 && pct >= 99.5 && unclassified == 0 && goErr == 0 {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-number:", err)
	os.Exit(2)
}
