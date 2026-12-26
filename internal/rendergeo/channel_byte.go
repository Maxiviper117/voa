//go:build !sdl3gpu || nativeonly

package rendergeo

// Channel is the ordinary Voa native byte coverage representation.
type Channel = uint8

// ChannelMax is the full-opacity channel.
const ChannelMax = 255
