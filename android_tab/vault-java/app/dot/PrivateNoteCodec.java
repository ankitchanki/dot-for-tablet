package app.dot;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;

/** Versioned, bounded envelope for one vault entry. Ciphertext authenticates the header. */
final class PrivateNoteCodec {
    static final int MAX_CONTENT = 64 * 1024;
    private static final int IV_SIZE = 12;
    private static final int TAG_SIZE = 16;
    private static final byte[] DOMAIN = "DotTablet/private-note/1".getBytes(StandardCharsets.US_ASCII);
    private static final int HEADER_SIZE = DOMAIN.length + IV_SIZE;
    static final int MAX_ENVELOPE = HEADER_SIZE + MAX_CONTENT + TAG_SIZE;

    static byte[] iv(byte[] file) throws IOException {
        if (file.length < HEADER_SIZE + TAG_SIZE || file.length > MAX_ENVELOPE
                || !Arrays.equals(DOMAIN, Arrays.copyOf(file, DOMAIN.length))) {
            throw new IOException("Unreadable private note envelope");
        }
        return Arrays.copyOfRange(file, DOMAIN.length, HEADER_SIZE);
    }

    static GCMParameterSpec parameters(byte[] file) throws IOException {
        return new GCMParameterSpec(TAG_SIZE * 8, iv(file));
    }

    static byte[] encrypt(Cipher cipher, byte[] text) throws Exception {
        if (text.length > MAX_CONTENT || cipher.getIV().length != IV_SIZE)
            throw new IOException("Private note size or cipher configuration invalid");
        cipher.updateAAD(DOMAIN);
        byte[] ciphertext = cipher.doFinal(text);
        byte[] file = new byte[HEADER_SIZE + ciphertext.length];
        System.arraycopy(DOMAIN, 0, file, 0, DOMAIN.length);
        System.arraycopy(cipher.getIV(), 0, file, DOMAIN.length, IV_SIZE);
        System.arraycopy(ciphertext, 0, file, HEADER_SIZE, ciphertext.length);
        return file;
    }

    static byte[] decrypt(Cipher cipher, byte[] file) throws Exception {
        iv(file);
        cipher.updateAAD(DOMAIN);
        return cipher.doFinal(file, HEADER_SIZE, file.length - HEADER_SIZE);
    }
}
