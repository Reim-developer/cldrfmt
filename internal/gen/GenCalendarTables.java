// GenCalendarTables generates the data-driven calendar tables embedded in
// internal/cldrdata/caltables.go from the ICU4J oracle:
//
//   - chinese: extended years -10000..20000 (new-year JDN + month structure)
//   - islamic and islamic-rgsa: AH -10000..20000 (month-length masks)
//   - islamic-umalqura: AH 1300..1600 (month-length masks)
//
// Usage: java -cp icu4j.jar GenCalendarTables <output.go>
//
// The generator verifies internal consistency (month lengths sum to the
// distance between consecutive new years) and reports whether islamic and
// islamic-rgsa agree over the full generated range.
import com.ibm.icu.util.Calendar;
import com.ibm.icu.util.ULocale;
import java.io.FileWriter;
import java.io.IOException;
import java.io.PrintWriter;
import java.util.ArrayList;
import java.util.List;

public class GenCalendarTables {
    static final int CHINESE_MIN = -10000;
    static final int CHINESE_MAX = 20000;
    static final int ISLAMIC_MIN = -10000;
    static final int ISLAMIC_MAX = 20000;
    static final int UMALQURA_MIN = 1300;
    static final int UMALQURA_MAX = 1600;

    static long jdnOf(Calendar cal) {
        long ms = cal.getTimeInMillis();
        return Math.floorDiv(ms, 86400000L) + 2440588L;
    }

    static Calendar calFor(String calName) {
        Calendar c = Calendar.getInstance(ULocale.forLanguageTag("en-u-ca-" + calName));
        c.setTimeZone(com.ibm.icu.util.TimeZone.getTimeZone("UTC"));
        return c;
    }

    // Chinese: per-year [newYearJDN, packedMonths, monthLengthSum] where
    // packedMonths bits 0..11 mark 30-day months, bits 12..15 hold
    // leapMonth+1 (0 = none), bit 16 marks a 30-day leap month.
    static List<long[]> genChinese() {
        Calendar cal = calFor("chinese");
        List<long[]> out = new ArrayList<>();
        for (int y = CHINESE_MIN; y <= CHINESE_MAX; y++) {
            cal.clear();
            cal.set(Calendar.EXTENDED_YEAR, y);
            cal.set(Calendar.MONTH, 0);
            cal.set(Calendar.DAY_OF_MONTH, 1);
            cal.set(Calendar.IS_LEAP_MONTH, 0);
            long jdn = jdnOf(cal);
            if (cal.get(Calendar.EXTENDED_YEAR) != y || cal.get(Calendar.MONTH) != 0
                    || cal.get(Calendar.DAY_OF_MONTH) != 1) {
                throw new IllegalStateException("chinese new year mismatch for EXT " + y);
            }
            int mask = 0;
            int sum = 0;
            for (int m = 0; m < 12; m++) {
                cal.clear();
                cal.set(Calendar.EXTENDED_YEAR, y);
                cal.set(Calendar.MONTH, m);
                cal.set(Calendar.DAY_OF_MONTH, 1);
                cal.set(Calendar.IS_LEAP_MONTH, 0);
                cal.getTimeInMillis();
                int len = cal.getActualMaximum(Calendar.DAY_OF_MONTH);
                if (len == 30) mask |= 1 << m;
                else if (len != 29) throw new IllegalStateException("chinese month len " + len);
                sum += len;
            }
            int leapIdx = -1;
            int leapLen = 0;
            for (int m = 0; m < 12; m++) {
                cal.clear();
                cal.set(Calendar.EXTENDED_YEAR, y);
                cal.set(Calendar.MONTH, m);
                cal.set(Calendar.DAY_OF_MONTH, 1);
                cal.set(Calendar.IS_LEAP_MONTH, 1);
                cal.getTimeInMillis();
                if (cal.get(Calendar.IS_LEAP_MONTH) == 1 && cal.get(Calendar.MONTH) == m
                        && cal.get(Calendar.EXTENDED_YEAR) == y) {
                    if (leapIdx >= 0) throw new IllegalStateException("two leap months EXT " + y);
                    leapIdx = m;
                    leapLen = cal.getActualMaximum(Calendar.DAY_OF_MONTH);
                    sum += leapLen;
                }
            }
            int packed = mask | ((leapIdx + 1) << 12) | ((leapLen == 30 ? 1 : 0) << 16);
            out.add(new long[]{jdn, packed, sum});
        }
        for (int i = 0; i + 1 < out.size(); i++) {
            long delta = out.get(i + 1)[0] - out.get(i)[0];
            if (delta != out.get(i)[2]) {
                throw new IllegalStateException("chinese year length mismatch EXT " + (CHINESE_MIN + i)
                        + ": delta " + delta + " sum " + out.get(i)[2]);
            }
        }
        return out;
    }

