// Regression 083: generic zone parsing matched a
// shorter generic name before a longer specific
// name.
//
// Bug: parsing the ar-EG vvvv Indochina Time text
// resolved to Asia/Kolkata (+05:30). The generic
// index matched the India generic name, a prefix
// of the Indochina name, before the specific index
// was consulted. ICU generic parsing matches the
// longest name across generic, location, and
// specific names.
//
// Fix: v parsing considers generic, location, and
// specific names of the field width and takes the
// longest match.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression083GenericLongestZoneName(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("ar-EG"), "yyyy-MM-dd HH:mm vvvv")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("٢٠٢٦-١٢-٠٩ ٢٠:٣٠ توقيت الهند الصينية")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
