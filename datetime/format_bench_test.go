package datetime_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func BenchmarkFormat(b *testing.B) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "EEEE, MMMM d, y 'at' h:mm:ss a zzzz")
	if err != nil {
		b.Fatal(err)
	}
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = f.Format(tm)
	}
}

func BenchmarkAppendFormat(b *testing.B) {
	f, err := datetime.Compile(locale.MustParse("vi-VN"), "EEEE, d MMMM y HH:mm:ss")
	if err != nil {
		b.Fatal(err)
	}
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	buf := make([]byte, 0, 128)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf = f.AppendFormat(buf[:0], tm)
	}
	_ = buf
}

func BenchmarkFormatDate(b *testing.B) {
	loc := locale.MustParse("de-DE")
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = datetime.FormatDate(loc, datetime.Full, tm)
	}
}
