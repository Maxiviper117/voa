package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.Map;

public final class BundledFontsTest {
    static void check(boolean condition) {
        if (!condition) throw new AssertionError("bundled font wire contract");
    }
    public static void main(String[] args) throws Exception {
        byte[] wire=Files.readAllBytes(Path.of(args[0]));
        Map<String,ByteBuffer> families=BundledFonts.decode(wire,(name,faces,indexes)->{
            check(faces.length==1 && indexes[0]==0 && faces[0].isDirect() && faces[0].isReadOnly());
            return faces[0];
        });
        check(families.size()==2 && families.get("app:brand").equals(families.get("app:second")));
        byte first=families.get("app:brand").get(0);
        byte[] corrupted=wire.clone(); Arrays.fill(wire,(byte)0);
        check(families.get("app:brand").get(0)==first);
        for (int n=0;n<corrupted.length;n++) {
            try { BundledFonts.decode(Arrays.copyOf(corrupted,n),(a,b,c)->b[0]); throw new AssertionError("truncated accepted "+n); }
            catch (IllegalArgumentException expected) {}
        }
        int[] called={0};
        try {
            BundledFonts.decode(corrupted,(a,b,c)->{
                if (++called[0]==2) throw new IllegalArgumentException("second face rejected");
                return b[0];
            });
            throw new AssertionError("partial decode accepted");
        } catch (IllegalArgumentException expected) {check(called[0]==2);}
        System.out.println("Bundled font wire: direct ownership, complete decode, " + corrupted.length + " truncations, native-stage failure");
    }
}
