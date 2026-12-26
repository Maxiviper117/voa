package io.voa.fontprobe;

import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import java.util.concurrent.CountDownLatch;

// Native Android SurfaceView acceptance canary, not the full app runtime.
// Lifecycle callbacks serialize admission; the UI never paints a glyph.
public final class ProbeActivity extends Activity implements SurfaceHolder.Callback2 {
    static { System.loadLibrary("voa_font_probe"); }
    private static native boolean draw(Surface surface, GlyphProvider provider,
                                       int width, int height, float density);
    private HandlerThread thread;
    private Handler worker;
    private int width, height;
    private boolean live, closing;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        thread = new HandlerThread("voa-font-render");
        thread.start();
        worker = new Handler(thread.getLooper());
        SurfaceView view = new SurfaceView(this);
        view.getHolder().addCallback(this);
        setContentView(view);
    }

    @Override public void surfaceCreated(SurfaceHolder holder) { if (!closing) live = true; }

    private void render(SurfaceHolder holder, boolean wait) {
        if (closing || !live || width <= 0 || height <= 0) return;
        final int w=width, h=height;
        final float density=getResources().getDisplayMetrics().density;
        final Surface surface=holder.getSurface();
        CountDownLatch done=new CountDownLatch(1);
        boolean posted = worker.post(() -> {
            try {
                if (!draw(surface, new GlyphProvider(), w, h, density))
                    Log.e("VoaFontProbe", "native frame rejected");
            } finally { done.countDown(); }
        });
        if (wait && posted) await(done);
    }

    private static void await(CountDownLatch done) {
        boolean interrupted = false;
        for (;;) {
            try { done.await(); break; }
            catch (InterruptedException e) { interrupted = true; }
        }
        if (interrupted) Thread.currentThread().interrupt();
    }

    @Override public void surfaceChanged(SurfaceHolder holder, int format, int w, int h) {
        if (closing) return;
        width=w; height=h;
        worker.removeCallbacksAndMessages(null);
        render(holder, false);
    }
    @Override public void surfaceRedrawNeeded(SurfaceHolder holder) { render(holder, true); }
    @Override public void surfaceDestroyed(SurfaceHolder holder) {
        live=false;
        if (!closing) drain();
        width=height=0;
    }

    private void drain() {
        worker.removeCallbacksAndMessages(null);
        CountDownLatch drained=new CountDownLatch(1);
        if (worker.post(drained::countDown)) await(drained);
    }

    @Override public void onDestroy() {
        // A later SurfaceView detach may still deliver surfaceDestroyed.
        // Prevent work admission and drain before stopping the HandlerThread.
        closing=true;
        live=false;
        drain();
        thread.quitSafely();
        super.onDestroy();
    }
}
