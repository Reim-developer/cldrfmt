package duration_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/duration"
	"github.com/Reim-developer/cldrfmt/locale"
)

// FuzzFormat formats hostile durations and field
// sets: formatting must return an error or a string,
// never panic.
func FuzzFormat(f *testing.F) {
	f.Add(int64(0), 0.0, int64(0))
	f.Add(int64(-90*60*1e9), 30.5, int64(2))
	f.Add(int64(1<<62), -1.25, int64(-3))
	tags := []string{"en-US", "lt-LT", "ar-EG", "fa-IR", "fi-FI", "ru-RU"}
	f.Fuzz(func(t *testing.T, nanos int64, seconds float64, days int64) {
		d := time.Duration(nanos)
		for _, tag := range tags {
			formatter, err := duration.New(locale.MustParse(tag))
			if err != nil {
				t.Fatal(err)
			}
			for _, style := range []duration.Style{duration.Long, duration.Short, duration.Narrow} {
				_, _ = formatter.Format(d, style)
			}
			_ = formatter.FormatDigital(d)
			fields := duration.Fields{Days: days, Seconds: seconds}
			_, _ = formatter.FormatFields(fields, duration.Long)
			_, _ = formatter.FormatDigitalFields(fields)
		}
	})
}
