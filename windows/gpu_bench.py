"""Generate a temporary Go overlay for Windows GPU pacing experiments only."""
import json
import sys
from pathlib import Path

out = Path(sys.argv[1]).resolve()
out.mkdir(exist_ok=True, parents=True)
platform = Path('internal/platform').resolve()
changes = {}


def patch(path, *edits):
    text = path.read_text(encoding='utf8')
    for old, new in edits:
        if text.count(old) != 1:
            raise ValueError(f"Unexpected {path}: {old}")
        text = text.replace(old, new)
    target = out / path.name
    target.write_text(text, encoding='utf8')
    changes[str(path.resolve())] = str(target)


patch(platform / 'native.go', ('#include "native.h"', r'''
#include "native.h"
#include <stdio.h>
static bool configure(SDL_Window *w, SDL_Renderer *r) {
    SDL_GPUDevice *d = SDL_GetGPURendererDevice(r);
    if (!d) return SDL_SetError("Requires GPU renderer");
    const char *f = SDL_getenv("VOA_FLIGHT"), *v = SDL_getenv("VOA_SYNC");
    if (!f || !v || strlen(f)!=1 || *f<'1' || *f>'3' || strlen(v)!=1 || (*v!='0' && *v!='1'))
        return SDL_SetError("Set VOA_FLIGHT=1..3 and VOA_SYNC=0..1");
    int before, after;
    if (!SDL_GetRenderVSync(r,&before) || !SDL_SetRenderVSync(r,*v-'0') ||
        !SDL_GetRenderVSync(r,&after) || !SDL_SetGPUAllowedFramesInFlight(d,*f-'0')) return false;
    SDL_PropertiesID p = SDL_GetGPUDeviceProperties(d);
    fprintf(stderr,"driver=%s adapter=%s version=%s flight=%s sync_before=%d requested=%s read=%d immediate=%d mailbox=%d vsync=%d\n",
        SDL_GetGPUDeviceDriver(d),SDL_GetStringProperty(p,SDL_PROP_GPU_DEVICE_NAME_STRING,"?"),
        SDL_GetStringProperty(p,SDL_PROP_GPU_DEVICE_DRIVER_VERSION_STRING,"?"),f,before,v,after,
        SDL_WindowSupportsGPUPresentMode(d,w,SDL_GPU_PRESENTMODE_IMMEDIATE),
        SDL_WindowSupportsGPUPresentMode(d,w,SDL_GPU_PRESENTMODE_MAILBOX),
        SDL_WindowSupportsGPUPresentMode(d,w,SDL_GPU_PRESENTMODE_VSYNC));
    return true;
}
'''), ('n.t = C.SDL_CreateTexture', '''
    if accelerated && !bool(C.configure(n.w,n.r)) {
        err:=sdlError("benchmark settings")
        n.Close()
        return nil,err
    }
    n.t = C.SDL_CreateTexture'''),
    ('const pixelFormat', '''func (n *Window) BenchTicks() int64 {return int64(C.SDL_GetTicksNS())}
const pixelFormat'''))

patch(platform / 'motion_gpu.h',
      ('SDL_GPUBuffer *vertices;', '''SDL_GPUBuffer *vertices;
    bool offscreen, prewait;
    Uint64 submission, completion;'''),
      ('m->device = d;', '''m->device = d;
    m->prewait = SDL_getenv("VOA_PREWAIT") && SDL_strcmp(SDL_getenv("VOA_PREWAIT"), "1")==0;
    m->offscreen = SDL_getenv("VOA_OFFSCREEN") && SDL_strcmp(SDL_getenv("VOA_OFFSCREEN"), "1")==0;'''),
      ('return SDL_SubmitGPUCommandBuffer(cmd) && SDL_RenderTexture(r, m->target, NULL, NULL);', '''
    Uint64 start = SDL_GetTicksNS();
    if (m->offscreen) {
        SDL_GPUFence *f = SDL_SubmitGPUCommandBufferAndAcquireFence(cmd);
        m->submission = SDL_GetTicksNS() - start;
        if (!f) return false;
        bool ok = SDL_WaitForGPUFences(m->device,true,&f,1);
        m->completion = SDL_GetTicksNS() - start;
        SDL_ReleaseGPUFence(m->device,f);
        return ok;
    }
    if (!SDL_SubmitGPUCommandBuffer(cmd)) return false;
    m->submission = SDL_GetTicksNS() - start;
    return SDL_RenderTexture(r,m->target,NULL,NULL);'''))
patch(platform / 'motion_gpu.go', ('#include "motion_gpu.h"', '#include "' + (out/'motion_gpu.h').as_posix() + '"'))
patch(platform / 'native_motion.go', ('presentStart := motionClock', '''
    if a.gpu.handle!=nil {
        st.RasterQueue=time.Duration(a.gpu.handle.submission)
        if bool(a.gpu.handle.offscreen){
            st.RasterEnd=time.Duration(a.gpu.handle.completion)
            return st,nil
        }
    }
    if a.gpu.handle!=nil && bool(a.gpu.handle.prewait){
        t:=motionClock(C.SDL_GetPerformanceCounter())
        if !bool(C.SDL_WaitForGPUSwapchain(a.gpu.handle.device,a.w.w)){return st,sdlError("swapchain wait")}
        st.SDLFlush=t.elapsed()
    }
    presentStart := motionClock'''))
patch(Path('cmd/motionlab/main.go'), ('"time"', '''"time"
    "syscall"'''), ('func main() {', '''
func cpuNS() int64 {
    h,e:=syscall.GetCurrentProcess();if e!=nil{panic(e)}
    var c,x,k,u syscall.Filetime
    if e=syscall.GetProcessTimes(h,&c,&x,&k,&u);e!=nil{panic(e)}
    return ((int64(k.HighDateTime)<<32)+int64(k.LowDateTime)+(int64(u.HighDateTime)<<32)+int64(u.LowDateTime))*100
}
func main() {'''), ('for i := 0; i < 480;', '''
    var begin,prev,cpu int64
    var gaps,submit,complete,other []float64
    for i := 0; i < 480;'''), ('start := time.Now()', '''
    if i==8 {cpu=cpuNS(); begin=w.BenchTicks()}
    start := w.BenchTicks()'''), ('elapsed := float64(time.Since(start)) / float64(time.Millisecond)', '''
    end:=w.BenchTicks()
    elapsed:=float64(end-start)/1e6
    if i>=8{
        if i>8{gaps=append(gaps,float64(end-prev)/1e6)}
        prev=end
        submit=append(submit,float64(st.RasterQueue)/1e6)
        complete=append(complete,float64(st.RasterEnd)/1e6)
        other=append(other,elapsed-float64(st.Present)/1e6)
    }'''), ('report := map[string]any{', '''
    cost:=float64(cpuNS()-cpu)/1e6
    report := map[string]any{
        "cpu_ms":cost, "loop_ms":float64(prev-begin)/1e6,
        "return_hz":float64(len(times))*1e9/float64(prev-begin),'''),
    ('b, e := json.MarshalIndent', '''
    for name,x:=range map[string][]float64{"prewait":sdlFlush,"gap":gaps,"submission":submit,"completed":complete,"nonpresent":other,"present":present}{
        report[name+"_p50"]=med(x)
        report[name+"_p95"]=x[int(.95*float64(len(x)-1))]
    }
    b, e := json.MarshalIndent'''))
(out/'overlay.json').write_text(json.dumps({'Replace':changes}),encoding='utf8')
