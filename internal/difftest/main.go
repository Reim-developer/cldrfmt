// Command difftest runs the ICU differential gate for
// cldrfmt: it generates date/time formatting cases across
// locales, styles, patterns, timestamps, and zones,
// formats them with cldrfmt and with ICU4J (via the Java
// oracle in this directory), and compares byte-for-byte.
//
// Usage:
//
//	go run ./internal/difftest -java /path/to/java -jar /path/to/icu4j.jar
//
// The gate is >= 99.5% byte-identical judged cases.
// Divergences caused by tzdata version skew (Go and ICU
// disagree on the zone offset itself) are classified
// separately from implementation divergences.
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
	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
	"github.com/Reim-developer/cldrfmt/locale"
)

type testCase struct {
	locale string
	kind   string // P, D, T, DT
	spec   string // pattern, or style index(es)
	millis int64
	zone   string
}

var zones = []string{
	"UTC", "America/Los_Angeles", "America/New_York",
	"Europe/Berlin", "Europe/London", "Europe/Dublin",
	"Asia/Ho_Chi_Minh", "Asia/Tokyo", "Asia/Kathmandu",
	"Asia/Kolkata", "Australia/Sydney", "Pacific/Auckland",
	"America/Santiago", "Africa/Casablanca", "Pacific/Chatham",
}

// timestamps are UTC instants (epoch millis) chosen to
// cover DST transitions, leap days, year boundaries,
// pre-1970 and far-future dates, and BC years.
var timestamps = []int64{
	millis(2026, 12, 9, 15, 4, 5, 0),
	millis(2026, 1, 1, 0, 0, 0, 0),
	millis(2026, 12, 31, 23, 59, 59, 999),
	millis(2027, 1, 1, 0, 0, 0, 1),
	millis(2024, 2, 29, 12, 0, 0, 0), // leap day
	millis(2023, 2, 28, 23, 59, 59, 500),
	millis(2026, 3, 8, 9, 59, 59, 0),  // US spring forward eve (UTC)
	millis(2026, 3, 8, 10, 0, 0, 0),   // US spring forward
	millis(2026, 11, 1, 5, 59, 59, 0), // US fall back
	millis(2026, 11, 1, 7, 0, 0, 0),
	millis(2026, 3, 29, 0, 59, 59, 0), // EU spring forward
	millis(2026, 3, 29, 1, 0, 0, 0),
	millis(2026, 10, 25, 0, 59, 59, 0), // EU fall back
	millis(2026, 10, 25, 1, 30, 0, 0),
	millis(2026, 4, 5, 15, 59, 59, 0),  // AU/NZ fall back
	millis(2026, 9, 27, 13, 59, 59, 0), // NZ spring forward
	millis(2026, 6, 15, 0, 0, 0, 0),    // midnight
	millis(2026, 6, 15, 12, 0, 0, 0),   // noon
	millis(2026, 6, 15, 23, 59, 59, 999),
	millis(2026, 6, 15, 11, 59, 59, 1),
	millis(1950, 6, 15, 12, 0, 0, 0), // pre-1970
	millis(1900, 1, 1, 0, 0, 0, 0),
	millis(1880, 6, 15, 12, 0, 0, 0), // LMT era
	millis(2100, 6, 15, 12, 0, 0, 0), // far future
	millis(9999, 12, 31, 23, 59, 59, 0),
	millis(0, 3, 15, 12, 0, 0, 0),   // 1 BC
	millis(-43, 3, 15, 12, 0, 0, 0), // 44 BC
	millis(1, 1, 1, 0, 0, 0, 0),
	millis(2021, 1, 1, 0, 0, 0, 0), // week-year boundary
	millis(2019, 12, 29, 0, 0, 0, 0),
	millis(2026, 2, 18, 3, 0, 0, 0), // Ramadan period (Casablanca)
	millis(2026, 3, 22, 3, 0, 0, 0),
}

func millis(y int, mo time.Month, d, h, mi, s, ms int) int64 {
	return time.Date(y, mo, d, h, mi, s, ms*1e6, time.UTC).UnixMilli()
}

