package pro.weaccess.assist;

import android.app.Activity;
import android.app.PictureInPictureParams;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.os.Bundle;
import android.util.Rational;
import android.view.View;

// An optional picture-in-picture map. The guide never overlays a touch
// target, injects a gesture, draws other apps' contents or accepts remote text.
public final class GuideActivity extends Activity {
    private Session session;
    private MapView map;
    static String region(int x,int y) {
        return new String[]{"En haut","Au milieu","En bas"}[Math.min(2,y*3/10000)]+" · "+
            new String[]{"à gauche","au centre","à droite"}[Math.min(2,x*3/10000)];
    }
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        session=Session.active;
        if (session==null || !session.sharing || !session.guide || session.touch) {finish();return;}
        map=new MapView(this);
        setContentView(map);
        session.guideWindow=this;
    }
    @Override public void onResume() {
        super.onResume();
        if (map==null || isInPictureInPictureMode()) return;
        try {
            if (!enterPictureInPictureMode(new PictureInPictureParams.Builder()
                .setAspectRatio(new Rational(3,4)).build())) finish();
        } catch(RuntimeException denied) {finish();}
    }
    @Override protected void onStop() {
        super.onStop();
        if (session!=null && session.guideWindow==this) session.guideWindow=null;
        finish();
    }
    void point(int x,int y) {
        map.x=x/10000f;map.y=y/10000f;
        map.setContentDescription(region(x,y));
        map.invalidate();
    }
    private static final class MapView extends View {
        private final Paint paint=new Paint(Paint.ANTI_ALIAS_FLAG);
        float x=-1,y;
        MapView(Context context) {super(context);}
        @Override protected void onDraw(Canvas c) {
            float w=getWidth(),h=getHeight(),r=Math.min(w,h)*0.065f;
            c.drawColor(0xff102756);
            paint.setColor(0xff597199);
            paint.setStrokeWidth(0.012f*w);
            for (int i=1;i<=2;i++) {
                c.drawLine(w*i/3,0,w*i/3,h,paint);
                c.drawLine(0,h*i/3,w,h*i/3,paint);
            }
            if (x>=0) {
                paint.setColor(0xffffffff);
                c.drawCircle(w*x,h*y,r*1.5f,paint);
                paint.setColor(0xff1389e9);
                c.drawCircle(w*x,h*y,r,paint);
            }
        }
    }
}
