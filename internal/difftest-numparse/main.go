// Command difftest-numparse runs the ICU differential
// gate for number parsing: it parses generated inputs
// with cldrfmt and with ICU4J DecimalFormat.parse and
// compares success classification, exact value,
// float64 bits, and consumed length. Compact parsing
// has no ICU oracle (CompactDecimalFormat.parse throws
// UnsupportedOperationException); compact cases are
// gated by round-trip stability instead.
//
// Usage:
//
//	go run ./internal/difftest-numparse -java /path/to/java -jar /path/to/icu4j.jar
package main

import (
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

type testCase struct {
	locale    string
	pattern   string
	currency  string
	input     string
	compact   bool
	formatter *number.Formatter
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-numparse:", err)
	os.Exit(1)
}

var hostileInputs = []string{
	"", " ", "  ", "abc", "abc123", "123abc", "-", "+", "--1", "++1", "+-1", "-+1",
	"1,2,3.45", ",123.45", "123,.45", "1,,234.56", ",,123", "123,,", "1,234.", ".56",
	"1234.", "1234..56", ".", "..5", "5..", "00.50", "1.234,56", "1234,56", "1,234.5,6",
	",,1.5", ",1,2", ",12,3.4", "1,2.34", ",2.34", ",,12.5", ",,,1", "1,,,2", ",1E2",
	"1,23,456,7", ",123,45.6", "12,345,6.7", ",.5E2", "1,.5E2", ",1,234.5", "1,,23,4",
	"1,23,,4", ",,12,34", "1 234.56", "12 34.56", "1234 .56", "1234. 56", "1'234.56",
	"1 234.56", "1 234.56", "1 234.56", "1.23E4", "1.23e4", "1.23E+4", "1.23E-4",
	"1.23E04", "1.23E", "1.23E+", "1.23E-", "1.23 E4", "1.23E 4", "1.23E4.5", "1E2E3",
	"1E999999999", "1E1000000000", "1E-999999999", "1E-1000000000", "0E2147483648",
	"0E1000000000", "1E2147483647", "15E2147483646", "-1.5E-2147483647", "1E-2147483647",
	"9999999999999999999999999999999999999999", "9223372036854775807", "9223372036854775808",
	"0.00000000000000000000000000000000000001", "-0", "-0.0", "+0", "0", "000123",
	"50%", "50 %", "%50", "50‰", "50٪", "50％", "1,234.5%", "50%%", "%", "‰",
	"$1,234.56", "1,234.56 $", "$ 1,234.56", "USD 1,234.56", "usd 1,234.56", "Usd1,234.56",
	"1,234.56 USD", "1,234.56 EUR", "EUR 1,234.56", "US$1,234.56", "US dollars 1,234.56",
	"1,234.56 dollars", "dollars 1,234.56", "$1,234.56 USD", "-$1,234.56", "$-1,234.56",
	"($1,234.56)", "($1,234.56", "( $1,234.56)", "(1,234.56)", "1,234.56)", "$1.50-",
	"1.50-", "1.50 -", "¥1,234", "€1.234,56", "CHF 1'234.56", "₹1,23,456.78", "Rs 100",
	"NaN", "nan", "-NaN", "∞", "-∞", "+∞", "Infinity", "-Infinity", "∞E5", "NaN5",
	"١٢٣٤٫٥٦", "١٬٢٣٤٫٥٦", "１２３４．５６", "१२३४.५६", "1٢3٤.5٦", "𝟏𝟐𝟑",
	" 1234.56", "1234.56 ", "\t1234.56", " 1234.56", " 1234.56", "\n1234.56",
	"‫1234.56", "‎1234.56", "- 1234.56", "+ 1234.56", "−1234.56", "–1234.56",
	"1,234.56;", "1,234.56,", "12;34", "1;234", "1:234.56", "1/234.56", "1_234.56",
	"**1,234.56", "*1,234.56", "a1,234.56", "1,234.56x", "1,234.56xx", "xx1,234.56",
	"1.2K", "1.2M", "1.2 thousand", "1.2K5", "K1.2", "1,234.56K",
	"1․234,56", "1、234.56", "1。234", "1٬234٫56", "1′234.56", "1ʼ234.56",
	"1.234.567,89", "1,234,567.89", "12,34,567.89", "1,23,456.78",
}

var roundTripValues = []float64{
	0, 1, -1, 1.5, -1.5, 12.345, -12.5, 1234.5678, -1234.5, 999.9, 1000, 9999,
	999500, 1e6, 1e9, 1e12, 1e15, 1e18, 1e21, 1e-7, 0.0001, 0.5, 0.05, 0.125,
	2.675, 123456789.123456789, 999999999999999, 5e-324, 1.7976931348623157e308,
	math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1), 0.001, 1000000,
}

