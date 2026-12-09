package number_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

var benchSink string

func BenchmarkDecimalFormat(b *testing.B) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSink = f.Format(1234567.891)
	}
}

func BenchmarkCompactFormat(b *testing.B) {
	f, err := number.NewCompact(locale.MustParse("en-US"), number.CompactShort)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSink = f.Format(1234567.891)
	}
}

func BenchmarkCurrencyFormat(b *testing.B) {
	f, err := number.NewCurrency(locale.MustParse("en-US"), "USD")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSink = f.Format(1234567.891)
	}
}

func BenchmarkDecimalAppendFormat(b *testing.B) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 0, 64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf = f.AppendFormat(buf[:0], 1234567.891)
	}
	benchSink = string(buf)
}

var benchFloatSink float64

func BenchmarkDecimalParse(b *testing.B) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, err := f.Parse("1,234,567.891")
		if err != nil {
			b.Fatal(err)
		}
		benchFloatSink = v
	}
}

func BenchmarkCurrencyParse(b *testing.B) {
	f, err := number.NewCurrency(locale.MustParse("en-US"), "USD")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, err := f.Parse("$1,234,567.89")
		if err != nil {
			b.Fatal(err)
		}
		benchFloatSink = v
	}
}

func BenchmarkPercentParse(b *testing.B) {
	f, err := number.NewPercent(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, err := f.Parse("12,345.6%")
		if err != nil {
			b.Fatal(err)
		}
		benchFloatSink = v
	}
}

func BenchmarkScientificParse(b *testing.B) {
	f, err := number.NewScientific(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, err := f.Parse("1.234567891E6")
		if err != nil {
			b.Fatal(err)
		}
		benchFloatSink = v
	}
}

func BenchmarkCompactParse(b *testing.B) {
	f, err := number.NewCompact(locale.MustParse("en-US"), number.CompactShort)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, err := f.Parse("1.2M")
		if err != nil {
			b.Fatal(err)
		}
		benchFloatSink = v
	}
}

func BenchmarkDecimalParseExact(b *testing.B) {
	f, err := number.NewDecimal(locale.MustParse("en-US"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := f.ParseExact("1,234,567.891")
		if err != nil {
			b.Fatal(err)
		}
		benchSink = s
	}
}
