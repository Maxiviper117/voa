// SDL 3.4 GPU renderer. Keep the SDL3 ABI, including float vertex colors
// and nanosecond event times, confined to this adapter.
#include <SDL3/SDL.h>
#if !SDL_VERSION_ATLEAST(3, 4, 0)
#error Voa requires SDL 3.4 or newer for the GPU renderer
#endif

typedef SDL_Rect NativeRect;
typedef SDL_FPoint FPoint;
typedef SDL_FColor VertexColor;
typedef SDL_Vertex GPUVertex;
typedef float ColorChannel;
enum { channelMax = 1 };

static int voa_init(void) { return !SDL_Init(SDL_INIT_VIDEO); }
static SDL_Window *voa_window(const char *title, int w, int h) {
    return SDL_CreateWindow(title, w, h, SDL_WINDOW_RESIZABLE | SDL_WINDOW_HIGH_PIXEL_DENSITY);
}
static SDL_Renderer *voa_renderer(SDL_Window *w, int accel) {
    if (!accel) return SDL_CreateRenderer(w, "software");
    // The renderer owns this device. Never silently fall back to another backend.
    SDL_Renderer *r = SDL_CreateGPURenderer(NULL, w);
    if (r && !SDL_GetGPURendererDevice(r)) {
        SDL_DestroyRenderer(r);
        SDL_SetError("SDL3 renderer has no GPU device");
        return NULL;
    }
    return r;
}
static const char *renderer_name(SDL_Renderer *r) {
    return SDL_GetRendererName(r);
}
static const char *device_name(SDL_Renderer *r) {
    if (SDL_strcmp(SDL_GetRendererName(r), "software") == 0) return "software";
    SDL_GPUDevice *device = SDL_GetGPURendererDevice(r);
    return SDL_GetGPUDeviceDriver(device);
}
static double voa_display_scale(SDL_Window *w){return SDL_GetWindowDisplayScale(w);}
static int window_refresh(SDL_Window *w) {
    const SDL_DisplayMode *mode = SDL_GetCurrentDisplayMode(SDL_GetDisplayForWindow(w));
    return mode ? (int)(mode->refresh_rate + 0.5f) : 0;
}
static void voa_start_text(SDL_Window *w) { SDL_StartTextInput(w); }
static void voa_stop_text(SDL_Window *w) { if (w) SDL_StopTextInput(w); }

// The shared drawing paths expect zero on success.
static int voa_GetRendererOutputSize(SDL_Renderer *r, int *w, int *h) {
    return !SDL_GetRenderOutputSize(r, w, h);
}
static int voa_UpdateTexture(SDL_Texture *t, const void *rect, const void *pixels, int pitch) {
    return !SDL_UpdateTexture(t, rect, pixels, pitch);
}
static int voa_SetTextureBlendMode(SDL_Texture *t, int mode) {
    return !SDL_SetTextureBlendMode(t, mode) || !SDL_SetTextureScaleMode(t, SDL_SCALEMODE_NEAREST);
}
static int voa_SetRenderDrawBlendMode(SDL_Renderer *r, int mode) {
    return !SDL_SetRenderDrawBlendMode(r, mode);
}
static int voa_RenderClear(SDL_Renderer *r) { return !SDL_RenderClear(r); }
static int voa_RenderCopy(SDL_Renderer *r, SDL_Texture *t, const SDL_FRect *src, const SDL_FRect *dst) {
    return !SDL_RenderTexture(r, t, src, dst);
}
static int voa_RenderGeometry(SDL_Renderer *r, SDL_Texture *t, const GPUVertex *v, int n, const int *indices, int count) {
    return !SDL_RenderGeometry(r, t, v, n, indices, count);
}
static int voa_read_frame(SDL_Renderer *r, int w, int h, uint32_t format, void *dst, int pitch) {
    SDL_Surface *s = SDL_RenderReadPixels(r, NULL);
    if (!s) return -1;
    if (s->w != w || s->h != h) {
        SDL_DestroySurface(s);
        SDL_SetError("Drawable size changed during capture");
        return -1;
    }
    bool ok = SDL_ConvertPixels(s->w, s->h, s->format, s->pixels, s->pitch, format, dst, pitch);
    SDL_DestroySurface(s);
    return !ok;
}
static int voa_present(SDL_Renderer *r) { return !SDL_RenderPresent(r); }

