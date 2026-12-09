package datetime

import (
	"strings"
	"unicode/utf8"

	"github.com/Reim-developer/cldrfmt/locale"
)

// calendarNumbering returns the algorithmic numbering
// system ICU applies to standard date/time formats for
// a calendar and locale: hanidec for the Chinese
// calendar in Japanese and Chinese locales, hebr for
// the Hebrew calendar in Hebrew locales. Pattern-
// compiled formatters use the locale numbering system.
func calendarNumbering(loc locale.Locale) string {
	lang := loc.Tag()
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		lang = lang[:i]
	}
	switch loc.Calendar() {
	case "chinese":
		if lang == "ja" || lang == "zh" {
			return "hanidec"
		}
	case "hebrew":
		if lang == "he" {
			return "hebr"
		}
	}
	return ""
}

var hanidecDigits = []rune("〇一二三四五六七八九")

// hanidecFormat renders v as a Chinese numeral
// (hanidec): 十 for 10, 十一 for 11, 一百零一 for 101.
func hanidecFormat(v int) string {
	if v == 0 {
		return "〇"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	units := []string{"", "十", "百", "千"}
	var b strings.Builder
	// Render in groups of four digits (万, 亿).
	groups := []int{}
	for v > 0 {
		groups = append(groups, v%10000)
		v /= 10000
	}
	groupUnits := []string{"", "万", "亿", "兆"}
	for gi := len(groups) - 1; gi >= 0; gi-- {
		g := groups[gi]
		if g == 0 {
			continue
		}
		digits := [4]int{g % 10, (g / 10) % 10, (g / 100) % 10, g / 1000}
		zeroPending := false
		started := false
		for pos := 3; pos >= 0; pos-- {
			d := digits[pos]
			if d == 0 {
				if started {
					zeroPending = true
				}
				continue
			}
			if zeroPending {
				b.WriteRune('〇')
				zeroPending = false
			}
			if !(d == 1 && pos == 1 && !started && gi == 0) {
				b.WriteRune(hanidecDigits[d])
			}
			b.WriteString(units[pos])
			started = true
		}
		b.WriteString(groupUnits[gi])
	}
	s := b.String()
	if neg {
		return "-" + s
	}
	return s
}

// chineseDayFormat renders a Chinese calendar day of
// month in the zh day style: 初一 to 初十, 十一 to
// 十九, 二十, 廿一 to 廿九, 三十.
func chineseDayFormat(d int) string {
	switch {
	case d >= 1 && d <= 10:
		if d == 10 {
			return "初十"
		}
		return "初" + string(hanidecDigits[d])
	case d >= 11 && d <= 19:
		return "十" + string(hanidecDigits[d-10])
	case d == 20:
		return "二十"
	case d >= 21 && d <= 29:
		return "廿" + string(hanidecDigits[d-20])
	case d == 30:
		return "三十"
	}
	return hanidecFormat(d)
}

var hanidecDigitValues = map[rune]int{
	'〇': 0, '零': 0, '一': 1, '二': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
}

// hanidecDayFormat renders a Chinese calendar day of
// month digit by digit (the ja day style): 一〇 for
// 10, 二九 for 29.
func hanidecDayFormat(d int) string {
	if d < 10 {
		return string(hanidecDigits[d])
	}
	return string(hanidecDigits[d/10]) + string(hanidecDigits[d%10])
}

// hanidecParse parses a Chinese numeral at pos,
// including the day styles (初一, 廿一, 二九). It
// returns the value and the position after the
// numeral.
func hanidecParse(s string, pos int) (int, int, bool) {
	start := pos
	value := 0
	section := 0
	lastDigit := -1
	seen := false
	bareDigits := 0 // consecutive bare digits, positional
	for pos < len(s) {
		r, size := utf8.DecodeRuneInString(s[pos:])
		if d, ok := hanidecDigitValues[r]; ok {
			if lastDigit >= 0 && section == 0 && value == 0 {
				// Adjacent bare digits read
				// positionally (二九 = 29, 一〇 = 10).
				bareDigits = bareDigits*10 + d
				lastDigit = -2
			} else {
				lastDigit = d
				if bareDigits == 0 {
					bareDigits = d
				}
			}
			seen = true
			pos += size
			continue
		}
		switch r {
		case '初':
			if seen {
				return 0, start, false
			}
			seen = true
			pos += size
		case '廿':
			section += 20
			lastDigit = -1
			bareDigits = 0
			seen = true
			pos += size
		case '十', '百', '千':
			mult := map[rune]int{'十': 10, '百': 100, '千': 1000}[r]
			if lastDigit < 0 {
				lastDigit = 1
			}
			section += lastDigit * mult
			lastDigit = -1
			bareDigits = 0
			seen = true
			pos += size
		case '万', '亿', '兆':
			mult := map[rune]int{'万': 10000, '亿': 100000000, '兆': 1000000000000}[r]
			if lastDigit > 0 {
				section += lastDigit
			}
			if section == 0 {
				section = 1
			}
			value += section * mult
			section = 0
			lastDigit = -1
			bareDigits = 0
			seen = true
			pos += size
		default:
			goto done
		}
	}
done:
	if !seen {
		return 0, start, false
	}
	if lastDigit == -2 {
		return bareDigits, pos, true
	}
	if lastDigit > 0 {
		section += lastDigit
	}
	return value + section, pos, true
}

var hebrUnits = []rune{0, 'א', 'ב', 'ג', 'ד', 'ה', 'ו', 'ז', 'ח', 'ט'}
var hebrTens = []rune{0, 'י', 'כ', 'ל', 'מ', 'נ', 'ס', 'ע', 'פ', 'צ'}
var hebrHundreds = []string{"", "ק", "ר", "ש", "ת", "תק", "תר", "תש", "תת", "תתק"}

// hebrFormat renders v as a Hebrew numeral with
// geresh/gershayim punctuation. Years from 5001 to
// 5999 render modulo 1000, as in ICU (5786 renders
// תשפ״ו); round thousands render as words (1000
// אלף, 5000 ה׳ אלפים).
func hebrFormat(v int, year bool) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	if year && v > 5000 && v < 6000 {
		v %= 1000
	}
	if v >= 1000 && v%1000 == 0 {
		th := v / 1000
		var s string
		switch th {
		case 1:
			s = "אלף"
		case 2:
			s = "אלפייים"
		default:
			s = hebrFormat(th, false) + " אלפים"
		}
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if v >= 1000 {
		th := v / 1000
		if th < 10 {
			b.WriteRune(hebrUnits[th])
			b.WriteRune('׳')
		} else {
			ths := hebrFormat(th, false)
			b.WriteString(ths)
			if !strings.HasSuffix(ths, "׳") {
				b.WriteRune('׳')
			}
		}
		v %= 1000
	}
	h := v / 100
	rest := v % 100
	b.WriteString(hebrHundreds[h])
	switch rest {
	case 15:
		b.WriteString("טו")
	case 16:
		b.WriteString("טז")
	default:
		if t := rest / 10; t > 0 {
			b.WriteRune(hebrTens[t])
		}
		if u := rest % 10; u > 0 {
			b.WriteRune(hebrUnits[u])
		}
	}
	s := b.String()
	// The last letter takes its final (sofit) form
	// when it has one and the numeral has at least two
	// letters, as in ICU's hebr numbering (a
	// single-letter numeral keeps the regular form).
	runes := []rune(s)
	if n := len(runes); n >= 2 {
		switch runes[n-1] {
		case 'כ':
			runes[n-1] = 'ך'
		case 'מ':
			runes[n-1] = 'ם'
		case 'נ':
			runes[n-1] = 'ן'
		case 'פ':
			runes[n-1] = 'ף'
		case 'צ':
			runes[n-1] = 'ץ'
		}
		s = string(runes)
	}
	// Punctuation: a single letter takes geresh; with
	// several letters, gershayim precedes the last.
	runes = []rune(s)
	if len(runes) == 1 {
		s += "׳"
	} else if len(runes) > 1 && runes[len(runes)-1] != '׳' {
		s = string(runes[:len(runes)-1]) + "״" + string(runes[len(runes)-1:])
	}
	if neg {
		return "-" + s
	}
	return s
}

var hebrLetterValues = map[rune]int{
	'א': 1, 'ב': 2, 'ג': 3, 'ד': 4, 'ה': 5, 'ו': 6, 'ז': 7, 'ח': 8, 'ט': 9,
	'י': 10, 'כ': 20, 'ך': 20, 'ל': 30, 'מ': 40, 'ם': 40, 'נ': 50, 'ן': 50,
	'ס': 60, 'ע': 70, 'פ': 80, 'ף': 80, 'צ': 90, 'ץ': 90,
	'ק': 100, 'ר': 200, 'ש': 300, 'ת': 400,
}

// hebrParse parses a Hebrew numeral at pos.
func runeAt(s string, pos int) rune {
	r, _ := utf8.DecodeRuneInString(s[pos:])
	return r
}

func hebrParse(s string, pos int) (int, int, bool) {
	value := 0
	seen := false
	// Round thousands render as words: אלף (1000),
	// אלפייים (2000), and a numeral followed by
	// אלפים (ה׳ אלפים = 5000).
	if strings.HasPrefix(s[pos:], "אלפייים") {
		return 2000, pos + len("אלפייים"), true
	}
	if strings.HasPrefix(s[pos:], "אלף") {
		value = 1000
		seen = true
		pos += len("אלף")
	}
	for pos < len(s) {
		r, size := utf8.DecodeRuneInString(s[pos:])
		if v, ok := hebrLetterValues[r]; ok {
			// A letter followed by geresh counts in
			// thousands when more letters follow; a
			// trailing geresh is punctuation.
			next := pos + size
			if next < len(s) {
				if r2, size2 := utf8.DecodeRuneInString(s[next:]); r2 == '׳' {
					after := next + size2
					thousands := false
					if after < len(s) {
						if _, isLetter := hebrLetterValues[runeAt(s, after)]; isLetter {
							thousands = true
						}
					}
					if thousands {
						value = (value + v) * 1000
					} else {
						value += v
					}
					pos = after
					seen = true
					continue
				}
			}
			value += v
			seen = true
			pos += size
			continue
		}
		if r == '״' || r == '"' {
			pos += size
			continue
		}
		break
	}
	if seen && strings.HasPrefix(s[pos:], " אלפים") {
		value *= 1000
		pos += len(" אלפים")
	}
	if !seen {
		return 0, pos, false
	}
	return value, pos, true
}
