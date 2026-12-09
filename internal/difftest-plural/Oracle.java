import com.ibm.icu.text.PluralRules;
import com.ibm.icu.text.PluralRules.FixedDecimal;
import com.ibm.icu.text.PluralRules.PluralType;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.InputStreamReader;

// Oracle for the plural differential gate. Input lines:
// locale \t type(C|O) \t kind(S|F) \t value
// For S (string decimal), value is the decimal string in
// plain or compact (mantissa c exponent) form; the oracle
// builds the equivalent FixedDecimal. For F, value is a
// double literal passed to select(double).
// Output: the selected category per line.
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, "UTF-8"));
        String line;
        StringBuilder out = new StringBuilder();
        while ((line = in.readLine()) != null) {
            String[] f = line.split("\t", -1);
            ULocale loc = ULocale.forLanguageTag(f[0]);
            PluralType type = f[1].equals("O") ? PluralType.ORDINAL : PluralType.CARDINAL;
            PluralRules rules = PluralRules.forLocale(loc, type);
            String cat;
            if (f[2].equals("F")) {
                cat = rules.select(Double.parseDouble(f[3]));
            } else {
                cat = rules.select(toFixedDecimal(f[3]));
            }
            out.append(cat).append('\n');
        }
        System.out.print(out);
    }

    static FixedDecimal toFixedDecimal(String s) {
        int ci = s.indexOf('c');
        int v = 0;
        String mantissa = ci >= 0 ? s.substring(0, ci) : s;
        int dot = mantissa.indexOf('.');
        if (dot >= 0) {
            v = mantissa.length() - dot - 1;
        }
        double value = Double.parseDouble(mantissa);
        if (ci >= 0) {
            int exponent = Integer.parseInt(s.substring(ci + 1));
            return FixedDecimal.createWithExponent(value, v, exponent);
        }
        return new FixedDecimal(value, v);
    }
}