var patterns = []string{
	"y", "yy", "yyy", "yyyy", "yyyyy",
	"Y", "YY", "YYYY",
	"G", "GG", "GGG", "GGGG", "GGGGG",
	"M", "MM", "MMM", "MMMM", "MMMMM",
	"L", "LL", "LLL", "LLLL", "LLLLL",
	"d", "dd", "D", "DD", "DDD",
	"E", "EE", "EEE", "EEEE", "EEEEE", "EEEEEE",
	"e", "ee", "eee", "eeee", "eeeee", "eeeeee",
	"c", "cc", "ccc", "cccc", "ccccc", "cccccc",
	"a", "aa", "aaa", "aaaa", "aaaaa",
	"h", "hh", "H", "HH", "K", "KK", "k", "kk",
	"m", "mm", "s", "ss",
	"S", "SS", "SSS", "SSSS", "SSSSSS",
	"z", "zz", "zzz", "zzzz",
	"Z", "ZZ", "ZZZ", "ZZZZ", "ZZZZZ",
	"X", "XX", "XXX", "XXXX", "XXXXX",
	"x", "xx", "xxx", "xxxx", "xxxxx",
	"yyyy-MM-dd", "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
	"EEEE, d MMMM y", "d MMMM y G", "GGGG yyyy-MM-dd",
	"h:mm:ss a zzzz", "HH:mm:ss ZZZZ", "HH:mm:ss.SSS ZZZZZ",
	"e c Y D", "yyyy-DDD", "MMM d, ''yy",
	"h 'o''clock' a", "EEEE d MMM y HH:mm:ss z",
	"yyyy-MM-dd HH:mm:ss xxxxx", "yyyy-MM-dd HH:mm:ss XXXXX",
	"Q", "QQ", "QQQ", "QQQQ", "QQQQQ", "QQQQQQ",
	"q", "qq", "qqq", "qqqq", "qqqqq",
	"U", "UU", "UUU", "UUUU", "UUUUU",
	"u", "uu", "uuu", "uuuu", "r", "rr", "rrr", "rrrr",
	"V", "VV", "VVV", "VVVV", "VVVVV",
	"v", "vv", "vvv", "vvvv", "vvvvv",
	"QQQQ y", "qqqq y", "y UUUU",
}

func generateCases() []testCase {
	var cases []testCase
	locales := locale.Supported()
	// Style cases: all locales x styles x timestamps x a
	// zone subset (styles exercise z via time formats).
	styleZones := []string{"UTC", "America/Los_Angeles", "Europe/Berlin", "Asia/Tokyo", "Australia/Sydney", "Asia/Kathmandu"}
	for _, loc := range locales {
		for style := 0; style < 4; style++ {
			for _, ts := range timestamps {
				for _, z := range styleZones {
					cases = append(cases,
						testCase{loc, "D", fmt.Sprint(style), ts, z},
						testCase{loc, "T", fmt.Sprint(style), ts, z},
						testCase{loc, "DT", fmt.Sprintf("%d,%d", style, style), ts, z},
					)
				}
			}
		}
		// Mixed date/time styles.
		for _, ts := range timestamps[:12] {
			for _, z := range styleZones[:3] {
				cases = append(cases,
					testCase{loc, "DT", "0,3", ts, z},
					testCase{loc, "DT", "3,0", ts, z},
					testCase{loc, "DT", "1,2", ts, z},
				)
			}
		}
		// Pattern cases.
		patTimes := []int64{
			timestamps[0], timestamps[4], timestamps[15],
			timestamps[16], timestamps[17], timestamps[20],
			timestamps[22], timestamps[25], timestamps[26],
			timestamps[28], timestamps[30], timestamps[7],
		}
		patZones := []string{"UTC", "America/Los_Angeles", "Europe/Dublin", "Asia/Kathmandu", "Australia/Sydney", "Africa/Casablanca"}
		for _, p := range patterns {
			for _, ts := range patTimes {
				for _, z := range patZones {
					cases = append(cases, testCase{loc, "P", p, ts, z})
				}
			}
		}
		// Zone-name sweep: V and v forms across the
		// full zone set (exemplar cities, short IDs,
		// generic names).
		for _, p := range []string{"V", "VV", "VVV", "VVVV", "v", "vvvv", "z", "zzzz"} {
			for _, ts := range []int64{timestamps[17], timestamps[1]} {
				for _, z := range sweepZones() {
					cases = append(cases, testCase{loc, "P", p, ts, z})
				}
			}
		}
	}
	return cases
}

// sweepZones returns every zone name the zone-name
// sweep exercises: the CLDR canonical set, alternate
// names resolving to it, and the Etc and POSIX zones
// Go can load.
func sweepZones() []string {
	set := map[string]bool{}
	for z := range cldrdata.CanonicalZones {
		set[z] = true
	}
	for z := range cldrdata.ZoneCanonical {
		set[z] = true
	}
	for _, z := range []string{
		"Etc/UTC", "Etc/GMT", "Etc/GMT+5", "Etc/GMT-8",
		"Etc/GMT+12", "GMT", "CST6CDT", "EST5EDT",
		"MST7MDT", "PST8PDT", "EST", "MST", "HST",
		"SystemV/CST6CDT", "SystemV/EST5", "UTC",
	} {
		set[z] = true
	}
	var out []string
	for z := range set {
		if z == "UTC" {
			out = append(out, z)
			continue
		}
		if _, err := time.LoadLocation(z); err == nil {
			out = append(out, z)
		}
	}
	sort.Strings(out)
	return out
}

