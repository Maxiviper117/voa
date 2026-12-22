package behavior

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
)

// Platform capabilities are supplied by adapters: no inference from HTTP headers.
type PlatformOS string

const (
	OSMac     PlatformOS = "macos"
	OSWindows PlatformOS = "windows"
	OSLinux   PlatformOS = "linux"
	OSOther   PlatformOS = "other"
)

type PointerKind string

const (
	PointerUnknown PointerKind = "unknown"
	PointerMouse   PointerKind = "mouse"
	PointerTouch   PointerKind = "touch"
	PointerPen     PointerKind = "pen"
)

type PointerInfo struct {
	Kind     PointerKind
	CanHover bool
}
type PointerPreference struct{ current PointerInfo }

func NewPointerPreference(initial PointerInfo) *PointerPreference { return &PointerPreference{initial} }
func (p *PointerPreference) Current() PointerInfo                 { return p.current }
func (p *PointerPreference) Update(v PointerInfo) bool {
	if v == p.current {
		return false
	}
	p.current = v
	return true
}

// Announcer is a testable semantic sink; a backend must connect it to the OS
// accessibility APIs to actually speak. PrepareAnnouncements supplies a no-op
// by default, not artificial accessibility claims.
type AnnouncementPriority string

const (
	Polite    AnnouncementPriority = "polite"
	Assertive AnnouncementPriority = "assertive"
)

type Announcement struct {
	Message  string
	Priority AnnouncementPriority
}
type Announcer struct{ Sink func(Announcement) }

func PrepareAnnouncements(sink func(Announcement)) Announcer { return Announcer{Sink: sink} }
func (a Announcer) Announce(msg string, p AnnouncementPriority) bool {
	if strings.TrimSpace(msg) == "" || a.Sink == nil {
		return false
	}
	if p != Assertive {
		p = Polite
	}
	a.Sink(Announcement{msg, p})
	return true
}

// IsRTL identifies locale language or explicitly requested script direction.
func IsRTL(locale string) bool {
	p := strings.Split(strings.ReplaceAll(strings.ToLower(locale), "_", "-"), "-")
	for _, v := range p[1:] {
		switch v {
		case "arab", "hebr", "thaa", "nkoo", "adlm", "syrc", "rohg":
			return true
		case "latn", "cyrl", "grek", "hans", "hant":
			return false
		}
	}
	switch p[0] {
	case "ar", "fa", "he", "iw", "ur", "ps", "dv", "yi", "sd", "ug", "ckb", "ku", "syr", "nqo":
		return true
	}
	return false
}
func shortcutTokens(chord string, os PlatformOS) ([]string, error) {
	seen := map[string]bool{}
	key := ""
	raw := strings.Split(strings.TrimSpace(chord), "+")
	for _, part := range raw {
		p := strings.ToLower(strings.TrimSpace(part))
		switch p {
		case "cmd", "command", "super", "win", "meta":
			p = "Meta"
		case "ctrl", "control":
			p = "Control"
		case "option", "alt":
			p = "Alt"
		case "shift":
			p = "Shift"
		case "mod":
			if os == OSMac {
				p = "Meta"
			} else {
				p = "Control"
			}
		case "":
			return nil, fmt.Errorf("empty shortcut key")
		default:
			if key != "" {
				return nil, fmt.Errorf("multiple shortcut keys")
			}
			key = p
			continue
		}
		if seen[p] {
			return nil, fmt.Errorf("duplicate modifier")
		}
		seen[p] = true
	}
	if key == "" {
		return nil, fmt.Errorf("missing key")
	}
	switch key {
	case "esc":
		key = "escape"
	case "return":
		key = "enter"
	case "spacebar":
		key = "space"
	case "left":
		key = "arrowleft"
	case "right":
		key = "arrowright"
	case "up":
		key = "arrowup"
	case "down":
		key = "arrowdown"
	}
	var result []string
	for _, v := range []string{"Control", "Alt", "Shift", "Meta"} {
		if seen[v] {
			result = append(result, v)
		}
	}
	return append(result, key), nil
}
func MatchChord(want, actual string, os PlatformOS) bool {
	a, e := shortcutTokens(want, os)
	b, err := shortcutTokens(actual, os)
	return e == nil && err == nil && strings.Join(a, "+") == strings.Join(b, "+")
}
func shortcutKey(k string) string {
	switch k {
	case "arrowleft":
		return "ArrowLeft"
	case "arrowright":
		return "ArrowRight"
	case "arrowup":
		return "ArrowUp"
	case "arrowdown":
		return "ArrowDown"
	case "escape":
		return "Escape"
	case "enter":
		return "Enter"
	case "space":
		return "Space"
	case "tab":
		return "Tab"
	}
	r := []rune(k)
	if len(r) == 1 {
		return string(unicode.ToUpper(r[0]))
	}
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}
func AccessibleShortcut(chord string, os PlatformOS) (string, error) {
	s, e := shortcutTokens(chord, os)
	if e != nil {
		return "", e
	}
	s[len(s)-1] = shortcutKey(s[len(s)-1])
	return strings.Join(s, "+"), nil
}
func DisplayShortcut(chord string, os PlatformOS) (string, error) {
	s, e := shortcutTokens(chord, os)
	if e != nil {
		return "", e
	}
	for i, v := range s {
		if os == OSMac {
			switch v {
			case "Control":
				s[i] = "⌃"
			case "Alt":
				s[i] = "⌥"
			case "Shift":
				s[i] = "⇧"
			case "Meta":
				s[i] = "⌘"
			default:
				s[i] = shortcutKey(v)
			}
		} else {
			switch v {
			case "Control":
				s[i] = "Ctrl"
			case "Meta":
				s[i] = "Win"
			case "Alt", "Shift":
			default:
				s[i] = shortcutKey(v)
			}
		}
	}
	if os == OSMac {
		return strings.Join(s, ""), nil
	}
	return strings.Join(s, "+"), nil
}

