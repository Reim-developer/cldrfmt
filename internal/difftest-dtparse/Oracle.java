import com.ibm.icu.text.SimpleDateFormat;
import com.ibm.icu.util.Calendar;
import com.ibm.icu.util.GregorianCalendar;
import com.ibm.icu.util.TimeZone;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.text.ParsePosition;
import java.util.Base64;
import java.util.Date;

// Oracle for the datetime-parse differential gate.
// Input lines (tab separated):
//   locale \t pattern(base64) \t zoneId \t input(base64)
// Output per line:
//   FAIL \t errorIndex (UTF-16 units)
//   OK \t index (UTF-16 units) \t epochMillis
// The calendar is forced to proleptic Gregorian
// (ca-gregory, cutover at Long.MIN_VALUE) to match
// Go's time.Time semantics.
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, "UTF-8"));
        String line;
        StringBuilder out = new StringBuilder();
        while ((line = in.readLine()) != null) {
            String[] f = line.split("\t", -1);
            try {
                out.append(run(f));
            } catch (Exception e) {
                out.append("!").append(e.getClass().getSimpleName()).append(": ").append(String.valueOf(e.getMessage()));
            }
            out.append('\n');
        }
        System.out.print(out);
    }

    static String run(String[] f) {
        ULocale locale = ULocale.forLanguageTag(f[0] + "-u-ca-gregory");
        String pattern = new String(Base64.getDecoder().decode(f[1]), StandardCharsets.UTF_8);
        TimeZone tz = TimeZone.getTimeZone(f[2]);
        String input = new String(Base64.getDecoder().decode(f[3]), StandardCharsets.UTF_8);
        SimpleDateFormat df = new SimpleDateFormat(pattern, locale);
        GregorianCalendar cal = new GregorianCalendar(tz, locale);
        cal.setGregorianChange(new Date(Long.MIN_VALUE));
        df.setCalendar(cal);
        df.setTimeZone(tz);
        ParsePosition pos = new ParsePosition(0);
        Date d = df.parse(input, pos);
        if (d == null) {
            return "FAIL\t" + pos.getErrorIndex();
        }
        return "OK\t" + pos.getIndex() + "\t" + d.getTime();
    }
}