static int wait_pointer(int *x, int *y, uint32_t *ticks, int timeout) {
    SDL_Event e;
    if (!SDL_WaitEventTimeout(&e, timeout)) return 0;
    *ticks = (uint32_t)(e.common.timestamp / SDL_NS_PER_MS);
    switch (e.type) {
    case SDL_EVENT_QUIT:
    case SDL_EVENT_WINDOW_CLOSE_REQUESTED:
        return 1;
    case SDL_EVENT_MOUSE_BUTTON_DOWN:
    case SDL_EVENT_MOUSE_BUTTON_UP:
        if (e.button.button != SDL_BUTTON_LEFT) return 5;
        *x = (int)e.button.x;
        *y = (int)e.button.y;
        return e.button.down ? 2 : 4;
    case SDL_EVENT_MOUSE_MOTION:
        *x = (int)e.motion.x;
        *y = (int)e.motion.y;
        return 3;
    default:
        return 5;
    }
}
#include "control_motion.h"
static int wait_control_wake(double *x, double *y, double *wheel, int *key, int *mod, int *repeat, char *text, int timeout, uint32_t wake, int latest) {
    SDL_Event e;
    if (!SDL_WaitEventTimeout(&e, timeout)) return 0;
    if (wake && e.type == wake) return 9;
    switch (e.type) {
    case SDL_EVENT_QUIT:
    case SDL_EVENT_WINDOW_CLOSE_REQUESTED:
        return 1;
    case SDL_EVENT_MOUSE_BUTTON_DOWN:
    case SDL_EVENT_MOUSE_BUTTON_UP:
        if (e.button.button != SDL_BUTTON_LEFT) return 3;
        *x = e.button.x;
        *y = e.button.y;
        return e.button.down ? 7 : 2;
    case SDL_EVENT_MOUSE_MOTION:
        if (latest) latest_control_motion(&e);
        *x = e.motion.x;
        *y = e.motion.y;
        return 6;
    case SDL_EVENT_MOUSE_WHEEL:
        *x = e.wheel.mouse_x; *y = e.wheel.mouse_y;
        *wheel = -64.0 * e.wheel.y * (e.wheel.direction == SDL_MOUSEWHEEL_FLIPPED ? -1 : 1);
        return 10;
    case SDL_EVENT_WINDOW_FOCUS_LOST:
        return 8;
    case SDL_EVENT_TEXT_INPUT:
        SDL_strlcpy(text, e.text.text, 32);
        return 4;
    case SDL_EVENT_KEY_DOWN:
        *key = e.key.key;
        *mod = e.key.mod;
        *repeat = e.key.repeat;
        return 5;
    default:
        return 3;
    }
}
static int wait_control(int *x, int *y, int *key, int *mod, int *repeat, char *text, int timeout) {
    double px=0,py=0,wheel=0;int kind=wait_control_wake(&px,&py,&wheel,key,mod,repeat,text,timeout,0,0);*x=(int)px;*y=(int)py;return kind;
}
static int wait_board_wake(double *x, double *y, int *key, char *text, int timeout, uint32_t wake) {
    int mod, repeat;
    double wheel=0;
    int kind = wait_control_wake(x, y, &wheel, key, &mod, &repeat, text, timeout, wake, 0);
    return kind == 9 ? 9 : kind > 5 ? 3 : kind;
}
static int wait_board(int *x, int *y, int *key, char *text, int timeout) {
    double px=0,py=0;int kind=wait_board_wake(&px,&py,key,text,timeout,0);*x=(int)px;*y=(int)py;return kind;
}
static int wait_event(int *x, int *y, int timeout) {
    uint32_t ticks;
    int kind = wait_pointer(x, y, &ticks, timeout);
    return kind == 4 ? 2 : kind > 1 ? 3 : kind;
}
static int push_pointer(SDL_Window *w, int kind, int x, int y) {
    SDL_Event e;
    SDL_zero(e);
    e.common.timestamp = SDL_GetTicksNS();
    if (kind == 3) {
        e.type = SDL_EVENT_MOUSE_MOTION;
        e.motion.windowID = SDL_GetWindowID(w);
        e.motion.state = SDL_BUTTON_LMASK;
        e.motion.x = x;
        e.motion.y = y;
    } else {
        e.type = kind == 2 ? SDL_EVENT_MOUSE_BUTTON_DOWN : SDL_EVENT_MOUSE_BUTTON_UP;
        e.button.windowID = SDL_GetWindowID(w);
        e.button.button = SDL_BUTTON_LEFT;
        e.button.down = kind == 2;
        e.button.x = x;
        e.button.y = y;
    }
    return SDL_PushEvent(&e);
}
static int push_click(SDL_Window *w, int x, int y) { return push_pointer(w, 4, x, y); }
static int push_control_wheel(SDL_Window *w, double x, double y, double delta) {
    SDL_Event e; SDL_zero(e); e.type=SDL_EVENT_MOUSE_WHEEL;
    e.wheel.windowID=SDL_GetWindowID(w); e.wheel.mouse_x=(float)x; e.wheel.mouse_y=(float)y;
    e.wheel.y=(float)(-delta/64); return SDL_PushEvent(&e);
}
static int push_control_key(SDL_Window *w, int key, int mod, int repeat) {
    SDL_Event e;
    SDL_zero(e);
    e.common.timestamp = SDL_GetTicksNS();
    e.type = SDL_EVENT_KEY_DOWN;
    e.key.windowID = SDL_GetWindowID(w);
    e.key.down = true;
    e.key.key = key;
    e.key.mod = mod;
    e.key.repeat = repeat;
    return SDL_PushEvent(&e);
}
static int push_key(SDL_Window *w, int key) { return push_control_key(w, key, 0, 0); }
static int push_text(SDL_Window *w, const char *text) {
    SDL_Event e;
    SDL_zero(e);
    e.common.timestamp = SDL_GetTicksNS();
    e.type = SDL_EVENT_TEXT_INPUT;
    e.text.windowID = SDL_GetWindowID(w);
    e.text.text = text;
    return SDL_PushEvent(&e);
}

static int voa_clipboard_write(const char *s){return SDL_SetClipboardText(s);}
static char *voa_clipboard_read(size_t *n){char *s=SDL_GetClipboardText();*n=s?strnlen(s,1048577):0;return s;}
