import com.ibm.icu.number.Notation;
import com.ibm.icu.number.NumberFormatter;
import com.ibm.icu.number.LocalizedNumberFormatter;
import com.ibm.icu.text.DecimalFormat;
import com.ibm.icu.text.DecimalFormatSymbols;
import com.ibm.icu.util.Currency;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.math.BigDecimal;
import java.util.Base64;

// Oracle for the number differential gate. Input lines
// (tab separated):
// locale \t kind \t pattern(base64) \t currency \t
// valueKind(F|D|L) \t value \t roundingMode \t minGroupingDigits
// Kinds: PAT (DecimalFormat with the given pattern),
// COMPACT_SHORT, COMPACT_LONG, COMPACT_CUR_SHORT,
// COMPACT_CUR_LONG, NARROW (NumberFormatter narrow
// currency). Output: base64 UTF-8 result per line, or
// "!" + message on oracle error.
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, "UTF-8"));
        String line;
        StringBuilder out = new StringBuilder();
        while ((line = in.readLine()) != null) {
            String[] f = line.split("\t", -1);
            try {
                String result = run(f);
                out.append(Base64.getEncoder().encodeToString(result.getBytes("UTF-8")));
            } catch (Exception e) {
                out.append("!").append(e.getClass().getSimpleName()).append(": ").append(String.valueOf(e.getMessage()));
            }
            out.append('\n');
        }
        System.out.print(out);
    }

    static String run(String[] f) {
        ULocale loc = ULocale.forLanguageTag(f[0]);
        String kind = f[1];
        String pattern = new String(Base64.getDecoder().decode(f[2]), java.nio.charset.StandardCharsets.UTF_8);
        String currency = f[3];
        char valueKind = f[4].charAt(0);
        String value = f[5];
        String rounding = f[6];
        int minGrouping = Integer.parseInt(f[7]);

        switch (kind) {
            case "PAT": {
                DecimalFormatSymbols symbols = new DecimalFormatSymbols(loc);
                DecimalFormat df = new DecimalFormat(pattern, symbols);
                df.setMinimumGroupingDigits(minGrouping);
                if (!currency.isEmpty()) {
                    df.setCurrency(Currency.getInstance(currency));
                }
                if (!rounding.isEmpty()) {
                    df.setRoundingMode(roundingOrdinal(rounding));
                }
                switch (valueKind) {
                    case 'F': return df.format(Double.parseDouble(value));
                    case 'D': return df.format(new BigDecimal(value));
                    default: return df.format(Long.parseLong(value));
                }
            }
            case "COMPACT_SHORT":
            case "COMPACT_LONG":
            case "COMPACT_CUR_SHORT":
            case "COMPACT_CUR_LONG": {
                LocalizedNumberFormatter settings = NumberFormatter.withLocale(loc);
                boolean lng = kind.endsWith("LONG");
                settings = settings.notation(lng ? Notation.compactLong() : Notation.compactShort());
                if (kind.contains("CUR")) {
                    settings = settings.unit(Currency.getInstance(currency.isEmpty() ? defaultCurrency(loc) : currency));
                }
                if (valueKind == 'D') {
                    return settings.format(new BigDecimal(value)).toString();
                }
                return settings.format(Double.parseDouble(value)).toString();
            }
            case "NARROW": {
                LocalizedNumberFormatter settings = NumberFormatter.withLocale(loc)
                        .unit(Currency.getInstance(currency))
                        .unitWidth(NumberFormatter.UnitWidth.NARROW);
                if (valueKind == 'D') {
                    return settings.format(new BigDecimal(value)).toString();
                }
                return settings.format(Double.parseDouble(value)).toString();
            }
            default:
                throw new IllegalArgumentException("unknown kind " + kind);
        }
    }

    static String defaultCurrency(ULocale loc) {
        return Currency.getInstance(loc).getCurrencyCode();
    }

    // java.math.RoundingMode ordinals, as accepted by
    // ICU DecimalFormat.setRoundingMode(int).
    static int roundingOrdinal(String name) {
        switch (name) {
            case "UP": return 0;
            case "DOWN": return 1;
            case "CEILING": return 2;
            case "FLOOR": return 3;
            case "HALF_UP": return 4;
            case "HALF_DOWN": return 5;
            default: return 6; // HALF_EVEN
        }
    }
}
