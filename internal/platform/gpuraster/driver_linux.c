//go:build linux && cgo

#include "gpu.h"
#include <dlfcn.h>
#include <pthread.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <limits.h>

// Define only the small EGL/GL ABI used here. Runtime library loading keeps
// the optional experimental compute rasterizer independent of SDL/GL headers
// and does not introduce a link-time dependency on EGL for the CPU backend.
typedef void* EGLDisplay;
typedef void* EGLConfig;
typedef void* EGLContext;
typedef void* EGLSurface;
typedef int EGLint;
typedef unsigned int EGLBoolean;
typedef unsigned int GLenum;
typedef unsigned int GLuint;
typedef int GLint;
typedef int GLsizei;
typedef char GLchar;
typedef ptrdiff_t GLsizeiptr;
typedef ptrdiff_t GLintptr;
typedef unsigned int GLbitfield;
typedef unsigned char GLubyte;

enum {
    EGL_PLATFORM_SURFACELESS_MESA = 0x31DD, EGL_OPENGL_API = 0x30A2,
    EGL_NONE = 0x3038, EGL_SURFACE_TYPE = 0x3033, EGL_PBUFFER_BIT = 1,
    EGL_RENDERABLE_TYPE = 0x3040, EGL_OPENGL_BIT = 8,
    EGL_CONTEXT_MAJOR_VERSION = 0x3098, EGL_CONTEXT_MINOR_VERSION = 0x30FB,
    EGL_CONTEXT_OPENGL_PROFILE_MASK = 0x30FD, EGL_CONTEXT_OPENGL_CORE_PROFILE_BIT = 1,
    EGL_WIDTH = 0x3057, EGL_HEIGHT = 0x3056,
    GL_COMPUTE_SHADER = 0x91B9, GL_COMPILE_STATUS = 0x8B81,
    GL_LINK_STATUS = 0x8B82, GL_SHADER_STORAGE_BUFFER = 0x90D2,
    GL_DYNAMIC_DRAW = 0x88E8, GL_DYNAMIC_COPY = 0x88EA,
    GL_TEXTURE_2D = 0x0DE1, GL_R32UI = 0x8236, GL_WRITE_ONLY = 0x88B9,
    GL_RED_INTEGER = 0x8D94, GL_UNSIGNED_INT = 0x1405,
    GL_SHADER_STORAGE_BARRIER_BIT = 0x2000, GL_SHADER_IMAGE_ACCESS_BARRIER_BIT = 0x20,
    GL_TEXTURE_UPDATE_BARRIER_BIT = 0x100, GL_TEXTURE_FETCH_BARRIER_BIT = 0x8,
    GL_BUFFER_UPDATE_BARRIER_BIT = 0x200, GL_RENDERER = 0x1F01, GL_VERSION = 0x1F02,
    GL_MAX_SHADER_STORAGE_BLOCK_SIZE = 0x90DE, GL_MAX_TEXTURE_SIZE = 0x0D33
};

#define EGL_FUNCTIONS(X) \
 X(void*, eglGetProcAddress, (const char*)) \
 X(EGLBoolean, eglInitialize, (EGLDisplay, EGLint*, EGLint*)) \
 X(EGLBoolean, eglBindAPI, (unsigned int)) \
 X(EGLBoolean, eglChooseConfig, (EGLDisplay,const EGLint*,EGLConfig*,EGLint,EGLint*)) \
 X(EGLContext, eglCreateContext, (EGLDisplay,EGLConfig,EGLContext,const EGLint*)) \
 X(EGLSurface, eglCreatePbufferSurface, (EGLDisplay,EGLConfig,const EGLint*)) \
 X(EGLBoolean, eglMakeCurrent, (EGLDisplay,EGLSurface,EGLSurface,EGLContext)) \
 X(EGLContext, eglGetCurrentContext, (void)) \
 X(EGLBoolean, eglDestroyContext, (EGLDisplay,EGLContext)) \
 X(EGLBoolean, eglDestroySurface, (EGLDisplay,EGLSurface)) \
 X(EGLBoolean, eglTerminate, (EGLDisplay)) \
 X(EGLint, eglGetError, (void))
