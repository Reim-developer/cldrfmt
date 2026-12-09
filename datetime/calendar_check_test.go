package datetime

import "testing"

func TestEngineSpotChecks(t *testing.T) {
	// Hebrew new years: 5783 2022-09-26, 5784 2023-09-16, 5785 2024-10-03, 5787 2026-09-12.
	for y, want := range map[int]int64{5783: 2459849, 5784: 2460204, 5785: 2460587, 5787: 2461296} {
		if got := hebrewNewYear(y); got != want {
			t.Errorf("hebrewNewYear(%d) = %d, want %d", y, got, want)
		}
	}
	// Hebrew year lengths 5783..5792.
	wantLens := []int{355, 383, 355, 354, 385, 355, 354, 383, 355, 354}
	for i, w := range wantLens {
		if got := hebrewYearLength(5783 + i); got != w {
			t.Errorf("hebrewYearLength(%d) = %d, want %d", 5783+i, got, w)
		}
	}
	// Persian: 1403-01-01 = 2024-03-20 (JDN 2460390), leap years 1395,1399,1403,1408,1412.
	if got := persianYearStart(1403); got != 2460390 {
		t.Errorf("persianYearStart(1403) = %d, want 2460390", got)
	}
	for _, y := range []int{1395, 1399, 1403, 1408, 1412} {
		if !persianLeap(y) {
			t.Errorf("persianLeap(%d) = false", y)
		}
	}
	// Hybrid cutover: 1582-10-04 Julian followed by 1582-10-15 Gregorian.
	if hybridJDN(1582, 10, 15)-hybridJDN(1582, 10, 4) != 1 {
		t.Errorf("cutover adjacency broken")
	}
	if y, m, d := hybridFromJDN(gregorianCutoverJDN - 1); y != 1582 || m != 10 || d != 4 {
		t.Errorf("hybridFromJDN(cutover-1) = %d-%d-%d", y, m, d)
	}
	// 1500-06-15 proleptic Gregorian is hybrid Jun 5.
	jdn := gregorianJDN(1500, 6, 15)
	if y, m, d := hybridFromJDN(jdn); y != 1500 || m != 6 || d != 5 {
		t.Errorf("hybrid 1500-06-15 = %d-%d-%d", y, m, d)
	}
	// Japanese era boundary: 2019-04-30 Heisei 31, 2019-05-01 Reiwa 1.
	jp := engineFor("japanese")
	f := jp.fieldsFromJDN(gregorianJDN(2019, 4, 30))
	if f.era != 235 || f.year != 31 {
		t.Errorf("2019-04-30 era/year = %d/%d", f.era, f.year)
	}
	f = jp.fieldsFromJDN(gregorianJDN(2019, 5, 1))
	if f.era != 236 || f.year != 1 {
		t.Errorf("2019-05-01 era/year = %d/%d", f.era, f.year)
	}
	// Meiji start 1868-10-23; 1868-10-22 is AD 1868.
	f = jp.fieldsFromJDN(hybridJDN(1868, 10, 22))
	if f.era != 1 || f.year != 1868 {
		t.Errorf("1868-10-22 era/year = %d/%d", f.era, f.year)
	}
	// Chinese: 2026-02-17 is new year (EXT 2026, year 43, era 78).
	cn := engineFor("chinese")
	f = cn.fieldsFromJDN(gregorianJDN(2026, 2, 17))
	if f.extYear != 2026 || f.year != 43 || f.era != 78 || f.month != 0 || f.day != 1 {
		t.Errorf("chinese 2026-02-17 = %+v", f)
	}
	// Chinese 2023 leap month 2: 2023-03-22 is leap month 2 day 1 (EXT 2023).
	f = cn.fieldsFromJDN(gregorianJDN(2023, 3, 22))
	if f.extYear != 2023 || f.month != 1 || !f.leapMonth || f.day != 1 {
		t.Errorf("chinese 2023-03-22 = %+v", f)
	}
	// Umalqura: 1300-01-01 = 1882-11-12.
	um := engineFor("islamic-umalqura")
	if got := um.yearStartJDN(1300); got != gregorianJDN(1882, 11, 12) {
		t.Errorf("umalqura 1300 start = %d", got)
	}
	// Islamic civil epoch: 1-01-01 = JDN 1948440.
	ic := engineFor("islamic-civil")
	if got := ic.yearStartJDN(1); got != 1948440 {
		t.Errorf("islamic civil epoch = %d", got)
	}
	// Indian: Saka 1946 starts 2024-03-21, 1947 starts 2025-03-22.
	ind := engineFor("indian")
	if got := ind.yearStartJDN(1946); got != gregorianJDN(2024, 3, 21) {
		t.Errorf("indian 1946 start = %d", got)
	}
	if got := ind.yearStartJDN(1947); got != gregorianJDN(2025, 3, 22) {
		t.Errorf("indian 1947 start = %d", got)
	}
	// Coptic: EXT 1741-01-01 = 2024-09-11.
	cop := engineFor("coptic")
	if got := cop.yearStartJDN(1741); got != gregorianJDN(2024, 9, 11) {
		t.Errorf("coptic 1741 start = %d want %d", got, gregorianJDN(2024, 9, 11))
	}
	// Ethiopic: 2017-01-01 = 2024-09-11.
	eth := engineFor("ethiopic")
	if got := eth.yearStartJDN(2017); got != gregorianJDN(2024, 9, 11) {
		t.Errorf("ethiopic 2017 start = %d", got)
	}
	// Buddhist: 2026-01-01 -> year 2569.
	bud := engineFor("buddhist")
	f = bud.fieldsFromJDN(gregorianJDN(2026, 1, 1))
	if f.year != 2569 || f.era != 0 {
		t.Errorf("buddhist 2026 = %d/%d", f.era, f.year)
	}
	// ROC: 2026 -> 115.
	roc := engineFor("roc")
	f = roc.fieldsFromJDN(gregorianJDN(2026, 1, 1))
	if f.era != 1 || f.year != 115 {
		t.Errorf("roc 2026 = %d/%d", f.era, f.year)
	}
}
