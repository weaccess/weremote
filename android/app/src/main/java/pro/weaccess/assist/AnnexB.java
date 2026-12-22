package pro.weaccess.assist;

import java.nio.ByteBuffer;

// Android encoders normally deliver Annex B. Some vendor encoders use
// four-byte lengths instead. WebCodecs needs start codes without an avcC/hvcC.
final class AnnexB {
    static byte[] read(ByteBuffer buffer) {
        ByteBuffer data=buffer.duplicate();
        byte[] out=new byte[data.remaining()];
        data.get(out);
        if (out.length<4) throw new IllegalArgumentException();
        if (out[0]==0 && out[1]==0 && (out[2]==1 || (out[2]==0 && out[3]==1))) return out;
        ByteBuffer b=ByteBuffer.wrap(out);
        while (b.hasRemaining()) {
            int offset=b.position(),length=b.getInt();
            if (length<=0 || length>b.remaining()) throw new IllegalArgumentException();
            b.putInt(offset,1);
            b.position(b.position()+length);
        }
        return out;
    }
}
