// Included by the platform GL driver to reuse its dynamically loaded API and
// resource ownership. Atlas buffers 0–3 are immutable after upload; only
// instance and tile buffers 4–6 are updated per Render.
int voa_glyph_upload(voa_gpu *g,const void *curves,size_t curves_len,const void *glyphs,size_t glyphs_len,
    const void *bands,size_t bands_len,const void *indices,size_t indices_len,char *err,int cap) {
    if(!voa_gpu_owner(g)){msg(err,cap,"glyph GPU not on owning thread");return 0;}
    return buffer(g,0,curves_len,curves,err,cap) && buffer(g,1,glyphs_len,glyphs,err,cap)
        && buffer(g,2,bands_len,bands,err,cap) && buffer(g,3,indices_len,indices,err,cap);
}
int voa_glyph_lut_upload(voa_gpu *g,const void *lut,size_t len,char *err,int cap){
    if(!voa_gpu_owner(g)){msg(err,cap,"glyph GPU not on owning thread");return 0;}
    return buffer(g,7,len,lut,err,cap);
}
int voa_glyph_render(voa_gpu *g,const void *instances,size_t instances_len,const void *tiles,size_t tiles_len,
    const void *references,size_t references_len,unsigned int bg,unsigned int linear,char *err,int cap) {
    if(!voa_gpu_owner(g)){msg(err,cap,"glyph GPU not on owning thread");return 0;}
    if(!buffer(g,4,instances_len,instances,err,cap)||!buffer(g,5,tiles_len,tiles,err,cap)
        ||!buffer(g,6,references_len,references,err,cap))return 0;
    g->glUseProgram(g->raster);
    u1(g,g->raster,"background",bg);
    u1(g,g->raster,"linearLight",linear);
    g->glUniform2i(g->glGetUniformLocation(g->raster,"size"),g->w,g->h);
    g->glBindImageTexture(0,g->texture,0,0,0,GL_WRITE_ONLY,GL_R32UI);
    g->glDispatchCompute((g->w+7)/8,(g->h+7)/8,1);
    g->glMemoryBarrier(GL_SHADER_IMAGE_ACCESS_BARRIER_BIT|GL_TEXTURE_UPDATE_BARRIER_BIT|GL_TEXTURE_FETCH_BARRIER_BIT);
    if(!checkgl(g,err,cap,"glyph compute dispatch"))return 0;
    g->glFinish();
    return checkgl(g,err,cap,"glyph completion fence");
}
