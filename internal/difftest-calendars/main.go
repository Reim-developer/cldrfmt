// Command difftest-calendars runs the ICU differential
// gate for non-Gregorian calendars: it formats and
// parses cases per calendar with cldrfmt and ICU4J and
// compares byte-for-byte (format) and by instant and
// success classification (parse).
//
// Usage:
//
//	go run ./internal/difftest-calendars -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is >= 99.5% agreement per calendar.
// Divergences are classified: tzdata skew (zone offset
// disagreement), documented table-range rejections
// (parse instants outside the Chinese/Islamic/Umalqura
// table ranges, which cldrfmt rejects and ICU
// computes), and implementation divergences. Consumed
// length differences in parsing are reported separately.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-calendars:", err)
	os.Exit(2)
}

func millis(y int, mo time.Month, d, h, mi, s int) int64 {
	return time.Date(y, mo, d, h, mi, s, 0, time.UTC).UnixMilli()
}

// calendars maps a BCP 47 calendar name to the locales
// exercised with it. "-" is the locale default calendar.
var calendars = []struct {
	name    string
	locales []string
}{
	{"gregory", []string{"en-US", "de-DE"}},
	{"buddhist", []string{"en-US", "th-TH", "en-GB"}},
	{"japanese", []string{"en-US", "ja-JP"}},
	{"roc", []string{"en-US", "zh-TW", "zh-CN"}},
	{"persian", []string{"en-US", "fa-IR"}},
	{"islamic", []string{"en-US", "ar-EG", "ur-PK"}},
	{"islamic-civil", []string{"en-US", "ar-EG"}},
	{"islamic-rgsa", []string{"en-US", "ar-EG"}},
	{"islamic-tbla", []string{"en-US", "ar-EG"}},
	{"islamic-umalqura", []string{"en-US", "ar-EG", "fa-IR"}},
	{"hebrew", []string{"en-US", "he-IL"}},
	{"chinese", []string{"en-US", "zh-CN", "zh-TW", "ja-JP", "ko-KR", "vi-VN"}},
	{"coptic", []string{"en-US", "ar-EG"}},
	{"ethiopic", []string{"en-US", "am-ET"}},
	{"indian", []string{"en-US", "hi-IN", "bn-BD"}},
	{"iso8601", []string{"en-US", "de-DE", "sv-SE"}},
	{"-", []string{"th-TH", "fa-IR", "am-ET", "en-US", "ja-JP", "ar-EG"}},
}

var instants = []int64{
	millis(2026, 2, 17, 12, 0, 0), millis(2026, 2, 16, 12, 0, 0),
	millis(2026, 1, 1, 0, 0, 0), millis(2025, 12, 31, 23, 59, 59),
	millis(2024, 2, 29, 12, 0, 0), millis(2023, 3, 22, 12, 0, 0),
	millis(2023, 1, 22, 12, 0, 0), millis(2024, 2, 10, 12, 0, 0),
	millis(2025, 1, 29, 12, 0, 0), millis(2019, 4, 30, 12, 0, 0),
	millis(2019, 5, 1, 12, 0, 0), millis(1989, 1, 7, 12, 0, 0),
	millis(1989, 1, 8, 12, 0, 0), millis(1926, 12, 25, 12, 0, 0),
	millis(1912, 7, 30, 12, 0, 0), millis(1868, 10, 23, 12, 0, 0),
	millis(1868, 10, 22, 12, 0, 0), millis(1912, 1, 1, 12, 0, 0),
	millis(1911, 12, 31, 12, 0, 0), millis(1582, 10, 15, 12, 0, 0),
	millis(1582, 10, 4, 12, 0, 0), millis(1500, 6, 15, 12, 0, 0),
	millis(2023, 9, 16, 12, 0, 0), millis(2024, 3, 11, 12, 0, 0),
	millis(2024, 3, 10, 12, 0, 0), millis(2024, 4, 9, 12, 0, 0),
	millis(2025, 9, 23, 12, 0, 0), millis(2026, 9, 12, 12, 0, 0),
	millis(2025, 6, 26, 12, 0, 0), millis(2026, 6, 16, 12, 0, 0),
	millis(1882, 11, 12, 12, 0, 0), millis(2174, 11, 25, 12, 0, 0),
	millis(1800, 6, 15, 12, 0, 0), millis(2200, 6, 15, 12, 0, 0),
	millis(2024, 3, 20, 12, 0, 0), millis(2025, 3, 21, 12, 0, 0),
	millis(2024, 9, 11, 12, 0, 0), millis(2024, 3, 21, 12, 0, 0),
	millis(2025, 3, 22, 12, 0, 0), millis(1900, 1, 31, 12, 0, 0),
	millis(2100, 2, 10, 12, 0, 0), millis(9999, 12, 31, 12, 0, 0),
	millis(1, 1, 1, 12, 0, 0), millis(0, 3, 15, 12, 0, 0),
	millis(-43, 3, 15, 12, 0, 0), millis(622, 7, 19, 12, 0, 0),
	millis(2026, 6, 15, 0, 0, 0), millis(2026, 6, 15, 23, 59, 59),
	millis(2021, 1, 1, 12, 0, 0), millis(2019, 12, 29, 12, 0, 0),
}

