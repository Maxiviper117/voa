package io.voa.appprobe;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.view.KeyEvent;
import android.os.Bundle;
import android.util.Log;
import android.view.MotionEvent;
import android.view.Display;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.InputConnection;
import android.view.inputmethod.InputMethodManager;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.ExtractedText;
import android.view.inputmethod.ExtractedTextRequest;
import android.view.inputmethod.SurroundingText;
import android.text.InputType;
import android.text.TextUtils;
import android.os.Handler;
import android.os.Looper;
import java.util.concurrent.atomic.AtomicBoolean;
import io.voa.fontprobe.GlyphProvider;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

// Actual Voa app.Program hosted on a SurfaceView. Android only owns the
// native surface, lifecycle, input callbacks and font glyph mask provider.
public final class AppActivity extends Activity implements SurfaceHolder.Callback2 {
    static { System.loadLibrary("voa_app_probe"); }
    private static native long create(int refresh);
    private static native boolean run(long session, GlyphProvider provider, AppActivity activity);
    private static native boolean attach(long session, long epoch, Surface surface, int w, int h, float density, boolean resize);
    private static native void detach(long session, long epoch);
    private static native long requestRedraw(long session, long epoch);
    private static native boolean awaitRedraw(long session, long epoch, long ticket);
    private static native boolean touch(long session, long epoch, long id, int kind, float x, float y);
    private static native void stop(long session);
    private static native void destroy(long session);

    private static native EditorSnapshot imeState(long session);
    private static native boolean imeEdit(long session, long token, int operation, String text, int a, int b);
    private static native void focusLost(long session);
    private static native boolean hardwareKey(long session,long epoch,long token,int device,int code,int unicode,boolean shift,boolean ctrl,boolean repeat);
    private static native boolean clipboardAction(long session,long token,int key);
    private static native ClipboardJob takeClipboard(long session);
    private static native boolean completeClipboard(long session,long id,boolean success,String text);

    static final class ClipboardJob {
        final long id; final boolean write; final String text;
        ClipboardJob(long id,boolean write,String text) {this.id=id;this.write=write;this.text=text;}
    }
    private final AtomicBoolean clipboardNotification=new AtomicBoolean();
    public void notifyClipboard() {
        if(clipboardNotification.compareAndSet(false,true))uiHandler.post(()->{
            clipboardNotification.set(false);
            performClipboard();
        });
    }
    private void performClipboard() {
        if(closing||session==0)return;
        ClipboardJob job=takeClipboard(session);
        if(job==null)return;
        boolean success=false;String result="";
        try {
            ClipboardManager manager=getSystemService(ClipboardManager.class);
            // Only explicit actor requests reach this native UI lane. Do not
            // inspect the clipboard for a write and never coerce URI content.
            if(manager!=null&&editorView!=null&&editorView.hasWindowFocus()){
                if(job.write){manager.setPrimaryClip(ClipData.newPlainText("Voa",job.text));success=true;}
                else {
                    ClipData clip=manager.getPrimaryClip();
                    if(clip!=null&&clip.getItemCount()>0){
                        CharSequence text=clip.getItemAt(0).getText();
                        if(text!=null&&text.length()<=1048576){result=text.toString();success=true;}
                    }
                }
            }
        } catch(RuntimeException e) {Log.w("VoaAppProbe","native clipboard rejected");}
        completeClipboard(session,job.id,success,result);
    }
    private boolean clipboardKey(long token,int key) {
        return !closing&&session!=0&&clipboardAction(session,token,key);
    }
    private boolean dispatchNativeKey(long token,KeyEvent event) {
        if(closing||session==0||!surfaceLive||event.getAction()!=KeyEvent.ACTION_DOWN)return false;
        // Text already delivered through InputConnection.commitText does not
        // enter here. Only actual framework KeyDown/sendKeyEvent callbacks do.
        return hardwareKey(session,epoch,token,event.getDeviceId(),event.getKeyCode(),event.getUnicodeChar(),
            event.isShiftPressed(),event.isCtrlPressed()&&!event.isAltPressed(),event.getRepeatCount()!=0);
    }

    // A detached synchronous shadow from Go; never an independent Java editor.
    static final class EditorSnapshot {
        final long token;
        final boolean active, full;
        final int depth, cursor, anchor, markStart, markEnd;
        final String text;
        EditorSnapshot(long token, boolean active, boolean full, int depth, int cursor, int anchor, int markStart, int markEnd, String text) {
            this.token=token; this.active=active; this.full=full; this.depth=depth;
            this.cursor=cursor; this.anchor=anchor; this.markStart=markStart; this.markEnd=markEnd; this.text=text;
        }
    }

    private long session, epoch;
    private EditorSurface editorView;
    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final AtomicBoolean imeNotification = new AtomicBoolean();
    private long visibleToken;
    private boolean visibleEditor;

