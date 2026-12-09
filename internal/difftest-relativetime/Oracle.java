import com.ibm.icu.text.DisplayContext;
import com.ibm.icu.text.RelativeDateTimeFormatter;
import com.ibm.icu.text.RelativeDateTimeFormatter.AbsoluteUnit;
import com.ibm.icu.text.RelativeDateTimeFormatter.Direction;
import com.ibm.icu.text.RelativeDateTimeFormatter.RelativeDateTimeUnit;
import com.ibm.icu.text.RelativeDateTimeFormatter.RelativeUnit;
import com.ibm.icu.text.RelativeDateTimeFormatter.Style;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

// Oracle for the relativetime differential gate. Input
// lines: locale \t style \t form \t unit \t arg
// style is LONG, SHORT, or NARROW. form is A (auto), N
// (numeric), DN (directional next), DL (directional
// last), or ABS (absolute; arg is a Direction name).
// Otherwise arg is a double literal. Output: the
// formatted string, NULL for an absent absolute form, or
// THROWS:<exception class>.
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(
                new InputStreamReader(System.in, StandardCharsets.UTF_8));
        PrintStream out = new PrintStream(System.out, true, StandardCharsets.UTF_8);
        Map<String, RelativeDateTimeFormatter> formatters = new HashMap<>();
        String line;
        StringBuilder sb = new StringBuilder();
        while ((line = in.readLine()) != null) {
            String[] f = line.split("\t", -1);
            String key = f[0] + "|" + f[1];
            RelativeDateTimeFormatter fmt = formatters.computeIfAbsent(key, k ->
                    RelativeDateTimeFormatter.getInstance(
                            ULocale.forLanguageTag(f[0]), null,
                            Style.valueOf(f[1]), DisplayContext.CAPITALIZATION_NONE));
            String result;
            try {
                switch (f[2]) {
                    case "A":
                        result = fmt.format(Double.parseDouble(f[4]),
                                RelativeDateTimeUnit.valueOf(f[3]));
                        break;
                    case "N":
                        result = fmt.formatNumeric(Double.parseDouble(f[4]),
                                RelativeDateTimeUnit.valueOf(f[3]));
                        break;
                    case "DN":
                        result = fmt.format(Double.parseDouble(f[4]), Direction.NEXT,
                                RelativeUnit.valueOf(f[3] + "S"));
                        break;
                    case "DL":
                        result = fmt.format(Double.parseDouble(f[4]), Direction.LAST,
                                RelativeUnit.valueOf(f[3] + "S"));
                        break;
                    case "ABS":
                        result = fmt.format(Direction.valueOf(f[4]),
                                AbsoluteUnit.valueOf(f[3]));
                        break;
                    default:
                        result = "THROWS:BadForm";
                }
            } catch (Throwable e) {
                result = "THROWS:" + e.getClass().getSimpleName();
            }
            sb.append(result == null ? "NULL" : result).append('\n');
        }
        out.print(sb);
    }
}
