package datetime_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestBestPattern(t *testing.T) {
	cases := []struct{ tag, skeleton, want string }{
		{"en-US", "yMd", "M/d/y"},
		{"en-US", "yMMMd", "MMM d, y"},
		{"en-US", "yMMMMd", "MMMM d, y"},
		{"en-US", "Md", "M/d"},
		{"en-US", "yM", "M/y"},
		{"en-US", "yd", "y ('day': d)"},
		{"en-US", "Hm", "HH:mm"},
		{"en-US", "Hms", "HH:mm:ss"},
		{"en-US", "HmsSSS", "HH:mm:ss.SSS"},
		{"en-US", "jms", "h:mm:ss\u202fa"},
		{"en-US", "Jm", "hh:mm"},
		{"en-US", "J", "hh"},
		{"en-US", "j", "h\u202fa"},
		{"en-US", "yQQQ", "QQQ y"},
		{"en-US", "QQQ", "QQQ"},
		{"en-US", "yQ", "QQQ y"},
		{"en-US", "yQQQQQ", "QQQQQ y"},
		{"en-US", "yqMd", "M/d/y ('quarter': q)"},
		{"en-US", "yMMMMQQQ", "QQQ y ('month': LLLL)"},
		{"en-US", "Qd", "Q ('day': d)"},
		{"en-US", "yQd", "QQQ y ('day': d)"},
		{"en-US", "w", "w"},
		{"en-US", "Ew", "ccc, w"},
		{"en-US", "yE", "ccc, y"},
		{"en-US", "ME", "ccc, L"},
		{"en-US", "yME", "ccc, M/y"},
		{"en-US", "yEd", "d EEE y"},
		{"en-US", "E", "ccc"},
		{"en-US", "EEEEE", "ccccc"},
		{"en-US", "e", "c"},
		{"en-US", "yMdE", "EEE, M/d/y"},
		{"en-US", "yMdEEEE", "EEEE, M/d/y"},
		{"en-US", "yMde", "e, M/d/y"},
		{"en-US", "yMdc", "e, M/d/y"},
		{"en-US", "yMdee", "ee, M/d/y"},
		{"en-US", "yMdeee", "EEE, M/d/y"},
		{"en-US", "yeeee", "cccc, y"},
		{"en-US", "yMdHm", "M/d/y, HH:mm"},
		{"en-US", "yMMMMdHm", "MMMM d, y 'at' HH:mm"},
		{"en-US", "yMMMdHm", "MMM d, y, HH:mm"},
		{"en-US", "yMdHms", "M/d/y, HH:mm:ss"},
		{"en-US", "Hmz", "HH:mm z"},
		{"en-US", "Hmzzzz", "HH:mm zzzz"},
		{"en-US", "HmO", "HH:mm O"},
		{"en-US", "HmV", "HH:mm V"},
		{"en-US", "Hmv", "HH:mm v"},
		{"en-US", "Hmvv", "HH:mm vv"},
		{"en-US", "yMdz", "M/d/y, z"},
		{"en-US", "Ez", "ccc, z"},
		{"en-US", "GHm", "G, HH:mm"},
		{"en-US", "GyMd", "M/d/y G"},
		{"en-US", "GGyMd", "M/d/y GG"},
		{"en-US", "MMMMM", "LLLLL"},
		{"en-US", "MMMMMM", "LLLLLL"},
		{"en-US", "yyMMdd", "MM/dd/yy"},
		{"en-US", "yyyyMMMMdd", "MMMM dd, yyyy"},
		{"en-US", "yyyy", "yyyy"},
		{"en-US", "yy", "’yy"},
		{"en-US", "dd", "dd"},
		{"en-US", "ddd", "d"},
		{"en-US", "yMddd", "MMM ddd, y"},
		{"en-US", "yMdddd", "MMM dddd, y"},
		{"en-US", "yMMddd", "MMM ddd, y"},
		{"en-US", "Mddd", "MMM ddd"},
		{"en-US", "hmmss", "h:mm:ss\u202fa"},
		{"en-US", "H", "HH"},
		{"en-US", "HHH", "HH"},
		{"en-US", "hh", "h\u202fa"},
		{"en-US", "K", "h\u202fa"},
		{"en-US", "k", "HH"},
		{"en-US", "Km", "h:mm\u202fa"},
		{"en-US", "Ha", "HH"},
		{"en-US", "Hma", "HH:mm"},
		{"en-US", "Hs", "HH ('second': s)"},
		{"en-US", "HmS", "HH:mm:ss.S"},
		{"en-US", "mS", "mm:ss.S"},
		{"en-US", "sS", "s.S"},
		{"en-US", "HS", "HH \u251c'F14': S\u2524"},
		{"en-US", "AS", "S ('second': A)"},
		{"en-US", "HA", "HH ('second': A)"},
		{"en-US", "mA", "mm:AA"},
		{"en-US", "HmA", "HH:mm:AA"},
		{"en-US", "AA", "A"},
		{"en-US", "yD", "y \u251c'day of year': D\u2524"},
		{"en-US", "yDD", "y \u251c'day of year': DD\u2524"},
		{"en-US", "HmW", "W, HH:mm"},
		{"en-US", "HmF", "F, HH:mm"},
		{"en-US", "u", "y"},
		{"en-US", "uu", "’yy"},
		{"en-US", "Y", "Y"},
		{"en-US", "YY", "’YY"},
		{"en-US", "r", "y"},
		{"en-US", "g", "g"},
		{"en-US", "gy", "y ('day': g)"},
		{"en-US", "yLd", "M/d/y"},
		{"en-US", "L", "L"},
		{"en-US", "LLLL", "LLLL"},
		{"en-US", "M", "L"},
		{"en-US", "MM", "LL"},
		{"en-US", "q", "q"},
		{"en-US", "yqqq", "qqq y"},
		{"en-US", "a", "a"},
		{"en-US", "aa", "aa"},
		{"en-US", "b", "b"},
		{"en-US", "hbb", "h\u202fbb"},
		{"en-US", "Bh", "h B"},
		{"en-US", "BBh", "h BB"},
		{"en-US", "yMdBhms", "M/d/y, h:mm:ss B"},
		{"en-US", "ms", "mm:ss"},
		{"en-US", "m", "m"},
		{"en-US", "mm", "m"},
		{"en-US", "ss", "s"},
		{"en-US", "am", "a ('minute': m)"},
		{"en-US", "ma", "a ('minute': m)"},
		{"en-US", "yMw", "M/y ('week': w)"},
		{"en-US", "yMdw", "M/d/y ('week': w)"},
		{"en-US", "yMdEw", "EEE, M/d/y ('week': w)"},
		{"en-US", "", ""},
		{"en-US", "yMd ", "M/d/y"},
		{"de-DE", "yMd", "d.M.y"},
		{"de-DE", "yMdHm", "d.M.y, HH:mm"},
		{"de-DE", "yMMMMdHm", "d. MMMM y 'um' HH:mm"},
		{"de-DE", "jms", "HH:mm:ss"},
		{"de-DE", "j", "HH 'Uhr'"},
		{"de-DE", "yMddd", "d.M.y"},
		{"de-DE", "yEd", "y EEE, d."},
		{"de-DE", "yD", "y \u251c'Tag des Jahres': D\u2524"},
		{"fr-FR", "yMdHm", "dd/MM/y HH:mm"},
		{"fr-FR", "yMMMdHm", "d MMM y, HH:mm"},
		{"fr-FR", "yMMMMdHm", "d MMMM y 'à' HH:mm"},
		{"fr-FR", "yQQQQHm", "QQQQ y HH:mm"},
		{"fr-FR", "yMddd", "ddd MMM y"},
		{"fr-FR", "GEHm", "EEE G HH:mm"},
		{"es-ES", "yMMMMdHm", "d 'de' MMMM 'de' y 'a' 'las' H:mm"},
		{"es-ES", "yMMMMdEEEEHm", "EEEE, d 'de' MMMM 'de' y, H:mm"},
		{"es-ES", "HH", "H"},
		{"ja-JP", "yMdHm", "y/M/d H:mm"},
		{"ja-JP", "jms", "H:mm:ss"},
		{"ja-JP", "Km", "aK:mm"},
		{"ja-JP", "h", "aK時"},
		{"ja-JP", "yy", "yy年"},
		{"ja-JP", "yEd", "y年 d日(EEE)"},
		{"ja-JP", "HmE", "H:mm (EEE)"},
		{"vi-VN", "yMdHm", "H:mm d/M/y"},
		{"vi-VN", "yMMMMdHm", "'lúc' H:mm d MMMM y"},
		{"en-GB", "yMd", "dd/MM/y"},
		{"ar-EG", "jms", "h:mm:ss a"},
		{"ar-EG", "J", "hh"},
	}
	for _, c := range cases {
		got, err := datetime.BestPattern(locale.MustParse(c.tag), c.skeleton)
		if err != nil {
			t.Errorf("BestPattern(%s, %q): %v", c.tag, c.skeleton, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", c.tag, c.skeleton, got, c.want)
		}
	}
}

func TestBestPatternErrors(t *testing.T) {
	loc := locale.MustParse("en-US")
	bad := []string{
		"p", "yMdp", "yY", "hH", "Eec", "ML", "zZ", "aB", "Khm",
		"yMy", "sA", "HmsA", "ja", "jB", "jH", "Yu", "gMd", "hba",
		"jC", "Ca", "yw", "Yw", "MMMMW", "MMW", "yQw", "yEw",
	}
	for _, s := range bad {
		_, err := datetime.BestPattern(loc, s)
		if !errors.Is(err, datetime.ErrInvalidSkeleton) {
			t.Errorf("BestPattern(%q): err = %v, want ErrInvalidSkeleton", s, err)
		}
		var se *datetime.SkeletonError
		if !errors.As(err, &se) {
			t.Errorf("BestPattern(%q): err type %T, want *SkeletonError", s, err)
		}
	}
	if _, err := datetime.BestPattern(locale.Locale{}, "yMd"); err == nil {
		t.Error("BestPattern with zero Locale: want error")
	}
}

func TestCompileSkeleton(t *testing.T) {
	tm := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	f, err := datetime.CompileSkeleton(locale.MustParse("en-US"), "yMMMdHm")
	if err != nil {
		t.Fatal(err)
	}
	if f.Pattern() != "MMM d, y, HH:mm" {
		t.Errorf("Pattern() = %q, want %q", f.Pattern(), "MMM d, y, HH:mm")
	}
	if got := f.Format(tm); got != "Dec 9, 2026, 15:04" {
		t.Errorf("Format = %q, want %q", got, "Dec 9, 2026, 15:04")
	}
}

func TestHostileSkeletons(t *testing.T) {
	loc := locale.MustParse("en-US")
	skeletons := []string{
		"", "'", "''", "'''", "y", "yyyyyyyyyyyyyyyyyyyy",
		"SSSSSSSSSSSSSSSSSSSS", "MMMMMMMMMM", "zzzzzzzz",
		"'yMd'", "yMd''MM", "\x00yMd", "yMd\xffMM", "123",
		"EEEEEEEEEEEEEEEEEEEE", "XXXXXXXXXXXXXXXXXXXX",
		"yMdHmszZOVXx", "GGGGGGGGGG", "jjjjjj", "JJJJJJ",
	}
	for _, s := range skeletons {
		_, _ = datetime.BestPattern(loc, s) // must not panic
		_, _ = datetime.CompileSkeleton(loc, s)
	}
}

func FuzzBestPattern(f *testing.F) {
	seeds := []string{
		"yMd", "yMMMdHms", "jms", "yQQQ", "HmsSSS", "yMdEEEE",
		"GyMd", "Hmv", "yMMMMdHm", "yw", "MMMMW", "yY", "p",
		"'quoted'", "''", "yMdHmzzzz", "Ew", "yD", "HS", "mA",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	loc := locale.MustParse("en-US")
	f.Fuzz(func(t *testing.T, skeleton string) {
		pattern, err := datetime.BestPattern(loc, skeleton)
		if err != nil {
			return
		}
		fm, err := datetime.Compile(loc, pattern)
		if err != nil {
			return
		}
		_ = fm.Format(time.Date(2026, 6, 15, 12, 30, 45, 123456789, time.UTC))
	})
}

func BenchmarkBestPattern(b *testing.B) {
	loc := locale.MustParse("en-US")
	skeletons := []string{"yMd", "yMMMdHms", "yMMMMdEEEEHm", "jms", "yQQQ", "HmsSSS", "yMdHmzzzz"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range skeletons {
			if _, err := datetime.BestPattern(loc, s); err != nil {
				b.Fatal(err)
			}
		}
	}
}