var patterns = []string{
	"G", "GGGG", "GGGGG", "y", "yy", "yyyy", "Y", "YY", "YYYY",
	"u", "uu", "uuuu", "r", "rr", "rrrr", "U", "UU", "UUUU",
	"M", "MM", "MMM", "MMMM", "MMMMM", "L", "LLL", "LLLL",
	"d", "dd", "D", "DDD", "E", "EEEE", "EEEEE", "e", "ee", "eeee",
	"c", "cc", "cccc", "Q", "QQ", "QQQ", "QQQQ", "q", "qqqq",
	"w", "ww", "W", "F", "g", "a", "aaaa", "B", "b", "z", "zzzz",
	"Z", "ZZZZZ", "X", "XXX", "x", "xxx",
	"G y-MM-dd", "yyyy-MM-dd", "EEEE, d MMMM y", "y MMMM d",
	"r(U)", "G y MMMM d", "yyyy-DDD", "Y-'W'ww-e", "y-MM-W-e",
	"y-MM-F-e", "yyyy-MM-dd HH:mm:ss z", "h:mm a",
	"G y MMMM d EEEE", "U M d", "u M d", "y M d",
}

var zones = []string{"UTC", "America/New_York", "Asia/Tokyo"}

type formatCase struct {
	locale, calendar, kind, spec, zone string
	millis                             int64
}

type parseCase struct {
	locale, calendar, kind, spec, input, zone string
	// fromFormat marks cases whose input is an
	// ICU-formatted instant; hostile cases are literal.
	fromFormat bool
	millis     int64
}

type hostile struct {
	locale, calendar, pattern, input string
}

