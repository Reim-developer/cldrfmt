// Package locale parses and negotiates BCP 47 language tags
// against the locales for which cldrfmt carries CLDR data.
//
// A Locale value identifies one supported locale. Parsing
// follows RFC 5646; resolution to a supported locale follows
// the CLDR locale inheritance and likely-subtag rules
// (UTS #35, Part 1, Section 4).
package locale

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Reim-developer/cldrfmt/internal/cldrdata"
)

// Errors returned by Parse.
var (
	// ErrInvalidTag reports a syntactically invalid tag.
	ErrInvalidTag = errors.New("locale: invalid language tag")
	// ErrUnsupportedLocale reports a well-formed tag whose
	// language cldrfmt carries no data for.
	ErrUnsupportedLocale = errors.New("locale: unsupported locale")
)

// Locale identifies one supported locale. The zero value is
// not a valid locale; obtain values from Parse.
type Locale struct {
	tag      string
	language string
	script   string
	region   string
	data     *cldrdata.Locale
}

// Tag returns the BCP 47 tag of the resolved supported
// locale, for example "en-US".
func (l Locale) Tag() string { return l.tag }

// String returns the BCP 47 tag of the locale.
func (l Locale) String() string { return l.tag }

// Language returns the primary language subtag, for
// example "en".
func (l Locale) Language() string { return l.language }

// Script returns the script subtag of the resolved locale
// in title case, or "" when the locale carries no script
// subtag (for example "Hans" is implied by "zh-CN" but not
// part of its tag).
func (l Locale) Script() string { return l.script }

// Region returns the region subtag of the resolved locale,
// for example "US".
func (l Locale) Region() string { return l.region }

// Valid reports whether l is a resolved locale.
func (l Locale) Valid() bool { return l.data != nil }

// Data returns the resolved CLDR data for the locale. It
// is exported for the formatting packages in this module.
func (l Locale) Data() *cldrdata.Locale { return l.data }

// Supported returns the BCP 47 tags of all locales
// cldrfmt carries data for, in sorted order.
func Supported() []string {
	tags := make([]string, 0, len(cldrdata.Locales))
	for tag := range cldrdata.Locales {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return tags
}

// Parse resolves a BCP 47 language tag to a supported
// locale. Underscores are accepted as subtag separators,
// and letter case is normalized. Variant and extension
// subtags are accepted and ignored for resolution.
//
// Resolution maximizes the tag with CLDR likely subtags
// and then falls back through progressively less specific
// forms (language-script-region, language-script,
// language-region, language), preferring a supported
// locale with matching script and region. A tag whose
// language is not supported returns ErrUnsupportedLocale.
func Parse(tag string) (Locale, error) {
	p, err := parseTag(tag)
	if err != nil {
		return Locale{}, err
	}
	max := maximize(p)
	if loc, ok := resolve(max); ok {
		return loc, nil
	}
	// Fall back on the unmaximized form as well: an explicit
	// region may match a supported locale even when
	// maximization points elsewhere.
	if loc, ok := resolve(p); ok {
		return loc, nil
	}
	return Locale{}, fmt.Errorf("%w: %q", ErrUnsupportedLocale, tag)
}

// MustParse is like Parse but panics on error. It is
// intended for tags known at compile time.
func MustParse(tag string) Locale {
	loc, err := Parse(tag)
	if err != nil {
		panic(err)
	}
	return loc
}

type parsedTag struct {
	language string
	script   string
	region   string
}

func parseTag(tag string) (parsedTag, error) {
	if tag == "" {
		return parsedTag{}, fmt.Errorf("%w: empty tag", ErrInvalidTag)
	}
	norm := strings.ReplaceAll(tag, "_", "-")
	parts := strings.Split(norm, "-")
	for _, p := range parts {
		if p == "" || len(p) > 8 || !isAlnum(p) {
			return parsedTag{}, fmt.Errorf("%w: %q", ErrInvalidTag, tag)
		}
	}
	lang := strings.ToLower(parts[0])
	if len(lang) < 2 || !isAlpha(lang) {
		return parsedTag{}, fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	out := parsedTag{language: lang}
	for _, p := range parts[1:] {
		switch {
		case len(p) == 4 && isAlpha(p) && out.script == "":
			out.script = title(p)
		case (len(p) == 2 && isAlpha(p) || len(p) == 3 && isDigit(p)) && out.region == "":
			out.region = strings.ToUpper(p)
		}
		// Variants, extensions, and private-use subtags are
		// accepted and ignored for resolution.
	}
	return out, nil
}

func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return len(s) > 0
}

func isDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return len(s) > 0
}

