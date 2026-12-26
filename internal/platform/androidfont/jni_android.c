#include "jni_android.h"
#include <jni.h>
#include <stdlib.h>
#include <android/log.h>

static int failed(JNIEnv *env) {
    if (!(*env)->ExceptionCheck(env)) return 0;
    (*env)->ExceptionDescribe(env);
    (*env)->ExceptionClear(env);
    return 1;
}
static uint8_t *copy_result(JNIEnv *env, jbyteArray payload, size_t max, size_t *length) {
    *length=0;
    if (failed(env) || payload==NULL) return NULL;
    jsize n=(*env)->GetArrayLength(env,payload);
    if (n<=0 || (size_t)n>max) return NULL;
    uint8_t *copy=malloc((size_t)n);
    if (!copy) return NULL;
    (*env)->GetByteArrayRegion(env,payload,0,n,(jbyte*)copy);
    if (failed(env)) {free(copy);return NULL;}
    *length=(size_t)n;
    return copy;
}
uint8_t *voa_font_shape(uintptr_t e, uintptr_t p, const uint16_t *text, int count,
                        float size, int bold, int mono, const uint16_t *family, int family_count,
                        const uint16_t *axes, int axes_count, size_t *length) {
    *length=0;
    if(count<0 || count>4096 || family_count<0 || family_count>256 || axes_count<0 || axes_count>4096 ||
       (count&&!text) || (family_count&&!family) || (axes_count&&!axes)) return NULL;
    JNIEnv *env=(JNIEnv*)e; jobject provider=(jobject)p;
    if ((*env)->PushLocalFrame(env,8)<0) {failed(env); return NULL;}
    uint8_t *out=NULL;
    jclass cls=(*env)->GetObjectClass(env,provider);
    jmethodID method=cls?(*env)->GetMethodID(env,cls,"shape","(Ljava/lang/String;FZZLjava/lang/String;Ljava/lang/String;)[B"):NULL;
    if (!failed(env) && method) {
        const jchar empty=0;
        jstring s=(*env)->NewString(env,count?(const jchar*)text:&empty,count);
        if (!failed(env) && s) {
            jstring f=(*env)->NewString(env,family_count?(const jchar*)family:&empty,family_count);
            if (!failed(env) && f) {
                jstring a=(*env)->NewString(env,axes_count?(const jchar*)axes:&empty,axes_count);
                if (!failed(env) && a) {
                    jbyteArray result=(jbyteArray)(*env)->CallObjectMethod(env,provider,method,s,(jfloat)size,(jboolean)bold,(jboolean)mono,f,a);
                    out=copy_result(env,result,1<<20,length);
                }
            }
        }
    }
    (*env)->PopLocalFrame(env,NULL);
    return out;
}
uint8_t *voa_font_mask(uintptr_t e, uintptr_t p, uint32_t face, uint32_t glyph,
                       float size, int phase, uint32_t foreground, size_t *length) {
    JNIEnv *env=(JNIEnv*)e; jobject provider=(jobject)p;
    if ((*env)->PushLocalFrame(env,4)<0) {failed(env);return NULL;}
    uint8_t *out=NULL;
    jclass cls=(*env)->GetObjectClass(env,provider);
    jmethodID method=cls?(*env)->GetMethodID(env,cls,"mask","(IIFII)[B"):NULL;
    if (!failed(env) && method) {
        jbyteArray result=(jbyteArray)(*env)->CallObjectMethod(env,provider,method,(jint)face,(jint)glyph,(jfloat)size,(jint)phase,(jint)foreground);
        out=copy_result(env,result,(32u<<20)+16,length);
    }
    (*env)->PopLocalFrame(env,NULL);
    return out;
}
