package pro.weaccess.assist;

import java.nio.ByteBuffer;
import org.junit.Test;
import static org.junit.Assert.*;

public class VideoTest {
    @Test public void detailAndFallback() {
        assertEquals(new VideoSize(864,1920),VideoSize.fit(1080,2400,1920));
        assertEquals(new VideoSize(1280,576),VideoSize.fit(2400,1080,1280));
        assertEquals(new VideoSize(720,1280),VideoSize.fit(720,1280,1920));
        for (int edge:new int[]{1280,1920}) {
            for (int x=320;x<4000;x+=16) {
                VideoSize size=VideoSize.fit(x,2560,edge);
                assertTrue(size.width()<=Math.min(x,edge) && size.height()<=edge);
                assertTrue(size.width()*size.height()<=edge*(edge==1920?1080:720));
            }
        }
    }
    @Test public void adaptAndBound() {
        AdaptiveRate rate=new AdaptiveRate();
        assertEquals(2_240_000,rate.update(1000,0,500,false));
        assertEquals(2_240_000,rate.update(1100,0,60,false));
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
