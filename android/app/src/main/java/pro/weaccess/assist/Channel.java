package pro.weaccess.assist;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.util.Locale;
import javax.crypto.Cipher;
import javax.crypto.Mac;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

// RFC 5869, SHA-256, one output block. Each direction has its own key.
// One WebSocket per invitation, ordered messages, no retry or resumption.
final class Channel {
    private final SecretKeySpec key;
    private long sequence;
    static String normalize(String s) {
        return s.replace("-","").replaceAll("\\s","").toUpperCase(Locale.ROOT);
    }
    static boolean valid(String s) { return s.matches("[A-HJ-NP-Z2-9]{24}"); }
    static boolean shortCode(String s) { return s.matches("[0-9]{9}"); }
    static String proof(String code) throws GeneralSecurityException {
        if (!shortCode(code) && !valid(code)) throw new GeneralSecurityException();
        String label=shortCode(code)?"WeRemote Android pairing v1 ":"WeRemote Android v2 ";
        byte[] bytes=MessageDigest.getInstance("SHA-256").digest(ascii(label+code));
        StringBuilder out=new StringBuilder();
        for(byte b:bytes) out.append(String.format(Locale.ROOT,"%02x",b&255));
        return out.toString();
    }
    private static byte[] ascii(String s) { return s.getBytes(StandardCharsets.US_ASCII); }
    Channel(String code,String id,String direction) throws GeneralSecurityException {
        if (!valid(code) || !id.matches("[0-9a-f]{32}")) throw new GeneralSecurityException();
        Mac hkdf=Mac.getInstance("HmacSHA256");
        hkdf.init(new SecretKeySpec(ascii(id),"HmacSHA256"));
        hkdf.init(new SecretKeySpec(hkdf.doFinal(ascii(code)),"HmacSHA256"));
        hkdf.update(ascii("WeRemote Android v2 "+direction));
        key=new SecretKeySpec(hkdf.doFinal(new byte[]{1}),"AES");
    }
    byte[] next(int mode,byte[] data) throws GeneralSecurityException {
        if (++sequence>1000000) throw new GeneralSecurityException();
        Cipher c=Cipher.getInstance("AES/GCM/NoPadding");
        c.init(mode,key,new GCMParameterSpec(128,ByteBuffer.allocate(12).putInt(0).putLong(sequence).array()));
        return c.doFinal(data);
    }
    long count() { return sequence; }
}
