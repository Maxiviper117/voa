cbuffer Pose : register(b0, space1) {
    float4 pivotOffset;
    float4 rotationAlphaTexture;
    float2 projection;
};
struct Varyings {
    float4 position : SV_Position;
    float4 color : TEXCOORD0;
    float3 uv : TEXCOORD1;
};
Varyings vertex(float2 xy : TEXCOORD0, float4 color : TEXCOORD1, float2 uv : TEXCOORD2) {
    float2 local = xy - pivotOffset.xy;
    float2 axis = rotationAlphaTexture.xy;
    float2 rotated = local.x * axis + local.y * float2(-axis.y, axis.x);
    float2 pixel = pivotOffset.xy + rotated + pivotOffset.zw;
    Varyings o;
    o.position = float4(pixel * projection + float2(-1, 1), 0, 1);
    o.color = float4(color.rgb, floor(color.a * rotationAlphaTexture.z * 255 + 0.5) / 255);
    o.uv = float3(uv, rotationAlphaTexture.w);
    return o;
}
Texture2D atlas : register(t0, space2);
SamplerState nearestSampler : register(s0, space2);
float4 fragment(Varyings i) : SV_Target {
    return i.color * (i.uv.z > 0.5 ? atlas.Sample(nearestSampler, i.uv.xy) : 1);
}
