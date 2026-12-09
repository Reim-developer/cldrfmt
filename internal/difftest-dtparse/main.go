// Command difftest-dtparse runs the ICU differential
// gate for datetime parsing: it parses generated
// inputs with cldrfmt and with ICU4J
// SimpleDateFormat.parse and compares success
// classification and the resulting instant at
// millisecond equality. Consumed length and error
// position divergences are classified separately.
//
// Usage:
//
//	go run ./internal/difftest-dtparse -java /path/to/java -jar /path/to/icu4j.jar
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
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

type testCase struct {
	locale    string
	pattern   string
	zone      string
	input     string
	formatter *datetime.Formatter
	loc       *time.Location
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "difftest-dtparse:", err)
	os.Exit(1)
}

var customPatterns = []string{
	"yyyy-MM-dd", "yyyy-MM-dd HH:mm:ss", "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
	"dd MMM yyyy", "dd MMMM yyyy", "EEEE, MMMM d, y", "EEE, dd MMM yyyy HH:mm:ss z",
	"M/d/yy", "dd/MM/yyyy", "yyyyMMdd", "HHmmss", "yyyyMMddHHmmss",
	"h:mm a", "hh:mm:ss a", "KK:mm a", "kk:mm", "HH:mm:ss.SSS", "H:m:s.S",
	"yyyy-DDD", "YYYY-'W'ww-e", "yyyy-ww-e", "yyyy-MM-W-e", "yyyy-MM-F-e",
	"yyyy-QQQ", "yyyy-QQQQ", "yyyy-qqqq", "G yyyy-MM-dd", "GGGG yyyy-MM-dd",
	"u-MM-dd", "yyyy-MM-dd HH:mm z", "yyyy-MM-dd HH:mm zzzz",
	"yyyy-MM-dd HH:mm Z", "yyyy-MM-dd HH:mm ZZZZ", "yyyy-MM-dd HH:mm ZZZZZ",
	"yyyy-MM-dd HH:mm X", "yyyy-MM-dd HH:mm XXX", "yyyy-MM-dd HH:mm XXXXX",
	"yyyy-MM-dd HH:mm x", "yyyy-MM-dd HH:mm xxx", "yyyy-MM-dd HH:mm O",
	"yyyy-MM-dd HH:mm OOOO", "yyyy-MM-dd HH:mm v", "yyyy-MM-dd HH:mm vvvv",
	"yyyy-MM-dd HH:mm V", "yyyy-MM-dd HH:mm VV", "yyyy-MM-dd HH:mm VVV",
	"yyyy-MM-dd HH:mm VVVV", "h:mm B", "h:mm b", "B", "A", "g",
	"yyyy-MM-dd A", "EEEE", "EEE", "eee", "ccc", "MMMM", "LLLL",
	"yy-MM-dd", "MM-dd", "HH:mm", "dd", "yyyy", "S", "SSS",
	"yyyy-MM-dd HH:mm:ss.SSSSSS", "e", "c", "Q", "w", "W", "F", "D",
}

var instants = []string{
	"2026-12-09T13:30:45.123Z", "2026-01-01T00:00:00Z", "2026-02-28T23:59:59Z",
	"2024-02-29T12:00:00Z", "2026-06-15T06:07:08Z", "1999-12-31T23:59:59Z",
	"2000-02-29T00:00:00Z", "2030-07-04T18:45:30Z", "2026-03-08T07:30:00Z",
	"2026-11-01T06:30:00Z", "2026-03-08T06:30:00Z", "2026-11-01T05:30:00Z",
	"1970-01-01T00:00:00Z", "1969-12-31T23:59:59Z", "1900-01-01T00:00:00Z",
	"2100-12-31T23:59:59Z", "2026-12-31T23:59:59Z", "2027-01-01T00:00:00Z",
	"2026-09-09T09:09:09Z", "2026-12-09T00:30:00Z",
}

