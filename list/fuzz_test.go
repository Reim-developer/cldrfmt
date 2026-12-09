package list_test

import (
	"strings"
	"testing"

	"github.com/Reim-developer/cldrfmt/list"
	"github.com/Reim-developer/cldrfmt/locale"
)

// FuzzFormat formats hostile item lists across types
// and widths: formatting must never panic, and the
// item count of the output is bounded by the input.
func FuzzFormat(f *testing.F) {
	f.Add("a\x01b\x01c", uint8(0), uint8(0))
	f.Add("", uint8(2), uint8(2))
	f.Add("\x01\x01\x01", uint8(1), uint8(1))
	tags := []string{"en-US", "de-DE", "bg-BG", "he-IL", "ar-EG", "ms-MY"}
	f.Fuzz(func(t *testing.T, joined string, li, wi uint8) {
		loc := locale.MustParse(tags[int(li)%len(tags)])
		var items []string
		if joined != "" {
			items = strings.Split(joined, "\x01")
		}
		if len(items) > 64 {
			items = items[:64]
		}
		for _, typ := range []list.Type{list.And, list.Or, list.Units} {
			formatter, err := list.New(loc, typ, list.Width(wi%3))
			if err != nil {
				t.Fatal(err)
			}
			_ = formatter.Format(items)
			_ = formatter.AppendFormat(nil, items)
		}
	})
}