    // Called on the borrowed render-worker JNI lane. Coalesce notifications
    // and apply native InputMethodManager changes only on the UI lane.
    public void notifyIME() {
        if (imeNotification.compareAndSet(false,true)) {
            uiHandler.post(() -> {
                imeNotification.set(false);
                refreshIME();
            });
        }
    }

    private EditorSnapshot currentIME() {
        return closing || session==0 ? null : imeState(session);
    }
    private void refreshIME() {
        if (editorView==null || closing || session==0) return;
        EditorSnapshot s=currentIME();
        boolean active=s!=null && s.active && editorView.hasWindowFocus();
        long token=s==null?0:s.token;
        InputMethodManager manager=getSystemService(InputMethodManager.class);
        if (manager==null) return;
        boolean changed=visibleEditor!=active || visibleToken!=token;
        visibleEditor=active; visibleToken=token;
        if (changed) {
            manager.restartInput(editorView);
            if (active) {
                editorView.requestFocus();
                manager.showSoftInput(editorView,InputMethodManager.SHOW_IMPLICIT);
            } else {
                manager.hideSoftInputFromWindow(editorView.getWindowToken(),0);
            }
        }
        if (active && s.full && s.depth==0)
            manager.updateSelection(editorView,s.anchor,s.cursor,s.markStart,s.markEnd);
    }

    private final class EditorSurface extends SurfaceView {
        EditorSurface() { super(AppActivity.this); setFocusable(true); setFocusableInTouchMode(true); }
        @Override public boolean onCheckIsTextEditor() {
            EditorSnapshot s=currentIME();
            return s!=null && s.active;
        }
        @Override public boolean onKeyDown(int keyCode,KeyEvent event){
            if(dispatchNativeKey(0,event))return true;
            return super.onKeyDown(keyCode,event);
        }
        @Override public InputConnection onCreateInputConnection(EditorInfo info) {
            EditorSnapshot s=currentIME();
            if (s==null || !s.active) return null;
            info.inputType=InputType.TYPE_CLASS_TEXT;
            info.imeOptions=EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI;
            if(s.full) {
                info.initialSelStart=s.anchor; info.initialSelEnd=s.cursor;
                info.setInitialSurroundingText(s.text);
            } else {
                // No fabricated document, selection, or absolute offsets.
                info.initialSelStart=-1; info.initialSelEnd=-1;
                info.imeOptions |= EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING;
            }
            return new NativeEditorConnection(this,s.token);
        }
    }

