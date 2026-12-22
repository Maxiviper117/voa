#ifndef VOA_PIXMAN_H
#define VOA_PIXMAN_H
#include "native.h"
#include <pixman.h>
#include <math.h>

typedef struct {
 int width, height;
 uint32_t *pixels;
 uint8_t *atlas;
 pixman_image_t *target, *mask;
} VoaPixman;
static void vp_close(VoaPixman *p) {
 if (!p) return;
 if (p->target) pixman_image_unref(p->target);
 if (p->mask) pixman_image_unref(p->mask);
 free(p->pixels); free(p->atlas); free(p);
}
static VoaPixman *vp_open(int w, int h) {
 VoaPixman *p=calloc(1,sizeof(*p)); if(!p) return NULL;
 p->width=w; p->height=h; p->pixels=calloc((size_t)w*h,4); p->atlas=calloc(1024*1024,1);
 if(p->pixels) p->target=pixman_image_create_bits(PIXMAN_a8r8g8b8,w,h,p->pixels,w*4);
 if(p->atlas) p->mask=pixman_image_create_bits(PIXMAN_a8,1024,1024,(uint32_t*)p->atlas,1024);
 if(!p->target || !p->mask){vp_close(p);return NULL;} return p;
}
static void vp_upload(VoaPixman*p,int x,int y,int w,int h,const uint32_t*src){
 for(int j=0;j<h;j++)for(int i=0;i<w;i++)p->atlas[(y+j)*1024+x+i]=src[j*w+i]>>24;
}
static void vp_clear(VoaPixman*p){
 pixman_color_t black={0,0,0,65535};pixman_image_t *s=pixman_image_create_solid_fill(&black);
 pixman_image_composite32(PIXMAN_OP_SRC,s,NULL,p->target,0,0,0,0,0,0,p->width,p->height);pixman_image_unref(s);
}
static pixman_image_t *vp_color(GPUVertex v, int alpha){
 pixman_color_t c={v.color.r*257*alpha/255,v.color.g*257*alpha/255,v.color.b*257*alpha/255,alpha*257};
 return pixman_image_create_solid_fill(&c);
}
static int vp_solids(VoaPixman*p,GPUVertex*v,int*ix,int n){
 pixman_triangle_t *tris=malloc((size_t)(n/3)*sizeof(*tris)); if(!tris)return -1;
 int count=0; GPUVertex color={0};
 for(int i=0;i+2<n;i+=3){
  GPUVertex a=v[ix[i]],b=v[ix[i+1]],c=v[ix[i+2]];
  /* The fringe has per-vertex alpha, which Pixman triangles cannot interpolate. */
  if(a.color.a!=b.color.a || a.color.a!=c.color.a || !a.color.a)continue;
  if(count && memcmp(&color.color,&a.color,sizeof(a.color))!=0){
   pixman_image_t *s=vp_color(color,color.color.a); if(!s){free(tris);return -1;}
   pixman_composite_triangles(PIXMAN_OP_OVER,s,p->target,PIXMAN_a8,0,0,0,0,count,tris); pixman_image_unref(s);count=0;
  }
  color=a;
  tris[count++]=(pixman_triangle_t){{pixman_double_to_fixed(a.position.x),pixman_double_to_fixed(a.position.y)}, {pixman_double_to_fixed(b.position.x),pixman_double_to_fixed(b.position.y)}, {pixman_double_to_fixed(c.position.x),pixman_double_to_fixed(c.position.y)}};
 }
 if(count){pixman_image_t *s=vp_color(color,color.color.a); if(!s){free(tris);return -1;} pixman_composite_triangles(PIXMAN_OP_OVER,s,p->target,PIXMAN_a8,0,0,0,0,count,tris);pixman_image_unref(s);}
 free(tris);return 0;
}
static int vp_text(VoaPixman*p,GPUVertex*v,int*ix,int n){
 for(int i=0;i+5<n;i+=6){
  GPUVertex a=v[ix[i]],b=v[ix[i+1]],d=v[ix[i+5]];
  double x=a.position.x,y=a.position.y,w=b.position.x-x,h=d.position.y-y;
  if(fabs(b.position.y-y)>0.001 || fabs(d.position.x-x)>0.001) return -2;
  if(w<=0 || h<=0)continue;
  double sx=(b.tex_coord.x-a.tex_coord.x)*1024/w, sy=(d.tex_coord.y-a.tex_coord.y)*1024/h;
  pixman_transform_t t={{{pixman_double_to_fixed(sx),0,pixman_double_to_fixed(a.tex_coord.x*1024-x*sx)}, {0,pixman_double_to_fixed(sy),pixman_double_to_fixed(a.tex_coord.y*1024-y*sy)}, {0,0,pixman_fixed_1}}};
  if(!pixman_image_set_transform(p->mask,&t))return -1;
  pixman_image_set_filter(p->mask,PIXMAN_FILTER_BILINEAR,NULL,0);
  pixman_image_t*s=vp_color(a,a.color.a);if(!s)return -1;
  int l=(int)ceil(x),top=(int)ceil(y),r=(int)ceil(x+w),bottom=(int)ceil(y+h);
  pixman_image_composite32(PIXMAN_OP_OVER,s,p->mask,p->target,0,0,l,top,l,top,r-l,bottom-top);
  pixman_image_unref(s);
 }
 return 0;
}
#endif
