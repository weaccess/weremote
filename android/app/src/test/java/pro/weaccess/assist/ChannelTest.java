package pro.weaccess.assist;

import java.util.Base64;
import java.security.GeneralSecurityException;
import javax.crypto.Cipher;
import org.junit.Test;
import static org.junit.Assert.*;

public class ChannelTest {
    @Test public void shortInvitationIsNotAMediaKey() throws Exception {
        String token=Channel.normalize("012 345-678");
        assertTrue(Channel.shortCode(token));
        assertEquals("4f0800606d495171b01d8e968e616f702213b916e4d393668917e8d9991251f4",Channel.proof(token));
        assertFalse(Channel.shortCode("12345678"));
        assertFalse(Channel.shortCode("1234567890"));
        assertFalse(Channel.shortCode("123ABC789"));
        assertThrows(GeneralSecurityException.class,()->new Channel(token,"00000000000000000000000000000000","frames"));
    }
    @Test public void guidanceHasNoInputAuthority() throws Exception {
        String token="ABCDEFGHJKLMNPQRSTUVWXYZ",id="00000000000000000000000000000000";
        byte[] record=new Channel(token,id,"pointers").next(Cipher.ENCRYPT_MODE,new byte[12]);
        assertEquals(28,record.length);
        assertArrayEquals(new byte[12],new Channel(token,id,"pointers").next(Cipher.DECRYPT_MODE,record));
        assertThrows(GeneralSecurityException.class,()->new Channel(token,id,"gestures").next(Cipher.DECRYPT_MODE,record));
        assertEquals("En haut · à gauche",GuideActivity.region(0,0));
        assertEquals("Au milieu · au centre",GuideActivity.region(5000,5000));
        assertEquals("En bas · à droite",GuideActivity.region(10000,10000));
    }
    @Test public void browserVector() throws Exception {
        String token=Channel.normalize("abcd-efgh jklm-npqr-stuv-wxyz");
        assertTrue(Channel.valid(token));
        assertFalse(Channel.valid(token.substring(1)));
        assertEquals("b9dfb20ae0ac428292538705ad8101945889c0aaf2e45eadf3b82cebc0cf2524",Channel.proof(token));
        byte[] record=Base64.getDecoder().decode("2rEYqdBC1vHW2HOBIax/+ricdFHz+2c=");
        Channel in=new Channel(token,"00000000000000000000000000000000","gestures");
        assertArrayEquals("example".getBytes(),in.next(Cipher.DECRYPT_MODE,record));
        assertThrows(GeneralSecurityException.class,()->in.next(Cipher.DECRYPT_MODE,record));
    }
}
