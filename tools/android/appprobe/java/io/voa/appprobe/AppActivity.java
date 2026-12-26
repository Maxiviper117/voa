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
import android.view.View;
import android.view.accessibility.AccessibilityManager;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityNodeProvider;
import android.view.accessibility.AccessibilityEvent;
import android.graphics.Rect;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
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
    private static native byte[] accessibilityState(long session);
    private static native boolean accessibilityAction(long session,long epoch,long revision,int id,int action,float progress);
    private static native void accessibilityFocusGained(long session);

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
    private boolean accessibilityPaused;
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

    // Android owns only virtual accessibility focus/hover. The checked
    // state, names, geometry and identities are snapshots from the Go actor.
    private static final class AccessibleControl {
        final int id,flags,role,progress; final Rect pixels; final String name,value;
        AccessibleControl(int id,Rect pixels,int flags,int role,int progress,String name,String value){this.id=id;this.pixels=pixels;this.flags=flags;this.role=role;this.progress=progress;this.name=name;this.value=value;}
        String className(){switch(role){case 0:return "android.widget.Switch";case 1:return "android.widget.Button";case 2:return "android.widget.SeekBar";case 3:return "android.widget.CheckBox";case 4:return "android.widget.RadioButton";case 5:return "android.widget.Spinner";default:return "android.widget.CheckedTextView";}}
        boolean checkable(){return role==0||role==3||role==4||role==6;}
        boolean mixed(){return (flags&4)!=0;}
        boolean clickable(){return enabled()&&role!=2&&!(role==4&&checked());}
        boolean checked(){return (flags&1)!=0;}
        boolean enabled(){return (flags&2)==0;}
    }
    private static final class AccessibleFrame {
        long epoch,revision; int width,height;
        final List<AccessibleControl> nodes=new ArrayList<>();
        AccessibleControl find(int id){for(AccessibleControl n:nodes)if(n.id==id)return n;return null;}
    }
    private AccessibleFrame currentAccessibility(){
        AccessibleFrame out=new AccessibleFrame();
        if(closing||accessibilityPaused||session==0||!surfaceLive||editorView==null||!editorView.hasWindowFocus())return out;
        byte[] wire=accessibilityState(session);
        if(wire==null||wire.length<28||wire.length>28+128*(40+2*1024))return out;
        try{
            ByteBuffer b=ByteBuffer.wrap(wire).order(ByteOrder.LITTLE_ENDIAN);
            out.epoch=b.getLong();out.revision=b.getLong();out.width=b.getInt();out.height=b.getInt();
            int count=b.getInt();
            if(out.epoch!=epoch||out.revision<=0||out.width<=0||out.height<=0||count<0||count>128)return new AccessibleFrame();
            for(int i=0;i<count;i++){
                int id=b.getInt(),l=b.getInt(),t=b.getInt(),r=b.getInt(),bottom=b.getInt(),flags=b.getInt(),role=b.getInt(),progress=b.getInt(),n=b.getInt(),v=b.getInt();
                if(id<=0||l<0||t<0||r<=l||bottom<=t||r>out.width||bottom>out.height||(flags&~7)!=0||role<0||role>6||((role==1||role==2||role==5)&&(flags&1)!=0)||((flags&4)!=0&&(role!=3||(flags&1)!=0))||(role!=2&&progress!=0)||progress<0||progress>100||n<=0||n>1024||v<0||v>1024||(role!=5&&v!=0)||n+v>b.remaining()||out.find(id)!=null)return new AccessibleFrame();
                byte[] name=new byte[n],value=new byte[v];b.get(name);b.get(value);
                out.nodes.add(new AccessibleControl(id,new Rect(l,t,r,bottom),flags,role,progress,new String(name,StandardCharsets.UTF_8),new String(value,StandardCharsets.UTF_8)));
            }
            if(b.hasRemaining())return new AccessibleFrame();
            return out;
        }catch(RuntimeException malformed){return new AccessibleFrame();}
    }
    private final AtomicBoolean accessibilityNotification=new AtomicBoolean();
    public void notifyAccessibility(){
        if(accessibilityNotification.compareAndSet(false,true))uiHandler.post(()->{
            accessibilityNotification.set(false);
            if(editorView!=null&&!closing)editorView.access.refresh();
        });
    }
    private final class ControlProvider extends AccessibilityNodeProvider {
        final EditorSurface view;
        int focused=-1,hovered=-1;
        AccessibleFrame last=new AccessibleFrame();
        ControlProvider(EditorSurface view){this.view=view;}
        Rect local(AccessibleFrame f,AccessibleControl n){
            if(f.width<=0||f.height<=0)return new Rect();
            return new Rect((int)Math.floor(n.pixels.left*(double)view.getWidth()/f.width),
                (int)Math.floor(n.pixels.top*(double)view.getHeight()/f.height),
                (int)Math.ceil(n.pixels.right*(double)view.getWidth()/f.width),
                (int)Math.ceil(n.pixels.bottom*(double)view.getHeight()/f.height));
        }
        boolean visible(Rect r){
            Rect clip=new Rect();
            return view.isShown()&&view.getLocalVisibleRect(clip)&&r.intersect(clip);
        }
        @Override public AccessibilityNodeInfo createAccessibilityNodeInfo(int id){
            AccessibleFrame f=currentAccessibility();
            if(id==View.NO_ID){
                AccessibilityNodeInfo info=AccessibilityNodeInfo.obtain(view);
                view.onInitializeAccessibilityNodeInfo(info);
                for(AccessibleControl n:f.nodes)if(visible(local(f,n)))info.addChild(view,n.id);
                return info;
            }
            AccessibleControl n=f.find(id);if(n==null)return null;
            Rect bounds=local(f,n);boolean shown=visible(bounds);
            if(!shown)return null;
            AccessibilityNodeInfo info=AccessibilityNodeInfo.obtain();
            info.setSource(view,id);info.setParent(view);info.setPackageName(getPackageName());
            info.setClassName(n.className());info.setText(n.name);
            info.setEnabled(n.enabled());info.setCheckable(n.checkable());info.setChecked(n.checkable()&&n.checked());
            if(n.mixed())info.setStateDescription("Mixed");
            if(n.role==5&&!n.value.isEmpty())info.setStateDescription(n.value);
            if(n.role==6)info.setSelected(n.checked());
            if(n.role==2)info.setRangeInfo(AccessibilityNodeInfo.RangeInfo.obtain(AccessibilityNodeInfo.RangeInfo.RANGE_TYPE_INT,0,100,n.progress));
            info.setClickable(n.clickable());info.setScrollable(n.enabled()&&n.role==2);info.setFocusable(true);
            // Accessibility focus is separate from text/keyboard focus.
            info.setAccessibilityFocused(focused==id);
            info.addAction(focused==id?AccessibilityNodeInfo.ACTION_CLEAR_ACCESSIBILITY_FOCUS:AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS);
            if(n.enabled()){
                if(n.clickable())info.addAction(AccessibilityNodeInfo.ACTION_CLICK);
                else if(n.role==2) {
                    info.addAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SET_PROGRESS);
                    if(n.progress<100)info.addAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD);
                    if(n.progress>0)info.addAction(AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD);
                }
            }
            info.setBoundsInParent(bounds);
            int[] xy=new int[2];view.getLocationOnScreen(xy);bounds.offset(xy[0],xy[1]);
            info.setBoundsInScreen(bounds);info.setVisibleToUser(true);
            return info;
        }
        @Override public List<AccessibilityNodeInfo> findAccessibilityNodeInfosByText(String text,int id){
            List<AccessibilityNodeInfo> result=new ArrayList<>();
            if(text==null||text.isEmpty())return result;
            AccessibleFrame f=currentAccessibility();
            String query=text.toLowerCase(Locale.ROOT);
            for(AccessibleControl n:f.nodes){
                if((id==View.NO_ID||id==n.id)&&(n.name.toLowerCase(Locale.ROOT).contains(query)||n.value.toLowerCase(Locale.ROOT).contains(query))){
                    AccessibilityNodeInfo info=createAccessibilityNodeInfo(n.id);
                    if(info!=null)result.add(info);
                }
            }
            return result;
        }
        @Override public AccessibilityNodeInfo findFocus(int focus){
            return focus==AccessibilityNodeInfo.FOCUS_ACCESSIBILITY&&focused>0?createAccessibilityNodeInfo(focused):null;
        }
        void event(int type,int id,AccessibleControl n){
            AccessibilityManager manager=getSystemService(AccessibilityManager.class);
            if(manager==null||!manager.isEnabled()||view.getParent()==null)return;
            AccessibilityEvent e=AccessibilityEvent.obtain(type);
            e.setSource(view,id);e.setPackageName(getPackageName());
            e.setClassName(n==null?"android.view.SurfaceView":n.className());
            if(n!=null){e.getText().add(n.name);e.setChecked(n.checked());e.setEnabled(n.enabled());}
            if(type==AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED)e.setContentChangeTypes(n==null?AccessibilityEvent.CONTENT_CHANGE_TYPE_SUBTREE:AccessibilityEvent.CONTENT_CHANGE_TYPE_STATE_DESCRIPTION);
            view.getParent().requestSendAccessibilityEvent(view,e);
        }
        @Override public boolean performAction(int id,int action,Bundle arguments){
            AccessibleFrame f=currentAccessibility();AccessibleControl n=f.find(id);
            if(n==null||!visible(local(f,n)))return false;
            if(action==AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS){
                if(focused==id)return false;
                if(focused>0)event(AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED,focused,f.find(focused));
                focused=id;event(AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUSED,id,n);return true;
            }
            if(action==AccessibilityNodeInfo.ACTION_CLEAR_ACCESSIBILITY_FOCUS&&focused==id){
                focused=-1;event(AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED,id,n);return true;
            }
            // Return accepted intent only. Never update the Java checked state.
            if(!n.enabled())return false;
            if(action==AccessibilityNodeInfo.ACTION_CLICK&&n.clickable())return accessibilityAction(session,f.epoch,f.revision,id,0,0);
            if(n.role==2){
                if(action==AccessibilityNodeInfo.AccessibilityAction.ACTION_SET_PROGRESS.getId()){
                    if(arguments==null||!arguments.containsKey(AccessibilityNodeInfo.ACTION_ARGUMENT_PROGRESS_VALUE))return false;
                    float progress=arguments.getFloat(AccessibilityNodeInfo.ACTION_ARGUMENT_PROGRESS_VALUE,Float.NaN);
                    if(!Float.isFinite(progress)||progress<0||progress>100)return false;
                    return accessibilityAction(session,f.epoch,f.revision,id,1,progress);
                }
                if(action==AccessibilityNodeInfo.ACTION_SCROLL_FORWARD&&n.progress<100)return accessibilityAction(session,f.epoch,f.revision,id,2,0);
                if(action==AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD&&n.progress>0)return accessibilityAction(session,f.epoch,f.revision,id,3,0);
            }
            return false;
        }
        boolean hover(MotionEvent e){
            AccessibilityManager manager=getSystemService(AccessibilityManager.class);
            if(manager==null||!manager.isTouchExplorationEnabled())return false;
            AccessibleFrame f=currentAccessibility();int id=-1;
            if(e.getActionMasked()!=MotionEvent.ACTION_HOVER_EXIT){
                for(AccessibleControl n:f.nodes){Rect r=local(f,n);if(visible(r)&&r.contains((int)e.getX(),(int)e.getY())){id=n.id;break;}}
            }
            if(id!=hovered){
                if(hovered>0)event(AccessibilityEvent.TYPE_VIEW_HOVER_EXIT,hovered,f.find(hovered));
                hovered=id;
                if(id>0)event(AccessibilityEvent.TYPE_VIEW_HOVER_ENTER,id,f.find(id));
            }
            return id>0||e.getActionMasked()==MotionEvent.ACTION_HOVER_EXIT;
        }
        void refresh(){
            AccessibleFrame f=currentAccessibility();
            // An accepted-frame callback can race another post. Keep focus
            // on the same live epoch until the next complete snapshot.
            if(f.epoch==0&&!accessibilityPaused&&surfaceLive&&view.hasWindowFocus()&&last.epoch==epoch)return;
            if(focused>0&&f.find(focused)==null){event(AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED,focused,last.find(focused));focused=-1;}
            if(hovered>0&&f.find(hovered)==null){event(AccessibilityEvent.TYPE_VIEW_HOVER_EXIT,hovered,last.find(hovered));hovered=-1;}
            boolean changed=f.epoch!=last.epoch||f.nodes.size()!=last.nodes.size();
            for(AccessibleControl n:f.nodes){
                AccessibleControl prior=last.find(n.id);
                if(prior==null||prior.flags!=n.flags||prior.role!=n.role||prior.progress!=n.progress||!prior.value.equals(n.value)||!prior.pixels.equals(n.pixels)||!prior.name.equals(n.name))changed=true;
                if(prior!=null&&(prior.checked()!=n.checked()||prior.mixed()!=n.mixed()||prior.progress!=n.progress||!prior.value.equals(n.value)))event(AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED,n.id,n);
            }
            last=f;
            if(changed)event(AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED,View.NO_ID,null);
        }
    }

    private final class EditorSurface extends SurfaceView {
        final ControlProvider access=new ControlProvider(this);
        @Override public AccessibilityNodeProvider getAccessibilityNodeProvider(){return access;}
        @Override public boolean dispatchHoverEvent(MotionEvent e){return access.hover(e)||super.dispatchHoverEvent(e);}

        EditorSurface() { super(AppActivity.this); setFocusable(true); setFocusableInTouchMode(true); setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_YES); }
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
        if (session == 0) {
            Log.e("VoaAppProbe", "no registered native program");
            finish();
            return;
        }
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
        refreshIME(); if(editorView!=null)editorView.access.refresh();
    }

    @Override public void surfaceDestroyed(SurfaceHolder holder) {
        primary = -1;
        surfaceLive=false;
        if (!closing && session != 0 && epoch != 0) detach(session, epoch);
        refreshIME(); if(editorView!=null)editorView.access.refresh();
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
        else if(session!=0&&!closing&&!accessibilityPaused)accessibilityFocusGained(session);
        if(editorView!=null)editorView.access.refresh();
    }

    @Override protected void onResume() {
        super.onResume();
        accessibilityPaused=false;
        if(session!=0&&!closing&&editorView!=null&&editorView.hasWindowFocus())accessibilityFocusGained(session);
    }

    @Override protected void onPause() {
        accessibilityPaused=true;
        cancelTouch();
        if(session!=0&&!closing)focusLost(session);refreshIME();
        if(editorView!=null)editorView.access.refresh();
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
