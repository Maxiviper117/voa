#include <jni.h>
#include <stdint.h>
#include <android/log.h>
#include "_cgo_export.h"
JNIEXPORT jboolean JNICALL Java_io_voa_fontprobe_ProbeActivity_draw(
        JNIEnv *env, jclass cls, jobject surface, jobject provider, jint width, jint height, jfloat density) {
    (void)cls;
    return voaFontDraw((uintptr_t)env,(uintptr_t)surface,(uintptr_t)provider,width,height,density) ? JNI_TRUE : JNI_FALSE;
}
void voa_font_log(const char *message) {
    __android_log_write(ANDROID_LOG_INFO,"VoaFontProbe",message);
}
