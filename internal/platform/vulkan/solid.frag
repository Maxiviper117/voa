#version 450
layout(location=0) in vec4 color;
layout(location=1) in vec3 sampleUV;
layout(set=0,binding=0) uniform sampler2D atlas;
layout(location=0) out vec4 pixel;
void main() { pixel = vec4(color.rgb, color.a * (sampleUV.z > 0.5 ? texture(atlas, sampleUV.xy).r : 1.0)); }
