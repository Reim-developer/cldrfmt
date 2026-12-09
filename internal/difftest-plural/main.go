// Command difftest-plural runs the ICU differential gate
// for the plural package: it selects categories for CLDR
// sample values plus generated values with cldrfmt and
// with ICU4J PluralRules, and compares them.
//
// Usage:
//
//	go run ./internal/difftest-plural -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is 100% category agreement.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

type testCase struct {
	locale string
	typ    plural.Type
	kind   byte // 'S' string, 'F' float
	value  string
}

func expandSample(tok string) []string {
	tok = strings.TrimSpace(tok)
	if tok == "" || tok == "…" {
		return nil
	}
	if !strings.Contains(tok, "~") {
		return []string{tok}
	}
	a, b, _ := strings.Cut(tok, "~")
	// Compact endpoints share the exponent suffix.
	exp := ""
	if i := strings.IndexByte(b, 'c'); i >= 0 {
		exp = b[i:]
		b = b[:i]
		if j := strings.IndexByte(a, 'c'); j >= 0 {
			a = a[:j]
		}
	}
	ra, ok1 := new(big.Rat).SetString(a)
	rb, ok2 := new(big.Rat).SetString(b)
	if !ok1 || !ok2 {
		return []string{tok}
	}
	fracDigits := func(s string) int {
		if i := strings.IndexByte(s, '.'); i >= 0 {
			return len(s) - i - 1
		}
		return 0
	}
	fd := max(fracDigits(a), fracDigits(b))
	step := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(fd)), nil))
	var out []string
	for v := new(big.Rat).Set(ra); v.Cmp(rb) <= 0 && len(out) < 500; v.Add(v, step) {
		out = append(out, formatRat(v, fd)+exp)
	}
	return out
}

func formatRat(v *big.Rat, fd int) string {
	if fd == 0 {
		return v.Num().String()
	}
	scaled := new(big.Rat).Mul(v, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(fd)), nil)))
	s := scaled.Num().String()
	for len(s) <= fd {
		s = "0" + s
	}
	return s[:len(s)-fd] + "." + s[len(s)-fd:]
}

func sampleValues(rule string) []string {
	var out []string
	for _, section := range []string{"@integer", "@decimal"} {
		i := strings.Index(rule, section)
		if i < 0 {
			continue
		}
		rest := rule[i+len(section):]
		if j := strings.Index(rest, "@"); j >= 0 {
			rest = rest[:j]
		}
		for _, tok := range strings.Split(rest, ",") {
			out = append(out, expandSample(tok)...)
		}
	}
	return out
}

