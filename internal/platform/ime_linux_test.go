//go:build !android && linux

package platform

import (
	"encoding/binary"
	"testing"
)

func TestXIMStyleNegotiation(t *testing.T) {
	styles := func(values ...uint32) []byte {
		data := make([]byte, 4+4*len(values))
		binary.NativeEndian.PutUint16(data, uint16(len(values)))
		for i, v := range values {
			binary.NativeEndian.PutUint32(data[4+i*4:], v)
		}
		return data
	}
	// Callback-only is not a supported server-owned style. Fcitx may
	// advertise Root and OverTheSpot but not OnTheSpot.
	for _, tc := range []struct {
		data []byte
		want uint32
	}{
		{styles(0x408, 0x404, 0x402), 0x404},
		{styles(0x408), 0x408},
		{styles(0x402), 0},
		{styles(0x104), 0},
		{styles(0x404)[:7], 0},
		{nil, 0},
	} {
		if got := imeStyleFixture(tc.data); got != tc.want {
			t.Fatalf("XIM selection %#x want %#x", got, tc.want)
		}
	}
}
