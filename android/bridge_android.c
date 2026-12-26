#include <jni.h>
#include <stdint.h>
#include <android/log.h>
#include "_cgo_export.h"

JNIEXPORT jlong JNICALL Java_io_voa_appprobe_AppActivity_create(
        JNIEnv *env,jclass cls,jint refresh) {
    (void)env; (void)cls; return (jlong)voaAppCreate(refresh);
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_run(
        JNIEnv *env,jclass cls,jlong handle,jobject provider,jobject activity) {
    (void)cls; return voaAppRun((uintptr_t)handle,(uintptr_t)env,(uintptr_t)provider,(uintptr_t)activity)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_attach(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch,jobject surface,jint width,jint height,jfloat density,jboolean resize) {
    (void)cls; return voaAppAttach((uintptr_t)handle,(uint64_t)epoch,(uintptr_t)env,(uintptr_t)surface,width,height,density,resize?1:0)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT void JNICALL Java_io_voa_appprobe_AppActivity_detach(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch) {
    (void)env; (void)cls; voaAppDetach((uintptr_t)handle,(uint64_t)epoch);
}
JNIEXPORT jlong JNICALL Java_io_voa_appprobe_AppActivity_requestRedraw(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch) {
    (void)env; (void)cls; return (jlong)voaAppRequestRedraw((uintptr_t)handle,(uint64_t)epoch);
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_awaitRedraw(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch,jlong ticket) {
    (void)env; (void)cls; return voaAppAwaitRedraw((uintptr_t)handle,(uint64_t)epoch,(uint64_t)ticket)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_touch(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch,jlong id,jint kind,jfloat x,jfloat y) {
    (void)env; (void)cls; return voaAppTouch((uintptr_t)handle,(uint64_t)epoch,(uint64_t)id,kind,x,y)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT void JNICALL Java_io_voa_appprobe_AppActivity_stop(
        JNIEnv *env,jclass cls,jlong handle) {
    (void)env; (void)cls; voaAppStop((uintptr_t)handle);
}
JNIEXPORT void JNICALL Java_io_voa_appprobe_AppActivity_destroy(
        JNIEnv *env,jclass cls,jlong handle) {
    (void)env; (void)cls; voaAppDestroy((uintptr_t)handle);
}

void voa_app_log(const char *message) {
    __android_log_write(ANDROID_LOG_INFO,"VoaAppProbe",message);
}


void voa_app_notify_ime(uintptr_t env_addr, uintptr_t activity_addr) {
    JNIEnv *env = (JNIEnv*)env_addr;
    jobject activity = (jobject)activity_addr;
    jclass cls = (*env)->GetObjectClass(env, activity);
    if (!cls) return;
    jmethodID notify = (*env)->GetMethodID(env,cls,"notifyIME","()V");
    if (notify) (*env)->CallVoidMethod(env,activity,notify);
    (*env)->DeleteLocalRef(env,cls);
}

uintptr_t voa_app_ime_snapshot(uintptr_t env_addr, uint64_t token, int active, int full, int depth, int cursor, int anchor, int markStart, int markEnd, const uint16_t *text, int length) {
    JNIEnv *env=(JNIEnv*)env_addr;
    jclass cls=(*env)->FindClass(env,"io/voa/appprobe/AppActivity$EditorSnapshot");
    if (!cls) return 0;
    jmethodID init=(*env)->GetMethodID(env,cls,"<init>","(JZZIIIIILjava/lang/String;)V");
    if (!init) { (*env)->DeleteLocalRef(env,cls); return 0; }
    jchar empty=0;
    jstring str=(*env)->NewString(env,length?(const jchar*)text:&empty,(jsize)length);
    jobject result=NULL;
    if (str) {
        result=(*env)->NewObject(env,cls,init,(jlong)token,active?JNI_TRUE:JNI_FALSE,full?JNI_TRUE:JNI_FALSE,(jint)depth,(jint)cursor,(jint)anchor,(jint)markStart,(jint)markEnd,str);
        (*env)->DeleteLocalRef(env,str);
    }
    (*env)->DeleteLocalRef(env,cls);
    return (uintptr_t)result;
}

JNIEXPORT jobject JNICALL Java_io_voa_appprobe_AppActivity_imeState(JNIEnv *env,jclass cls,jlong handle) {
    (void)cls; return (jobject)voaAppIMEState((uintptr_t)handle,(uintptr_t)env);
}

JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_imeEdit(JNIEnv *env,jclass cls,jlong handle,jlong token,jint op,jstring text,jint a,jint b) {
    (void)cls;
    const jchar *chars=NULL;
    jsize len=0;
    if (text) {
        len=(*env)->GetStringLength(env,text);
        if (len>8096) return JNI_FALSE;
        chars=(*env)->GetStringChars(env,text,NULL);
        if (!chars) return JNI_FALSE;
    }
    int result=voaAppIMEEdit((uintptr_t)handle,(uint64_t)token,op,(uint16_t*)chars,len,a,b);
    if (chars) (*env)->ReleaseStringChars(env,text,chars);
    return result?JNI_TRUE:JNI_FALSE;
}

JNIEXPORT void JNICALL Java_io_voa_appprobe_AppActivity_focusLost(JNIEnv *env,jclass cls,jlong handle) {
    (void)env; (void)cls; voaAppFocusLost((uintptr_t)handle);
}


void voa_app_notify_clipboard(uintptr_t env_addr,uintptr_t activity_addr){
    JNIEnv *env=(JNIEnv*)env_addr; jobject activity=(jobject)activity_addr;
    jclass cls=(*env)->GetObjectClass(env,activity);
    if(!cls)return;
    jmethodID method=(*env)->GetMethodID(env,cls,"notifyClipboard","()V");
    if(method)(*env)->CallVoidMethod(env,activity,method);
    (*env)->DeleteLocalRef(env,cls);
}
uintptr_t voa_app_clipboard_job(uintptr_t env_addr,uint64_t id,int write,const uint16_t *text,int length){
    JNIEnv *env=(JNIEnv*)env_addr;
    jclass cls=(*env)->FindClass(env,"io/voa/appprobe/AppActivity$ClipboardJob");
    if(!cls)return 0;
    jmethodID init=(*env)->GetMethodID(env,cls,"<init>","(JZLjava/lang/String;)V");
    if(!init){(*env)->DeleteLocalRef(env,cls);return 0;}
    jchar empty=0;
    jstring str=(*env)->NewString(env,length?(const jchar*)text:&empty,length);
    jobject job=NULL;
    if(str){job=(*env)->NewObject(env,cls,init,(jlong)id,write?JNI_TRUE:JNI_FALSE,str);(*env)->DeleteLocalRef(env,str);}
    (*env)->DeleteLocalRef(env,cls);
    return (uintptr_t)job;
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_clipboardAction(JNIEnv *env,jclass cls,jlong handle,jlong token,jint key){
    (void)env;(void)cls;return voaAppClipboardAction((uintptr_t)handle,(uint64_t)token,key)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT jobject JNICALL Java_io_voa_appprobe_AppActivity_takeClipboard(JNIEnv *env,jclass cls,jlong handle){
    (void)cls;return (jobject)voaAppTakeClipboard((uintptr_t)handle,(uintptr_t)env);
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_completeClipboard(JNIEnv *env,jclass cls,jlong handle,jlong id,jboolean success,jstring text){
    (void)cls;
    const jchar *chars=NULL;jsize len=0;
    if(text){
        len=(*env)->GetStringLength(env,text);
        if(len>1048576)return voaAppCompleteClipboard((uintptr_t)handle,(uint64_t)id,0,NULL,0)?JNI_TRUE:JNI_FALSE;
        chars=(*env)->GetStringChars(env,text,NULL);
        if(!chars)return JNI_FALSE;
    }
    int result=voaAppCompleteClipboard((uintptr_t)handle,(uint64_t)id,success?1:0,(uint16_t*)chars,len);
    if(chars)(*env)->ReleaseStringChars(env,text,chars);
    return result?JNI_TRUE:JNI_FALSE;
}

int voa_app_dead_char(uintptr_t env_addr, int accent, int base) {
    JNIEnv *env=(JNIEnv*)env_addr;
    jclass cls=(*env)->FindClass(env,"android/view/KeyCharacterMap");
    if (!cls) { if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env); return -1; }
    jmethodID method=(*env)->GetStaticMethodID(env,cls,"getDeadChar","(II)I");
    jint result=method?(*env)->CallStaticIntMethod(env,cls,method,(jint)accent,(jint)base):-1;
    if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); result=-1; }
    (*env)->DeleteLocalRef(env,cls);
    return result;
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_hardwareKey(JNIEnv *env,jclass cls,jlong handle,jlong epoch,jlong token,jint device,jint code,jint unicode,jboolean shift,jboolean ctrl,jboolean repeat){
    (void)cls;
    return voaAppHardwareKey((uintptr_t)handle,(uintptr_t)env,(uint64_t)epoch,(uint64_t)token,device,code,unicode,shift,ctrl,repeat)?JNI_TRUE:JNI_FALSE;
}

void voa_app_notify_accessibility(uintptr_t env_addr,uintptr_t activity_addr){
    JNIEnv *env=(JNIEnv*)env_addr; jobject activity=(jobject)activity_addr;
    jclass cls=(*env)->GetObjectClass(env,activity);
    if(!cls)return;
    jmethodID method=(*env)->GetMethodID(env,cls,"notifyAccessibility","()V");
    if(method)(*env)->CallVoidMethod(env,activity,method);
    (*env)->DeleteLocalRef(env,cls);
}
uintptr_t voa_app_accessibility_bytes(uintptr_t env_addr,const uint8_t *data,int length){
    JNIEnv *env=(JNIEnv*)env_addr;
    if(length<28||length>28+128*(40+2*1024))return 0;
    jbyteArray out=(*env)->NewByteArray(env,(jsize)length);
    if(out)(*env)->SetByteArrayRegion(env,out,0,(jsize)length,(const jbyte*)data);
    return (uintptr_t)out;
}
JNIEXPORT jbyteArray JNICALL Java_io_voa_appprobe_AppActivity_accessibilityState(JNIEnv *env,jclass cls,jlong handle){
    (void)cls;return (jbyteArray)voaAppAccessibilityState((uintptr_t)handle,(uintptr_t)env);
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_accessibilityAction(JNIEnv *env,jclass cls,jlong handle,jlong epoch,jlong revision,jint id,jint action,jfloat progress){
    (void)env;(void)cls;return voaAppAccessibilityAction((uintptr_t)handle,(uint64_t)epoch,(uint64_t)revision,id,action,progress)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT void JNICALL Java_io_voa_appprobe_AppActivity_accessibilityFocusGained(JNIEnv *env,jclass cls,jlong handle){
    (void)env;(void)cls;voaAppAccessibilityFocusGained((uintptr_t)handle);
}

/* Java copies the bounded wire data to its own direct buffers. No Go pointer
 * survives the JNI call, and all local references are retired on failure. */
int voa_app_fonts(uintptr_t env_addr, uintptr_t provider_addr, const uint8_t *data, int size) {
    JNIEnv *env=(JNIEnv*)env_addr;
    jobject provider=(jobject)provider_addr;
    if (!data || size<1 || size>(16<<20)+4096) return 0;
    jclass cls=(*env)->GetObjectClass(env,provider);
    if (!cls) goto fail;
    jmethodID method=(*env)->GetMethodID(env,cls,"registerFonts","([B)V");
    (*env)->DeleteLocalRef(env,cls);
    if (!method) goto fail;
    jbyteArray bytes=(*env)->NewByteArray(env,size);
    if (!bytes) goto fail;
    (*env)->SetByteArrayRegion(env,bytes,0,size,(const jbyte*)data);
    if (!(*env)->ExceptionCheck(env)) (*env)->CallVoidMethod(env,provider,method,bytes);
    (*env)->DeleteLocalRef(env,bytes);
    if (!(*env)->ExceptionCheck(env)) return 1;
fail:
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionDescribe(env);
        (*env)->ExceptionClear(env);
    }
    return 0;
}
