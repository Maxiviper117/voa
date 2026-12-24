// PollLatestControl consumes absolute pointer positions. Only take a contiguous
// prefix: a motion-only peek would jump over release, focus or key events.
// The window thread is the sole consumer. Limit work before the next frame.
#ifndef VOA_SDL3_GPU
int SDL_PeepEvents(SDL_Event*, int, int, uint32_t, uint32_t);
typedef struct {uint32_t type,timestamp,windowID,which,state;int32_t x,y,xrel,yrel;} MotionMouse;
#endif

static int same_control_motion(const SDL_Event *first, const SDL_Event *next) {
    if (first->type != next->type) return 0;
#ifdef VOA_SDL3_GPU
    const SDL_MouseMotionEvent a = first->motion, b = next->motion;
#else
    MotionMouse a, b;
    memcpy(&a, first, sizeof(a));
    memcpy(&b, next, sizeof(b));
#endif
    return a.windowID == b.windowID && a.which == b.which && a.state == b.state;
}

static void latest_control_motion(SDL_Event *event) {
#ifdef VOA_SDL3_GPU
    const SDL_EventAction peek = SDL_PEEKEVENT, take = SDL_GETEVENT;
#else
    const int peek = 1, take = 2;
#endif
    enum { limit = 128 };
    SDL_Event batch[limit];
    int n = SDL_PeepEvents(batch, limit, peek, 0, 0xffff);
    int count = 0;
    while (count < n && same_control_motion(event, &batch[count])) count++;
    if (!count) return;
    int read = SDL_PeepEvents(batch, count, take, event->type, event->type);
    if (read > 0) *event = batch[read - 1];
}