var zones = []string{"UTC", "America/New_York", "Europe/Paris", "Asia/Ho_Chi_Minh", "Australia/Sydney", "Europe/Dublin", "Asia/Kathmandu", "Pacific/Chatham"}

type hostile struct{ pattern, input string }

var hostiles = []hostile{
	{"yyyy-MM-dd", ""}, {"yyyy-MM-dd", " "}, {"yyyy-MM-dd", "abc"},
	{"yyyy-MM-dd", "2026-13-01"}, {"yyyy-MM-dd", "2026-00-01"},
	{"yyyy-MM-dd", "2026-02-30"}, {"yyyy-MM-dd", "2026-02-29"},
	{"yyyy-MM-dd", "2024-02-29"}, {"yyyy-MM-dd", "2026-12-00"},
	{"yyyy-MM-dd", "2026-12-99"}, {"yyyy-MM-dd", "2026-12-32"},
	{"yyyy-MM-dd", "2026-1-5"}, {"yyyy-MM-dd", "2026-12-009"},
	{"yyyy-MM-dd", "2026/12/09"}, {"yyyy-MM-dd", "2026-12"},
	{"yyyy-MM-dd", "2026-12-09x"}, {"yyyy-MM-dd", "x2026-12-09"},
	{"yyyy-MM-dd", " 2026-12-09"}, {"yyyy-MM-dd", "2026- 12-09"},
	{"yyyy-MM-dd", "2026 - 12 - 09"}, {"yyyy-MM-dd", "2026--1-15"},
	{"yyyy-MM-dd", "2026-12--5"}, {"yyyy-MM-dd", "-44-03-15"},
	{"yyyy-MM-dd", "0-01-01"}, {"yyyy-MM-dd", "10000-01-01"},
	{"yyyy-MM-dd", "0002026-01-01"}, {"yyyy-MM-dd", "1234567890-01-01"},
	{"yyyy-MM-dd", "+2026-12-09"}, {"yyyy-MM-dd", "2,026-12-09"},
	{"yyyy-MM-dd", "2026.5-12-09"}, {"yyyy-MM-dd", "2026-12-09 "},
	{"yyyy-MM-dd", "9999-12-31"}, {"yyyy-MM-dd", "1582-10-15"},
	{"yyyy-MM-dd", "1582-10-04"}, {"yyyy-MM-dd", "1500-06-15"},
	{"yyyyMMdd", "20261209"}, {"yyyyMMdd", "2026129"}, {"yyyyMMdd", "202612099"},
	{"yyyyMMdd", "20260009"}, {"yyMMdd", "61209"}, {"yyMMdd", "261209"},
	{"HHmmss", "133045"}, {"HHmmss", "13304"}, {"HHmmss", "13"}, {"HHmmss", "1330"},
	{"Hms", "133045"}, {"HH:mm", "24:30"}, {"HH:mm", "25:30"}, {"HH:mm", "-5:30"},
	{"HH:mm", "13:60"}, {"HH:mm", "13:99"}, {"HH:mm:ss", "13:30:60"},
	{"hh:mm a", "12:30 AM"}, {"hh:mm a", "12:30 PM"}, {"hh:mm a", "13:30 PM"},
	{"hh:mm a", "00:30 PM"}, {"hh:mm", "12:30"}, {"hh:mm", "13:30"},
	{"HH:mm a", "13:30 PM"}, {"HH:mm a", "13:30 AM"}, {"a HH:mm", "PM 13:30"},
	{"KK:mm a", "12:30 AM"}, {"KK:mm a", "12:30 PM"}, {"kk:mm", "24:30"},
	{"kk:mm", "00:30"}, {"h:mm a", "1:30 pm"}, {"h:mm a", "1:30 Pm"},
	{"yy-MM-dd", "46-06-15"}, {"yy-MM-dd", "45-06-15"}, {"yy-MM-dd", "99-06-15"},
	{"yy-MM-dd", "00-06-15"}, {"yy-MM-dd", "26-06-15"}, {"y-MM-dd", "26-06-15"},
	{"MM-dd", "12-09"}, {"HH:mm", "13:30"}, {"dd", "09"}, {"yyyy", "2026"},
	{"yyyy-MM-dd HH:mm:ss.SSS", "2026-12-09 13:30:45.5"},
	{"yyyy-MM-dd HH:mm:ss.SSS", "2026-12-09 13:30:45.1234"},
	{"yyyy-MM-dd HH:mm:ss.SSS", "2026-12-09 13:30:45.123456789012"},
	{"S", "1234567890"}, {"SSS", "5"}, {"SSSS", "1"},
	{"dd MMM yyyy", "09 Dec 2026"}, {"dd MMM yyyy", "09 december 2026"},
	{"dd MMM yyyy", "09 DEC 2026"}, {"dd MMMM yyyy", "09 Dec 2026"},
	{"dd MMM yyyy", "09 Sept 2026"}, {"dd MMM yyyy", "09 Sep. 2026"},
	{"dd MMMMM yyyy", "09 D 2026"}, {"MMM'.'yyyy", "Sep.2026"},
	{"MMM'.'yyyy", "Sep2026"}, {"dd. MMM yyyy", "09 Sep 2026"},
	{"yyyy-MM-dd EEE", "2026-12-09 Wed"}, {"yyyy-MM-dd EEE", "2026-12-09 Thu"},
	{"EEE yyyy-MM-dd", "Thu 2026-12-09"}, {"EEE", "Wed"}, {"EEE", "T"},
	{"EEEEE", "W"}, {"EEEE", "Wednesday"}, {"EEE", "Wednesday"},
	{"eee", "3"}, {"MMMM", "12"}, {"QQQ", "4"}, {"EEEE", "3"},
	{"G yyyy-MM-dd", "BC 44-03-15"}, {"G yyyy-MM-dd", "AD 2026-12-09"},
	{"GGGG yyyy-MM-dd", "Before Christ 44-03-15"}, {"G yyyy-MM-dd", "B 44-03-15"},
	{"GGGGG yyyy-MM-dd", "B 44-03-15"}, {"GGGGG yyyy-MM-dd", "BC 44-03-15"},
	{"yyyy-QQ", "2026-04"}, {"yyyy-QQ-dd", "2026-04-15"},
	{"yyyy-QQ-MM-dd", "2026-04-12-09"}, {"yyyy-MM-QQ-dd", "2026-12-01-09"},
	{"yyyy-QQQ", "2026-Q4"}, {"yyyy-QQQQ", "2026-4th quarter"},
	{"yyyy-DDD", "2026-343"}, {"yyyy-DDD", "2026-366"}, {"yyyy-DDD", "2026-000"},
	{"yyyy-MM-dd DDD", "2026-12-09 100"}, {"yyyy-DDD MM-dd", "2026-100 12-09"},
	{"YYYY-ww-e", "2026-50-3"}, {"YYYY-ww-e", "2027-01-1"},
	{"YYYY-ww-e", "2026-53-1"}, {"YYYY-ww-e", "2026-54-1"},
	{"YYYY-ww-e", "2026-00-1"}, {"YYYY-MM-dd", "2026-12-09"},
	{"yyyy-ww", "2026-50"}, {"yyyy-ww-MM", "2026-50-12"},
	{"yyyy-MM-ww", "2026-12-50"}, {"yyyy-ww-dd", "2026-50-09"},
	{"yyyy-dd-ww", "2026-09-50"}, {"yyyy-MM-W-e", "2026-12-2-3"},
	{"yyyy-MM-W-e", "2026-12-5-3"}, {"yyyy-MM-W-e", "2026-12-6-3"},
	{"yyyy-MM-F-e", "2026-12-2-3"}, {"yyyy-MM-F-e", "2026-12-5-6"},
	{"yyyy-MM-dd F e", "2026-12-09 2 3"}, {"e", "3"}, {"e", "8"}, {"e", "0"},
	{"c", "3"}, {"YY-ww-e", "46-50-3"}, {"YY-ww-e", "45-50-3"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 EST"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 PST"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 est"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 GMT"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 GMT+07:00"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 UTC+07:00"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 UT+07:00"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 XYZ"},
	{"yyyy-MM-dd HH:mm z", "2026-12-09 13:30 Eastern Standard Time"},
	{"yyyy-MM-dd HH:mm zzzz", "2026-12-09 13:30 EST"},
	{"yyyy-MM-dd HH:mm zzzz", "2026-12-09 13:30 Eastern Standard Time"},
	{"yyyy-MM-dd HH:mm z", "2026-07-09 13:30 EST"},
	{"yyyy-MM-dd HH:mm z", "2026-07-09 13:30 EDT"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 -0500"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 GMT+07:00"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 EST"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 +07"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 +7"},
	{"yyyy-MM-dd HH:mm Z", "2026-12-09 13:30 Z"},
	{"yyyy-MM-dd HH:mm ZZZZ", "2026-12-09 13:30 GMT+7"},
	{"yyyy-MM-dd HH:mm ZZZZZ", "2026-12-09 13:30 -05:00"},
	{"yyyy-MM-dd HH:mm ZZZZZ", "2026-12-09 13:30 Z"},
	{"yyyy-MM-dd HH:mm X", "2026-12-09 13:30 Z"},
	{"yyyy-MM-dd HH:mm X", "2026-12-09 13:30 +07"},
	{"yyyy-MM-dd HH:mm X", "2026-12-09 13:30 +0700"},
	{"yyyy-MM-dd HH:mm X", "2026-12-09 13:30 +07:00"},
	{"yyyy-MM-dd HH:mm XX", "2026-12-09 13:30 +0700"},
	{"yyyy-MM-dd HH:mm XXX", "2026-12-09 13:30 +07:00"},
	{"yyyy-MM-dd HH:mm XXX", "2026-12-09 13:30 Z"},
	{"yyyy-MM-dd HH:mm XXX", "2026-12-09 13:30 -05:00:30"},
	{"yyyy-MM-dd HH:mm XXXXX", "2026-12-09 13:30 +07:00:30"},
	{"yyyy-MM-dd HH:mm x", "2026-12-09 13:30 Z"},
	{"yyyy-MM-dd HH:mm x", "2026-12-09 13:30 +07:00"},
	{"yyyy-MM-dd HH:mm O", "2026-12-09 13:30 GMT+7"},
	{"yyyy-MM-dd HH:mm OOOO", "2026-12-09 13:30 GMT+07:00"},
	{"yyyy-MM-dd HH:mm v", "2026-12-09 13:30 ET"},
	{"yyyy-MM-dd HH:mm vvvv", "2026-12-09 13:30 Eastern Time"},
	{"yyyy-MM-dd HH:mm v", "2026-12-09 13:30 Eastern Time"},
	{"yyyy-MM-dd HH:mm vvvv", "2026-12-09 13:30 ET"},
	{"yyyy-MM-dd HH:mm v", "2026-12-09 13:30 GMT+07:00"},
	{"yyyy-MM-dd HH:mm V", "2026-12-09 13:30 usnyc"},
	{"yyyy-MM-dd HH:mm VV", "2026-12-09 13:30 America/New_York"},
	{"yyyy-MM-dd HH:mm VV", "2026-12-09 13:30 america/new_york"},
	{"yyyy-MM-dd HH:mm VV", "2026-12-09 13:30 US/Eastern"},
	{"yyyy-MM-dd HH:mm VV", "2026-12-09 13:30 Etc/GMT+7"},
	{"yyyy-MM-dd HH:mm VV", "2026-12-09 13:30 GMT+07:00"},
	{"yyyy-MM-dd HH:mm VVV", "2026-12-09 13:30 New York"},
	{"yyyy-MM-dd HH:mm VVVV", "2026-12-09 13:30 New York Time"},
	{"yyyy-MM-dd HH:mm VVVV", "2026-12-09 13:30 New York"},
	{"yyyy-MM-dd HH:mm z z", "2026-12-09 13:30 EST PST"},
	{"yyyy-MM-dd'T'HH:mm", "2026-12-09T13:30"},
	{"yyyy-MM-dd'T'HH:mm", "2026-12-09t13:30"},
	{"yyyy'XX'MM", "2026X12"}, {"yyyy' at 'MM", "2026 a 12"},
	{"yyyy MM dd", "2026 12 09"}, {"yyyy MM dd", "2026  12   09"},
	{"yyyy MM dd", "20261209"}, {"yyyy-MM dd", "2026-1209"},
	{"yyyy-MM-dd HH:mm", "2026-12-09,13:30"},
	{"h:mm B", "1:30 in the afternoon"}, {"h:mm B", "1:30 at night"},
	{"h:mm B", "12:30 noon"}, {"h:mm B", "11:30 in the afternoon"},
	{"h:mm B", "11:30 in the evening"}, {"h:mm B", "11:30 midnight"},
	{"B", "in the morning"}, {"B", "noon"}, {"B", "midnight"},
	{"B", "AM"}, {"BBBBB", "n"}, {"mm B", "45 in the evening"},
	{"H:mm B", "1:30 in the afternoon"}, {"H:mm B", "0:30 in the afternoon"},
	{"h:mm b", "1:30 PM"}, {"h:mm b", "12:30 noon"}, {"h:mm b", "1:30 in the morning"},
	{"b", "noon"}, {"b", "AM"}, {"h:mm aaaaa", "1:30 a"}, {"h:mm bbbbb", "12:30 n"},
	{"A", "48645000"}, {"A", "90000000"}, {"HH A", "01 48645000"},
	{"A HH", "48645000 01"}, {"A mm", "48645000 30"}, {"mm A", "30 48645000"},
	{"g", "2461000"}, {"g", "60999"}, {"g", "0"},
	{"yyyy-MM-dd g", "2026-12-09 2461000"},
	{"U", "2026"}, {"U", "26"}, {"u", "-44"}, {"r", "2026"},
	{"yyyy-MM-dd", "٢٠٢٦-١٢-٠٩"},
	{"HH:mm", "١٣:٣٠"},
	{"yyyy-MM-dd HH:mm", "2026-12-09 13:30"},
}

func mutations(s string) []string {
	var out []string
	out = append(out, s+"x", "x"+s, " "+s, s+" ", s+"-")
	if len(s) > 3 {
		out = append(out, s[:len(s)-1], s[1:], s[:1])
	}
	if strings.Contains(s, "-") {
		out = append(out, strings.Replace(s, "-", "/", 1))
		out = append(out, strings.Replace(s, "-", " ", 1))
	}
	if strings.Contains(s, ":") {
		out = append(out, strings.Replace(s, ":", ".", 1))
	}
	return out
}

func generateCases() []testCase {
	var cases []testCase
	seen := map[string]bool{}
	add := func(c testCase) {
		key := c.locale + "|" + c.pattern + "|" + c.zone + "|" + c.input
		if seen[key] {
			return
		}
		seen[key] = true
		cases = append(cases, c)
	}
	locales := locale.Supported()
	sort.Strings(locales)
	var times []time.Time
	for _, s := range instants {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			fatal(err)
		}
		times = append(times, t)
	}
	zoneLocs := map[string]*time.Location{}
	for _, z := range zones {
		l, err := time.LoadLocation(z)
		if err != nil {
			fatal(err)
		}
		zoneLocs[z] = l
	}
	compile := func(loc locale.Locale, pat string) *datetime.Formatter {
		f, err := datetime.Compile(loc, pat)
		if err != nil {
			fatal(err)
		}
		return f
	}
	for _, tag := range locales {
		loc, err := locale.Parse(tag + "-u-ca-gregory")
		if err != nil {
			fatal(err)
		}
		d := loc.Data()
		var stdPatterns []string
		for _, s := range d.DateFormats {
			stdPatterns = append(stdPatterns, s)
		}
		for _, s := range d.TimeFormats {
			stdPatterns = append(stdPatterns, s)
		}
		for i := 0; i < 4; i++ {
			combined := strings.Replace(d.AtTimeFmt[i], "{1}", d.DateFormats[i], 1)
			combined = strings.Replace(combined, "{0}", d.TimeFormats[i], 1)
			stdPatterns = append(stdPatterns, combined)
		}
		for _, pat := range stdPatterns {
			f := compile(loc, pat)
			for _, z := range []string{"UTC", "America/New_York"} {
				for _, t := range times[:10] {
					add(testCase{tag, pat, z, f.Format(t.In(zoneLocs[z])), f, zoneLocs[z]})
				}
			}
		}
		for _, pat := range customPatterns {
			f := compile(loc, pat)
			for _, t := range times[:6] {
				add(testCase{tag, pat, "UTC", f.Format(t), f, time.UTC})
			}
			for _, z := range []string{"Europe/Paris", "Asia/Ho_Chi_Minh"} {
				for _, t := range times[:3] {
					add(testCase{tag, pat, z, f.Format(t.In(zoneLocs[z])), f, zoneLocs[z]})
				}
			}
		}
		// Mutations of a few round-trip strings.
		for _, pat := range []string{"yyyy-MM-dd HH:mm:ss", "dd MMM yyyy", "EEEE, MMMM d, y", "h:mm a"} {
			f := compile(loc, pat)
			s := f.Format(times[0])
			for _, m := range mutations(s) {
				add(testCase{tag, pat, "UTC", m, f, time.UTC})
			}
		}
	}
	// Hostile cases on a locale subset.
	hostileLocales := []string{"en-US", "en-GB", "de-DE", "fr-FR", "ru-RU", "ja-JP", "zh-CN", "ar-EG", "th-TH", "hi-IN", "pt-BR", "ko-KR"}
	for _, tag := range hostileLocales {
		loc, err := locale.Parse(tag + "-u-ca-gregory")
		if err != nil {
			continue
		}
		for _, h := range hostiles {
			f := compile(loc, h.pattern)
			add(testCase{tag, h.pattern, "UTC", h.input, f, time.UTC})
			add(testCase{tag, h.pattern, "America/New_York", h.input, f, zoneLocs["America/New_York"]})
		}
	}
	return cases
}

