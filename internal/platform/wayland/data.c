//go:build linux && nativewayland

#define _GNU_SOURCE
#include "data.h"
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/random.h>
#include <time.h>
#include <unistd.h>

#define MAX_TEXT (1u<<20)
#define MAX_SOURCES 16
#define MAX_OFFERS 64
#define MAX_WRITERS 8
#define TIMEOUT 2000
#define BUDGET (64u<<10)
typedef struct Offer Offer;
typedef struct Source Source;
typedef struct {int fd;char*bytes;size_t size,offset;int64_t deadline;} Writer;
struct Offer {
    struct VoaWLData *owner; Offer *next; struct wl_data_offer *proxy;
    char mime[64],uri[64],marker[80];int rank;
    uint32_t actions,action;
};
struct Source {
    struct VoaWLData *owner; Source *next; struct wl_data_source *proxy;
    char marker[80];char *bytes;size_t size;
};
struct VoaWLData {
    VoaWLInputState *input;
    struct wl_data_device_manager *manager;
    struct wl_seat *seat;
    struct wl_data_device *device;
    struct wl_surface *surface;
    Offer *offers,*selection,*drag;
    Source *sources,*pendingSource,*currentSource;
    int offerCount,sourceCount,focused,fixture;
    uint32_t serial;
    int64_t serialAt,deadline;
    uint64_t pending;
    int write,readfd;
    char *read;
    size_t readSize,readCap;
    Writer writers[MAX_WRITERS];
    VoaWLDropZone zones[256],dropZone;
    size_t zoneCount;
    uint32_t dragEnterSerial;
    double dragX,dragY;
    int dragFormat,dropfd,suspended,dragOnSurface;
    char *dropBytes;
    size_t dropSize,dropCap;
    uint64_t dropSerial,awaitSerial,dropFinished;
    int64_t dropDeadline,fixtureAt;
};
static int64_t now_ms(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (int64_t)t.tv_sec*1000+t.tv_nsec/1000000;}
static int set_nonblock(int fd){
    int flags=fcntl(fd,F_GETFL);
    return flags>=0&&fcntl(fd,F_SETFL,flags|O_NONBLOCK)>=0&&fcntl(fd,F_SETFD,FD_CLOEXEC)>=0;
}
static void reader_drop(VoaWLData*d){
    if(d->readfd>=0)close(d->readfd);
    d->readfd=-1;free(d->read);d->read=NULL;d->readSize=d->readCap=0;
}
static void complete(VoaWLData*d,int ok,const char*text,size_t size){
    if(!d->pending)return;
    uint64_t id=d->pending;
    d->pending=0;d->pendingSource=NULL;d->deadline=0;
    voa_input_inject(d->input,(VoaWLInput){.kind=12,.clipboard_id=id,.clipboard_ok=ok},text,size);
    reader_drop(d);
}
static void writer_drop(Writer*w){
    if(w->fd>=0)close(w->fd);
    free(w->bytes);*w=(Writer){.fd=-1};
}
// A disappearing clipboard reader must not deliver SIGPIPE to the application.
// Do not change the process-wide signal disposition.
static ssize_t write_no_sigpipe(int fd,const void*data,size_t size){
    sigset_t block,old,pending;sigemptyset(&block);sigaddset(&block,SIGPIPE);
    if(pthread_sigmask(SIG_BLOCK,&block,&old)!=0){errno=EIO;return -1;}
    int preexisting=sigpending(&pending)==0&&sigismember(&pending,SIGPIPE);
    ssize_t n=write(fd,data,size);int saved=errno;
    if(n<0&&saved==EPIPE&&!preexisting){struct timespec zero={0};while(sigtimedwait(&block,NULL,&zero)<0&&errno==EINTR){}}
    pthread_sigmask(SIG_SETMASK,&old,NULL);errno=saved;return n;
}
static void offer_destroy(VoaWLData*d,Offer*o){
    if(!o)return;
    Offer **p=&d->offers;while(*p&&*p!=o)p=&(*p)->next;
    if(*p){*p=o->next;d->offerCount--;}
    if(d->selection==o)d->selection=NULL;
    if(d->drag==o)d->drag=NULL;
    if(o->proxy)wl_data_offer_destroy(o->proxy);
    free(o);
}
static void source_destroy(Source*s){
    if(!s)return;
    VoaWLData*d=s->owner;Source **p=&d->sources;while(*p&&*p!=s)p=&(*p)->next;
    if(*p){*p=s->next;d->sourceCount--;}
    if(d->pendingSource==s)complete(d,0,NULL,0);
    if(d->currentSource==s)d->currentSource=NULL;
    if(s->proxy)wl_data_source_destroy(s->proxy);
    free(s->bytes);free(s);
}
static Offer*find_offer(VoaWLData*d,struct wl_data_offer*p){
    if(!p)return NULL;
    for(Offer*o=d->offers;o;o=o->next)if(o->proxy==p)return o;
    return NULL;
}
static int mime_rank(const char*m){
    if(!strcasecmp(m,"text/plain;charset=utf-8"))return 3;
    if(!strcmp(m,"UTF8_STRING"))return 2;
    if(!strcasecmp(m,"text/plain"))return 1;
    return 0;
}
static void drag_negotiate(VoaWLData*);
static void drop_clear(VoaWLData*,int);
static void offer_mime(void*data,struct wl_data_offer*proxy,const char*mime){
    (void)proxy;Offer*o=data;VoaWLData*d=o->owner;
    if(!mime)return;
    int rank=mime_rank(mime);if(rank>o->rank&&strlen(mime)<sizeof(o->mime)){o->rank=rank;strcpy(o->mime,mime);}
    if(!strcasecmp(mime,"text/uri-list")&&strlen(mime)<sizeof(o->uri))strcpy(o->uri,mime);
    if(d->pendingSource&&!strcmp(mime,d->pendingSource->marker))strcpy(o->marker,mime);
}
static void offer_actions(void*d,struct wl_data_offer*proxy,uint32_t a){(void)proxy;Offer*o=d;o->actions=a;if(o->owner->drag==o)drag_negotiate(o->owner);}
static void offer_action(void*d,struct wl_data_offer*proxy,uint32_t a){(void)proxy;Offer*o=d;o->action=a;}
static const struct wl_data_offer_listener offer_listener={.offer=offer_mime,.source_actions=offer_actions,.action=offer_action};
static void new_offer(void*data,struct wl_data_device*device,struct wl_data_offer*proxy){
    (void)device;VoaWLData*d=data;
    if(d->offerCount>=MAX_OFFERS){wl_data_offer_destroy(proxy);return;}
    Offer*o=calloc(1,sizeof(*o));if(!o){wl_data_offer_destroy(proxy);return;}
    o->owner=d;o->proxy=proxy;o->next=d->offers;d->offers=o;d->offerCount++;
    if(wl_data_offer_add_listener(proxy,&offer_listener,o)<0)offer_destroy(d,o);
}
static void ownership(VoaWLData*d,const char*marker){
    if(d->pending&&d->write&&d->focused&&d->pendingSource&&marker&&!strcmp(marker,d->pendingSource->marker)){
        d->currentSource=d->pendingSource;complete(d,1,NULL,0);
    }
}
static void selection(void*data,struct wl_data_device*device,struct wl_data_offer*proxy){
    (void)device;VoaWLData*d=data;Offer*o=find_offer(d,proxy);
    if(d->selection&&d->selection!=o){
        if(d->pending&&!d->write)complete(d,0,NULL,0);
        offer_destroy(d,d->selection);
    }
    d->selection=o;
    ownership(d,o?o->marker:NULL);
}
static int offered(Offer*o){return (o->rank?1:0)|(o->uri[0]?2:0);}
static int drop_match(VoaWLData*d,VoaWLDropZone*zone){
    if(d->suspended||!d->drag||!d->dragOnSurface||!(d->drag->actions&WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY))return 0;
    for(size_t i=d->zoneCount;i>0;i--){
        VoaWLDropZone z=d->zones[i-1];if(d->dragX>=z.x&&d->dragY>=z.y&&d->dragX<z.x+z.w&&d->dragY<z.y+z.h){
            *zone=z;int supported=offered(d->drag)&z.formats;return supported&2?2:supported&1?1:0;
        }
    }
    return 0;
}
static const char*drop_mime(VoaWLData*d){return d->dragFormat==2?d->drag->uri:d->dragFormat==1?d->drag->mime:NULL;}
static void drag_negotiate(VoaWLData*d){
    if(!d->drag||d->dropfd>=0||d->awaitSerial)return;
    VoaWLDropZone z={0};d->dragFormat=drop_match(d,&z);d->dropZone=z;
    if(d->drag->proxy){
        uint32_t v=wl_data_offer_get_version(d->drag->proxy);
        if(v<3){d->dragFormat=0;wl_data_offer_accept(d->drag->proxy,d->dragEnterSerial,NULL);return;}
        uint32_t a=d->dragFormat?WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY:0;
        wl_data_offer_set_actions(d->drag->proxy,a,a);
        wl_data_offer_accept(d->drag->proxy,d->dragEnterSerial,drop_mime(d));
    }
}
static void drop_read_close(VoaWLData*d){
    if(d->dropfd>=0)close(d->dropfd);
    d->dropfd=-1;free(d->dropBytes);d->dropBytes=NULL;d->dropSize=d->dropCap=0;
}
static void drop_clear(VoaWLData*d,int finish){
    if(finish&&d->drag&&d->awaitSerial){
        if(d->drag->proxy)wl_data_offer_finish(d->drag->proxy);
        d->dropFinished++;
    }
    drop_read_close(d);offer_destroy(d,d->drag);d->dragFormat=0;d->dragEnterSerial=0;d->dragOnSurface=0;
    d->awaitSerial=0;d->dropDeadline=0;d->dropZone=(VoaWLDropZone){0};
}
static int drop_start(VoaWLData*d,int64_t at){
    if(!d->drag||!d->dragFormat||d->dropfd>=0||d->awaitSerial)return -1;
    VoaWLDropZone z={0};int f=drop_match(d,&z);
    if(f!=d->dragFormat||z.id!=d->dropZone.id||d->drag->action!=WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY){drop_clear(d,0);return -1;}
    d->dropZone=z;
    int fds[2];if(pipe2(fds,O_CLOEXEC)<0){drop_clear(d,0);return -1;}
    if(!set_nonblock(fds[0])){close(fds[0]);close(fds[1]);drop_clear(d,0);return -1;}
    d->dropfd=fds[0];d->dropDeadline=at+TIMEOUT;return fds[1];
}
static void drag_enter(void*data,struct wl_data_device*device,uint32_t serial,struct wl_surface*surface,wl_fixed_t x,wl_fixed_t y,struct wl_data_offer*proxy){
    (void)device;VoaWLData*d=data;
    drop_clear(d,0);d->drag=find_offer(d,proxy);
    if(!d->drag)return;
    d->dragOnSurface=surface==d->surface;d->dragEnterSerial=serial;d->dragX=wl_fixed_to_double(x);d->dragY=wl_fixed_to_double(y);
    if(surface!=d->surface){
        wl_data_offer_accept(d->drag->proxy,serial,NULL);
        if(wl_data_offer_get_version(d->drag->proxy)>=3)wl_data_offer_set_actions(d->drag->proxy,0,0);
        return;
    }
    drag_negotiate(d);
}
static void drag_leave(void*data,struct wl_data_device*device){
    (void)device;VoaWLData*d=data;
    if(d->dropfd<0&&!d->awaitSerial)drop_clear(d,0);
}
static void drag_motion(void*data,struct wl_data_device*device,uint32_t t,wl_fixed_t x,wl_fixed_t y){
    (void)device;(void)t;VoaWLData*d=data;
    if(d->dropfd>=0||d->awaitSerial)return;
    d->dragX=wl_fixed_to_double(x);d->dragY=wl_fixed_to_double(y);drag_negotiate(d);
}
static void drag_drop(void*data,struct wl_data_device*device){
    (void)device;VoaWLData*d=data;int fd=drop_start(d,now_ms());
    if(fd>=0){wl_data_offer_receive(d->drag->proxy,drop_mime(d),fd);close(fd);}
    else if(d->dropfd<0&&!d->awaitSerial)drop_clear(d,0);
}
static const struct wl_data_device_listener device_listener={.data_offer=new_offer,.enter=drag_enter,.leave=drag_leave,.motion=drag_motion,.drop=drag_drop,.selection=selection};
static int writer_begin(VoaWLData*d,int fd,const char*bytes,size_t size,int64_t at){
    if(fd<0)return 0;
    if(!set_nonblock(fd)){close(fd);return 0;}
    if(!size){close(fd);return 1;}
    for(int i=0;i<MAX_WRITERS;i++)if(d->writers[i].fd<0){
        char*copy=malloc(size);if(!copy){close(fd);return 0;}
        memcpy(copy,bytes,size);d->writers[i]=(Writer){.fd=fd,.bytes=copy,.size=size,.deadline=at+TIMEOUT};return 1;
    }
    close(fd);return 0;
}
static void source_target(void*d,struct wl_data_source*s,const char*m){(void)d;(void)s;(void)m;}
static void source_send(void*data,struct wl_data_source*p,const char*mime,int32_t fd){
    (void)p;Source*s=data;
    if(mime&&!strcmp(mime,s->marker)){close(fd);return;}
    if(!mime||!mime_rank(mime)){close(fd);return;}
    writer_begin(s->owner,fd,s->bytes,s->size,now_ms());
}
static void source_cancelled(void*data,struct wl_data_source*p){(void)p;source_destroy(data);}
static void source_performed(void*d,struct wl_data_source*p){(void)d;(void)p;}
static void source_finished(void*d,struct wl_data_source*p){(void)d;(void)p;}
static void source_action(void*d,struct wl_data_source*p,uint32_t a){(void)d;(void)p;(void)a;}
static const struct wl_data_source_listener source_listener={.target=source_target,.send=source_send,.cancelled=source_cancelled,.dnd_drop_performed=source_performed,.dnd_finished=source_finished,.action=source_action};
VoaWLData*voa_data_new(VoaWLInputState*input){
    VoaWLData*d=calloc(1,sizeof(*d));if(!d)return NULL;d->input=input;d->readfd=-1;d->dropfd=-1;
    for(int i=0;i<MAX_WRITERS;i++)d->writers[i].fd=-1;
    return d;
}
static void unbind(VoaWLData*d){
    drop_clear(d,0);
    complete(d,0,NULL,0);
    while(d->offers)offer_destroy(d,d->offers);
    while(d->sources)source_destroy(d->sources);
    if(d->device){
        if(wl_data_device_get_version(d->device)>=WL_DATA_DEVICE_RELEASE_SINCE_VERSION)wl_data_device_release(d->device);else wl_data_device_destroy(d->device);
    }
    d->device=NULL;d->serial=0;d->focused=0;
}
void voa_data_bind(VoaWLData*d,struct wl_data_device_manager*manager,struct wl_seat*seat){
    if(d->manager==manager&&d->seat==seat)return;
    unbind(d);d->manager=manager;d->seat=seat;
    if(manager&&seat){
        d->device=wl_data_device_manager_get_data_device(manager,seat);
        if(d->device&&wl_data_device_add_listener(d->device,&device_listener,d)<0){
            if(wl_data_device_get_version(d->device)>=WL_DATA_DEVICE_RELEASE_SINCE_VERSION)wl_data_device_release(d->device);else wl_data_device_destroy(d->device);
            d->device=NULL;
        }
    }
}
void voa_data_close(VoaWLData*d){
    if(!d)return;
    unbind(d);reader_drop(d);
    for(int i=0;i<MAX_WRITERS;i++)writer_drop(&d->writers[i]);
    free(d);
}
void voa_data_focus(VoaWLData*d,int focused){
    d->focused=focused;
    if(!focused){d->serial=0;complete(d,0,NULL,0);offer_destroy(d,d->selection);}
}
void voa_data_serial(VoaWLData*d,uint32_t serial,int64_t at){if(serial){d->serial=serial;d->serialAt=at;}}
static int nonce(char out[80]){
    unsigned char bytes[16];size_t n=0;while(n<sizeof(bytes)){ssize_t r=getrandom(bytes+n,sizeof(bytes)-n,GRND_NONBLOCK);if(r<0&&errno==EINTR)continue;if(r<=0)return 0;n+=(size_t)r;}
    const char prefix[]="application/x-voa-clipboard-";memcpy(out,prefix,sizeof(prefix)-1);
    static const char hex[]="0123456789abcdef";size_t o=sizeof(prefix)-1;
    for(size_t i=0;i<sizeof(bytes);i++){out[o++]=hex[bytes[i]>>4];out[o++]=hex[bytes[i]&15];}out[o]=0;return 1;
}
static Source*new_source(VoaWLData*d,const char*text,size_t size){
    if(d->sourceCount>=MAX_SOURCES||size>MAX_TEXT||(size&&!text))return NULL;
    Source*s=calloc(1,sizeof(*s));if(!s)return NULL;
    s->owner=d;s->size=size;s->bytes=malloc(size?size:1);if(!s->bytes||!nonce(s->marker)){free(s->bytes);free(s);return NULL;}
    if(size)memcpy(s->bytes,text,size);
    if(!d->fixture){
        s->proxy=wl_data_device_manager_create_data_source(d->manager);
        if(!s->proxy||wl_data_source_add_listener(s->proxy,&source_listener,s)<0){if(s->proxy)wl_data_source_destroy(s->proxy);free(s->bytes);free(s);return NULL;}
        wl_data_source_offer(s->proxy,"text/plain;charset=utf-8");wl_data_source_offer(s->proxy,"text/plain");wl_data_source_offer(s->proxy,"UTF8_STRING");wl_data_source_offer(s->proxy,s->marker);
    }
    s->next=d->sources;d->sources=s;d->sourceCount++;return s;
}
static int start_read(VoaWLData*d,uint64_t id,int64_t at){
    int fds[2];if(pipe2(fds,O_CLOEXEC)<0)return -1;
    if(!set_nonblock(fds[0])){close(fds[0]);close(fds[1]);return -1;}
    d->readfd=fds[0];d->pending=id;d->write=0;d->deadline=at+TIMEOUT;return fds[1];
}
int voa_data_request(VoaWLData*d,uint64_t id,int write,const char*text,size_t size,int64_t at){
    if(!id||!d->focused||(!d->fixture&&!d->device)||size>MAX_TEXT)return 0;
    if(d->pending)complete(d,0,NULL,0);
    if(write){
        if(!d->serial||at<d->serialAt||at-d->serialAt>5000)return 0;
        Source*s=new_source(d,text,size);if(!s)return 0;
        d->pending=id;d->write=1;d->pendingSource=s;d->deadline=at+TIMEOUT;
        if(!d->fixture)wl_data_device_set_selection(d->device,s->proxy,d->serial);
        d->serial=0; // A write consumes its authorizing user gesture.
        // No success until the focused client receives the exact unique
        // ownership marker in the compositor's selection event.
        return 1;
    }
    if(!d->selection||!d->selection->rank||d->fixture)return 0;
    int fd=start_read(d,id,at);if(fd<0)return 0;
    wl_data_offer_receive(d->selection->proxy,d->selection->mime,fd);close(fd);return 1;
}
int voa_data_fds(VoaWLData*d,struct pollfd*out,int cap){
    int n=0;if(d->readfd>=0&&n<cap)out[n++]=(struct pollfd){.fd=d->readfd,.events=POLLIN};
    if(d->dropfd>=0&&n<cap)out[n++]=(struct pollfd){.fd=d->dropfd,.events=POLLIN};
    for(int i=0;i<MAX_WRITERS&&n<cap;i++)if(d->writers[i].fd>=0)out[n++]=(struct pollfd){.fd=d->writers[i].fd,.events=POLLOUT};
    return n;
}
int voa_data_timeout(VoaWLData*d,int timeout,int64_t at){
    if(d->pending){int64_t left=d->deadline-at;if(left<=0)return 0;if(left<timeout)timeout=(int)left;}
    if(d->dropfd>=0||d->awaitSerial){int64_t left=d->dropDeadline-at;if(left<=0)return 0;if(left<timeout)timeout=(int)left;}
    for(int i=0;i<MAX_WRITERS;i++)if(d->writers[i].fd>=0){int64_t left=d->writers[i].deadline-at;if(left<=0)return 0;if(left<timeout)timeout=(int)left;}
    return timeout;
}
static void drop_eof(VoaWLData*d,int64_t at){
    VoaWLDropZone z={0};int f=drop_match(d,&z);
    if(!d->dropSize||d->drag->action!=WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY||f!=d->dragFormat||z.id!=d->dropZone.id||z.revision<d->dropZone.revision){drop_clear(d,0);return;}
    if(d->dropSerial==UINT64_MAX){drop_clear(d,0);return;}uint64_t serial=++d->dropSerial;
    VoaWLInput e={.kind=13,.drop_id=d->dropZone.id,.drop_revision=d->dropZone.revision,.drop_serial=serial,.drop_format=d->dragFormat,.drop_uri_list=d->dragFormat==2};
    if(!voa_input_inject(d->input,e,d->dropBytes,d->dropSize)){drop_clear(d,0);return;}
    drop_read_close(d);d->awaitSerial=serial;d->dropDeadline=at+TIMEOUT;
}
static void drop_progress(VoaWLData*d,int64_t at){
    if(d->fixture)d->fixtureAt=at;
    if((d->dropfd>=0||d->awaitSerial)&&at>=d->dropDeadline){drop_clear(d,0);return;}
    if(d->dropfd<0)return;
    char buf[8192];size_t budget=BUDGET;
    while(budget){
        ssize_t n=read(d->dropfd,buf,sizeof(buf));
        if(n>0){
            if((size_t)n>MAX_TEXT-d->dropSize){drop_clear(d,0);break;}
            size_t need=d->dropSize+(size_t)n;
            if(need>d->dropCap){
                size_t cap=d->dropCap?d->dropCap*2:8192;if(cap<need)cap=need;if(cap>MAX_TEXT)cap=MAX_TEXT;
                char*b=realloc(d->dropBytes,cap);if(!b){drop_clear(d,0);break;}d->dropBytes=b;d->dropCap=cap;
            }
            memcpy(d->dropBytes+d->dropSize,buf,(size_t)n);d->dropSize=need;budget-=((size_t)n>budget?budget:(size_t)n);
        }else if(n==0){drop_eof(d,at);break;}
        else if(errno==EINTR)continue;
        else if(errno==EAGAIN||errno==EWOULDBLOCK)break;
        else{drop_clear(d,0);break;}
    }
}
void voa_data_progress(VoaWLData*d,int64_t at){
    drop_progress(d,at);
    if(d->pending&&at>=d->deadline)complete(d,0,NULL,0);
    if(d->pending&&!d->write&&d->readfd>=0){
        char buf[8192];size_t budget=BUDGET;
        while(budget){
            ssize_t n=read(d->readfd,buf,sizeof(buf));
            if(n>0){
                if((size_t)n>MAX_TEXT-d->readSize){complete(d,0,NULL,0);break;}
                size_t need=d->readSize+(size_t)n;
                if(need>d->readCap){
                    size_t cap=d->readCap?d->readCap*2:8192;if(cap<need)cap=need;if(cap>MAX_TEXT)cap=MAX_TEXT;
                    char*b=realloc(d->read,cap);if(!b){complete(d,0,NULL,0);break;}d->read=b;d->readCap=cap;
                }
                memcpy(d->read+d->readSize,buf,(size_t)n);d->readSize=need;budget-=((size_t)n>budget?budget:(size_t)n);
            }else if(n==0){complete(d,1,d->read,d->readSize);break;}
            else if(errno==EINTR)continue;
            else if(errno==EAGAIN||errno==EWOULDBLOCK)break;
            else{complete(d,0,NULL,0);break;}
        }
    }
    for(int i=0;i<MAX_WRITERS;i++){
        Writer*w=&d->writers[i];if(w->fd<0)continue;if(at>=w->deadline){writer_drop(w);continue;}
        size_t remaining=w->size-w->offset;size_t want=remaining>BUDGET?BUDGET:remaining;
        ssize_t n=write_no_sigpipe(w->fd,w->bytes+w->offset,want);
        if(n>0){w->offset+=(size_t)n;if(w->offset==w->size)writer_drop(w);}
        else if(n<0&&errno!=EAGAIN&&errno!=EWOULDBLOCK&&errno!=EINTR)writer_drop(w);
    }
}
void voa_data_fixture(VoaWLData*d){d->fixture=1;}
int voa_data_fixture_confirm(VoaWLData*d,int mode){
    if(!d->fixture)return 0;
    const char*marker=NULL;
    if(d->pendingSource){if(mode==1)marker=d->pendingSource->marker;else if(mode==2&&d->pendingSource->next)marker=d->pendingSource->next->marker;}
    ownership(d,marker);return 1;
}
int voa_data_fixture_read(VoaWLData*d,uint64_t id,int64_t at){
    if(!d->fixture||!d->focused||!id)return -1;
    if(d->pending)complete(d,0,NULL,0);
    return start_read(d,id,at);
}
int voa_data_fixture_send(VoaWLData*d,int64_t at){
    if(!d->fixture||!d->currentSource)return -1;
    int fds[2];if(pipe2(fds,O_CLOEXEC|O_NONBLOCK)<0)return -1;
    if(!writer_begin(d,fds[1],d->currentSource->bytes,d->currentSource->size,at)){close(fds[0]);return -1;}
    return fds[0];
}

