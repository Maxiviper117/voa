//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

type dropReport struct {
	Files, TextBytes, Finished                                                                                                                                                                   int
	Topmost, NoBeforeDrop, PartialRead, LeaveAfterDrop, StaleReceipt, DuplicateReceipt, RetiredZone, RemoteURI, NoMove, Oversize, Timeout, Suspended, QueuedExpiry, NoFallthrough, StaleRevision bool
}

func TestWaylandDropContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.fixtureDataEnable()
	if !h.configure(1, 320, 240, false) {
		t.Fatal("configure")
	}
	var report dropReport
	zones := []scene.DropZone{
		{ID: 1, Revision: 10, Formats: scene.DropText, Bounds: scene.Rect{X: 0, Y: 0, W: 100, H: 100}},
		{ID: 2, Revision: 11, Formats: scene.DropFiles, Bounds: scene.Rect{X: 10, Y: 10, W: 40, H: 40}},
	}
	require := func(ok bool) {
		t.Helper()
		if !ok {
			t.Fatal("drop operation failed")
		}
	}
	noDrop := func() {
		t.Helper()
		if e, ok := h.NextInput(false); ok && e.Kind != 3 {
			t.Fatalf("unexpected drop event %+v", e)
		}
	}
	begin := func(at int64) int {
		t.Helper()
		fd := h.fixtureDropBegin(at)
		if fd < 0 {
			t.Fatal("no drop receive pipe")
		}
		return fd
	}
	put := func(fd int, text string) {
		t.Helper()
		if n, err := syscall.Write(fd, []byte(text)); err != nil || n != len(text) {
			t.Fatal(n, err)
		}
	}
	event := func() scene.DropEvent {
		t.Helper()
		e, ok := h.NextInput(false)
		if !ok || e.Kind != scene.DropInputKind || e.Drop == nil {
			t.Fatalf("missing drop %+v", e)
		}
		return *e.Drop
	}
	require(h.DropZones(zones))
	if h.fixtureDropEnter(scene.DropText, true, 15, 15) != 0 {
		t.Fatal("unsupported topmost zone fell through")
	}
	report.NoFallthrough = true
	if h.fixtureDropEnter(scene.DropText|scene.DropFiles, true, 15, 15) != scene.DropFiles {
		t.Fatal("topmost files not preferred")
	}
	h.fixtureTick(100)
	noDrop()
	report.NoBeforeDrop = true
	fd := begin(101)
	put(fd, "file:///tmp/a%20b.txt\r\n")
	h.fixtureTick(102)
	noDrop()
	put(fd, "file:///tmp/c.txt\r\n")
	h.fixtureDropLeave() // protocol leave may follow drop before pipe EOF.
	h.fixtureTick(103)
	noDrop()
	syscall.Close(fd)
	h.fixtureTick(104)
	d := event()
	if d.ID != 2 || d.Revision != 11 || d.Format != scene.DropFiles || !slices.Equal(d.Files, []string{"/tmp/a b.txt", "/tmp/c.txt"}) {
		t.Fatal(d)
	}
	report.Topmost = true
	report.Files = len(d.Files)
	report.PartialRead = true
	report.LeaveAfterDrop = true
	if h.fixtureDropFinished() != 0 || h.DropAck(d.Serial+1, true) {
		t.Fatal("stale receipt accepted")
	}
	report.StaleReceipt = true
	require(h.DropAck(d.Serial, true))
	if h.fixtureDropFinished() != 1 || h.DropAck(d.Serial, true) {
		t.Fatal("duplicate receipt accepted")
	}
	report.DuplicateReceipt = true
	// Target generation changes during transfer; no payload is delivered.
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != scene.DropText {
		t.Fatal("text target")
	}
	fd = begin(200)
	put(fd, "text")
	require(h.DropZones([]scene.DropZone{{ID: 3, Revision: 12, Formats: scene.DropText, Bounds: scene.Rect{X: 0, Y: 0, W: 100, H: 100}}}))
	syscall.Close(fd)
	h.fixtureTick(201)
	noDrop()
	report.RetiredZone = true
	require(h.DropZones(zones))
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != scene.DropText {
		t.Fatal("text target")
	}
	fd = begin(210)
	put(fd, "stale")
	zones[0].Revision = 9
	require(h.DropZones(zones))
	syscall.Close(fd)
	h.fixtureTick(211)
	noDrop()
	report.StaleRevision = true
	zones[0].Revision = 10
	require(h.DropZones(zones))
	// Reject MOVE-only offers; the source can never delete the dragged files.
	if h.fixtureDropEnter(scene.DropFiles, false, 15, 15) != 0 || h.fixtureDropBegin(250) >= 0 {
		t.Fatal("MOVE accepted")
	}
	report.NoMove = true
	// Remote URI payloads never reach the actor or receive a successful finish.
	if h.fixtureDropEnter(scene.DropFiles, true, 15, 15) != scene.DropFiles {
		t.Fatal("files target")
	}
	fd = begin(300)
	put(fd, "file://example.com/tmp/a\r\n")
	syscall.Close(fd)
	h.fixtureTick(301)
	noDrop()
	if h.fixtureDropFinished() != 1 {
		t.Fatal("remote file finished")
	}
	report.RemoteURI = true
	// A newer presentation of the same target is allowed, but the event keeps
	// the precise target/revision captured at drop time.
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != scene.DropText {
		t.Fatal("text target")
	}
	fd = begin(400)
	put(fd, "ação")
	zones[0].Revision = 13
	require(h.DropZones(zones))
	syscall.Close(fd)
	h.fixtureTick(401)
	d = event()
	if d.ID != 1 || d.Revision != 10 || d.Text != "ação" {
		t.Fatal(d)
	}
	report.TextBytes = len(d.Text)
	h.fixtureTick(2401)
	if h.DropAck(d.Serial, true) || h.fixtureDropFinished() != 1 {
		t.Fatal("expired actor receipt finished")
	}
	report.Timeout = true
	// Oversized data is rejected incrementally while the owner remains responsive.
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != scene.DropText {
		t.Fatal("text target")
	}
	fd = begin(2500)
	if err = syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	chunk := []byte(strings.Repeat("x", 8192))
	total := 0
	for total <= scene.MaxClipboardBytes {
		n, err := syscall.Write(fd, chunk)
		if err != nil && err != syscall.EAGAIN && err != syscall.EWOULDBLOCK {
			t.Fatal(err)
		}
		if n > 0 {
			total += n
		}
		h.fixtureTick(2501)
	}
	syscall.Close(fd)
	noDrop()
	report.Oversize = true
	// Even an already enqueued drop is suppressed if it expires before
	// the actor can consume it; a late success cannot finish the source.
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != scene.DropText {
		t.Fatal("text target")
	}
	fd = begin(2550)
	put(fd, "expire queued")
	syscall.Close(fd)
	h.fixtureTick(2551)
	h.fixtureTick(4551)
	noDrop()
	if h.fixtureDropFinished() != 1 {
		t.Fatal("expired queued drop finished")
	}
	report.QueuedExpiry = true
	// Hidden/suspended surface must not advertise a live target.
	require(h.configure(2, 0, 0, true))
	if h.fixtureDropEnter(scene.DropText, true, 2, 2) != 0 || h.fixtureDropBegin(4600) >= 0 {
		t.Fatal("suspended target accepted")
	}
	report.Suspended = true
	report.Finished = int(h.fixtureDropFinished())
	if dir := os.Getenv("VOA_WAYLAND_DROP_REPORT"); dir != "" {
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "drop.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", report)
}
