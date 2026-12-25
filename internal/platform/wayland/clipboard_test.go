//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

type clipboardReport struct {
	Confirmed, Rejected, StaleIgnored, NoGesture, SerialConsumed, FocusCancelled, TimedOut, TooLarge, InvalidUTF8, NULRejected, PartialRead, ImmutableSend, BrokenReader bool
	Reads, Writes, Bytes                                                                                                                                                 int
}

func TestWaylandClipboardContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.fixtureDataEnable()
	h.fixtureDataFocus(true)
	var report clipboardReport
	noResult := func() {
		t.Helper()
		if e, ok := h.NextInput(false); ok {
			t.Fatalf("premature completion %+v", e)
		}
	}
	result := func(id uint64, ok bool, text string) {
		t.Helper()
		v, have := h.NextInput(false)
		if !have || v.Kind != scene.ClipboardResultKind || v.ClipboardID != id || v.ClipboardOK != ok || v.Text != text {
			t.Fatalf("result %+v %v wanted %d %v %q", v, have, id, ok, text)
		}
		noResult()
	}
	// No user gesture, and an expired gesture, cannot create a write.
	if h.fixtureDataRequest(1, true, "denied", 1000) {
		t.Fatal("write without gesture")
	}
	h.fixtureDataSerial(10, 0)
	if h.fixtureDataRequest(1, true, "expired", 5001) {
		t.Fatal("expired serial accepted")
	}
	report.NoGesture = true
	h.fixtureDataSerial(11, 6000)
	if !h.fixtureDataRequest(2, true, "ação 日本語", 6000) {
		t.Fatal("write not accepted")
	}
	noResult()
	h.fixtureDataConfirm(0)
	noResult()
	h.fixtureDataConfirm(1)
	result(2, true, "")
	report.Confirmed = true
	report.Writes++
	if h.fixtureDataRequest(3, true, "reused", 6001) {
		t.Fatal("serial reused")
	}
	report.SerialConsumed = true
	// New ownership cannot be acknowledged using a previous source marker.
	h.fixtureDataSerial(12, 6100)
	if !h.fixtureDataRequest(3, true, "second", 6100) {
		t.Fatal("second write")
	}
	h.fixtureDataConfirm(2)
	noResult()
	report.StaleIgnored = true
	h.fixtureDataConfirm(1)
	result(3, true, "")
	report.Writes++
	// Send snapshots are immutable even if another write is confirmed.
	fd := h.fixtureDataSend(6101)
	if fd < 0 {
		t.Fatal("fixture send")
	}
	defer syscall.Close(fd)
	h.fixtureDataSerial(13, 6200)
	if !h.fixtureDataRequest(4, true, "third", 6200) {
		t.Fatal("third write")
	}
	h.fixtureDataConfirm(1)
	result(4, true, "")
	report.Writes++
	h.fixtureTick(6201)
	buf := make([]byte, 32)
	n, err := syscall.Read(fd, buf)
	if err != nil || string(buf[:n]) != "second" {
		t.Fatalf("send snapshot %q %v", buf[:n], err)
	}
	report.ImmutableSend = true
	// Broken reader does not generate SIGPIPE at process level.
	broken := h.fixtureDataSend(6202)
	if broken < 0 {
		t.Fatal("broken fixture send")
	}
	syscall.Close(broken)
	h.fixtureTick(6203)
	report.BrokenReader = true
	h.fixtureDataSerial(14, 6300)
	if !h.fixtureDataRequest(5, true, "pending cut", 6300) {
		t.Fatal("pending write")
	}
	h.fixtureDataFocus(false)
	result(5, false, "")
	h.fixtureDataConfirm(1)
	noResult()
	report.FocusCancelled = true
	h.fixtureDataFocus(true)
	h.fixtureDataSerial(15, 6400)
	if !h.fixtureDataRequest(6, true, "timeout", 6400) {
		t.Fatal("timeout write")
	}
	h.fixtureTick(8399)
	noResult()
	h.fixtureTick(8400)
	result(6, false, "")
	h.fixtureDataConfirm(1)
	noResult()
	report.TimedOut = true
	// Read asynchronously in pieces, with EOF as the only success boundary.
	readfd := h.fixtureDataRead(7, 8500)
	if readfd < 0 {
		t.Fatal("read fixture")
	}
	if _, err = syscall.Write(readfd, []byte("ação ")); err != nil {
		t.Fatal(err)
	}
	h.fixtureTick(8501)
	noResult()
	if _, err = syscall.Write(readfd, []byte("日本語")); err != nil {
		t.Fatal(err)
	}
	h.fixtureTick(8502)
	noResult()
	syscall.Close(readfd)
	h.fixtureTick(8503)
	result(7, true, "ação 日本語")
	report.PartialRead = true
	report.Reads++
	report.Bytes += len("ação 日本語")
	// Invalid UTF-8 or embedded NUL must complete as failure, not silently
	// truncate or lose the receipt.
	for _, tc := range []struct {
		id   uint64
		data []byte
	}{{8, []byte{0xff, 0xfe}}, {9, []byte{'a', 0, 'b'}}} {
		f := h.fixtureDataRead(tc.id, 8600)
		if f < 0 {
			t.Fatal("invalid read fixture")
		}
		if _, err = syscall.Write(f, tc.data); err != nil {
			t.Fatal(err)
		}
		syscall.Close(f)
		h.fixtureTick(8601)
		result(tc.id, false, "")
	}
	report.InvalidUTF8 = true
	report.NULRejected = true
	// Drive >1 MiB without blocking the source or render owner.
	large := h.fixtureDataRead(10, 8700)
	if large < 0 {
		t.Fatal("large fixture")
	}
	if err = syscall.SetNonblock(large, true); err != nil {
		t.Fatal(err)
	}
	chunk := []byte(strings.Repeat("x", 8192))
	total := 0
	for total <= scene.MaxClipboardBytes {
		n, err := syscall.Write(large, chunk)
		if err != nil && err != syscall.EAGAIN && err != syscall.EWOULDBLOCK {
			t.Fatal(err)
		}
		if n > 0 {
			total += n
		}
		h.fixtureTick(8701)
	}
	syscall.Close(large)
	result(10, false, "")
	report.TooLarge = true
	// A pending source must reject exactly once on replacement.
	h.fixtureDataSerial(16, 8800)
	if !h.fixtureDataRequest(11, true, "first", 8800) {
		t.Fatal("pending first")
	}
	h.fixtureDataSerial(17, 8801)
	if !h.fixtureDataRequest(12, true, "second", 8801) {
		t.Fatal("pending second")
	}
	result(11, false, "")
	h.fixtureDataConfirm(2)
	noResult()
	h.fixtureDataConfirm(1)
	result(12, true, "")
	report.Rejected = true
	report.Writes++
	if dir := os.Getenv("VOA_WAYLAND_CLIPBOARD_REPORT"); dir != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "clipboard.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", report)
}