func title(s string) string {
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// maximize fills missing script and region subtags from
// CLDR likely subtags, following UTS #35 lookup order.
func maximize(p parsedTag) parsedTag {
	keys := []string{}
	if p.script != "" && p.region != "" {
		keys = append(keys, p.language+"_"+p.script+"_"+p.region)
	}
	if p.script != "" {
		keys = append(keys, p.language+"_"+p.script)
	}
	if p.region != "" {
		keys = append(keys, p.language+"_"+p.region)
	}
	keys = append(keys, p.language)
	for _, k := range keys {
		if v, ok := cldrdata.LikelySubtags[k]; ok {
			m := parseMaximized(v)
			if p.script == "" {
				p.script = m.script
			}
			if p.region == "" {
				p.region = m.region
			}
			if p.language == "und" {
				p.language = m.language
			}
			return p
		}
	}
	return p
}

func parseMaximized(v string) parsedTag {
	parts := strings.Split(v, "_")
	out := parsedTag{language: strings.ToLower(parts[0])}
	for _, p := range parts[1:] {
		if len(p) == 4 {
			out.script = title(p)
		} else {
			out.region = strings.ToUpper(p)
		}
	}
	return out
}

// supportedMaximized holds each supported locale's
// maximized subtags, computed once.
var supportedMaximized = func() map[string]parsedTag {
	m := map[string]parsedTag{}
	for tag := range cldrdata.Locales {
		p, _ := parseTag(tag)
		m[tag] = maximize(p)
	}
	return m
}()

// resolve finds the best supported locale for a parsed
// (usually maximized) tag.
func resolve(p parsedTag) (Locale, bool) {
	// Exact tag.
	if loc, ok := lookup(p.language, p.script, p.region, true); ok {
		return loc, true
	}
	// Language + region.
	if loc, ok := lookup(p.language, "", p.region, false); ok {
		return loc, true
	}
	// Language + script (against maximized supported forms).
	if p.script != "" {
		for _, tag := range Supported() {
			sm := supportedMaximized[tag]
			if sm.language == p.language && sm.script == p.script {
				return makeLocale(tag), true
			}
		}
	}
	// Language only: prefer the supported locale whose
	// maximized region matches, else the first supported
	// locale for the language in sorted order.
	var first string
	for _, tag := range Supported() {
		sm := supportedMaximized[tag]
		if sm.language != p.language {
			continue
		}
		if first == "" {
			first = tag
		}
		if p.region != "" && sm.region == p.region {
			return makeLocale(tag), true
		}
	}
	if first != "" {
		return makeLocale(first), true
	}
	return Locale{}, false
}

func lookup(lang, script, region string, exactScript bool) (Locale, bool) {
	for tag, d := range cldrdata.Locales {
		if d.Language != lang || d.Region != region {
			continue
		}
		if exactScript && script != "" && d.Script != "" && d.Script != script {
			continue
		}
		return makeLocale(tag), true
	}
	return Locale{}, false
}

func makeLocale(tag string) Locale {
	d := cldrdata.Locales[tag]
	return Locale{
		tag:      tag,
		language: d.Language,
		script:   d.Script,
		region:   d.Region,
		data:     d,
	}
}