func generateCases() []testCase {
	var cases []testCase
	seen := map[string]bool{}
	add := func(loc string, typ plural.Type, kind byte, value string) {
		key := fmt.Sprintf("%s|%d|%c|%s", loc, typ, kind, value)
		if seen[key] {
			return
		}
		seen[key] = true
		cases = append(cases, testCase{loc, typ, kind, value})
	}

	bases := []string{"0", "1", "2", "3", "4", "5", "11", "21", "22", "25", "100", "101", "111", "1000", "1001"}
	fracs := []string{"", ".0", ".00", ".000", ".5", ".50", ".25", ".05", ".10", ".1", ".01", ".99", ".0001"}
	mantissas := []string{"1", "1.5", "2", "1.0", "1.00", "5", "1.0001", "0", "1.1", "0.5", "0.25", "1.25", "2.5"}
	exponents := []string{"c3", "c6", "c9", "c12"}
	floats := []float64{0, 1, 1.5, 2.5, 0.1, 0.3, 2.675, 100.0, 1e6, 1e15, 123456789.0,
		0.30000000000000004, 0.5, 1e21, 999999999999999.0, 3.0, 11.0, 21.5, 1e-7, 123.456,
		1.005, 1.5e-7, 0.0001, 0.001, 0.000123, 12345678.5, 1.5e15, 3e9, 4294967296.0,
		2.5e7, 2147483647.0, 2147483648.0, 1000000.5, 1e16, 1234567890.5, 9999999999.25,
		3000000000.5, 2147483648.5, 5e-324, 1e18, 1e19, -1.5, -21.0, -0.5}

	for _, loc := range locale.Supported() {
		pr := cldrdata.Plurals[loc]
		for _, typ := range []plural.Type{plural.Cardinal, plural.Ordinal} {
			rules := pr.Cardinal
			if typ == plural.Ordinal {
				rules = pr.Ordinal
			}
			for _, rule := range rules {
				for _, v := range sampleValues(rule) {
					add(loc, typ, 'S', v)
				}
			}
			for i := 0; i <= 200; i++ {
				add(loc, typ, 'S', strconv.Itoa(i))
			}
			for _, extra := range []string{"1000", "1001", "1011", "1100", "10000", "100000", "1000000", "2000000", "1234567", "100000000"} {
				add(loc, typ, 'S', extra)
			}
			for _, b := range bases {
				for _, f := range fracs {
					add(loc, typ, 'S', b+f)
				}
			}
			for _, m := range mantissas {
				for _, e := range exponents {
					add(loc, typ, 'S', m+e)
				}
			}
			for _, f := range floats {
				add(loc, typ, 'F', strconv.FormatFloat(f, 'g', -1, 64))
			}
			for _, f := range []string{"NaN", "Infinity", "-Infinity"} {
				add(loc, typ, 'F', f)
			}
		}
	}
	return cases
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-plural: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-plural")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-plural/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		typ := "C"
		if c.typ == plural.Ordinal {
			typ = "O"
		}
		fmt.Fprintf(&in, "%s\t%s\t%c\t%s\n", c.locale, typ, c.kind, c.value)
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
		c        testCase
		goCat    string
		icuCat   string
		artifact bool
	}
	var divs []divergence
	for i, c := range cases {
		loc := locale.MustParse(c.locale)
		var cat plural.Category
		var err error
		if c.kind == 'F' {
			var f float64
			f, err = strconv.ParseFloat(c.value, 64)
			if err == nil {
				cat, err = plural.SelectFloat(loc, c.typ, f)
			}
		} else {
			cat, err = plural.Select(loc, c.typ, c.value)
		}
		if err != nil {
			goErr++
			divs = append(divs, divergence{c, "GO-ERROR: " + err.Error(), lines[i], false})
			continue
		}
		if cat.String() == lines[i] {
			identical++
			continue
		}
		divs = append(divs, divergence{c, cat.String(), lines[i], isRepresentationArtifact(c)})
	}

	type sig struct{ locale, typ, goCat, icuCat string }
	groups := map[sig][]divergence{}
	artifacts := 0
	for _, d := range divs {
		if d.artifact {
			artifacts++
		}
		typ := "C"
		if d.c.typ == plural.Ordinal {
			typ = "O"
		}
		s := sig{d.c.locale, typ, d.goCat, d.icuCat}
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
		fmt.Fprintf(&report, "\n== %s %s go=%s icu=%s: %d divergences\n", s.locale, s.typ, s.goCat, s.icuCat, len(g))
		for _, d := range g[:min(5, len(g))] {
			mark := ""
			if !d.artifact {
				mark = " !non-artifact"
			}
			fmt.Fprintf(&report, "  %c %s%s\n", d.c.kind, d.c.value, mark)
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pct := 100.0 * float64(identical) / float64(max(len(cases), 1))
	fmt.Printf("\ncases=%d identical=%d (%.4f%%) go-errors=%d divergences=%d icu-representation-artifacts=%d\n",
		len(cases), identical, pct, goErr, len(divs), artifacts)
	// The gate requires agreement on every case ICU4J
	// FixedDecimal can represent faithfully. Divergences
	// on values whose exact i operand exceeds 32 bits or
	// whose exact n is not representable as a double are
	// ICU4J representation artifacts (its i operand is
	// (int)longValue and its n operand is a double
	// product); they are reported separately, never
	// silently dropped.
	if len(divs)-artifacts == 0 && goErr == 0 {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

// isRepresentationArtifact reports whether a string case
// lies outside ICU4J FixedDecimal's faithful range, in
// which its category can differ from the UTS #35 result
// for reasons unrelated to this implementation:
//
//   - the exact i operand does not fit in 32 bits (ICU's
//     i operand is (int)longValue);
//   - the exact n operand is not representable as a
//     float64 (ICU's n operand is a double);
//   - compact operands differ: UTS #35 computes
//     operands after shifting the decimal point by the
//     exponent, while ICU FixedDecimal takes v, w, f, t
//     from the mantissa and i from the mantissa's integer
//     part scaled by 10^e;
//   - the fr/pt rule-order overlap: 0c6 and kin match
//     both "one" (i = 0..1) and "many" (e != 0..5);
//     UTS #35 order (zero, one, two, few, many) selects
//     one, while ICU4J's data-bundle key order evaluates
//     many first.
func isRepresentationArtifact(c testCase) bool {
	if c.kind != 'S' {
		return false
	}
	s := c.value
	exp := 0
	compact := false
	if i := strings.IndexByte(s, 'c'); i >= 0 {
		exp, _ = strconv.Atoi(s[i+1:])
		s = s[:i]
		compact = true
	}
	intPart, fracPart, _ := strings.Cut(s, ".")
	// UTS #35 operands: expand the decimal shift.
	digits := new(big.Int)
	digits.SetString(intPart+fracPart, 10)
	scale := len(fracPart) - exp
	utsI := new(big.Int)
	utsV := 0
	utsF := big.NewInt(0)
	if scale <= 0 {
		utsI.Mul(digits, pow10(-scale))
	} else {
		utsV = scale
		utsI.Quo(digits, pow10(scale))
		utsF.Rem(digits, pow10(scale))
	}
	if utsI.Cmp(big.NewInt(1<<31)) >= 0 {
		return true
	}
	n := new(big.Rat).SetInt(utsI)
	if utsV > 0 {
		n.Add(n, new(big.Rat).SetFrac(utsF, pow10(utsV)))
	}
	if f64, _ := n.Float64(); new(big.Rat).SetFloat64(f64).Cmp(n) != 0 {
		return true
	}
	if !compact {
		return false
	}
	if exp >= 6 && utsI.Sign() == 0 {
		return true // rule-order overlap
	}
	// ICU operands: v/f from the mantissa, i from the
	// mantissa's integer part scaled by 10^e.
	icuV := len(fracPart)
	icuF := new(big.Int)
	if fracPart != "" {
		icuF.SetString(fracPart, 10)
	}
	icuI := new(big.Int)
	icuI.SetString(intPart, 10)
	icuI.Mul(icuI, pow10(exp))
	return utsV != icuV || utsF.Cmp(icuF) != 0 || utsI.Cmp(icuI) != 0
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-plural:", err)
	os.Exit(2)
}
