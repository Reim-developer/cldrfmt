import com.ibm.icu.text.DateFormat;
import com.ibm.icu.text.SimpleDateFormat;
import com.ibm.icu.util.Calendar;
import com.ibm.icu.util.GregorianCalendar;
import com.ibm.icu.util.TimeZone;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.Date;

/**
 * Differential oracle for cldrfmt: formats cases with ICU4J
 * and prints results for byte-for-byte comparison.
 *
 * Input lines (tab-separated):
 *   localeTag \t kind \t spec \t epochMillis \t zoneId
 * kind P: spec is the base64-encoded LDML pattern.
 * kind D: spec is a date style index (0=FULL..3=SHORT).
 * kind T: spec is a time style index.
 * kind DT: spec is "dateStyle,timeStyle".
 *
 * Output lines: base64(formatted) \t offsetMillis \t status
 * status is OK or ERR:<message>. offsetMillis is the ICU
 * zone offset at the instant, used to classify tzdata skew.
 *
 * The calendar is forced to proleptic Gregorian
 * (ca-gregory, cutover at Long.MIN_VALUE) to match Go's
 * time.Time semantics.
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
                ULocale locale = ULocale.forLanguageTag(f[0] + "-u-ca-gregory");
                long millis = Long.parseLong(f[3]);
                TimeZone tz = TimeZone.getTimeZone(f[4]);
                GregorianCalendar cal = new GregorianCalendar(tz, locale);
                cal.setGregorianChange(new Date(Long.MIN_VALUE));
                cal.setTimeInMillis(millis);
                int offset = tz.getOffset(millis);

                DateFormat df;
                switch (f[1]) {
                    case "P": {
                        String pattern = new String(
                            Base64.getDecoder().decode(f[2]), StandardCharsets.UTF_8);
                        df = new SimpleDateFormat(pattern, locale);
                        break;
                    }
                    case "D":
                        df = DateFormat.getDateInstance(Integer.parseInt(f[2]), locale);
                        break;
                    case "T":
                        df = DateFormat.getTimeInstance(Integer.parseInt(f[2]), locale);
                        break;
                    case "DT": {
                        String[] st = f[2].split(",");
                        df = DateFormat.getDateTimeInstance(
                            Integer.parseInt(st[0]), Integer.parseInt(st[1]), locale);
                        break;
                    }
                    default:
                        throw new IllegalArgumentException("kind " + f[1]);
                }
                df.setTimeZone(tz);
                df.setCalendar(cal);
                String formatted = df.format(new Date(millis));
                out.append(Base64.getEncoder().encodeToString(
                        formatted.getBytes(StandardCharsets.UTF_8)))
                   .append('\t').append(offset).append("\tOK\n");
            } catch (Exception e) {
                out.append("\t0\tERR:").append(e.getClass().getSimpleName())
                   .append(':').append(String.valueOf(e.getMessage())).append('\n');
            }
        }
        System.out.print(out);
    }
}
