package pro.weaccess.assist;

import java.nio.ByteBuffer;
import org.junit.Test;
import static org.junit.Assert.*;

public class VideoTest {
    @Test public void adaptAndBound() {
        AdaptiveRate rate=new AdaptiveRate();
        assertEquals(1_120_000,rate.update(1000,0,500,false));
        assertEquals(1_120_000,rate.update(1100,0,60,false));
        for (int i=2;i<40;i++) rate.update(i*1000,150000,50,false);
        assertEquals(AdaptiveRate.FLOOR,rate.target);
        for (int i=40;i<120;i++) rate.update(i*1000,0,60,false);
        assertEquals(AdaptiveRate.CEILING,rate.target);
        assertTrue(rate.update(120000,0,60,true)<AdaptiveRate.CEILING);
    }
    @Test public void annexB() {
        byte[] source={0,0,0,2,103,10,0,0,0,2,104,11};
        byte[] expected={0,0,0,1,103,10,0,0,0,1,104,11};
        assertArrayEquals(expected,AnnexB.read(ByteBuffer.wrap(source)));
        assertArrayEquals(expected,AnnexB.read(ByteBuffer.wrap(expected)));
        assertThrows(IllegalArgumentException.class,()->AnnexB.read(ByteBuffer.wrap(new byte[]{0,0,0,8,1})));
    }
}
