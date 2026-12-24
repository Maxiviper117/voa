// Reuse headless EGL context and persistent GL buffers. This is a dedicated
// color-conformance probe, not the default SDL presentation renderer.
int voa_glyph_blend_upload(voa_gpu *g,const void *lut,size_t bytes,char *err,int cap) {
    if(!voa_gpu_owner(g)){msg(err,cap,"text blend GPU not on owner thread");return 0;}
    if(bytes!=(256+65536)*sizeof(uint32_t)){msg(err,cap,"text transfer table length");return 0;}
    return buffer(g,0,bytes,lut,err,cap);
}
int voa_glyph_blend_render(voa_gpu *g,const void *pixels,size_t bytes,char *err,int cap) {
    if(!voa_gpu_owner(g)){msg(err,cap,"text blend GPU not on owner thread");return 0;}
    if(bytes!=(size_t)g->w*g->h*3*sizeof(uint32_t)){msg(err,cap,"text blend sample length");return 0;}
    if(!buffer(g,1,bytes,pixels,err,cap))return 0;
    g->glUseProgram(g->raster);
    g->glUniform2i(g->glGetUniformLocation(g->raster,"size"),g->w,g->h);
    g->glBindImageTexture(0,g->texture,0,0,0,GL_WRITE_ONLY,GL_R32UI);
    g->glDispatchCompute((g->w+7)/8,(g->h+7)/8,1);
    g->glMemoryBarrier(GL_SHADER_IMAGE_ACCESS_BARRIER_BIT|GL_TEXTURE_UPDATE_BARRIER_BIT|GL_TEXTURE_FETCH_BARRIER_BIT);
    if(!checkgl(g,err,cap,"text blend dispatch"))return 0;
    g->glFinish();
    return checkgl(g,err,cap,"text blend completion");
}
