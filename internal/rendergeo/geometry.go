// Package rendergeo holds pointer-free vertex/index records shared by the
// retained renderer, native CPU compositor and GPU upload adapters.
package rendergeo

import "math"

// Point is a pair of physical pixel or texture coordinates.
type Point struct{ X, Y float32 }

// Color contains channels in the representation selected for the build.
type Color struct{ R, G, B, A Channel }

// Vertex is one pointer-free geometry record. The native upload boundary
// verifies its exact ABI before borrowing its storage.
type Vertex struct {
	Position Point
	Color    Color
	TexCoord Point
}

// Index is a signed 32-bit geometry index, matching native int32 APIs.
type Index = int32

// FromByte converts a coverage/color channel without losing byte precision.
func FromByte(v uint8) Channel { return Channel(float64(v) * ChannelMax / 255) }

// Byte quantizes a native channel to Voa's CPU compositor coverage.
func Byte(v Channel) uint8 { return uint8(math.Round(float64(v) * 255 / ChannelMax)) }

// New creates an opaque RGB vertex with supplied texture coordinates.
func New(x, y, u, v float64, rgb uint32) Vertex {
	return Vertex{Position: Point{float32(x), float32(y)}, Color: Color{FromByte(uint8(rgb >> 16)), FromByte(uint8(rgb >> 8)), FromByte(uint8(rgb)), ChannelMax}, TexCoord: Point{float32(u), float32(v)}}
}

// RGB returns the quantized packed color.
func (v Vertex) RGB() uint32 {
	return uint32(Byte(v.Color.R))<<16 | uint32(Byte(v.Color.G))<<8 | uint32(Byte(v.Color.B))
}

// Apply transforms an existing prepared vertex range in place. It keeps UVs
// unchanged, and quantizes coverage exactly as the desktop motion path did.
func Apply(vertices []Vertex, centerX, centerY, dx, dy, scale, angle, opacity float64) {
	sn, cs := math.Sincos(angle)
	opacity = max(0, min(1, opacity))
	for i := range vertices {
		v := &vertices[i]
		x, y := (float64(v.Position.X)-centerX)*scale, (float64(v.Position.Y)-centerY)*scale
		v.Position.X = float32(centerX + x*cs - y*sn + dx)
		v.Position.Y = float32(centerY + x*sn + y*cs + dy)
		alpha := float64(v.Color.A) / ChannelMax * opacity
		v.Color.A = FromByte(uint8(math.Round(255 * alpha)))
	}
}