#define GL_FUNCTIONS(X) \
 X(const GLubyte*, glGetString, (GLenum)) \
 X(GLenum, glGetError, (void)) \
 X(void, glGetIntegerv, (GLenum, GLint*)) \
 X(GLuint, glCreateShader, (GLenum)) \
 X(void, glShaderSource, (GLuint,GLsizei,const GLchar*const*,const GLint*)) \
 X(void, glCompileShader, (GLuint)) \
 X(void, glGetShaderiv, (GLuint,GLenum,GLint*)) \
 X(void, glGetShaderInfoLog, (GLuint,GLsizei,GLsizei*,GLchar*)) \
 X(void, glDeleteShader, (GLuint)) \
 X(GLuint, glCreateProgram, (void)) \
 X(void, glAttachShader, (GLuint,GLuint)) \
 X(void, glLinkProgram, (GLuint)) \
 X(void, glGetProgramiv, (GLuint,GLenum,GLint*)) \
 X(void, glGetProgramInfoLog, (GLuint,GLsizei,GLsizei*,GLchar*)) \
 X(void, glDeleteProgram, (GLuint)) \
 X(void, glUseProgram, (GLuint)) \
 X(GLint, glGetUniformLocation, (GLuint,const GLchar*)) \
 X(void, glUniform1ui, (GLint,GLuint)) \
 X(void, glUniform2i, (GLint,GLint,GLint)) \
 X(void, glGenBuffers, (GLsizei,GLuint*)) \
 X(void, glDeleteBuffers, (GLsizei,const GLuint*)) \
 X(void, glBindBuffer, (GLenum,GLuint)) \
 X(void, glBufferData, (GLenum,GLsizeiptr,const void*,GLenum)) \
 X(void, glBufferSubData, (GLenum,GLintptr,GLsizeiptr,const void*)) \
 X(void, glGetBufferSubData, (GLenum,GLintptr,GLsizeiptr,void*)) \
 X(void, glBindBufferBase, (GLenum,GLuint,GLuint)) \
 X(void, glGenTextures, (GLsizei,GLuint*)) \
 X(void, glDeleteTextures, (GLsizei,const GLuint*)) \
 X(void, glBindTexture, (GLenum,GLuint)) \
 X(void, glTexStorage2D, (GLenum,GLsizei,GLenum,GLsizei,GLsizei)) \
 X(void, glBindImageTexture, (GLuint,GLuint,GLint,unsigned char,GLint,GLenum,GLenum)) \
 X(void, glGetTexImage, (GLenum,GLint,GLenum,GLenum,void*)) \
 X(void, glDispatchCompute, (GLuint,GLuint,GLuint)) \
 X(void, glMemoryBarrier, (GLbitfield)) \
 X(void, glFinish, (void))

struct voa_gpu {
    void *lib;
    EGLDisplay d;
    EGLContext ctx;
    EGLSurface surface;
    int w,h,max_edges,block_limit;
    pthread_t owner;
    GLuint flatten,rows,raster,texture,b[9];
    size_t cap[9];
    char renderer[256],version[256];
#define X(ret,name,args) ret (*name) args;
    EGL_FUNCTIONS(X)
    GL_FUNCTIONS(X)
#undef X
};