func formatGo(c testCase) (string, int, error) {
	loc := time.UTC
	if c.zone != "UTC" {
		l, err := time.LoadLocation(c.zone)
		if err != nil {
			return "", 0, err
		}
		loc = l
	}
	t := time.UnixMilli(c.millis).In(loc)
	_, off := t.Zone()
	l := locale.MustParse(c.locale + "-u-ca-gregory")
	switch c.kind {
	case "P":
		f, err := datetime.Compile(l, c.spec)
		if err != nil {
			return "", off, err
		}
		return f.Format(t), off, nil
	case "D":
		s, err := datetime.FormatDate(l, datetime.Style(c.spec[0]-'0'), t)
		return s, off, err
	case "T":
		s, err := datetime.FormatTime(l, datetime.Style(c.spec[0]-'0'), t)
		return s, off, err
	case "DT":
		s, err := datetime.FormatDateTime(l, datetime.Style(c.spec[0]-'0'), datetime.Style(c.spec[2]-'0'), t)
		return s, off, err
	}
	return "", off, fmt.Errorf("kind %s", c.kind)
}

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		spec := c.spec
		if c.kind == "P" {
			spec = base64.StdEncoding.EncodeToString([]byte(spec))
		}
		fmt.Fprintf(&in, "%s\t%s\t%s\t%d\t%s\n", c.locale, c.kind, spec, c.millis, c.zone)
	}
	cmd := exec.Command(*javaBin, "-cp", tmp+string(os.PathListSeparator)+*jar, "Oracle")
	cmd.Stdin = &in
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		fatal(fmt.Errorf("oracle: %v\n%s", err, stderr.String()))
	}
	lines := []string{}
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) != len(cases) {
		fatal(fmt.Errorf("oracle returned %d lines for %d cases", len(lines), len(cases)))
	}

	var judged, identical, tzSkew, oracleErr, goErr int
	type divergence struct {
		c           testCase
		goOut, icu  string
		goOff, icuO int
	}
	var divs []divergence
	for i, c := range cases {
		f := strings.Split(lines[i], "\t")
		if len(f) < 3 || !strings.HasPrefix(f[2], "OK") {
			oracleErr++
			continue
		}
		icuBytes, _ := base64.StdEncoding.DecodeString(f[0])
		icuOut := string(icuBytes)
		var icuOffMs int
		fmt.Sscanf(f[1], "%d", &icuOffMs)
		goOut, goOff, err := formatGo(c)
		if err != nil {
			goErr++
			divs = append(divs, divergence{c, "GO-ERROR: " + err.Error(), icuOut, goOff, icuOffMs / 1000})
			continue
		}
		judged++
		if goOut == icuOut {
			identical++
			continue
		}
		if goOff != icuOffMs/1000 {
			tzSkew++
			continue
		}
		divs = append(divs, divergence{c, goOut, icuOut, goOff, icuOffMs / 1000})
	}

	// Group divergences by (locale, kind, spec) signature
	// for a compact summary.
	type sig struct{ locale, kind, spec string }
	groups := map[sig][]divergence{}
	for _, d := range divs {
		s := sig{d.c.locale, d.c.kind, d.c.spec}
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
		return sigs[i].locale+sigs[i].spec < sigs[j].locale+sigs[j].spec
	})

	var report strings.Builder
	for _, s := range sigs {
		g := groups[s]
		fmt.Fprintf(&report, "\n== %s %s %q: %d divergences\n", s.locale, s.kind, s.spec, len(g))
		for _, d := range g[:min(3, len(g))] {
			fmt.Fprintf(&report, "  millis=%d zone=%s\n    go:  %q\n    icu: %q\n", d.c.millis, d.c.zone, d.goOut, d.icu)
		}
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(report.String()), 0o644)
	} else {
		fmt.Print(report.String())
	}

	pct := 100.0 * float64(identical) / float64(max(judged, 1))
	fmt.Printf("\ncases=%d judged=%d identical=%d (%.4f%%) tzdata-skew=%d oracle-errors=%d go-errors=%d impl-divergences=%d\n",
		len(cases), judged, identical, pct, tzSkew, oracleErr, goErr, len(divs))
	if pct >= 99.5 && goErr == 0 {
		fmt.Println("GATE: PASS")
	} else {
		fmt.Println("GATE: FAIL")
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest:", err)
	os.Exit(2)
}
