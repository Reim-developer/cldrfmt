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

func BenchmarkParse(b *testing.B) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "EEEE, MMMM d, y h:mm:ss a")
	if err != nil {
		b.Fatal(err)
	}
	const s = "Wednesday, December 9, 2026 1:30:45 PM"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := f.Parse(s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseNumeric(b *testing.B) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "yyyy-MM-dd HH:mm:ss")
	if err != nil {
		b.Fatal(err)
	}
	const s = "2026-12-09 13:30:45"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := f.Parse(s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseZone(b *testing.B) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "yyyy-MM-dd HH:mm zzzz")
	if err != nil {
		b.Fatal(err)
	}
	const s = "2026-12-09 08:30 Eastern Standard Time"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := f.Parse(s); err != nil {
			b.Fatal(err)
		}
	}
}
