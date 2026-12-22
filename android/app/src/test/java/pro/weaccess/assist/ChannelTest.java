package pro.weaccess.assist;

import java.util.Base64;
import java.security.GeneralSecurityException;
import javax.crypto.Cipher;
import org.junit.Test;
import static org.junit.Assert.*;

public class ChannelTest {
    @Test public void browserVector() throws Exception {
        String token=Channel.normalize("abcd-efgh jklm-npqr-stuv-wxyz");
        assertTrue(Channel.valid(token));
        assertFalse(Channel.valid(token.substring(1)));
        assertEquals("772d40c62fd22e2f708f60c20995bd125ab6817aff056aa133c79d56a94a29d2",Channel.proof(token));
        byte[] record=Base64.getDecoder().decode("ParRlS7yASmJZCfBBR1DEQrOk+TRqkI=");
        Channel in=new Channel(token,"00000000000000000000000000000000","gestures");
        assertArrayEquals("example".getBytes(),in.next(Cipher.DECRYPT_MODE,record));
        assertThrows(GeneralSecurityException.class,()->in.next(Cipher.DECRYPT_MODE,record));
    }
}
