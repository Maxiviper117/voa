//go:build sdl3gpu && !nativeonly

package rendergeo

// Channel matches the optional SDL3 adapter's normalized float ABI.
// The production default and Android path remain byte coverage.
type Channel = float32

// ChannelMax is the full-opacity channel.
const ChannelMax = 1
