package gpuraster

// GlyphBlendSample is one opaque sRGB destination, source RGB color and three
// packed 8-bit coverage channels (0xRRGGBB). Equal channels model grayscale
// masks; different channels require known LCD geometry and opaque output.
type GlyphBlendSample struct {
	Destination, Source, Coverage uint32
}
