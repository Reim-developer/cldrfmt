import com.ibm.icu.number.NumberFormatter;
import com.ibm.icu.text.DecimalFormat;
import com.ibm.icu.text.DecimalFormatSymbols;
import com.ibm.icu.text.ListFormatter;
import com.ibm.icu.text.MeasureFormat;
import com.ibm.icu.text.NumberFormat;
import com.ibm.icu.text.SimpleDateFormat;
import com.ibm.icu.util.Measure;
import com.ibm.icu.util.MeasureUnit;
import com.ibm.icu.util.TimeZone;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Date;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/**
 * Differential oracle for the unit, list, and duration
 * gates.
 *
 * Input lines (tab-separated), output is
 * base64(formatted) or ERR:...:
 *
 *   U  locale width subtype value
 *      MeasureFormat single catalog unit.
 *   C  locale width compoundSpec value
 *      NumberFormatter compound unit. compoundSpec is
 *      "numParts;denParts;constDen" where each part is
 *      "subtype+prefixType+power" (prefixType may be
 *      empty), parts comma-separated.
 *   M  locale width measuresSpec
 *      MeasureFormat.formatMeasures; measuresSpec is
 *      "value:subtype" entries joined by ";".
 *   L  locale type width itemsB64
 *      ListFormatter; items are joined by U+0001
 *      before base64 encoding.
 *   D  locale style nanos
 *      Unit-based duration: decompose per the cldrfmt
 *      specification and format with
 *      MeasureFormat.formatMeasures.
 *   F  locale style fieldsSpec
 *      Unit-based duration from fields "y,mo,w,d,h,m,s"
 *      (s is a double), formatted with formatMeasures.
 *   G  locale patternHms patternMs nanos
 *      Digital duration rendered with SimpleDateFormat
 *      from the CLDR durationUnit patterns supplied by
 *      the harness.
 *
 * Widths and styles are 0=long/wide, 1=short,
 * 2=narrow. List types are 0=and, 1=or, 2=units.
 */
public class Oracle {
    static final MeasureFormat.FormatWidth[] MF_WIDTHS = {
        MeasureFormat.FormatWidth.WIDE,
        MeasureFormat.FormatWidth.SHORT,
        MeasureFormat.FormatWidth.NARROW
    };
    static final NumberFormatter.UnitWidth[] NF_WIDTHS = {
        NumberFormatter.UnitWidth.FULL_NAME,
        NumberFormatter.UnitWidth.SHORT,
        NumberFormatter.UnitWidth.NARROW
    };
    static final ListFormatter.Type[] LIST_TYPES = {
        ListFormatter.Type.AND, ListFormatter.Type.OR, ListFormatter.Type.UNITS
    };
    static final ListFormatter.Width[] LIST_WIDTHS = {
        ListFormatter.Width.WIDE, ListFormatter.Width.SHORT, ListFormatter.Width.NARROW
    };

    static Map<String, MeasureFormat> mfCache = new HashMap<>();
    static Map<String, ListFormatter> lfCache = new HashMap<>();

    static MeasureFormat measureFormat(ULocale loc, int width) {
        String key = loc + "/" + width;
        return mfCache.computeIfAbsent(key,
            k -> MeasureFormat.getInstance(loc, MF_WIDTHS[width]));
    }

