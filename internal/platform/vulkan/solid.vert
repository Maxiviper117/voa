#version 450
layout(location=0) in vec2 position;
layout(location=1) in vec4 srgb;
layout(location=2) in vec3 uvMask;
layout(location=0) out vec4 color;
layout(location=1) out vec3 sampleUV;
layout(push_constant) uniform Viewport { vec2 scale; vec2 center; vec2 rotScale; vec2 translate; float opacity; } viewport;
vec3 linearize(vec3 v) {
    return mix(v / 12.92, pow((v + 0.055) / 1.055, vec3(2.4)), greaterThan(v, vec3(0.04045)));
}
void main() {
    vec2 local=position-viewport.center;
    vec2 p=viewport.center+vec2(local.x*viewport.rotScale.x-local.y*viewport.rotScale.y,local.x*viewport.rotScale.y+local.y*viewport.rotScale.x)+viewport.translate;
    gl_Position = vec4(p * viewport.scale - vec2(1), 0, 1);
    color = vec4(linearize(srgb.rgb), floor(srgb.a*clamp(viewport.opacity,0,1)*255+0.5)/255);
    sampleUV = uvMask;
}