static void msg(char *err, int cap, const char *s) { snprintf(err,cap,"%s",s); }
static int checkgl(voa_gpu *g, char *err, int cap, const char *where) {
    GLenum e=g->glGetError();
    if (e) { snprintf(err,cap,"%s GL error 0x%x",where,e); return 0; }
    return 1;
}
static GLuint program(voa_gpu *g, const char *src, char *err, int cap) {
    GLuint sh=g->glCreateShader(GL_COMPUTE_SHADER);
    if (!sh) { msg(err,cap,"create compute shader failed"); return 0; }
    g->glShaderSource(sh,1,&src,NULL);
    g->glCompileShader(sh);
    GLint good=0;
    g->glGetShaderiv(sh,GL_COMPILE_STATUS,&good);
    if (!good) { msg(err,cap,"shader compile: "); size_t used=strlen(err); g->glGetShaderInfoLog(sh,cap-(int)used,NULL,err+used); g->glDeleteShader(sh); return 0; }
    GLuint p=g->glCreateProgram(); g->glAttachShader(p,sh); g->glLinkProgram(p);
    g->glDeleteShader(sh);
    g->glGetProgramiv(p,GL_LINK_STATUS,&good);
    if (!good) { msg(err,cap,"shader link: "); size_t used=strlen(err); g->glGetProgramInfoLog(p,cap-(int)used,NULL,err+used); g->glDeleteProgram(p); return 0; }
    return p;
}
int voa_gpu_owner(voa_gpu *g) { return g && pthread_equal(g->owner,pthread_self()) && g->eglGetCurrentContext()==g->ctx; }
void voa_gpu_close(voa_gpu *g) {
    if (!g) return;
    if (g->ctx) {
        if (g->glDeleteProgram) {
            if(g->flatten) g->glDeleteProgram(g->flatten);
            if(g->raster) g->glDeleteProgram(g->raster);
            if(g->rows) g->glDeleteProgram(g->rows);
        }
        if (g->glDeleteTextures && g->texture) g->glDeleteTextures(1,&g->texture);
        if (g->glDeleteBuffers) g->glDeleteBuffers(9,g->b);
        g->eglMakeCurrent(g->d,NULL,NULL,NULL);
        g->eglDestroyContext(g->d,g->ctx);
    }
    if(g->surface) g->eglDestroySurface(g->d,g->surface);
    if(g->d) g->eglTerminate(g->d);
    if(g->lib) dlclose(g->lib);
    free(g);
}
voa_gpu *voa_gpu_open(int w,int h,int max_edges,const char *flat,const char *rows,const char *rast,char *err,int cap) {
    voa_gpu *g=calloc(1,sizeof(*g));
    if(!g) { msg(err,cap,"out of memory"); return NULL; }
    g->w=w; g->h=h; g->max_edges=max_edges; g->owner=pthread_self();
    g->lib=dlopen("libEGL.so.1",RTLD_NOW|RTLD_LOCAL);
    if(!g->lib) { msg(err,cap,"EGL library unavailable"); goto failed; }
#define X(ret,name,args) g->name=dlsym(g->lib,#name); if(!g->name) { msg(err,cap,"missing EGL entry " #name); goto failed; }
    EGL_FUNCTIONS(X)
#undef X
    if(g->eglGetCurrentContext()) { msg(err,cap,"another EGL context is already current"); goto failed; }
    EGLDisplay (*getPlatform)(unsigned int,void*,const EGLint*)=g->eglGetProcAddress("eglGetPlatformDisplayEXT");
    if(!getPlatform) { msg(err,cap,"surfaceless EGL unavailable"); goto failed; }
    g->d=getPlatform(EGL_PLATFORM_SURFACELESS_MESA,NULL,NULL);
    if(!g->d || !g->eglInitialize(g->d,NULL,NULL) || !g->eglBindAPI(EGL_OPENGL_API)) { msg(err,cap,"headless EGL/OpenGL unavailable"); goto failed; }
    EGLint cfg_at[]={EGL_SURFACE_TYPE,EGL_PBUFFER_BIT,EGL_RENDERABLE_TYPE,EGL_OPENGL_BIT,EGL_NONE};
    EGLConfig cfg=NULL; EGLint count=0;
    if(!g->eglChooseConfig(g->d,cfg_at,&cfg,1,&count) || count==0) { msg(err,cap,"no EGL OpenGL configuration"); goto failed; }
    EGLint ctx_at[]={EGL_CONTEXT_MAJOR_VERSION,4,EGL_CONTEXT_MINOR_VERSION,3,EGL_CONTEXT_OPENGL_PROFILE_MASK,EGL_CONTEXT_OPENGL_CORE_PROFILE_BIT,EGL_NONE};
    g->ctx=g->eglCreateContext(g->d,cfg,NULL,ctx_at);
    EGLint surf_at[]={EGL_WIDTH,1,EGL_HEIGHT,1,EGL_NONE};
    g->surface=g->eglCreatePbufferSurface(g->d,cfg,surf_at);
    if(!g->ctx || !g->surface || !g->eglMakeCurrent(g->d,g->surface,g->surface,g->ctx)) { msg(err,cap,"OpenGL 4.3 compute context unavailable"); goto failed; }
#define X(ret,name,args) g->name=g->eglGetProcAddress(#name); if(!g->name) { msg(err,cap,"missing GL entry " #name); goto failed; }
    GL_FUNCTIONS(X)
#undef X
    snprintf(g->renderer,sizeof(g->renderer),"%s",g->glGetString(GL_RENDERER));
    snprintf(g->version,sizeof(g->version),"%s",g->glGetString(GL_VERSION));
    GLint max_texture=0;
    g->glGetIntegerv(GL_MAX_TEXTURE_SIZE,&max_texture);
    g->glGetIntegerv(GL_MAX_SHADER_STORAGE_BLOCK_SIZE,&g->block_limit);
    if(w>max_texture || h>max_texture || g->block_limit<=0) { msg(err,cap,"GPU texture or storage limit exceeded"); goto failed; }
    if(flat && *flat) { g->flatten=program(g,flat,err,cap); if(!g->flatten) goto failed; }
    if(rows && *rows) { g->rows=program(g,rows,err,cap); if(!g->rows) goto failed; }
    g->raster=program(g,rast,err,cap);
    if(!g->raster) goto failed;
    g->glGenBuffers(9,g->b);
    g->glGenTextures(1,&g->texture);
    g->glBindTexture(GL_TEXTURE_2D,g->texture);
    g->glTexStorage2D(GL_TEXTURE_2D,1,GL_R32UI,w,h);
    if(!checkgl(g,err,cap,"setup")) goto failed;
    return g;
failed:
    voa_gpu_close(g);
    return NULL;
}

