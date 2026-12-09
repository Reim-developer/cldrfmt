import com.ibm.icu.text.DateFormat;
import com.ibm.icu.text.SimpleDateFormat;
import com.ibm.icu.util.Calendar;
import com.ibm.icu.util.TimeZone;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.text.ParsePosition;
import java.util.Base64;
import java.util.Date;

/**
 * Differential oracle for the calendar gate.
 *
 * Format input lines (tab-separated):
 *   localeTag \t calendar \t kind \t spec \t epochMillis \t zoneId
 * kind P: spec is the base64-encoded LDML pattern.
 * kind D/T: spec is a style index (0=FULL..3=SHORT).
 * kind DT: spec is "dateStyle,timeStyle".
 * calendar is a BCP 47 calendar name, or "-" for the
 * locale default calendar.
 * Output: base64(formatted) \t offsetMillis \t OK|ERR:...
 *
 * Parse input lines:
 *   localeTag \t calendar \t P \t patternB64 \t inputB64 \t zoneId
 *   localeTag \t calendar \t PS \t styleIndex \t inputB64 \t zoneId
 * Output: OK \t index(UTF-16 units) \t epochMillis
 *      or FAIL \t errorIndex
 */
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(
            new InputStreamReader(System.in, StandardCharsets.UTF_8));
        StringBuilder out = new StringBuilder();
        String line;
        while ((line = in.readLine()) != null) {
            if (line.isEmpty()) continue;
            String[] f = line.split("\t", -1);
            try {
                out.append(run(f));
            } catch (Exception e) {
                out.append("\t0\tERR:").append(e.getClass().getSimpleName())
                   .append(':').append(String.valueOf(e.getMessage()));
            }
            out.append('\n');
        }
        System.out.print(out);
    }

    static ULocale localeOf(String tag, String calendar) {
        if (calendar.equals("-")) {
            return ULocale.forLanguageTag(tag);
        }
        return ULocale.forLanguageTag(tag + "-u-ca-" + calendar);
    }

    static String run(String[] f) {
        ULocale locale = localeOf(f[0], f[1]);
        String kind = f[2];
        TimeZone tz = TimeZone.getTimeZone(f[5]);
        Calendar cal = Calendar.getInstance(tz, locale);
        if (cal instanceof com.ibm.icu.util.GregorianCalendar) {
            // Gregorian-derived calendars are proleptic in
            // cldrfmt (Go time.Time semantics); force the
            // same reckoning here. Non-Gregorian calendars
            // keep ICU's internal hybrid related-year
            // computation, which cldrfmt reproduces.
            ((com.ibm.icu.util.GregorianCalendar) cal)
                .setGregorianChange(new Date(Long.MIN_VALUE));
        }
        DateFormat df;
        switch (kind) {
            case "P": {
                String pattern = new String(
                    Base64.getDecoder().decode(f[3]), StandardCharsets.UTF_8);
                df = new SimpleDateFormat(pattern, locale);
                break;
            }
            case "D":
                df = DateFormat.getDateInstance(Integer.parseInt(f[3]), locale);
                break;
            case "T":
                df = DateFormat.getTimeInstance(Integer.parseInt(f[3]), locale);
                break;
            case "DT": {
                String[] st = f[3].split(",");
                df = DateFormat.getDateTimeInstance(
                    Integer.parseInt(st[0]), Integer.parseInt(st[1]), locale);
                break;
            }
            case "PS":
                df = DateFormat.getDateInstance(Integer.parseInt(f[3]), locale);
                break;
            default:
                throw new IllegalArgumentException("kind " + kind);
        }
        df.setTimeZone(tz);
        df.setCalendar(cal);
        if (kind.equals("P") && f.length > 6) {
            // parse mode: f[6] is base64 input
            String input = new String(
                Base64.getDecoder().decode(f[6]), StandardCharsets.UTF_8);
            return parse(df, input);
        }
        if (kind.equals("PS")) {
            String input = new String(
                Base64.getDecoder().decode(f[4]), StandardCharsets.UTF_8);
            return parse(df, input);
        }
        long millis = Long.parseLong(f[4]);
        int offset = tz.getOffset(millis);
        String formatted = df.format(new Date(millis));
        return Base64.getEncoder().encodeToString(
                formatted.getBytes(StandardCharsets.UTF_8))
            + "\t" + offset + "\tOK";
    }

    static String parse(DateFormat df, String input) {
        df.getCalendar().clear();
        ParsePosition pos = new ParsePosition(0);
        Date d = df.parse(input, pos);
        if (d == null) {
            return "FAIL\t" + pos.getErrorIndex();
        }
        return "OK\t" + pos.getIndex() + "\t" + d.getTime();
    }
}
