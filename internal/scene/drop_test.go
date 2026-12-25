package scene

import (
	"runtime"
	"strings"
	"testing"
)

func TestDecodeDrop(t *testing.T) {
	d, ok := DecodeDrop(1, 2, 3, DropText, false, "ação😀\r\n世界")
	if !ok || d.Text != "ação😀\r\n世界" || !ValidDropData(d) {
		t.Fatal(d, ok)
	}
	for _, bad := range []string{"file://remote/tmp/a", "https://example.org/a", "file:///tmp/%00", "file:///tmp/a#x", "file:///tmp/%FF", "file:relative", "file:///tmp/a\nhttps://example.org/", "file:///tmp/a\n" + strings.Repeat("file:///tmp/b\n", 256)} {
		if _, ok := DecodeDrop(1, 2, 3, DropFiles, true, bad); ok {
			t.Fatal("malformed or remote list accepted")
		}
	}
	d, ok = DecodeDrop(1, 2, 3, DropFiles, true, "# comment\r\nfile:///tmp/a%20b\r\nfile://localhost/tmp/%E2%9C%93\n")
	if !ok || len(d.Files) != 2 || d.Files[0] != "/tmp/a b" || d.Files[1] != "/tmp/✓" {
		t.Fatal(d, ok)
	}
	paths := "/tmp/a\x00/tmp/b"
	if runtime.GOOS == "windows" {
		paths = "C:\\tmp\\a\x00C:\\tmp\\b"
	}
	if d, ok = DecodeDrop(1, 2, 3, DropFiles, false, paths); !ok || !ValidDropData(d) || len(d.Files) != 2 {
		t.Fatal(d, ok)
	}
	for _, bad := range []string{"\x00", "\xff", strings.Repeat("x", MaxClipboardBytes+1)} {
		if _, ok := DecodeDrop(1, 2, 3, DropText, false, bad); ok {
			t.Fatal("invalid text accepted")
		}
	}
}
