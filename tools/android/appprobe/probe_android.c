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
