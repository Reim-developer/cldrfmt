import com.ibm.icu.text.DecimalFormat;
import com.ibm.icu.text.DecimalFormatSymbols;
import com.ibm.icu.util.Currency;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.text.ParsePosition;
import java.util.Base64;

// Oracle for the number-parse differential gate. Input
// lines (tab separated):
// locale \t pattern(base64) \t currency \t input(base64)
// Output per line:
//   FAIL \t errorIndex (UTF-16 units)
//   OK \t index (UTF-16 units) \t kind \t exact \t doubleBitsHex
// kind is BD (exact = unscaledValue:scale), LONG
// (exact = integer), or DBL (exact = NaN/Infinity/
// -Infinity/-0.0/0.0).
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
        ULocale loc = ULocale.forLanguageTag(f[0]);
        String pattern = new String(Base64.getDecoder().decode(f[1]), StandardCharsets.UTF_8);
        String currency = f[2];
        String input = new String(Base64.getDecoder().decode(f[3]), StandardCharsets.UTF_8);
        DecimalFormat df = new DecimalFormat(pattern, new DecimalFormatSymbols(loc));
        if (!currency.isEmpty()) {
            df.setCurrency(Currency.getInstance(currency));
        }
        df.setParseBigDecimal(true);
        ParsePosition pos = new ParsePosition(0);
        Number n = df.parse(input, pos);
        if (n == null) {
            return "FAIL\t" + pos.getErrorIndex();
        }
        String kind;
        String exact;
        if (n instanceof com.ibm.icu.math.BigDecimal) {
            com.ibm.icu.math.BigDecimal bd = (com.ibm.icu.math.BigDecimal) n;
            kind = "BD";
            exact = bd.toString();
        } else if (n instanceof java.math.BigDecimal) {
            java.math.BigDecimal bd = (java.math.BigDecimal) n;
            kind = "BD";
            exact = bd.toString();
        } else if (n instanceof Double) {
            kind = "DBL";
            double d = n.doubleValue();
            if (Double.isNaN(d)) {
                exact = "NaN";
            } else if (d == Double.POSITIVE_INFINITY) {
                exact = "Infinity";
            } else if (d == Double.NEGATIVE_INFINITY) {
                exact = "-Infinity";
            } else if (d == 0.0 && Double.doubleToRawLongBits(d) < 0) {
                exact = "-0.0";
            } else {
                exact = "0.0";
            }
        } else {
            kind = "LONG";
            exact = Long.toString(n.longValue());
        }
        String bits = Long.toHexString(Double.doubleToRawLongBits(n.doubleValue()));
        return "OK\t" + pos.getIndex() + "\t" + kind + "\t" + exact + "\t" + bits;
    }
}