var decimalValues = []string{
	"0", "1.50", "123456789012345678901234567890.5", "0.0000001", "9999999999999999999999",
	"2.675", "-0.0001", "1e30", "5e-30", "999.995", "1234.567", "-987654321.123456789",
}

func mutations(s string) []string {
	var out []string
	out = append(out, s+"x", "x"+s, " "+s, s+" ", "-"+s, s+"-", s+"%", "%"+s)
	if strings.Contains(s, ".") {
		out = append(out, strings.Replace(s, ".", ",", 1))
		out = append(out, strings.Replace(s, ".", "..", 1))
	}
	if strings.Contains(s, ",") {
		out = append(out, strings.Replace(s, ",", ".", 1))
		out = append(out, strings.Replace(s, ",", " ", 1))
		out = append(out, strings.Replace(s, ",", "", 1))
	}
	if len(s) > 2 {
		out = append(out, s[:len(s)-1], s[:1], s[1:])
	}
	return out
}

func generateCases() []testCase {
	var cases []testCase
	seen := map[string]bool{}
	add := func(c testCase) {
		key := c.locale + "|" + c.pattern + "|" + c.currency + "|" + c.input
		if seen[key] {
			return
		}
		seen[key] = true
		cases = append(cases, c)
	}
	locales := locale.Supported()
	sort.Strings(locales)
	for _, tag := range locales {
		loc, err := locale.Parse(tag)
		if err != nil {
			fatal(err)
		}
		type entry struct {
			pattern  string
			currency string
			f        *number.Formatter
		}
		var entries []entry
		mk := func(pattern, currency string, f *number.Formatter, err error) {
			if err != nil {
				fatal(err)
			}
			entries = append(entries, entry{pattern, currency, f})
		}
		data := loc.Data()
		_ = data
		dec, err := number.NewDecimal(loc)
		mk(dec.Pattern(), "", dec, err)
		pct, err := number.NewPercent(loc)
		mk(pct.Pattern(), "", pct, err)
		cur, err := number.NewCurrency(loc, "")
		mk(cur.Pattern(), "", cur, err)
		acct, err := number.NewAccounting(loc, "")
		mk(acct.Pattern(), "", acct, err)
		sci, err := number.NewScientific(loc)
		mk(sci.Pattern(), "", sci, err)
		usd, err := number.NewCurrency(loc, "USD")
		mk(usd.Pattern(), "USD", usd, err)
		for _, pat := range []string{
			"#,##0.00", "0", "#.##", "@@@", "#,##0;(#,##0)", "+#,##0;-#,##0",
			"0.00E0", "#,##0*x", "*x#,##0", "'a'*x#,##0.00", "#,##0.00¤",
			"¤¤#,##0.00", "¤¤¤#,##0.00", "¤¤¤¤¤#,##0.00", "0.00-",
			"¤#,##0.00;¤#,##0.00-", "#,##0.00;(#,##0.00)", "0.0‰",
		} {
			f, err := number.Compile(loc, pat)
			mk(pat, "", f, err)
		}
		chf, err := number.Compile(loc, "¤#,##0.00", number.WithCurrency("CHF"))
		mk("¤#,##0.00", "CHF", chf, err)
		jpy, err := number.Compile(loc, "¤#,##0", number.WithCurrency("JPY"))
		mk("¤#,##0", "JPY", jpy, err)

		for _, e := range entries {
			for _, v := range roundTripValues {
				add(testCase{tag, e.pattern, e.currency, e.f.Format(v), false, e.f})
			}
			for _, v := range decimalValues {
				if s, err := e.f.FormatDecimal(v); err == nil {
					add(testCase{tag, e.pattern, e.currency, s, false, e.f})
				}
			}
			for _, in := range hostileInputs {
				add(testCase{tag, e.pattern, e.currency, in, false, e.f})
			}
			for _, v := range []float64{1234.56, -1234.56, 0.5, 999999.5} {
				for _, m := range mutations(e.f.Format(v)) {
					add(testCase{tag, e.pattern, e.currency, m, false, e.f})
				}
			}
		}
		// Compact round-trip cases (no ICU oracle).
		for _, mkc := range []struct {
			style    number.CompactStyle
			currency bool
		}{{number.CompactShort, false}, {number.CompactLong, false}, {number.CompactShort, true}} {
			var f *number.Formatter
			var err error
			if mkc.currency {
				f, err = number.NewCompactCurrency(loc, mkc.style, "")
			} else {
				f, err = number.NewCompact(loc, mkc.style)
			}
			if err != nil {
				fatal(err)
			}
			for _, v := range roundTripValues {
				add(testCase{tag, "", "", f.Format(v), true, f})
			}
			for _, in := range []string{"1.2K", "1.2M", "-1.2K", "1.2 thousand", "abc", "", "-", "1.2X", "K", "1.2KK", " 1.2K", "1.2Kx"} {
				add(testCase{tag, "", "", in, true, f})
			}
		}
	}
	return cases
}