static int buffer(voa_gpu *g,unsigned int i,size_t bytes,const void *data,char *err,int cap) {
    if(bytes<4) bytes=4;
    if(bytes>(size_t)g->block_limit) { msg(err,cap,"GPU storage block limit exceeded"); return 0; }
    g->glBindBuffer(GL_SHADER_STORAGE_BUFFER,g->b[i]);
    if(bytes>g->cap[i]) {
        size_t capacity=bytes; // Avoid exceeding driver block limit on growth.
        if (g->cap[i] && g->cap[i] <= (size_t)g->block_limit/2 && g->cap[i]*2>capacity) capacity=g->cap[i]*2;
        g->glBufferData(GL_SHADER_STORAGE_BUFFER,capacity,NULL,data?GL_DYNAMIC_DRAW:GL_DYNAMIC_COPY);
        if(!checkgl(g,err,cap,"buffer allocation")) return 0;
        g->cap[i]=capacity;
    }
    if(data) g->glBufferSubData(GL_SHADER_STORAGE_BUFFER,0,bytes,data);
    if(i<8) g->glBindBufferBase(GL_SHADER_STORAGE_BUFFER,i,g->b[i]);
    return checkgl(g,err,cap,"buffer upload");
}
static void u1(voa_gpu *g,GLuint p,const char *name,unsigned int v) { g->glUniform1ui(g->glGetUniformLocation(p,name),v); }
int voa_gpu_render(voa_gpu *g,const void *commands,size_t commands_len,const uint32_t *draws,size_t draws_len,
    const uint32_t *tiles,size_t tiles_len,const uint32_t *indices,size_t indices_len,
    unsigned int n,unsigned int row_count,unsigned int max_rows,unsigned int bg,char *err,int cap) {
    if(!voa_gpu_owner(g)) { msg(err,cap,"GPU not on owning OS thread"); return 0; }
    // Binding 0 commands; 1 draws; 2 edges; 3 edge counts; 4 tiles; 5 indices; 6 overflow status.
    uint32_t status[2]={0,0};
    if (!buffer(g,0,commands_len,commands,err,cap) || !buffer(g,1,draws_len,draws,err,cap)
        || !buffer(g,2,(size_t)n*g->max_edges*32,NULL,err,cap)
        || !buffer(g,3,(size_t)n*4,NULL,err,cap)
        || !buffer(g,4,tiles_len,tiles,err,cap) || !buffer(g,5,indices_len,indices,err,cap)
        || !buffer(g,6,sizeof(status),status,err,cap)) return 0;
    if(n) {
        g->glUseProgram(g->flatten);
        u1(g,g->flatten,"drawCount",n); u1(g,g->flatten,"maxEdges",g->max_edges);
        g->glDispatchCompute((n+31)/32,1,1);
        g->glMemoryBarrier(GL_SHADER_STORAGE_BARRIER_BIT|GL_BUFFER_UPDATE_BARRIER_BIT);
        if (!checkgl(g,err,cap,"flatten dispatch")) return 0;
    }
    if(g->rows) {
        // Compact global crossing pool: budget 16 crossing records per row on
        // average, capped to the driver's block-size limit. Overflow invalidates
        // the whole frame, not an individual truncated contour.
        size_t capacity=(size_t)row_count*16;
        if(capacity>(size_t)g->block_limit/8) capacity=(size_t)g->block_limit/8;
        if(!buffer(g,7,(size_t)row_count*8,NULL,err,cap)||!buffer(g,8,capacity*8,NULL,err,cap)) return 0;
        g->glBindBufferBase(GL_SHADER_STORAGE_BUFFER,0,g->b[8]);
        if(n && max_rows) {
            if(n>65535) { msg(err,cap,"GPU row dispatch path budget exhausted"); return 0; }
            g->glUseProgram(g->rows);
            u1(g,g->rows,"maxEdges",g->max_edges); u1(g,g->rows,"capacity",(unsigned int)capacity);
            g->glUniform2i(g->glGetUniformLocation(g->rows,"size"),g->w,g->h);
            g->glDispatchCompute((max_rows+31)/32,n,1);
            g->glMemoryBarrier(GL_SHADER_STORAGE_BARRIER_BIT|GL_BUFFER_UPDATE_BARRIER_BIT);
            if (!checkgl(g,err,cap,"row dispatch")) return 0;
        }
    }
    g->glUseProgram(g->raster);
    u1(g,g->raster,"maxEdges",g->max_edges);
    u1(g,g->raster,"background",bg);
    g->glUniform2i(g->glGetUniformLocation(g->raster,"size"),g->w,g->h);
    g->glBindImageTexture(0,g->texture,0,0,0,GL_WRITE_ONLY,GL_R32UI);
    g->glDispatchCompute((g->w+7)/8,(g->h+7)/8,1);
    g->glMemoryBarrier(GL_SHADER_IMAGE_ACCESS_BARRIER_BIT|GL_TEXTURE_UPDATE_BARRIER_BIT|GL_TEXTURE_FETCH_BARRIER_BIT|GL_BUFFER_UPDATE_BARRIER_BIT);
    if (!checkgl(g,err,cap,"raster dispatch")) return 0;
    g->glFinish();
    // A small status read is not a framebuffer readback. Any overflow rejects
    // the frame; no partly flattened path can be presented as correct.
    g->glBindBuffer(GL_SHADER_STORAGE_BUFFER,g->b[6]);
    g->glGetBufferSubData(GL_SHADER_STORAGE_BUFFER,0,sizeof(status),status);
    if(status[0]) { msg(err,cap,"GPU path edge or crossing budget exhausted; use CPU fallback"); return 0; }
    return checkgl(g,err,cap,"completion");
}
int voa_gpu_read(voa_gpu *g,uint32_t *pixels,size_t n,char *err,int cap) {
    if(!voa_gpu_owner(g)) { msg(err,cap,"GPU not on owner thread"); return 0; }
    if(n!=(size_t)g->w*g->h) { msg(err,cap,"readback size mismatch"); return 0; }
    g->glBindTexture(GL_TEXTURE_2D,g->texture);
    g->glGetTexImage(GL_TEXTURE_2D,0,GL_RED_INTEGER,GL_UNSIGNED_INT,pixels);
    return checkgl(g,err,cap,"texture readback");
}
const char *voa_gpu_renderer(voa_gpu *g) { return g->renderer; }
const char *voa_gpu_version(voa_gpu *g) { return g->version; }
unsigned int voa_gpu_texture(voa_gpu *g) { return g->texture; }

#include "glyph_driver.inc"

#include "glyph_blend_driver.inc"