// Viewport tracks available logical pixels and onscreen keyboard geometry.
// The caller supplies platform input; this is not an OS viewport binding.
type ViewportState struct {
	Visible     Rect
	Keyboard    Rect
	Scale       float64
	HasKeyboard bool
}
type ViewportTracker struct {
	state     ViewportState
	listeners map[uint64]func(ViewportState)
	nextID    uint64
}

func NewViewportTracker(initial ViewportState) *ViewportTracker {
	return &ViewportTracker{state: initial, listeners: map[uint64]func(ViewportState){}}
}
func (v *ViewportTracker) State() ViewportState { return v.state }
func (v *ViewportTracker) Update(state ViewportState) bool {
	if state == v.state {
		return false
	}
	v.state = state
	ids := make([]uint64, 0, len(v.listeners))
	for id := range v.listeners {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if fn := v.listeners[id]; fn != nil {
			fn(state)
		}
	}
	return true
}
func (v *ViewportTracker) Subscribe(fn func(ViewportState)) func() {
	if fn == nil {
		return func() {}
	}
	v.nextID++
	id := v.nextID
	v.listeners[id] = fn
	return func() { delete(v.listeners, id) }
}

// AvoidKeyboard returns an upward translation when the target overlaps the keyboard.
// It keeps the top within viewport; extremely tall targets may still require scrolling.
func AvoidKeyboard(target Rect, state ViewportState, gap float64) float64 {
	if !state.HasKeyboard {
		return 0
	}
	k := state.Keyboard
	if target.X >= k.X+k.W || target.X+target.W <= k.X {
		return 0
	}
	if target.Y >= k.Y+k.H {
		return 0
	}
	needed := math.Max(0, target.Y+target.H+math.Max(0, gap)-k.Y)
	return -math.Min(needed, math.Max(0, target.Y-state.Visible.Y))
}
func MatchesSheet(viewport Rect, maxWidth, maxHeight float64) bool {
	return (maxWidth > 0 && viewport.W <= maxWidth) || (maxHeight > 0 && viewport.H <= maxHeight)
}

// PlatformCapabilities are reported by the native adapter rather than guessed.
// A false TopLayer indicates that the toolkit itself must emulate stacking.
type PlatformCapabilities struct{ NativeTopLayer, KeyboardInsets, AccessibilityAnnouncements bool }

func (c PlatformCapabilities) SupportsTopLayer() bool { return c.NativeTopLayer }