    static ListFormatter listFormatter(ULocale loc, int type, int width) {
        String key = loc + "/" + type + "/" + width;
        return lfCache.computeIfAbsent(key,
            k -> ListFormatter.getInstance(loc, LIST_TYPES[type], LIST_WIDTHS[width]));
    }

    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(
            new InputStreamReader(System.in, StandardCharsets.UTF_8));
        StringBuilder out = new StringBuilder();
        String line;
        while ((line = in.readLine()) != null) {
            if (line.isEmpty()) continue;
            String[] f = line.split("\t", -1);
            try {
                String r = run(f);
                out.append(Base64.getEncoder().encodeToString(r.getBytes(StandardCharsets.UTF_8)));
            } catch (Exception e) {
                out.append("ERR:").append(e.getClass().getSimpleName())
                   .append(':').append(String.valueOf(e.getMessage()));
            }
            out.append('\n');
        }
        System.out.print(out);
    }

    static String run(String[] f) {
        ULocale loc = ULocale.forLanguageTag(f[1]);
        switch (f[0]) {
            case "U": {
                MeasureUnit u = MeasureUnit.forIdentifier(f[3]);
                double v = parseValue(f[4]);
                return measureFormat(loc, Integer.parseInt(f[2])).format(new Measure(v, u));
            }
            case "C": {
                MeasureUnit u = buildCompound(f[3]);
                double v = parseValue(f[4]);
                return NumberFormatter.withLocale(loc).unit(u)
                    .unitWidth(NF_WIDTHS[Integer.parseInt(f[2])]).format(v).toString();
            }
            case "M": {
                List<Measure> ms = new ArrayList<>();
                for (String e : f[3].split(";")) {
                    String[] p = e.split(":", 2);
                    ms.add(new Measure(parseValue(p[0]), MeasureUnit.forIdentifier(p[1])));
                }
                return measureFormat(loc, Integer.parseInt(f[2]))
                    .formatMeasures(ms.toArray(new Measure[0]));
            }
            case "L": {
                String joined = new String(Base64.getDecoder().decode(f[4]), StandardCharsets.UTF_8);
                List<String> items = new ArrayList<>();
                if (!joined.isEmpty()) {
                    for (String s : joined.split("\u0001", -1)) items.add(s);
                }
                return listFormatter(loc, Integer.parseInt(f[2]), Integer.parseInt(f[3])).format(items);
            }
            case "D": {
                long nanos = Long.parseLong(f[3]);
                return measureFormat(loc, Integer.parseInt(f[2]))
                    .formatMeasures(decompose(nanos).toArray(new Measure[0]));
            }
            case "F": {
                return measureFormat(loc, Integer.parseInt(f[2]))
                    .formatMeasures(fieldsMeasures(f[3]).toArray(new Measure[0]));
            }
            case "G": {
                return digital(loc, f[2], f[3], Long.parseLong(f[4]));
            }
            default:
                throw new IllegalArgumentException("kind " + f[0]);
        }
    }

    static double parseValue(String s) {
        switch (s) {
            case "NaN": return Double.NaN;
            case "Inf": return Double.POSITIVE_INFINITY;
            case "-Inf": return Double.NEGATIVE_INFINITY;
            default: return Double.parseDouble(s);
        }
    }

    static MeasureUnit buildCompound(String spec) {
        String[] sides = spec.split(";", -1);
        MeasureUnit result = null;
        for (String p : sides[0].split(",")) {
            MeasureUnit part = buildPart(p, 1);
            result = result == null ? part : result.product(part);
        }
        if (!sides[1].isEmpty()) {
            for (String p : sides[1].split(",")) {
                result = result.product(buildPart(p, -1));
            }
        }
        long constDen = Long.parseLong(sides[2]);
        if (constDen > 0) {
            result = result.withConstantDenominator(constDen);
        }
        return result;
    }

    static MeasureUnit buildPart(String spec, int sign) {
        String[] p = spec.split("\\+", -1);
        MeasureUnit u = MeasureUnit.forIdentifier(p[0]);
        if (!p[1].isEmpty()) {
            u = u.withPrefix(MeasureUnit.MeasurePrefix.valueOf(prefixName(p[1])));
        }
        int power = Integer.parseInt(p[2]);
        if (power != 1) {
            u = u.withDimensionality(sign * power);
        } else if (sign < 0) {
            u = u.reciprocal();
        }
        return u;
    }

    static String prefixName(String type) {
        switch (type) {
            case "10p-1": return "DECI";
            case "10p-2": return "CENTI";
            case "10p-3": return "MILLI";
            case "10p-6": return "MICRO";
            case "10p-9": return "NANO";
            case "10p-12": return "PICO";
            case "10p-15": return "FEMTO";
            case "10p-18": return "ATTO";
            case "10p-21": return "ZEPTO";
            case "10p-24": return "YOCTO";
            case "10p-27": return "RONTO";
            case "10p-30": return "QUECTO";
            case "10p1": return "DEKA";
            case "10p2": return "HECTO";
            case "10p3": return "KILO";
            case "10p6": return "MEGA";
            case "10p9": return "GIGA";
            case "10p12": return "TERA";
            case "10p15": return "PETA";
            case "10p18": return "EXA";
            case "10p21": return "ZETTA";
            case "10p24": return "YOTTA";
            case "10p27": return "RONNA";
            case "10p30": return "QUETTA";
            case "1024p1": return "KIBI";
            case "1024p2": return "MEBI";
            case "1024p3": return "GIBI";
            case "1024p4": return "TEBI";
            case "1024p5": return "PEBI";
            case "1024p6": return "EXBI";
            case "1024p7": return "ZEBI";
            case "1024p8": return "YOBI";
            default: throw new IllegalArgumentException("prefix " + type);
        }
    }

    // decompose mirrors the cldrfmt duration
    // decomposition specification.
    static List<Measure> decompose(long nanos) {
        boolean neg = nanos < 0;
        long a = Math.abs(nanos);
        List<Measure> ms = new ArrayList<>();
        final long SEC = 1_000_000_000L;
        if (a > 0 && a < SEC) {
            if (a % 1_000_000L == 0) {
                ms.add(new Measure(a / 1_000_000L, MeasureUnit.MILLISECOND));
            } else if (a % 1_000L == 0) {
                ms.add(new Measure(a / 1_000L, MeasureUnit.MICROSECOND));
            } else {
                ms.add(new Measure(a, MeasureUnit.NANOSECOND));
            }
        } else {
            long days = a / (86400L * SEC);
            a -= days * 86400L * SEC;
            long hours = a / (3600L * SEC);
            a -= hours * 3600L * SEC;
            long minutes = a / (60L * SEC);
            a -= minutes * 60L * SEC;
            double seconds = a / (double) SEC;
            if (days > 0) ms.add(new Measure(days, MeasureUnit.DAY));
            if (hours > 0) ms.add(new Measure(hours, MeasureUnit.HOUR));
            if (minutes > 0) ms.add(new Measure(minutes, MeasureUnit.MINUTE));
            if (seconds > 0 || ms.isEmpty()) ms.add(new Measure(seconds, MeasureUnit.SECOND));
        }
        if (neg && !ms.isEmpty()) {
            Measure m0 = ms.get(0);
            ms.set(0, new Measure(-m0.getNumber().doubleValue(), m0.getUnit()));
        }
        return ms;
    }

    static List<Measure> fieldsMeasures(String spec) {
        String[] p = spec.split(",", -1);
        long[] ints = new long[6];
        for (int i = 0; i < 6; i++) ints[i] = Long.parseLong(p[i]);
        double seconds = Double.parseDouble(p[6]);
        MeasureUnit[] units = {
            MeasureUnit.YEAR, MeasureUnit.MONTH, MeasureUnit.WEEK,
            MeasureUnit.DAY, MeasureUnit.HOUR, MeasureUnit.MINUTE
        };
        List<Measure> ms = new ArrayList<>();
        int sign = 0;
        for (long v : ints) if (v != 0) sign = v > 0 ? 1 : -1;
        if (seconds != 0) sign = seconds > 0 ? 1 : -1;
        for (int i = 0; i < 6; i++) {
            if (ints[i] != 0) ms.add(new Measure(Math.abs(ints[i]), units[i]));
        }
        if (seconds != 0 || ms.isEmpty()) {
            ms.add(new Measure(Math.abs(seconds), MeasureUnit.SECOND));
        }
        if (sign < 0 && !ms.isEmpty()) {
            Measure m0 = ms.get(0);
            ms.set(0, new Measure(-m0.getNumber().doubleValue(), m0.getUnit()));
        }
        return ms;
    }

    // digital renders a digital duration with
    // SimpleDateFormat from the CLDR durationUnit
    // patterns: total hours (quoted literal when 24 or
    // more), minutes and seconds from the pattern, and
    // fractional seconds appended with the locale
    // decimal separator.
    static String digital(ULocale loc, String hms, String ms, long nanos) {
        boolean neg = nanos < 0;
        long a = Math.abs(nanos);
        long totalSeconds = a / 1_000_000_000L;
        long fracNanos = a % 1_000_000_000L;
        long hours = totalSeconds / 3600;
        String pattern = hours > 0 ? hms : ms;
        // Convert the duration pattern to a date pattern:
        // h becomes H (0-23); total hours beyond 23 are
        // substituted as a quoted literal.
        String datePattern;
        long millis;
        if (hours >= 24) {
            DecimalFormat nf = (DecimalFormat) NumberFormat.getInstance(loc);
            nf.applyPattern("0");
            String hoursStr = nf.format(hours);
            datePattern = replaceRun(pattern, 'h', "'" + hoursStr + "'");
            millis = (totalSeconds % 3600) * 1000L;
        } else {
            datePattern = replaceRunWidth(pattern, 'h', 'H');
            millis = totalSeconds * 1000L;
        }
        SimpleDateFormat df = new SimpleDateFormat(datePattern, loc);
        df.setTimeZone(TimeZone.getTimeZone("UTC"));
        String out = df.format(new Date(millis));
        if (fracNanos > 0) {
            DecimalFormatSymbols sym = DecimalFormatSymbols.getInstance(loc);
            String frac = String.format("%09d", fracNanos);
            frac = frac.replaceAll("0+$", "");
            StringBuilder locFrac = new StringBuilder();
            char zero = sym.getZeroDigit();
            for (char c : frac.toCharArray()) {
                locFrac.append((char) (zero + (c - '0')));
            }
            out = out + sym.getDecimalSeparator() + locFrac;
        }
        if (neg) {
            // The locale minus sign as ICU renders it,
            // including any bidi marks in the CLDR
            // minusSign symbol: the prefix of a formatted
            // negative number before the positive form.
            // NumberFormatter carries the full minusSign
            // symbol; a DecimalFormat with an applied
            // pattern drops its bidi marks.
            String negOne = NumberFormatter.withLocale(loc).format(-1).toString();
            String one = NumberFormatter.withLocale(loc).format(1).toString();
            int idx = negOne.indexOf(one);
            String prefix = idx >= 0 ? negOne.substring(0, idx) : "-";
            out = prefix + out;
        }
        return out;
    }

    static String replaceRunWidth(String pattern, char from, char to) {
        StringBuilder b = new StringBuilder();
        for (char c : pattern.toCharArray()) {
            b.append(c == from ? to : c);
        }
        return b.toString();
    }

    static String replaceRun(String pattern, char field, String replacement) {
        StringBuilder b = new StringBuilder();
        int i = 0;
        while (i < pattern.length()) {
            char c = pattern.charAt(i);
            if (c == field) {
                while (i < pattern.length() && pattern.charAt(i) == field) i++;
                b.append(replacement);
            } else {
                b.append(c);
                i++;
            }
        }
        return b.toString();
    }
}
