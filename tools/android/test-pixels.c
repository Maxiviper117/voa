/* Host-only test of the exact conversion routine used in Android's real
 * ANativeWindow transfer. No mock Android API or SDK is used here. */
#include "../../internal/platform/androidsurface/pixels.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
int main(void) {
    uint32_t src[17*11], dst[23*11];
    const uint32_t untouched=0xdeadbeefu;
    int cases=0;
    for(int i=0;i<17*11;i++)
        src[i]=0x27000000u|((uint32_t)(i*223)&0x00ffffffu);
    for(int left=0;left<17;left++) for(int top=0;top<11;top++)
    for(int right=left+1;right<=17;right++) for(int bottom=top+1;bottom<=11;bottom++) {
        for(int i=0;i<23*11;i++) dst[i]=untouched;
        int pixels=voa_android_copy_rgba(src,17,11,dst,23,left,top,right,bottom);
        assert(pixels==(right-left)*(bottom-top));
        for(int y=0;y<11;y++) for(int x=0;x<23;x++) {
            if(x>=left&&x<right&&y>=top&&y<bottom) {
                const uint8_t *bytes=(const uint8_t*)&dst[y*23+x];
                uint32_t p=src[y*17+x];
                assert(bytes[0]==(uint8_t)(p>>16));
                assert(bytes[1]==(uint8_t)(p>>8));
                assert(bytes[2]==(uint8_t)p);
                assert(bytes[3]==255);
            } else assert(dst[y*23+x]==untouched);
        }
        cases++;
    }
    for(int i=0;i<23*11;i++) dst[i]=untouched;
    assert(!voa_android_copy_rgba(src,17,11,dst,16,0,0,17,11));
    assert(!voa_android_copy_rgba(src,17,11,dst,23,-1,0,17,11));
    assert(!voa_android_copy_rgba(src,17,11,dst,23,0,0,18,11));
    assert(!voa_android_copy_rgba(src,17,11,dst,23,0,0,1,12));
    assert(!voa_android_copy_rgba(src,17,11,dst,23,1,0,1,11));
    for(int i=0;i<23*11;i++) assert(dst[i]==untouched);
    printf("%d exact expanded-damage/RGBA/stride cases, all invalid inputs rejected\n",cases);
    return 0;
}