// yearOverflow reports whether the case carries a
// year magnitude beyond ICU's int Julian-day
// arithmetic (365*year overflows int32 past about
// 5,885,493 years).
func yearOverflow(c testCase) bool {
	s := c.input
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j-i >= 8 {
			if v, err := strconv.ParseInt(s[i:j], 10, 64); err == nil && v > 5885493 {
				return true
			}
		}
		i = j
	}
	return false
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

func main() {
	javaBin := flag.String("java", "java", "path to java binary")
	jar := flag.String("jar", "", "path to icu4j jar")
	out := flag.String("out", "", "write divergences to this file")
	flag.Parse()
	if *jar == "" {
		fmt.Fprintln(os.Stderr, "difftest-dtparse: -jar is required")
		os.Exit(2)
	}
	javac := filepath.Join(filepath.Dir(*javaBin), "javac")
	tmp, err := os.MkdirTemp("", "cldrfmt-difftest-dtparse")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	src, err := filepath.Abs("internal/difftest-dtparse/Oracle.java")
	if err != nil {
		fatal(err)
	}
	if outb, err := exec.Command(javac, "-cp", *jar, "-d", tmp, src).CombinedOutput(); err != nil {
		fatal(fmt.Errorf("javac: %v\n%s", err, outb))
	}

	cases := generateCases()
	var in bytes.Buffer
	for _, c := range cases {
		fmt.Fprintf(&in, "%s\t%s\t%s\t%s\n", c.locale,
			base64.StdEncoding.EncodeToString([]byte(c.pattern)), c.zone,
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
	if len(lines) != len(cases) {
		fatal(fmt.Errorf("oracle returned %d lines for %d cases", len(lines), len(cases)))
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
	for i, c := range cases {
		line := lines[i]
		if strings.HasPrefix(line, "!") {
			divs = append(divs, divergence{c, "", line, "oracle-error"})
			classCounts["oracle-error"]++
			continue
		}
		f := strings.Split(line, "\t")
		goT, goN, goErr := c.formatter.ParsePrefix(c.input, c.loc)
		if f[0] == "FAIL" {
			icuErrPos, _ := strconv.Atoi(f[1])
			if goErr == nil {
				divs = append(divs, divergence{c, fmt.Sprintf("ok ms=%d n=%d", goT.UnixMilli(), goN), line, "go-ok-icu-fail"})
				classCounts["go-ok-icu-fail"]++
				continue
			}
			agree++
			goPos := 0
			if pe, ok := goErr.(*datetime.ParseError); ok {
				goPos = pe.Pos
			}
			if goPos != utf16ToByte(c.input, icuErrPos) {
				class := "error-position"
				if icuErrPos < 0 {
					// ICU leaks its internal ~pos
					// encoding as a negative error
					// index for numeric-run failures.
					class = "icu-negative-errorindex"
				}
				divs = append(divs, divergence{c, fmt.Sprintf("fail pos=%d", goPos), line, class})
				classCounts[class]++
			}
			continue
		}
		icuN, _ := strconv.Atoi(f[1])
		icuMs, _ := strconv.ParseInt(f[2], 10, 64)
		if goErr != nil {
			divs = append(divs, divergence{c, fmt.Sprintf("fail %v", goErr), line, "go-fail-icu-ok"})
			classCounts["go-fail-icu-ok"]++
			continue
		}
		if goT.UnixMilli() != icuMs {
			class := "ms-mismatch"
			if yearOverflow(c) {
				// ICU GregorianCalendar computes the
				// Julian day with int arithmetic that
				// overflows for years beyond about
				// 5.9 million; cldrfmt uses exact
				// int64 proleptic arithmetic.
				class = "icu-year-overflow"
			}
			divs = append(divs, divergence{c, fmt.Sprintf("ms=%d n=%d", goT.UnixMilli(), goN), line, class})
			classCounts[class]++
			continue
		}
		agree++
		if goN != utf16ToByte(c.input, icuN) {
			divs = append(divs, divergence{c, fmt.Sprintf("n=%d", goN), line, "consumed-length"})
			classCounts["consumed-length"]++
		}
	}

	total := len(cases)
	pct := 100 * float64(agree) / float64(total)
	fmt.Printf("dtparse gate: %d/%d instant+classification agreement = %.4f%%\n", agree, total, pct)
	keys := make([]string, 0, len(classCounts))
	for k := range classCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %s: %d\n", k, classCounts[k])
	}
	if *out != "" {
		var b bytes.Buffer
		for _, d := range divs {
			fmt.Fprintf(&b, "[%s] %s |%s| zone=%s input=%q go=%s icu=%s\n", d.class, d.c.locale, d.c.pattern, d.c.zone, d.c.input, d.goOut, d.icu)
		}
		if err := os.WriteFile(*out, b.Bytes(), 0o644); err != nil {
			fatal(err)
		}
	}
	if pct < 99.5 {
		fmt.Println("GATE FAIL")
		os.Exit(1)
	}
	fmt.Println("GATE PASS")
}
