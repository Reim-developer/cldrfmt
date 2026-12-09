package list

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
)

func TestFormat(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		typ   Type
		width Width
		items []string
		want  string
	}{
		{And, Wide, nil, ""},
		{And, Wide, []string{"a"}, "a"},
		{And, Wide, []string{"a", "b"}, "a and b"},
		{And, Wide, []string{"a", "b", "c"}, "a, b, and c"},
		{And, Wide, []string{"a", "b", "c", "d"}, "a, b, c, and d"},
		{And, Wide, []string{"", "b"}, " and b"},
		{And, Short, []string{"a", "b", "c"}, "a, b, & c"},
		{And, Narrow, []string{"a", "b", "c"}, "a, b, c"},
		{Or, Wide, []string{"a", "b", "c"}, "a, b, or c"},
		{Units, Wide, []string{"a", "b", "c"}, "a, b, c"},
		{Units, Narrow, []string{"a", "b", "c"}, "a b c"},
	}
	for _, c := range cases {
		got, err := Format(en, c.typ, c.width, c.items)
		if err != nil {
			t.Fatalf("Format(%v, %v, %q): %v", c.typ, c.width, c.items, err)
		}
		if got != c.want {
			t.Errorf("Format(%v, %v, %q) = %q, want %q", c.typ, c.width, c.items, got, c.want)
		}
	}
}

func TestFormatLocales(t *testing.T) {
	cases := []struct {
		tag   string
		typ   Type
		width Width
		items []string
		want  string
	}{
		{"de-DE", And, Wide, []string{"a", "b", "c"}, "a, b und c"},
		{"de-DE", Units, Wide, []string{"a", "b"}, "a, b"},
		{"de-DE", Units, Wide, []string{"a", "b", "c"}, "a, b und c"},
		{"fr-FR", And, Wide, []string{"a", "b", "c"}, "a, b et c"},
		{"ja-JP", And, Wide, []string{"a", "b", "c"}, "a、b、c"},
		{"ru-RU", Units, Wide, []string{"a", "b", "c"}, "a b c"},
	}
	for _, c := range cases {
		got, err := Format(locale.MustParse(c.tag), c.typ, c.width, c.items)
		if err != nil {
			t.Fatalf("Format(%s): %v", c.tag, err)
		}
		if got != c.want {
			t.Errorf("Format(%s, %v, %v, %q) = %q, want %q", c.tag, c.typ, c.width, c.items, got, c.want)
		}
	}
}

func TestNewErrors(t *testing.T) {
	en := locale.MustParse("en-US")
	if _, err := New(locale.Locale{}, And, Wide); err == nil {
		t.Error("New(zero locale): want error")
	}
	if _, err := New(en, Type(9), Wide); err == nil {
		t.Error("New(bad type): want error")
	}
	if _, err := New(en, And, Width(9)); err == nil {
		t.Error("New(bad width): want error")
	}
}

func TestAppendFormat(t *testing.T) {
	f, err := New(locale.MustParse("en-US"), And, Wide)
	if err != nil {
		t.Fatal(err)
	}
	got := f.AppendFormat([]byte("x:"), []string{"a", "b", "c"})
	if want := "x:a, b, and c"; string(got) != want {
		t.Errorf("AppendFormat = %q, want %q", got, want)
	}
	if f.Locale().Tag() != "en-US" || f.Type() != And || f.Width() != Wide {
		t.Errorf("accessors: %v %v %v", f.Locale(), f.Type(), f.Width())
	}
}
