package duration

import (
	"errors"
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/locale"
)

func TestFormat(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		d     time.Duration
		style Style
		want  string
	}{
		{0, Long, "0 seconds"},
		{90 * time.Minute, Long, "1 hour, 30 minutes"},
		{25*time.Hour + 2*time.Minute, Long, "1 day, 1 hour, 2 minutes"},
		{1500 * time.Millisecond, Long, "1.5 seconds"},
		{500 * time.Millisecond, Long, "500 milliseconds"},
		{1500 * time.Microsecond, Long, "1,500 microseconds"},
		{42 * time.Nanosecond, Long, "42 nanoseconds"},
		{-90 * time.Minute, Long, "-1 hour, 30 minutes"},
		{2*time.Hour + 30*time.Minute + 15*time.Second, Short, "2 hr, 30 min, 15 sec"},
		{2*time.Hour + 30*time.Minute, Narrow, "2h 30m"},
	}
	for _, c := range cases {
		got, err := Format(en, c.d, c.style)
		if err != nil {
			t.Fatalf("Format(%v): %v", c.d, err)
		}
		if got != c.want {
			t.Errorf("Format(%v, %v) = %q, want %q", c.d, c.style, got, c.want)
		}
	}
}

func TestFormatFields(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		f    Fields
		want string
	}{
		{Fields{}, "0 seconds"},
		{Fields{Years: 1, Months: 2, Days: 3}, "1 year, 2 months, 3 days"},
		{Fields{Minutes: 90}, "90 minutes"},
		{Fields{Seconds: 1.5}, "1.5 seconds"},
		{Fields{Days: -1, Hours: -2}, "-1 day, 2 hours"},
		{Fields{Weeks: 2}, "2 weeks"},
	}
	for _, c := range cases {
		got, err := FormatFields(en, c.f, Long)
		if err != nil {
			t.Fatalf("FormatFields(%+v): %v", c.f, err)
		}
		if got != c.want {
			t.Errorf("FormatFields(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
	if _, err := FormatFields(en, Fields{Days: 1, Hours: -1}, Long); !errors.Is(err, ErrInvalidFields) {
		t.Errorf("mixed signs: err = %v", err)
	}
}

func TestFormatDigital(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0:00"},
		{61 * time.Second, "1:01"},
		{3600 * time.Second, "1:00:00"},
		{90061 * time.Second, "25:01:01"},
		{1500 * time.Millisecond, "0:01.5"},
		{86400 * time.Second, "24:00:00"},
		{-61 * time.Second, "-1:01"},
		{500 * time.Millisecond, "0:00.5"},
		{123456789 * time.Nanosecond, "0:00.123456789"},
	}
	for _, c := range cases {
		got, err := FormatDigital(en, c.d)
		if err != nil {
			t.Fatalf("FormatDigital(%v): %v", c.d, err)
		}
		if got != c.want {
			t.Errorf("FormatDigital(%v) = %q, want %q", c.d, got, c.want)
		}
	}
	fi := locale.MustParse("fi-FI")
	if got, _ := FormatDigital(fi, 90061*time.Second); got != "25.01.01" {
		t.Errorf("fi digital = %q, want 25.01.01", got)
	}
	ar := locale.MustParse("ar-EG")
	if got, _ := FormatDigital(ar, 61*time.Second); got != "١:٠١" {
		t.Errorf("ar digital = %q", got)
	}
}

func TestFormatDigitalFields(t *testing.T) {
	f, err := New(locale.MustParse("en-US"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.FormatDigitalFields(Fields{Days: 1, Hours: 2, Seconds: 3.25})
	if err != nil {
		t.Fatal(err)
	}
	if want := "26:00:03.25"; got != want {
		t.Errorf("FormatDigitalFields = %q, want %q", got, want)
	}
	if _, err := f.FormatDigitalFields(Fields{Months: 1}); !errors.Is(err, ErrInvalidFields) {
		t.Errorf("months digital: err = %v", err)
	}
}

func TestNewErrors(t *testing.T) {
	if _, err := New(locale.Locale{}); err == nil {
		t.Error("New(zero locale): want error")
	}
	f, err := New(locale.MustParse("en-US"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Format(time.Second, Style(9)); err == nil {
		t.Error("Format(bad style): want error")
	}
}