    // Islamic family: per-year [yearStartJDN, month30Mask, monthLengthSum].
    static List<long[]> genIslamic(String calName, int min, int max) {
        Calendar cal = calFor(calName);
        List<long[]> out = new ArrayList<>();
        for (int y = min; y <= max; y++) {
            cal.clear();
            cal.set(Calendar.YEAR, y);
            cal.set(Calendar.MONTH, 0);
            cal.set(Calendar.DAY_OF_MONTH, 1);
            long jdn = jdnOf(cal);
            if (cal.get(Calendar.YEAR) != y || cal.get(Calendar.MONTH) != 0
                    || cal.get(Calendar.DAY_OF_MONTH) != 1) {
                throw new IllegalStateException(calName + " year start mismatch AH " + y);
            }
            int mask = 0;
            int sum = 0;
            for (int m = 0; m < 12; m++) {
                cal.clear();
                cal.set(Calendar.YEAR, y);
                cal.set(Calendar.MONTH, m);
                cal.set(Calendar.DAY_OF_MONTH, 1);
                cal.getTimeInMillis();
                int len = cal.getActualMaximum(Calendar.DAY_OF_MONTH);
                if (len == 30) mask |= 1 << m;
                else if (len != 29) throw new IllegalStateException(calName + " month len " + len);
                sum += len;
            }
            out.add(new long[]{jdn, mask, sum});
        }
        for (int i = 0; i + 1 < out.size(); i++) {
            long delta = out.get(i + 1)[0] - out.get(i)[0];
            if (delta != out.get(i)[2]) {
                throw new IllegalStateException(calName + " year length mismatch AH " + (min + i)
                        + ": delta " + delta + " sum " + out.get(i)[2]);
            }
        }
        return out;
    }

    static void emitInts(PrintWriter w, String name, String typ, List<String> vals) {
        w.printf("var %s = []%s{\n", name, typ);
        for (int i = 0; i < vals.size(); i += 8) {
            w.print("\t");
            for (int j = i; j < Math.min(i + 8, vals.size()); j++) {
                w.print(vals.get(j));
                w.print(", ");
            }
            w.println();
        }
        w.println("}");
        w.println();
    }

    public static void main(String[] args) throws IOException {
        List<long[]> chinese = genChinese();
        System.err.println("chinese done: EXT " + CHINESE_MIN + ".." + CHINESE_MAX
                + " baseJDN=" + chinese.get(0)[0]);
        long j2023 = chinese.get(2023 - CHINESE_MIN)[0];
        if (j2023 != 2459967L) throw new IllegalStateException("EXT2023 JDN " + j2023);

        List<long[]> islamic = genIslamic("islamic", ISLAMIC_MIN, ISLAMIC_MAX);
        List<long[]> rgsa = genIslamic("islamic-rgsa", ISLAMIC_MIN, ISLAMIC_MAX);
        int rgsaDiffs = 0;
        for (int i = 0; i < islamic.size(); i++) {
            if (islamic.get(i)[0] != rgsa.get(i)[0] || islamic.get(i)[1] != rgsa.get(i)[1]) rgsaDiffs++;
        }
        System.err.println("islamic vs rgsa differing years: " + rgsaDiffs + " of " + islamic.size());

        List<long[]> umalqura = genIslamic("islamic-umalqura", UMALQURA_MIN, UMALQURA_MAX);
        System.err.println("umalqura done: baseJDN=" + umalqura.get(0)[0]);

        try (PrintWriter w = new PrintWriter(new FileWriter(args[0]))) {
            w.println("// Code generated by internal/gen/GenCalendarTables.java from ICU4J 79.1. DO NOT EDIT.");
            w.println();
            w.println("package cldrdata");
            w.println();
            w.println("// Data-driven calendar tables. Ranges are inclusive.");
            w.println("//");
            w.println("// Chinese months are packed per extended year: bits 0..11 mark");
            w.println("// 30-day months, bits 12..15 hold leapMonth+1 (0 = no leap month),");
            w.println("// bit 16 marks a 30-day leap month. New-year JDNs are stored as");
            w.println("// deltas from ChineseBaseJDN (first entry) and each previous year.");
            w.println("// Islamic months are packed as a 12-bit mask of 30-day months;");
            w.println("// a year's length is 348 + popcount(mask).");
            w.println();
            w.printf("const ChineseMinYear = %d\n", CHINESE_MIN);
            w.printf("const ChineseMaxYear = %d\n", CHINESE_MAX);
            w.printf("const ChineseBaseJDN = %d\n\n", chinese.get(0)[0]);
            List<String> deltas = new ArrayList<>();
            List<String> packed = new ArrayList<>();
            for (int i = 0; i < chinese.size(); i++) {
                long d = i == 0 ? 0 : chinese.get(i)[0] - chinese.get(i - 1)[0];
                deltas.add(Long.toString(d));
                packed.add(String.format("0x%05x", chinese.get(i)[1]));
            }
            emitInts(w, "ChineseYearDelta", "uint16", deltas);
            emitInts(w, "ChineseYearMonths", "uint32", packed);

            w.printf("const IslamicMinYear = %d\n", ISLAMIC_MIN);
            w.printf("const IslamicMaxYear = %d\n", ISLAMIC_MAX);
            w.printf("const IslamicBaseJDN = %d\n\n", islamic.get(0)[0]);
            List<String> imasks = new ArrayList<>();
            for (long[] e : islamic) imasks.add(String.format("0x%03x", e[1]));
            emitInts(w, "IslamicYearMonths", "uint16", imasks);
            if (rgsaDiffs > 0) {
                w.printf("const IslamicRGSABaseJDN = %d\n\n", rgsa.get(0)[0]);
                List<String> rmasks = new ArrayList<>();
                for (long[] e : rgsa) rmasks.add(String.format("0x%03x", e[1]));
                emitInts(w, "IslamicRGSAYearMonths", "uint16", rmasks);
            }

            w.printf("const UmalquraMinYear = %d\n", UMALQURA_MIN);
            w.printf("const UmalquraMaxYear = %d\n", UMALQURA_MAX);
            w.printf("const UmalquraBaseJDN = %d\n\n", umalqura.get(0)[0]);
            List<String> umasks = new ArrayList<>();
            for (long[] e : umalqura) umasks.add(String.format("0x%03x", e[1]));
            emitInts(w, "UmalquraYearMonths", "uint16", umasks);
        }
        System.err.println("wrote " + args[0]);
    }
}
