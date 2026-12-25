package scene

import (
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// DropFormat identifies explicitly accepted external data. It is a mask for
// target advertisements and a single bit for an actual drop.
type DropFormat uint8

const (
	// DropText is committed UTF-8 text, not HTML or executable content.
	DropText DropFormat = 1 << iota
	// DropFiles is a list of local filesystem paths; no file is opened.
	DropFiles
)

// DropEvent is an owned snapshot from one explicit external drop gesture.
// The actor must validate the presented target generation before using data.
type DropEvent struct {
	ID, Revision, Serial uint64
	Format               DropFormat
	Expires              time.Time
	Text                 string
	Files                []string
}

// DropZone is a presented, clipped rectangle with a stable target generation.
type DropZone struct {
	ID, Revision uint64
	Formats      DropFormat
	Bounds       Rect
}

// MaxDropFiles bounds file list parsing and copying on the native owner.
const MaxDropFiles = 256

// DropInputKind is the native FIFO kind for a fully transferred external drop.
const DropInputKind = 13

// ValidDropFormat checks a declared nonempty set of supported formats.
func ValidDropFormat(mask DropFormat) bool { return mask != 0 && mask&^(DropText|DropFiles) == 0 }

// DecodeDrop validates bounded raw native payloads and keeps paths inert. X11
// sends RFC 2483 text/uri-list; Win32 sends absolute UTF-8 paths separated by NUL.
// Non-local, non-file and malformed URI lists are rejected as one transaction.
func DecodeDrop(id, rev, serial uint64, format DropFormat, uriList bool, raw string) (DropEvent, bool) {
	d := DropEvent{ID: id, Revision: rev, Serial: serial, Format: format}
	if id == 0 || rev == 0 || serial == 0 || len(raw) == 0 || len(raw) > MaxClipboardBytes || !utf8.ValidString(raw) {
		return DropEvent{}, false
	}
	if format == DropText {
		if strings.ContainsRune(raw, 0) {
			return DropEvent{}, false
		}
		d.Text = raw
		return d, true
	}
	if format != DropFiles {
		return DropEvent{}, false
	}
	if uriList {
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			u, e := url.Parse(line)
			if e != nil || u.Scheme != "file" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) || !strings.HasPrefix(u.Path, "/") || strings.ContainsRune(u.Path, 0) || !utf8.ValidString(u.Path) {
				return DropEvent{}, false
			}
			d.Files = append(d.Files, u.Path)
			if len(d.Files) > MaxDropFiles {
				return DropEvent{}, false
			}
		}
	} else {
		for _, path := range strings.Split(raw, "\x00") {
			if path == "" || !filepath.IsAbs(path) {
				return DropEvent{}, false
			}
			d.Files = append(d.Files, path)
			if len(d.Files) > MaxDropFiles {
				return DropEvent{}, false
			}
		}
	}
	if len(d.Files) == 0 {
		return DropEvent{}, false
	}
	return d, true
}

// ValidDropData verifies the already decoded event before actor delivery.
func ValidDropData(d DropEvent) bool {
	if d.ID == 0 || d.Revision == 0 || d.Serial == 0 {
		return false
	}
	if d.Format == DropText {
		return len(d.Files) == 0 && d.Text != "" && len(d.Text) <= MaxClipboardBytes && utf8.ValidString(d.Text) && !strings.ContainsRune(d.Text, 0)
	}
	if d.Format != DropFiles || d.Text != "" || len(d.Files) == 0 || len(d.Files) > MaxDropFiles {
		return false
	}
	size := 0
	for _, p := range d.Files {
		if !filepath.IsAbs(p) || !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
			return false
		}
		size += len(p) + 1
		if size > MaxClipboardBytes {
			return false
		}
	}
	return true
}