    private final class NativeEditorConnection extends BaseInputConnection {
        private final long token;
        private boolean retired;
        NativeEditorConnection(EditorSurface view,long token) { super(view,true); this.token=token; }
        private EditorSnapshot snapshot() {
            EditorSnapshot s=currentIME();
            return !retired && s!=null && s.active && s.token==token ? s : null;
        }
        private boolean edit(int kind,CharSequence text,int a,int b) {
            if (snapshot()==null) return false;
            boolean accepted=imeEdit(session,token,kind,text==null?null:text.toString(),a,b);
            if (accepted) refreshIME();
            return accepted;
        }
        @Override public Handler getHandler() { return uiHandler; }
        @Override public boolean beginBatchEdit() { return edit(1,null,0,0); }
        @Override public boolean endBatchEdit() {
            if (!edit(2,null,0,0)) return false;
            EditorSnapshot s=snapshot();
            return s!=null && s.depth>0;
        }
        @Override public boolean setSelection(int start,int end) { return edit(3,null,start,end); }
        @Override public boolean setComposingRegion(int start,int end) { return edit(4,null,start,end); }
        @Override public boolean setComposingText(CharSequence text,int cursor) { return edit(5,text,cursor,0); }
        @Override public boolean commitText(CharSequence text,int cursor) { return edit(6,text,cursor,0); }
        @Override public boolean finishComposingText() { return edit(7,null,0,0); }
        @Override public boolean deleteSurroundingText(int before,int after) {return edit(8,null,before,after);}
        @Override public boolean deleteSurroundingTextInCodePoints(int before,int after) {return edit(9,null,before,after);}
        private int scalarStart(String text,int i) {
            return i>0 && i<text.length() && Character.isLowSurrogate(text.charAt(i)) ? i+1 : i;
        }
        private int scalarEnd(String text,int i) {
            return i>0 && i<text.length() && Character.isLowSurrogate(text.charAt(i)) ? i-1 : i;
        }
        @Override public CharSequence getTextBeforeCursor(int n,int flags) {
            EditorSnapshot s=snapshot(); if (s==null||!s.full||n<0) return null;
            int end=Math.min(s.anchor,s.cursor);
            return s.text.substring(scalarStart(s.text,Math.max(0,end-n)),end);
        }
        @Override public CharSequence getTextAfterCursor(int n,int flags) {
            EditorSnapshot s=snapshot(); if (s==null||!s.full||n<0) return null;
            int start=Math.max(s.anchor,s.cursor);
            return s.text.substring(start,scalarEnd(s.text,start+Math.min(n,s.text.length()-start)));
        }
        @Override public CharSequence getSelectedText(int flags) {
            EditorSnapshot s=snapshot(); if (s==null||!s.full||s.anchor==s.cursor) return null;
            return s.text.substring(Math.min(s.anchor,s.cursor),Math.max(s.anchor,s.cursor));
        }
        @Override public SurroundingText getSurroundingText(int before,int after,int flags) {
            EditorSnapshot s=snapshot(); if (s==null||!s.full||before<0||after<0) return null;
            int a=Math.min(s.anchor,s.cursor),b=Math.max(s.anchor,s.cursor);
            int start=scalarStart(s.text,Math.max(0,a-before));
            int end=scalarEnd(s.text,b+Math.min(after,s.text.length()-b));
            return new SurroundingText(s.text.substring(start,end),s.anchor-start,s.cursor-start,start);
        }
        @Override public int getCursorCapsMode(int modes) {
            EditorSnapshot s=snapshot(); return s==null||!s.full?0:TextUtils.getCapsMode(s.text,Math.min(s.anchor,s.cursor),modes);
        }
        @Override public ExtractedText getExtractedText(ExtractedTextRequest req,int flags) {
            // Extracted-text monitoring is not advertised for the single-line probe.
            EditorSnapshot s=snapshot(); if(s==null||!s.full||(flags&GET_EXTRACTED_TEXT_MONITOR)!=0)return null;
            ExtractedText out=new ExtractedText();
            out.text=s.text; out.startOffset=0; out.partialStartOffset=-1; out.partialEndOffset=-1;
            out.selectionStart=s.anchor; out.selectionEnd=s.cursor;
            out.flags=ExtractedText.FLAG_SINGLE_LINE; return out;
        }
        // Don't let BaseInputConnection silently edit its own dummy Editable.
        @Override public android.text.Editable getEditable() {return null;}
        @Override public boolean performEditorAction(int action) {
            if(action!=EditorInfo.IME_ACTION_DONE || !finishComposingText()) return false;
            InputMethodManager manager=getSystemService(InputMethodManager.class);
            if(manager!=null)manager.hideSoftInputFromWindow(editorView.getWindowToken(),0);
            return true;
        }
        @Override public boolean sendKeyEvent(KeyEvent event) {
            return snapshot()!=null&&dispatchNativeKey(token,event);
        }
        @Override public boolean performContextMenuAction(int id) {
            if(snapshot()==null)return false;
            int key=0;
            if(id==android.R.id.copy)key='c';
            else if(id==android.R.id.cut)key='x';
            else if(id==android.R.id.paste||id==android.R.id.pasteAsPlainText)key='v';
            else if(id==android.R.id.selectAll)key='a';
            return key!=0&&clipboardKey(token,key);
        }
        @Override public void closeConnection() {
            // Complete a valid outstanding native batch; stale connections
            // have no right to finalize anything on the new editor.
            EditorSnapshot s=snapshot();
            while (s!=null && s.depth>0) {
                if (!edit(2,null,0,0)) break;
                s=snapshot();
            }
            retired=true;
        }
    }

    private int primary = -1;
    private boolean closing, surfaceLive;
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
            if (!run(handle, new GlyphProvider(), this)) {
                Log.e("VoaAppProbe", "native app runtime failed");
            }
        }, "voa-app-render");
        worker.start();
        EditorSurface view = new EditorSurface();
        editorView=view;
        view.getHolder().addCallback(this);
        view.setOnTouchListener((v, event) -> handleTouch(event));
        setContentView(view);
        view.requestFocus();
    }

    @Override public void surfaceCreated(SurfaceHolder holder) {
        // Dimensions and density are admitted by surfaceChanged.
        surfaceLive=false;
    }

    @Override public void surfaceChanged(SurfaceHolder holder, int format, int w, int h) {
        if (closing || session == 0 || w <= 0 || h <= 0) return;
        long previousEpoch=epoch;
        ++epoch;
        primary = -1;
        boolean accepted=attach(session, epoch, holder.getSurface(), w, h, getResources().getDisplayMetrics().density,surfaceLive);
        if(!accepted) {
            Log.e("VoaAppProbe", "native surface attach rejected");
            if(surfaceLive && previousEpoch!=0) detach(session,previousEpoch);
        }
        surfaceLive=accepted;
        refreshIME();
    }

    @Override public void surfaceDestroyed(SurfaceHolder holder) {
        primary = -1;
        surfaceLive=false;
        if (!closing && session != 0 && epoch != 0) detach(session, epoch);
        refreshIME();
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
        if (!focused) {cancelTouch(); if(session!=0&&!closing)focusLost(session);refreshIME();}
    }

    @Override protected void onPause() {
        cancelTouch();
        if(session!=0&&!closing)focusLost(session);refreshIME();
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