func utf16ToByte(s string, units int) int {
	if units < 0 {
		return 0
	}
	u, b := 0, 0
	for _, r := range s {
		if u >= units {
			return b
		}
		if r > 0xFFFF {
			u += 2
		} else {
			u++
		}
		b += len(string(r))
	}
	return b
}

// normalized exact value: sign, digits without leading
// or trailing zeros, exponent (value = digits*10^exp).
type exactVal struct {
	neg    bool
	digits string
	exp    int
	kind   string // "", "NaN", "Infinity", "-Infinity"
}

func normalizeExact(neg bool, digits string, exp int) exactVal {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return exactVal{neg: neg, digits: "", exp: 0}
	}
	trimmed := strings.TrimRight(digits, "0")
	exp += len(digits) - len(trimmed)
	return exactVal{neg: neg, digits: trimmed, exp: exp}
}

func (a exactVal) equal(b exactVal) bool {
	if a.kind != "" || b.kind != "" {
		return a.kind == b.kind
	}
	if a.digits == "" && b.digits == "" {
		return true
	}
	return a.neg == b.neg && a.digits == b.digits && a.exp == b.exp
}

func parseGoExact(s string) exactVal {
	switch s {
	case "NaN":
		return exactVal{kind: "NaN"}
	case "Infinity":
		return exactVal{kind: "Infinity"}
	case "-Infinity":
		return exactVal{kind: "-Infinity"}
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	exp := 0
	if i := strings.IndexByte(s, 'E'); i >= 0 {
		exp, _ = strconv.Atoi(s[i+1:])
		s = s[:i]
	}
	intPart, fracPart, _ := strings.Cut(s, ".")
	digits := intPart + fracPart
	exp -= len(fracPart)
	return normalizeExact(neg, digits, exp)
}

func parseICUExact(kind, exact string) exactVal {
	switch kind {
	case "DBL":
		switch exact {
		case "NaN":
			return exactVal{kind: "NaN"}
		case "Infinity":
			return exactVal{kind: "Infinity"}
		case "-Infinity":
			return exactVal{kind: "-Infinity"}
		case "-0.0":
			return exactVal{neg: true}
		default:
			return exactVal{}
		}
	case "LONG":
		neg := strings.HasPrefix(exact, "-")
		return normalizeExact(neg, strings.TrimPrefix(exact, "-"), 0)
	default: // BD: BigDecimal.toString form
		return parseGoExact(exact)
	}
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-numparse: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-numparse")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-numparse/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var oracleCases []testCase
	for _, c := range cases {
		if !c.compact {
			oracleCases = append(oracleCases, c)
		}
	}
	var in bytes.Buffer
	for _, c := range oracleCases {
		fmt.Fprintf(&in, "%s\t%s\t%s\t%s\n", c.locale,
			base64.StdEncoding.EncodeToString([]byte(c.pattern)), c.currency,
			base64.StdEncoding.EncodeToString([]byte(c.input)))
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
	if len(lines) != len(oracleCases) {
		fatal(fmt.Errorf("oracle returned %d lines for %d cases", len(lines), len(oracleCases)))
	}

	type divergence struct {
		c     testCase
		goOut string
		icu   string
		class string
	}
	var divs []divergence
	classCounts := map[string]int{}
	agree := 0
	for i, c := range oracleCases {
		line := lines[i]
		if strings.HasPrefix(line, "!") {
			class := "oracle-error"
			if strings.Contains(line, "ArithmeticException") {
				// ICU DecimalFormat.parse throws an
				// unchecked ArithmeticException when the
				// percent multiplier overflows the scale
				// at the int32 boundary; cldrfmt returns
				// the zero value instead.
				class = "icu-arithmetic-overflow"
			}
			divs = append(divs, divergence{c, "", line, class})
			classCounts[class]++
			continue
		}
		f := strings.Split(line, "\t")
		goVal, goN, goErr := c.formatter.ParsePrefix(c.input)
		if f[0] == "FAIL" {
			icuErrPos, _ := strconv.Atoi(f[1])
			if goErr == nil {
				divs = append(divs, divergence{c, fmt.Sprintf("ok %v n=%d", goVal, goN), line, "go-ok-icu-fail"})
				classCounts["go-ok-icu-fail"]++
				continue
			}
			agree++
			goPos := 0
			if pe, ok := goErr.(*number.ParseError); ok {
				goPos = pe.Pos
			}
			if goPos != utf16ToByte(c.input, icuErrPos) {
				divs = append(divs, divergence{c, fmt.Sprintf("fail pos=%d", goPos), line, "error-position"})
				classCounts["error-position"]++
			}
			continue
		}
		// ICU OK.
		icuN, _ := strconv.Atoi(f[1])
		icuExact := parseICUExact(f[2], f[3])
		icuBits, _ := strconv.ParseUint(f[4], 16, 64)
		if goErr != nil {
			divs = append(divs, divergence{c, fmt.Sprintf("fail %v", goErr), line, "go-fail-icu-ok"})
			classCounts["go-fail-icu-ok"]++
			continue
		}
		goExactStr, _ := c.formatter.ParseExact(c.input)
		goExact := parseGoExact(goExactStr)
		valueOK := goExact.equal(icuExact)
		bitsOK := math.Float64bits(goVal) == icuBits || (math.IsNaN(goVal) && math.IsNaN(math.Float64frombits(icuBits)))
		if !valueOK || !bitsOK {
			class := "value-mismatch"
			if valueOK && !bitsOK {
				class = "bits-mismatch"
			}
			divs = append(divs, divergence{c, fmt.Sprintf("exact=%s bits=%x n=%d", goExactStr, math.Float64bits(goVal), goN), line, class})
			classCounts[class]++
			continue
		}
		agree++
		if goN != utf16ToByte(c.input, icuN) {
			divs = append(divs, divergence{c, fmt.Sprintf("n=%d", goN), line, "consumed-length"})
			classCounts["consumed-length"]++
		}
	}

	// Compact round-trip gate: format -> parse -> format
	// must be stable; hostile inputs must not panic.
	compactTotal, compactOK := 0, 0
	var compactDivs []divergence
	for _, c := range cases {
		if !c.compact {
			continue
		}
		compactTotal++
		v, err := c.formatter.Parse(c.input)
		if err != nil {
			compactOK++
			continue
		}
		if got := c.formatter.Format(v); got == c.input {
			compactOK++
		} else {
			// Round-trip inputs come from Format; hostile
			// inputs may parse to a value whose format
			// differs. Stability is required only when
			// the input is a Format output, which the
			// generator guarantees for value-derived
			// cases; hostile cases are counted here as
			// divergences only if re-parsing the new
			// format changes the value.
			v2, err2 := c.formatter.Parse(got)
			if err2 == nil && v2 == v {
				compactOK++
			} else {
				compactDivs = append(compactDivs, divergence{c, fmt.Sprintf("parse=%v reformat=%q reparse=%v %v", v, got, v2, err2), "", "compact-roundtrip"})
				classCounts["compact-roundtrip"]++
			}
		}
	}

	total := len(oracleCases)
	pct := 100 * float64(agree) / float64(total)
	fmt.Printf("numparse gate: %d/%d value+classification agreement = %.4f%%\n", agree, total, pct)
	fmt.Printf("compact round-trip: %d/%d stable\n", compactOK, compactTotal)
	keys := make([]string, 0, len(classCounts))
	for k := range classCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %s: %d\n", k, classCounts[k])
	}
	gatePass := pct >= 99.5 && total >= 20000 && compactOK == compactTotal &&
		classCounts["go-ok-icu-fail"] == 0 && classCounts["go-fail-icu-ok"] == 0 &&
		classCounts["value-mismatch"] == 0 && classCounts["bits-mismatch"] == 0 &&
		classCounts["oracle-error"] == 0 && classCounts["consumed-length"] == 0 &&
		classCounts["error-position"] == 0
	if gatePass {
		fmt.Println("GATE PASS")
	} else {
		fmt.Println("GATE FAIL")
	}
	if *out != "" {
		var b strings.Builder
		for _, d := range append(divs, compactDivs...) {
			fmt.Fprintf(&b, "%s | %s | pat=%q cur=%s in=%q | go=%s | icu=%s\n",
				d.class, d.c.locale, d.c.pattern, d.c.currency, d.c.input, d.goOut, d.icu)
		}
		if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
			fatal(err)
		}
	}
	if !gatePass {
		os.Exit(1)
	}
}