var hostiles = []hostile{
	{"en-US", "japanese", "G y", "Meiji 1"},
	{"en-US", "japanese", "G y M", "Heisei 1 1"},
	{"en-US", "japanese", "G y M d", "Reiwa 8 2 17"},
	{"en-US", "japanese", "G y", "Taishō 1"},
	{"en-US", "japanese", "G y", "Taisho 1"},
	{"en-US", "japanese", "G y M d", "Shōwa 64 1 7"},
	{"en-US", "japanese", "G y M d", "Heisei 31 5 1"},
	{"en-US", "japanese", "y M d", "8 2 17"},
	{"en-US", "japanese", "yy M d", "08 2 17"},
	{"en-US", "chinese", "G y M d", "78 43 1 1"},
	{"en-US", "chinese", "U M d", "bing-wu 1 1"},
	{"en-US", "chinese", "u M d", "2023 2bis 1"},
	{"en-US", "chinese", "MMMM d u", "Second Monthbis 1 2023"},
	{"en-US", "chinese", "y M d", "43 13 1"},
	{"en-US", "chinese", "u M d", "2026 12 30"},
	{"en-US", "chinese", "U M d", "61 1 1"},
	{"zh-CN", "chinese", "U M d", "丙午 1 1"},
	{"en-US", "hebrew", "MMMM y", "Adar II 5784"},
	{"en-US", "hebrew", "MMMM y", "Adar 5784"},
	{"en-US", "hebrew", "MMMM y", "Adar II 5783"},
	{"en-US", "hebrew", "M y", "6 5783"},
	{"en-US", "hebrew", "M y", "7 5783"},
	{"en-US", "hebrew", "y M W e", "5784 7 2 3"},
	{"en-US", "hebrew", "y Q W e", "5783 3 2 3"},
	{"en-US", "hebrew", "y M d", "5784 13 1"},
	{"en-US", "islamic-umalqura", "y M d", "1200 1 1"},
	{"en-US", "islamic-umalqura", "y M d", "1600 12 30"},
	{"en-US", "islamic-umalqura", "y M d", "1601 1 1"},
	{"en-US", "islamic", "G y", "BH 5"},
	{"en-US", "islamic", "y M d", "1447 9 1"},
	{"en-US", "islamic-civil", "y M d", "1447 9 1"},
	{"en-US", "persian", "y M d", "1404 12 30"},
	{"en-US", "persian", "yy M d", "04 1 1"},
	{"en-US", "buddhist", "y M d", "2569 1 1"},
	{"en-US", "buddhist", "yy M d", "69 1 1"},
	{"en-US", "roc", "G y", "Minguo 115"},
	{"en-US", "roc", "G y", "B.R.O.C. 12"},
	{"en-US", "roc", "y M d", "115 1 1"},
	{"en-US", "coptic", "y M d", "1742 13 5"},
	{"en-US", "coptic", "y M d", "1742 13 6"},
	{"en-US", "ethiopic", "y M d", "2018 13 6"},
	{"en-US", "ethiopic", "G y", "AA 5500"},
	{"en-US", "gregory", "yyyy-MM-dd", "1582-10-10"},
	{"en-US", "gregory", "yyyy-MM-dd", "1500-06-15"},
	{"en-US", "gregory", "y", "-44"},
	{"en-US", "indian", "y M d", "1947 1 31"},
	{"en-US", "indian", "y M d", "1946 1 31"},
	{"en-US", "chinese", "y M d", "43 1 1"},
	{"th-TH", "-", "y M d", "2569 2 17"},
	{"fa-IR", "-", "y M d", "1404 11 28"},
}

func localeFor(tag, calendar string) locale.Locale {
	if calendar == "-" {
		return locale.MustParse(tag)
	}
	return locale.MustParse(tag + "-u-ca-" + calendar)
}