void voa_data_surface(VoaWLData*d,struct wl_surface*surface){d->surface=surface;}
void voa_data_suspend(VoaWLData*d,int suspended){d->suspended=suspended;if(suspended&&!d->awaitSerial)drop_clear(d,0);}
int voa_data_drop_zones(VoaWLData*d,const VoaWLDropZone*z,size_t count){
    if(count>256||(!z&&count)||(!d->fixture&&count&&(!d->device||wl_data_device_get_version(d->device)<3)))return 0;
    for(size_t i=0;i<count;i++){
        VoaWLDropZone x=z[i];if(!x.id||!x.revision||x.formats<1||x.formats>3||!isfinite(x.x)||!isfinite(x.y)||!isfinite(x.w)||!isfinite(x.h)||!isfinite(x.x+x.w)||!isfinite(x.y+x.h)||x.w<=0||x.h<=0)return 0;
    }
    if(count)memcpy(d->zones,z,count*sizeof(*z));
    d->zoneCount=count;
    if(d->dropfd>=0){VoaWLDropZone now={0};if(drop_match(d,&now)!=d->dragFormat||now.id!=d->dropZone.id||now.revision<d->dropZone.revision)drop_clear(d,0);}
    else if(!d->awaitSerial)drag_negotiate(d);
    return 1;
}
int voa_data_drop_remaining(VoaWLData*d,uint64_t serial,int64_t at){
    if(d->fixture)at=d->fixtureAt;
    if(!serial||d->awaitSerial!=serial)return 0;
    int64_t left=d->dropDeadline-at;if(left<=0){drop_clear(d,0);return 0;}return (int)left;
}
int voa_data_drop_ack(VoaWLData*d,uint64_t serial,int accepted,int64_t at){
    if(!voa_data_drop_remaining(d,serial,at))return 0;
    drop_clear(d,accepted!=0&&d->drag&&d->drag->action==WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY);return 1;
}
int voa_data_fixture_drop_enter(VoaWLData*d,int formats,int copy,double x,double y){
    if(!d->fixture)return 0;
    drop_clear(d,0);
    Offer*o=calloc(1,sizeof(*o));if(!o)return 0;o->owner=d;o->next=d->offers;d->offers=o;d->offerCount++;
    if(formats&1){o->rank=3;strcpy(o->mime,"text/plain;charset=utf-8");}
    if(formats&2)strcpy(o->uri,"text/uri-list");
    o->actions=copy?WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY:WL_DATA_DEVICE_MANAGER_DND_ACTION_MOVE;
    o->action=o->actions;
    d->drag=o;d->dragOnSurface=1;d->dragX=x;d->dragY=y;d->dragEnterSerial=1;drag_negotiate(d);return d->dragFormat;
}
int voa_data_fixture_drop_begin(VoaWLData*d,int64_t at){if(!d->fixture)return -1;d->fixtureAt=at;return drop_start(d,at);}
void voa_data_fixture_drop_leave(VoaWLData*d){if(d->fixture)drag_leave(d,NULL);}
uint64_t voa_data_fixture_drop_finished(VoaWLData*d){return d->fixture?d->dropFinished:0;}
