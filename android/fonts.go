package android

import (
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
)

const (
	maxFontFamilies  = 16
	maxFontFaces     = 8
	maxFontFaceBytes = 8 << 20
	maxFontBytes     = 16 << 20
)

// FontFace is an app-owned OpenType or TrueType font, optionally a face in a
// TrueType collection. Data is copied by RegisterFontFamily.
type FontFace struct {
	Data     []byte
	TTCIndex int
}

type fontRegistry struct {
	mu       sync.Mutex
	families map[string][]FontFace
	size     int
	frozen   bool
	wire     []byte
}

var appFonts fontRegistry

// RegisterFontFamily registers immutable embedded font data for Android. Use a
// unique ASCII name beginning with app: (for example app:brand). Register in
// main.init before the first Activity. Faces use intrinsic weight and slant;
// native Android validates the actual family and uses system fallback for
// uncovered glyphs. Explicit variation axes still require exact face proof.
func RegisterFontFamily(name string, faces ...FontFace) error {
	return appFonts.register(name, faces)
}

func validAppFamily(name string) bool {
	if len(name) < 5 || len(name) > 64 || name[:4] != "app:" {
		return false
	}
	for _, r := range name[4:] {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// Validate only bounded container structure; native Font.Builder is responsible
// for parsing the font and intrinsic styles.
func validFontFace(f FontFace) bool {
	b := f.Data
	if len(b) < 12 || len(b) > maxFontFaceBytes || f.TTCIndex < 0 || f.TTCIndex >= 4096 {
		return false
	}
	off := uint64(0)
	if string(b[:4]) == "ttcf" {
		n := uint64(binary.BigEndian.Uint32(b[8:]))
		if n < 1 || n > 4096 || uint64(f.TTCIndex) >= n || 12+4*n > uint64(len(b)) {
			return false
		}
		off = uint64(binary.BigEndian.Uint32(b[12+4*f.TTCIndex:]))
	} else if f.TTCIndex != 0 {
		return false
	}
	if off+12 > uint64(len(b)) {
		return false
	}
	sig := binary.BigEndian.Uint32(b[off:])
	if sig != 0x00010000 && sig != 0x4f54544f {
		return false
	}
	n := uint64(binary.BigEndian.Uint16(b[off+4:]))
	if n < 1 || n > 4096 || off+12+16*n > uint64(len(b)) {
		return false
	}
	for i := uint64(0); i < n; i++ {
		p := off + 12 + 16*i
		start := uint64(binary.BigEndian.Uint32(b[p+8:]))
		length := uint64(binary.BigEndian.Uint32(b[p+12:]))
		if start+length > uint64(len(b)) {
			return false
		}
	}
	return true
}

func (r *fontRegistry) register(name string, faces []FontFace) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		return fmt.Errorf("Android font registration is closed")
	}
	if !validAppFamily(name) || len(faces) < 1 || len(faces) > maxFontFaces {
		return fmt.Errorf("invalid Android app font family")
	}
	if len(r.families) >= maxFontFamilies || r.families[name] != nil {
		return fmt.Errorf("duplicate or too many Android app font families")
	}
	size := 0
	for _, f := range faces {
		if !validFontFace(f) {
			return fmt.Errorf("invalid Android app font face in %s", name)
		}
		size += len(f.Data)
		if size > maxFontBytes-r.size {
			return fmt.Errorf("Android app font byte budget exceeded")
		}
	}
	owned := make([]FontFace, len(faces))
	for i, f := range faces {
		owned[i] = FontFace{Data: append([]byte(nil), f.Data...), TTCIndex: f.TTCIndex}
	}
	if r.families == nil {
		r.families = make(map[string][]FontFace)
	}
	r.families[name] = owned
	r.size += size
	return nil
}

// Freeze at creation, before native callbacks can start. All sessions borrow
// the same immutable wire snapshot; JNI copies it before returning.
func (r *fontRegistry) freeze() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		return r.wire
	}
	r.frozen = true
	if len(r.families) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.families))
	for name := range r.families {
		names = append(names, name)
	}
	sort.Strings(names)
	b := make([]byte, 0, r.size+4096)
	put := func(n int) { b = binary.LittleEndian.AppendUint32(b, uint32(n)) }
	put(len(names))
	for _, name := range names {
		put(len(name))
		b = append(b, name...)
		faces := r.families[name]
		put(len(faces))
		for _, face := range faces {
			put(face.TTCIndex)
			put(len(face.Data))
			b = append(b, face.Data...)
		}
	}
	r.wire = b
	r.families = nil
	return r.wire
}
