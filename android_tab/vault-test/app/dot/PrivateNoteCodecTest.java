package app.dot;

import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;

public final class PrivateNoteCodecTest {
    private static void require(boolean condition) {
        if (!condition) throw new AssertionError("vault check failed");
    }

    private static byte[] encrypt(SecretKey key, byte[] text) throws Exception {
        Cipher enc = Cipher.getInstance("AES/GCM/NoPadding");
        enc.init(Cipher.ENCRYPT_MODE, key);
        return PrivateNoteCodec.encrypt(enc, text);
    }

    private static byte[] decrypt(SecretKey key, byte[] record) throws Exception {
        Cipher dec = Cipher.getInstance("AES/GCM/NoPadding");
        dec.init(Cipher.DECRYPT_MODE, key, PrivateNoteCodec.parameters(record));
        return PrivateNoteCodec.decrypt(dec, record);
    }

    private static void rejects(SecretKey key, byte[] file) throws Exception {
        try { decrypt(key, file); }
        catch (java.io.IOException | java.security.GeneralSecurityException expected) { return; }
        throw new AssertionError("invalid record accepted");
    }

    public static void main(String[] args) throws Exception {
        KeyGenerator gen = KeyGenerator.getInstance("AES");
        gen.init(256);
        SecretKey key = gen.generateKey();
        String marker = "no-plaintext-marker-with-multilingual-content नमस्ते 🖊";
        byte[] plaintext = marker.getBytes(StandardCharsets.UTF_8);
        byte[] record = encrypt(key, plaintext);
        require(Arrays.equals(plaintext, decrypt(key, record)));
        require(!new String(record, StandardCharsets.UTF_8).contains(marker));
        require(!Arrays.equals(PrivateNoteCodec.iv(record), PrivateNoteCodec.iv(encrypt(key, plaintext))));
        for (int i = 0; i < record.length; i++) {
            byte[] changed = record.clone();
            changed[i] ^= 1;
            rejects(key, changed);
        }
        rejects(key, Arrays.copyOf(record, record.length - 1));
        rejects(key, Arrays.copyOf(record, record.length + 1));
        rejects(gen.generateKey(), record);
        require(decrypt(key, encrypt(key, new byte[0])).length == 0);
        require(decrypt(key, encrypt(key, new byte[PrivateNoteCodec.MAX_CONTENT])).length == PrivateNoteCodec.MAX_CONTENT);
        try { encrypt(key, new byte[PrivateNoteCodec.MAX_CONTENT + 1]); }
        catch (java.io.IOException expected) {
            System.out.println("Private note codec: round trip, encrypted record, nonce, each-byte tamper, wrong key, length bounds passed.");
            return;
        }
        throw new AssertionError("oversized input accepted");
    }
}
