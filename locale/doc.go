// Package locale parses and negotiates BCP 47 language tags
// against the locales for which cldrfmt carries CLDR data.
//
// A Locale value identifies one supported locale. Parsing
// follows RFC 5646; resolution to a supported locale follows
// the CLDR locale inheritance and likely-subtag rules
// (UTS #35, Part 1, Section 4).
package locale
