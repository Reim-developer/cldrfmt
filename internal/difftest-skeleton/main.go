// Command difftest-skeleton runs the ICU differential
// gate for skeleton matching: it computes best patterns
// for a corpus of skeletons across all supported
// locales with cldrfmt and with ICU4J
// DateTimePatternGenerator.getBestPattern, and compares
// them. A case is identical when both sides return the
// same pattern or both reject the skeleton.
//
// Usage:
//
//	go run ./internal/difftest-skeleton -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is at least 99.5% identical cases.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

type testCase struct {
	locale   string
	skeleton string
}

// systematicSkeletons is the fixed skeleton corpus run
// for every locale, in addition to each locale's
// available-format skeletons.
var systematicSkeletons = []string{
	// Date fields.
	"yMd", "yMMMd", "yMMMMd", "MMMd", "Md", "yMdEEE", "EEEEMMMMd",
	"yQQQ", "yw", "D", "yM", "yMM", "yMMM", "yMMMM", "MMd", "MMMM",
	"MMM", "yQQQQ", "yQ", "Q", "QQQ", "QQQQ", "QQQQQ", "q", "yq",
	"yqqq", "E", "EE", "EEE", "EEEE", "EEEEE", "EEEEEE", "EEEEEEE",
	"e", "ee", "eee", "eeee", "eeeee", "eeeeee", "c", "cc", "ccc",
	"cccc", "ccccc", "cccccc", "Ed", "yEd", "yE", "ME", "yME",
	"Ew", "w", "ww", "www", "W", "WW", "yW", "MdW", "MMMMW",
	"MMW", "MMMW", "yMMMMW", "yMMMW", "MMMdW", "MMMMdW", "yMw",
	"yMdw", "yMdEw", "F", "FF", "dF", "yF", "yMdF", "DD", "yD", "yMMd", "MMd", "Mdd", "yMdd", "Ld", "LLd", "yLd", "yLLd", "Ldd", "yLdd", "LLdd", "yLLdd", "ew", "EHmz", "HmEz", "EHmsz", "Ch", "Jh", "JK", "jJ", "Jj",
	"yDD", "G", "GG", "GGGG", "GGGGG", "Gy", "GyMd", "yMdG",
	"GyMMMMEd", "y", "yy", "yyy", "yyyy", "yyyyy", "Y", "YY",
	"u", "uu", "U", "r", "g", "gy", "d", "dd", "ddd", "dddd",
	"M", "MM", "MMMMM", "MMMMMM", "L", "LL", "LLL", "LLLL",
	"yLd", "yMde", "yMdc", "yMdee", "yMdeee", "yMdeeee", "yMdccc",
	"yMdcccc", "yMddd", "yMdddd", "yMMdd", "yyMMdd", "yyyyMMMMdd",
	"yMMddd", "Mddd", "Qd", "QM", "QMd", "yQd", "DQ", "yDQ",
	"yQMd", "yMMMMQQQ", "yMdQQQ", "yqMd", "yQMd", "yd", "ydd",
	"yddd", "GE", "GQ", "yMdE", "yMdEE", "yMdEEEE", "yMdEEEEE",
	"yMdEEEEEE", "yMEEE", "yeeee", "yEEEE", "yEEEEE", "yeee",
	"yccc", "ye", "yc", "ycc", "yee", "MdE", "MEd", "yMEd",
	"yMDF", "EF", "yEF", "Qw", "wQ", "yQw", "yEw", "yMMMMEddd",
	// Time fields.
	"Hm", "Hms", "hm", "hms", "HmsSSS", "jms", "Jm", "H", "HH",
	"HHH", "HHHH", "h", "hh", "hhh", "K", "KK", "k", "kk", "Km",
	"km", "HmsS", "HmsSS", "HmsSSSS", "ms", "m", "s", "mm",
	"ss", "mmm", "Hss", "Hs", "hs", "HmS", "mS", "sS", "HS",
	"AS", "A", "AA", "HA", "HAA", "mA", "mAA", "HmA", "a", "aa",
	"aaa", "aaaa", "B", "Bh", "Bhm", "Bhms", "hB", "hb", "b",
	"bb", "bbb", "bbbb", "bbbbb", "Hma", "Ha", "am", "ma", "msa",
	"sa", "j", "J", "C", "jm", "Jms", "Cms", "jj", "JJ", "hmmss",
	"HHmmss", "Hmm", "Hmms", "HHms", "hhms", "z", "zz", "zzz",
	"zzzz", "zzzzz", "Z", "ZZZZ", "ZZZZZ", "ZZZZZZ", "O", "OO",
	"OOO", "OOOO", "V", "VV", "VVV", "VVVV", "X", "XX", "XXX",
	"XXXX", "XXXXX", "XXXXXX", "x", "xxx", "v", "vv", "vvvv",
	"Hmz", "Hmzzzz", "HmO", "HmV", "HmX", "Hmv", "Hmsz", "HmsZ",
	"HmsO", "HmsV", "HmsX", "Hmsx", "Hmsv", "HmZZZZ", "HmXXXX",
	"HmOOOO", "HmVVVV", "Hmvv", "Hmvvvv", "Hmzz", "Ez", "EHm",
	"Ehm", "EBhm", "HmE", "HmsE", "jhmS", "Hmsb", "hbb", "BBh",
	"BBB", "msSSS",
	// Date and time combinations.
	"yMdHm", "yMMMdHms", "yMdHms", "yMMMMdHm", "yMdEEEEHm",
	"yMMMMdEEEEHm", "yMMMdHm", "yMdHmz", "yMdHmzzzz", "yMdHmsz",
	"yMdHmsv", "GyMdHm", "yMdBh", "yMdBhms", "yMdH", "yMdj",
	"yMdJ", "yMdC", "yMdz", "yMdO", "yMdA", "yMdS", "yMdHS",
	"yEHm", "yMdEHm", "MdHm", "MMMdHm", "MMMMdHm", "EEEEMMMMdHm",
	"yQMdHm", "QdHm", "HmW", "HmF", "GHm", "GEHm", "yMdHmE",
	"yMdHmEEEE", "yQQQQHm", "EEEEdHm", "yEEEEdHm", "yMMMdEEEEHm",
	"yMMMMdEEEEEHm", "yMdHmss", "yMdHmm", "yMdHmSSS", "yMdHmZ",
	"yMdHmV", "yMdHmO", "yMdHmX", "yMdHmv", "yHmE", "MdHmE",
	"MMMdHmE", "EEHm", "EEEHm", "EEEEHm", "yEEHm", "yEEEHm",
	"yEEEEHm", "yMMMMdHmzzzz", "yMdEEEE", "yMdHmG", "yMdK",
	"yMdk", "yMdh",
	// Invalid and conflicting skeletons (both sides
	// must reject).
	"p", "yMdp", "yY", "hH", "Eec", "ML", "zZ", "aB", "Khm",
	"yMy", "sA", "HmsA", "ja", "jB", "jH", "Yu", "gMd", "hba",
	"jC", "Ca", "Yw", "wy", "yww", "ywE", "Eyw", "MMMMWW",
	"MMMMWd", "ywHm", "jhm", "KhmS",
}

