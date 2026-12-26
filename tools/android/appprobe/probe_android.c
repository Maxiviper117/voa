#include <jni.h>
#include <stdint.h>
#include <android/log.h>
#include "_cgo_export.h"

JNIEXPORT jlong JNICALL Java_io_voa_appprobe_AppActivity_create(
        JNIEnv *env,jclass cls,jint refresh) {
    (void)env; (void)cls; return (jlong)voaAppCreate(refresh);
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_run(
        JNIEnv *env,jclass cls,jlong handle,jobject provider) {
    (void)cls; return voaAppRun((uintptr_t)handle,(uintptr_t)env,(uintptr_t)provider)?JNI_TRUE:JNI_FALSE;
}
JNIEXPORT jboolean JNICALL Java_io_voa_appprobe_AppActivity_attach(
        JNIEnv *env,jclass cls,jlong handle,jlong epoch,jobject surface,jint width,jint height,jfloat density) {
    (void)cls; return voaAppAttach((uintptr_t)handle,(uint64_t)epoch,(uintptr_t)env,(uintptr_t)surface,width,height,density)?JNI_TRUE:JNI_FALSE;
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
