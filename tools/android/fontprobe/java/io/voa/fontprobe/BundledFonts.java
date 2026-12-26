package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.Map;

// Bounded independently checked wire format. All families are built in a
// temporary map; the caller publishes only a complete result.
final class BundledFonts {
    interface Factory<T> { T build(String name, ByteBuffer[] faces, int[] indexes) throws Exception; }

    static <T> Map<String,T> decode(byte[] data, Factory<T> factory) throws Exception {
        if (data == null || data.length > (16<<20)+4096) throw new IllegalArgumentException("font wire size");
        ByteBuffer b = ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);
        int count = bounded(b, 1, 16);
        LinkedHashMap<String,T> result = new LinkedHashMap<>();
        int total = 0;
        for (int i=0; i<count; i++) {
            int length = bounded(b, 5, 64);
            if (length > b.remaining()) throw new IllegalArgumentException("font name length");
            byte[] nameBytes = new byte[length];
            b.get(nameBytes);
            String name = new String(nameBytes, StandardCharsets.US_ASCII);
            if (!name.matches("app:[a-z0-9_-]+") || result.containsKey(name))
                throw new IllegalArgumentException("invalid or duplicate app font name");
            int n = bounded(b, 1, 8);
            ByteBuffer[] faces = new ByteBuffer[n];
            int[] indexes = new int[n];
            for (int j=0;j<n;j++) {
                indexes[j]=bounded(b,0,4095);
                int size=bounded(b,12,8<<20);
                if (size>b.remaining() || size>(16<<20)-total) throw new IllegalArgumentException("font data length");
                total+=size;
                ByteBuffer src=b.slice(); src.limit(size);
                ByteBuffer owned=ByteBuffer.allocateDirect(size);
                owned.put(src); owned.flip();
                faces[j]=owned.asReadOnlyBuffer();
                b.position(b.position()+size);
            }
            T family=factory.build(name,faces,indexes);
            if (family==null) throw new IllegalArgumentException("font family construction failed");
            result.put(name,family);
        }
        if (b.hasRemaining()) throw new IllegalArgumentException("trailing font data");
        return result;
    }

    private static int bounded(ByteBuffer b,int min,int max) {
        if (b.remaining()<4) throw new IllegalArgumentException("truncated font wire");
        int n=b.getInt();
        if (n<min || n>max) throw new IllegalArgumentException("font wire bounds");
        return n;
    }
}