func generateCases() []testCase {
	var cases []testCase
	seen := map[string]bool{}
	add := func(loc, skel string) {
		key := loc + "\t" + skel
		if seen[key] {
			return
		}
		seen[key] = true
		cases = append(cases, testCase{loc, skel})
	}
	for _, loc := range locale.Supported() {
		keys := make([]string, 0, len(cldrdata.Skeletons[loc].AvailableFormats))
		for k := range cldrdata.Skeletons[loc].AvailableFormats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			base := k
			if i := strings.Index(base, "-count-"); i >= 0 {
				base = base[:i]
			}
			if i := strings.Index(base, "-alt-"); i >= 0 {
				base = base[:i]
			}
			add(loc, base)
		}
		for _, s := range systematicSkeletons {
			add(loc, s)
		}
	}
	return cases
}

// fieldSet parses a pattern into field type to
// (char, count) for divergence classification.
func fieldSet(pattern string) map[byte][2]int {
	out := map[byte][2]int{}
	i := 0
	for i < len(pattern) {
		c := pattern[i]
		if c == '\'' {
			i++
			for i < len(pattern) {
				if pattern[i] == '\'' {
					if i+1 < len(pattern) && pattern[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			j := i
			for j < len(pattern) && pattern[j] == c {
				j++
			}
			out[c] = [2]int{int(c), j - i}
			i = j
			continue
		}
		i++
	}
	return out
}

var typeOf = func() [256]byte {
	var t [256]byte
	groups := []string{"G", "yYuUr", "Qq", "ML", "w", "W", "dg", "D", "F", "Eec", "abB", "hHKk", "m", "sA", "S", "zZOvVXx"}
	for gi, g := range groups {
		for i := 0; i < len(g); i++ {
			t[g[i]] = byte(gi + 1)
		}
	}
	return t
}()

var typeNames = []string{"", "era", "year", "quarter", "month", "weekOfYear", "weekOfMonth", "day", "dayOfYear", "dayOfWeekInMonth", "weekday", "dayPeriod", "hour", "minute", "second", "fractional", "zone"}

// classify names a divergence by comparing the field
// sets of the two patterns.
func classify(goPat, icuPat string) string {
	gf, inf := fieldSet(goPat), fieldSet(icuPat)
	gt, it := map[byte]byte{}, map[byte]byte{}
	for c := range gf {
		gt[typeOf[c]] = c
	}
	for c := range inf {
		it[typeOf[c]] = c
	}
	for typ := byte(1); typ < byte(len(typeNames)); typ++ {
		_, gok := gt[typ]
		_, iok := it[typ]
		if gok && !iok {
			return "extra-field:" + typeNames[typ]
		}
		if iok && !gok {
			return "missing-field:" + typeNames[typ]
		}
	}
	for typ := byte(1); typ < byte(len(typeNames)); typ++ {
		gc, gok := gt[typ]
		ic, iok := it[typ]
		if gok && iok && gc != ic {
			return "char:" + typeNames[typ]
		}
	}
	for typ := byte(1); typ < byte(len(typeNames)); typ++ {
		gc, gok := gt[typ]
		ic, iok := it[typ]
		if gok && iok && gf[gc][1] != inf[ic][1] {
			return "length:" + typeNames[typ]
		}
	}
	if strings.Contains(goPat, "\u251c") || strings.Contains(icuPat, "\u251c") ||
		strings.Contains(goPat, "('") || strings.Contains(icuPat, "('") {
		return "append-form"
	}
	return "literal/combining"
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-skeleton: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-skeleton")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-skeleton/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		fmt.Fprintf(&in, "%s\t%s\n", c.locale, c.skeleton)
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

	var identical, bothError, patternIdentical, patternCases int
	type divergence struct {
		c     testCase
		goPat string
		icu   string
		class string
	}
	var divs []divergence
	for i, c := range cases {
		icu := lines[i]
		icuErr := strings.HasPrefix(icu, "ERROR:")
		goPat, err := datetime.BestPattern(locale.MustParse(c.locale), c.skeleton)
		if err != nil {
			if icuErr {
				identical++
				bothError++
				continue
			}
			divs = append(divs, divergence{c, "GO-ERROR: " + err.Error(), icu, "go-error-icu-ok"})
			continue
		}
		if icuErr {
			divs = append(divs, divergence{c, goPat, icu, "icu-error-go-ok"})
			continue
		}
		patternCases++
		if goPat == icu {
			identical++
			patternIdentical++
			continue
		}
		divs = append(divs, divergence{c, goPat, icu, classify(goPat, icu)})
	}

	groups := map[string][]divergence{}
	for _, d := range divs {
		groups[d.class] = append(groups[d.class], d)
	}
	classes := make([]string, 0, len(groups))
	for cl := range groups {
		classes = append(classes, cl)
	}
	sort.Slice(classes, func(i, j int) bool { return len(groups[classes[i]]) > len(groups[classes[j]]) })

	var report strings.Builder
	for _, cl := range classes {
		g := groups[cl]
		fmt.Fprintf(&report, "\n== %s: %d divergences\n", cl, len(g))
		shown := g
		if *out == "" && len(shown) > 8 {
			shown = shown[:8]
		}
		for _, d := range shown {
			fmt.Fprintf(&report, "  %s %q\n    go:  %q\n    icu: %q\n", d.c.locale, d.c.skeleton, d.goPat, d.icu)
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pct := 100.0 * float64(identical) / float64(max(len(cases), 1))
	ppct := 100.0 * float64(patternIdentical) / float64(max(patternCases, 1))
	fmt.Printf("\ncases=%d identical=%d (%.4f%%) pattern-identical=%d/%d (%.4f%%) both-error=%d divergences=%d\n",
		len(cases), identical, pct, patternIdentical, patternCases, ppct, bothError, len(divs))
	if pct >= 99.5 {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-skeleton:", err)
	os.Exit(2)
}
