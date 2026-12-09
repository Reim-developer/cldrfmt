import com.ibm.icu.text.DateTimePatternGenerator;
import com.ibm.icu.util.ULocale;
import java.io.BufferedReader;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.InputStreamReader;
import java.io.PrintStream;

// Oracle for the skeleton differential gate. Input
// lines: locale \t skeleton. Output: the ICU4J
// DateTimePatternGenerator best pattern per line, or
// ERROR:<message> when ICU throws.
public class Oracle {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, "UTF-8"));
        PrintStream out = new PrintStream(new FileOutputStream(FileDescriptor.out), true, "UTF-8");
        java.util.Map<String, DateTimePatternGenerator> gens = new java.util.HashMap<>();
        String line;
        while ((line = in.readLine()) != null) {
            String[] f = line.split("\t", -1);
            DateTimePatternGenerator g = gens.computeIfAbsent(f[0],
                    k -> DateTimePatternGenerator.getInstance(ULocale.forLanguageTag(k)));
            try {
                out.println(g.getBestPattern(f[1]));
            } catch (Exception e) {
                out.println("ERROR:" + e.getMessage());
            }
        }
    }
}
