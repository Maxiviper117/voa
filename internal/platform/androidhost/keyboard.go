package androidhost

import (
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/scene"
)

// hardwareInput translates Android KeyEvent.getKeyCode/getUnicodeChar into
// the existing platform-neutral control protocol. Android performs keyboard
// layout translation; a physical key must not create both a key and text event.
func hardwareInput(code int, char rune, shift, ctrl, repeat, editing bool) (scene.ControlInput, bool) {
	e := scene.ControlInput{Kind: 5, Shift: shift, Ctrl: ctrl, Repeat: repeat, At: time.Now()}
	switch code {
	case 19: // DPAD_UP
		e.Key = 1073741906
	case 20:
		e.Key = 1073741905
	case 21:
		e.Key = 1073741904
	case 22:
		e.Key = 1073741903
	case 23, 66, 160: // DPAD_CENTER, ENTER, NUMPAD_ENTER
		e.Key = 13
	case 61:
		e.Key = 9
	case 67:
		e.Key = 8
	case 111:
		e.Key = 27
	case 112:
		e.Key = 127
	case 122:
		e.Key = 1073741898
	case 123:
		e.Key = 1073741901
	default:
		if code == 62 && !editing && !ctrl { // SPACE activates non-editor controls.
			e.Key = 32
			break
		}
		if ctrl {
			// Android can return a control rune for Ctrl+letter, so normalize
			// shortcuts from actual Android A-Z virtual key codes.
			if code < 29 || code > 54 {
				return scene.ControlInput{}, false
			}
			e.Key = 'a' + code - 29
		} else {
			// Dead-key markers are encoded outside Unicode scalar range.
			if char == 0 || !utf8.ValidRune(char) || unicode.IsControl(char) {
				return scene.ControlInput{}, false
			}
			e.Kind, e.Text = 4, string(char)
		}
	}
	return e, true
}

// HardwareKey admits a native key-down event after the presented surface
// receipt. Physical keys (token zero) target current actor focus in FIFO
// order; an IME-synthesized key must additionally match the native connection
// and may not cross an editor generation boundary. No key-up emits text.
func (h *Host) HardwareKey(epoch, token uint64, code int, char rune, shift, ctrl, repeat bool) bool {
	return h.HardwareKeyNative(epoch, token, 0, code, char, shift, ctrl, repeat, nil)
}

// HardwareKeyNative resolves Android KeyCharacterMap dead-key markers on the
// serialized callback lane. combine calls the native layout's dead-character
// function: zero means no combined scalar, negative means native failure.
func (h *Host) HardwareKeyNative(epoch, token uint64, device, code int, char rune, shift, ctrl, repeat bool, combine func(rune, rune) rune) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.readyLocked() || h.focusLost || h.focusRetired || epoch != h.info.Epoch ||
		(token != 0 && (!h.ime.active || token != h.ime.token)) {
		return false
	}
	if (h.dead.source != 0 && h.dead.token != h.ime.token) || h.dead.session != h.ime.session || h.dead.epoch != epoch || h.dead.device != device || h.dead.source != token {
		h.dead = deadKey{}
	}
	marked := uint32(char)&0x80000000 != 0
	if marked && combine != nil && !ctrl {
		accent := rune(uint32(char) & 0x7fffffff)
		if !h.ime.active || accent == 0 || !utf8.ValidRune(accent) || unicode.IsControl(accent) {
			return false
		}
		if h.dead.accent == 0 {
			h.dead = deadKey{accent: accent, epoch: epoch, token: h.ime.token, session: h.ime.session, source: token, device: device}
			return true
		}
		if repeat {
			return true
		}
		char = accent
	}
	e, ok := hardwareInput(code, char, shift, ctrl, repeat, h.ime.active)
	if !ok || h.queueCount >= inputCapacity {
		return false
	}
	composed := false
	if h.dead.accent != 0 {
		accent := h.dead.accent
		if e.Kind == 4 && combine != nil {
			scalar := combine(accent, char)
			if scalar < 0 || (scalar != 0 && (!utf8.ValidRune(scalar) || unicode.IsControl(scalar))) {
				h.dead = deadKey{}
				return false
			}
			if scalar == 0 {
				e.Text = string([]rune{accent, char})
			} else {
				e.Text = string(scalar)
			}
			composed = true
		}
		// Navigation, deletion, shortcuts, or a completed native combination
		// ends this pending accent. Physical combinations remain bound to
		// the editor session; native connection events to their generation.
		h.dead = deadKey{}
	}
	// Clipboard shortcuts from a real editor are explicit actor intents,
	// preserving the single native clipboard request/result admission path.
	if token != 0 && ctrl && h.ime.active && (e.Key == 'a' || e.Key == 'c' || e.Key == 'x' || e.Key == 'v') {
		if repeat {
			return false
		}
		return h.clipboardActionLocked(h.ime.token, e.Key)
	}
	if ctrl && repeat && (e.Key == 'a' || e.Key == 'c' || e.Key == 'x' || e.Key == 'v') {
		return false
	}
	var generation, session uint64
	if token != 0 {
		generation = h.ime.generation
	} else if composed {
		session = h.ime.session
	}
	h.order++
	h.queue[(h.queueHead+h.queueCount)%inputCapacity] = queuedInput{epoch: epoch, order: h.order, input: e, editorGeneration: generation, editorSession: session, physicalSpace: !composed && token == 0 && code == 62 && !ctrl && (char == ' ' || char == 0)}
	h.queueCount++
	h.wake.Notify()
	return true
}

type deadKey struct {
	accent                        rune
	epoch, token, session, source uint64
	device                        int
}
