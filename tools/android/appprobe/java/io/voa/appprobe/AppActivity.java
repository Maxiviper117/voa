package io.voa.appprobe;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;
import android.view.MotionEvent;
import android.view.Display;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import io.voa.fontprobe.GlyphProvider;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

// Actual Voa app.Program hosted on a SurfaceView. Android only owns the
// native surface, lifecycle, input callbacks and font glyph mask provider.
public final class AppActivity extends Activity implements SurfaceHolder.Callback2 {
    static { System.loadLibrary("voa_app_probe"); }
    private static native long create(int refresh);
    private static native boolean run(long session, GlyphProvider provider);
    private static native boolean attach(long session, long epoch, Surface surface, int w, int h, float density);
    private static native void detach(long session, long epoch);
    private static native long requestRedraw(long session, long epoch);
    private static native boolean awaitRedraw(long session, long epoch, long ticket);
    private static native boolean touch(long session, long epoch, long id, int kind, float x, float y);
    private static native void stop(long session);
    private static native void destroy(long session);

    private long session, epoch;
    private int primary = -1;
    private boolean closing;
    private Thread worker;
    private ExecutorService redraws;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        Display display = getDisplay();
        int refresh = display == null ? 60 : Math.round(display.getRefreshRate());
        session = create(refresh);
        final long handle = session;
        redraws = Executors.newSingleThreadExecutor();
        worker = new Thread(() -> {
            if (!run(handle, new GlyphProvider())) {
                Log.e("VoaAppProbe", "native app runtime failed");
            }
        }, "voa-app-render");
        worker.start();
        SurfaceView view = new SurfaceView(this);
        view.getHolder().addCallback(this);
        view.setOnTouchListener((v, event) -> handleTouch(event));
        setContentView(view);
    }

    @Override public void surfaceCreated(SurfaceHolder holder) {
        // Dimensions and density are admitted by surfaceChanged.
    }

    @Override public void surfaceChanged(SurfaceHolder holder, int format, int w, int h) {
        if (closing || session == 0 || w <= 0 || h <= 0) return;
        ++epoch;
        primary = -1;
        if (!attach(session, epoch, holder.getSurface(), w, h, getResources().getDisplayMetrics().density))
            Log.e("VoaAppProbe", "native surface attach rejected");
    }

    @Override public void surfaceDestroyed(SurfaceHolder holder) {
        primary = -1;
        if (!closing && session != 0 && epoch != 0) detach(session, epoch);
    }

    @Override public void surfaceRedrawNeeded(SurfaceHolder holder) {
        if (!closing && session != 0 && epoch != 0) {
            long ticket = requestRedraw(session, epoch);
            if (ticket != 0 && !awaitRedraw(session, epoch, ticket))
                Log.w("VoaAppProbe", "redraw retired or timed out");
        }
    }

    @Override public void surfaceRedrawNeededAsync(SurfaceHolder holder, Runnable finished) {
        if (closing || session == 0 || epoch == 0) { finished.run(); return; }
        final long handle = session, ticketEpoch = epoch;
        final long ticket = requestRedraw(handle, ticketEpoch);
        if (ticket == 0) { finished.run(); return; }
        redraws.execute(() -> {
            try {
                if (!awaitRedraw(handle, ticketEpoch, ticket)) Log.w("VoaAppProbe", "redraw retired or timed out");
            } finally { finished.run(); }
        });
    }

    private boolean send(MotionEvent event, int index, int kind) {
        if (session == 0 || closing || epoch == 0 || index < 0 || index >= event.getPointerCount()) return false;
        return touch(session, epoch, (long)event.getPointerId(index) + 1, kind,
            event.getX(index), event.getY(index));
    }

    private void cancelTouch() {
        if (primary >= 0 && session != 0 && !closing && epoch != 0)
            touch(session, epoch, (long)primary + 1, 11, 0, 0);
        primary = -1;
    }

    private boolean handleTouch(MotionEvent event) {
        final int action = event.getActionMasked();
        final int index = event.getActionIndex();
        switch (action) {
            case MotionEvent.ACTION_DOWN:
                cancelTouch();
                primary = event.getPointerId(index);
                if (!send(event, index, 7)) primary = -1;
                break;
            case MotionEvent.ACTION_MOVE:
                if (primary >= 0) {
                    int p = event.findPointerIndex(primary);
                    if (p < 0 || !send(event, p, 6)) cancelTouch();
                }
                break;
            case MotionEvent.ACTION_POINTER_UP:
            case MotionEvent.ACTION_UP:
                if (primary >= 0 && event.getPointerId(index) == primary) {
                    if (!send(event, index, 2)) cancelTouch();
                    primary = -1;
                }
                break;
            case MotionEvent.ACTION_CANCEL:
                cancelTouch();
                break;
            default: break; // secondary contacts do not synthesize a click
        }
        return true;
    }

    @Override public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (!focused) cancelTouch();
    }

    @Override protected void onPause() {
        cancelTouch();
        super.onPause();
    }

    @Override public void onDestroy() {
        cancelTouch();
        closing = true;
        final long handle = session;
        session = 0;
        if (handle != 0) {
            stop(handle); // retire/drain surface; wakes app and redraw waiters
            boolean interrupted = false;
            for (;;) {
                try { worker.join(); break; }
                catch (InterruptedException e) { interrupted = true; }
            }
            redraws.shutdown();
            for (;;) {
                try { if (redraws.awaitTermination(1, TimeUnit.SECONDS)) break; }
                catch (InterruptedException e) { interrupted = true; }
            }
            // No UI, render, or redraw callback can use the cgo handle now.
            destroy(handle);
            if (interrupted) Thread.currentThread().interrupt();
        }
        super.onDestroy();
    }
}