func runOracle(javaBin, jar, tmp string, lines []string) []string {
	cmd := exec.Command(javaBin, "-cp", tmp+string(os.PathListSeparator)+jar, "Oracle")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		fatal(fmt.Errorf("oracle: %v\n%s", err, stderr.String()))
	}
	var out []string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	if len(out) != len(lines) {
		fatal(fmt.Errorf("oracle returned %d lines for %d cases", len(out), len(lines)))
	}
	return out
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-calendars: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-calendars")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-calendars/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	// Format cases.
	var fc []formatCase
	for _, cal := range calendars {
		for _, loc := range cal.locales {
			for style := 0; style < 4; style++ {
				for _, ts := range instants {
					fc = append(fc,
						formatCase{loc, cal.name, "D", fmt.Sprint(style), "UTC", ts},
						formatCase{loc, cal.name, "DT", fmt.Sprintf("%d,%d", style, style), "UTC", ts},
					)
				}
			}
			for _, p := range patterns {
				for _, ts := range instants {
					fc = append(fc, formatCase{loc, cal.name, "P", p, "UTC", ts})
				}
			}
			// Zone subset for a pattern slice.
			for _, p := range patterns[:20] {
				for _, ts := range instants[:12] {
					for _, z := range zones[1:] {
						fc = append(fc, formatCase{loc, cal.name, "P", p, z, ts})
					}
				}
			}
		}
	}
	var lines []string
	for _, c := range fc {
		spec := c.spec
		if c.kind == "P" {
			spec = b64(spec)
		}
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%s", c.locale, c.calendar, c.kind, spec, c.millis, c.zone))
	}
	results := runOracle(*javaBin, *jar, tmp, lines)

	type calStats struct {
		fJudged, fIdentical, fTzSkew, fOracleErr, fGoErr int
		pJudged, pAgree, pRange, pLength                 int
	}
	stats := map[string]*calStats{}
	stat := func(cal string) *calStats {
		if stats[cal] == nil {
			stats[cal] = &calStats{}
		}
		return stats[cal]
	}
	type divergence struct{ cal, desc, goOut, icuOut string }
	var divs []divergence

	icuFormatted := make([]string, len(fc))
	for i, c := range fc {
		st := stat(c.calendar)
		f := strings.Split(results[i], "\t")
		if len(f) < 3 || f[2] != "OK" {
			st.fOracleErr++
			continue
		}
		icuBytes, _ := base64.StdEncoding.DecodeString(f[0])
		icuOut := string(icuBytes)
		icuFormatted[i] = icuOut
		var icuOffMs int
		fmt.Sscanf(f[1], "%d", &icuOffMs)
		loc := time.UTC
		if c.zone != "UTC" {
			l, err := time.LoadLocation(c.zone)
			if err != nil {
				fatal(err)
			}
			loc = l
		}
		t := time.UnixMilli(c.millis).In(loc)
		_, goOff := t.Zone()
		l := localeFor(c.locale, c.calendar)
		var goOut string
		var ferr error
		switch c.kind {
		case "P":
			var fm *datetime.Formatter
			fm, ferr = datetime.Compile(l, c.spec)
			if ferr == nil {
				goOut = fm.Format(t)
			}
		case "D":
			goOut, ferr = datetime.FormatDate(l, datetime.Style(c.spec[0]-'0'), t)
		case "DT":
			goOut, ferr = datetime.FormatDateTime(l, datetime.Style(c.spec[0]-'0'), datetime.Style(c.spec[2]-'0'), t)
		}
		if ferr != nil {
			st.fGoErr++
			divs = append(divs, divergence{c.calendar, fmt.Sprintf("format %s %s %q millis=%d", c.locale, c.kind, c.spec, c.millis), "GO-ERROR: " + ferr.Error(), icuOut})
			continue
		}
		st.fJudged++
		if goOut == icuOut {
			st.fIdentical++
			continue
		}
		if goOff != icuOffMs/1000 {
			st.fTzSkew++
			continue
		}
		divs = append(divs, divergence{c.calendar, fmt.Sprintf("format %s %s %q millis=%d zone=%s", c.locale, c.kind, c.spec, c.millis, c.zone), goOut, icuOut})
	}

	// Parse cases: ICU-formatted inputs for pattern and
	// date-style cases, plus hostiles.
	var pc []parseCase
	for i, c := range fc {
		if icuFormatted[i] == "" {
			continue
		}
		if c.kind == "P" {
			pc = append(pc, parseCase{c.locale, c.calendar, "P", c.spec, icuFormatted[i], c.zone, true, c.millis})
		} else if c.kind == "D" {
			pc = append(pc, parseCase{c.locale, c.calendar, "PS", c.spec, icuFormatted[i], c.zone, true, c.millis})
		}
	}
	for _, h := range hostiles {
		pc = append(pc, parseCase{h.locale, h.calendar, "P", h.pattern, h.input, "UTC", false, 0})
	}
	lines = lines[:0]
	for _, c := range pc {
		if c.kind == "P" {
			lines = append(lines, fmt.Sprintf("%s\t%s\tP\t%s\t0\t%s\t%s", c.locale, c.calendar, b64(c.spec), c.zone, b64(c.input)))
		} else {
			lines = append(lines, fmt.Sprintf("%s\t%s\tPS\t%s\t%s\t%s", c.locale, c.calendar, c.spec, b64(c.input), c.zone))
		}
	}
	results = runOracle(*javaBin, *jar, tmp, lines)
	for i, c := range pc {
		st := stat(c.calendar)
		f := strings.Split(results[i], "\t")
		loc := time.UTC
		if c.zone != "UTC" {
			l, err := time.LoadLocation(c.zone)
			if err != nil {
				fatal(err)
			}
			loc = l
		}
		l := localeFor(c.locale, c.calendar)
		var got time.Time
		var consumed int
		var perr error
		if c.kind == "P" {
			var fm *datetime.Formatter
			fm, perr = datetime.Compile(l, c.spec)
			if perr == nil {
				got, consumed, perr = fm.ParsePrefix(c.input, loc)
			}
		} else {
			got, perr = datetime.ParseDate(l, datetime.Style(c.spec[0]-'0'), c.input)
			if perr == nil {
				consumed = len(c.input)
			}
		}
		icuOK := len(f) >= 1 && f[0] == "OK"
		goOK := perr == nil
		st.pJudged++
		if icuOK != goOK {
			if goOK == false && icuOK && isRangeRejection(c, f) {
				st.pRange++
				continue
			}
			divs = append(divs, divergence{c.calendar, fmt.Sprintf("parse-class %s %q input=%q", c.locale, c.spec, c.input),
				fmt.Sprintf("go ok=%v err=%v", goOK, perr), strings.Join(f, "\t")})
			continue
		}
		if !icuOK {
			st.pAgree++
			continue
		}
		var icuMs int64
		fmt.Sscanf(f[2], "%d", &icuMs)
		if got.UnixMilli() != icuMs {
			if isRangeRejection(c, f) {
				st.pRange++
				continue
			}
			divs = append(divs, divergence{c.calendar, fmt.Sprintf("parse-instant %s %q input=%q", c.locale, c.spec, c.input),
				fmt.Sprintf("go %d (%v)", got.UnixMilli(), got), fmt.Sprintf("icu %d", icuMs)})
			continue
		}
		st.pAgree++
		// Consumed length: ICU reports UTF-16 units.
		var icuIdx int
		fmt.Sscanf(f[1], "%d", &icuIdx)
		if utf16Len(c.input[:consumed]) != icuIdx {
			st.pLength++
		}
	}

	// Report.
	var report strings.Builder
	groups := map[string][]divergence{}
	for _, d := range divs {
		key := d.cal + " " + d.desc
		if i := strings.Index(d.desc, " millis="); i > 0 {
			key = d.cal + " " + d.desc[:i]
		}
		if i := strings.Index(d.desc, " input="); i > 0 {
			key = d.cal + " " + d.desc[:i]
		}
		groups[key] = append(groups[key], d)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(groups[keys[i]]) != len(groups[keys[j]]) {
			return len(groups[keys[i]]) > len(groups[keys[j]])
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		g := groups[k]
		fmt.Fprintf(&report, "\n== %s: %d divergences\n", k, len(g))
		for _, d := range g[:min(3, len(g))] {
			fmt.Fprintf(&report, "  %s\n    go:  %q\n    icu: %q\n", d.desc, d.goOut, d.icuOut)
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pass := true
	for _, cal := range calendars {
		st := stat(cal.name)
		fPct := 100.0 * float64(st.fIdentical) / float64(max(st.fJudged, 1))
		pPct := 100.0 * float64(st.pAgree) / float64(max(st.pJudged-st.pRange, 1))
		fmt.Printf("%-18s format %d/%d (%.4f%%) tzskew=%d oracleErr=%d goErr=%d | parse %d/%d (%.4f%%) range=%d lengthDiff=%d\n",
			cal.name, st.fIdentical, st.fJudged, fPct, st.fTzSkew, st.fOracleErr, st.fGoErr,
			st.pAgree, st.pJudged, pPct, st.pRange, st.pLength)
		if fPct < 99.5 || pPct < 99.5 || st.fGoErr > 0 {
			pass = false
		}
	}
	if pass {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

// isRangeRejection reports whether a parse divergence
// is the documented table-range behavior: ICU resolves
// an instant outside the Chinese/Islamic/Umalqura
// table range, which cldrfmt rejects.
func isRangeRejection(c parseCase, f []string) bool {
	if c.calendar != "chinese" && c.calendar != "islamic" && c.calendar != "islamic-rgsa" && c.calendar != "islamic-umalqura" {
		return false
	}
	if len(f) < 3 || f[0] != "OK" {
		return false
	}
	var icuMs int64
	fmt.Sscanf(f[2], "%d", &icuMs)
	jdn := icuMs/86400000 + 2440588
	switch c.calendar {
	case "chinese":
		// EXT -10000..20000 new-year span.
		return jdn < -1931320 || jdn >= 9025945
	case "islamic-umalqura":
		return jdn < 2408762 || jdn >= 2515427
	default:
		return jdn < -1595587 || jdn >= 9035780
	}
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}
