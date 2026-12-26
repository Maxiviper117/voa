"""Read the fresh measurements emitted by native Go acceptance probes."""
import json
import os
from pathlib import Path


class Borders:
    def set_backend(self, backend: str):
        if backend not in ("cpu", "gpu"):
            raise ValueError(backend)
        path = Path(os.environ["VOA_BORDER_DIR"]) / (backend + ".json")
        self.report = json.loads(path.read_text())

    def set_scale(self, scale: str):
        self.scale = scale

    def worst_corner(self):
        return self.report["WorstCorner"][self.scale]

    def center_error(self):
        return self.report["CenterError"]

    def ring_error(self):
        return self.report["RingError"]


class CPUPresentation:
    def set_expected_backend(self, expected_backend: str):
        path = Path(os.environ["VOA_CPU_PRESENT_REPORT"]) / "surface.json"
        self.report = json.loads(path.read_text())
        actual = self.report["Backend"]
        allowed = {"x11-shm", "win32-dib"} if expected_backend == "desktop" else {expected_backend}
        if actual not in allowed:
            raise ValueError(f"Expected {allowed}, got {actual}")
        if self.report["EditBytes"] <= 0:
            raise ValueError("No edited pixels presented")

    def full_bytes(self):
        return self.report["FullBytes"]

    def edit_bytes(self):
        return self.report["EditBytes"]

    def expose_bytes(self):
        return self.report["ExposeBytes"]

    def resize_bytes(self):
        return self.report["ResizeBytes"]

    def pixel_exact(self):
        return int(self.report["Exact"])

    def idle_skipped(self):
        return int(self.report["Idle"])

    def no_sdl_resources(self):
        return int(self.report["NoSDLResources"])


class WindowHost:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_HOST_REPORT"]) / "host.json").read_text())

    def frames(self):
        return self.report["Frames"]

    def ordered_events(self):
        return self.report["OrderedEvents"]

    def wake_events(self):
        return self.report["WakeEvents"]

    def depth(self):
        return self.report["LiveDepth"]

    def same_thread(self):
        return int(self.report["SameThread"])

    def pixel_exact(self):
        return int(self.report["PixelExact"])

    def warm_glyphs(self):
        return int(self.report["WarmGlyphs"])

    def no_sdl(self):
        return int(self.report["NoSDL"])

    def suspended(self):
        return int(self.report["Suspended"])

    def close_first(self):
        return int(self.report["CloseFirst"])

    def safe_stop(self):
        return int(self.report["SafeStop"])


class NativeKeyboard:
    def set_fixture(self, fixture: str):
        if fixture != "xkb":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_KEYBOARD_REPORT"]) / "keyboard.json").read_text())

    def portuguese(self):
        return self.report["Portuguese"]

    def acute(self):
        return self.report["Acute"]

    def caps(self):
        return self.report["Caps"]

    def focus_reset(self):
        return self.report["FocusReset"]

    def layout_reset(self):
        return self.report["LayoutReset"]

    def alt_gr(self):
        return self.report["AltGr"]

    def shortcut_text(self):
        return self.report["ShortcutText"]

    def shift_tab(self):
        return self.report["ShiftTab"]

    def keypad(self):
        return self.report["Keypad"]

    def repeat(self):
        return self.report["Repeat"]

    def group(self):
        return self.report["Group"]


class NativePointer:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_POINTER_REPORT"]) / "pointer.json").read_text())

    def normal_release(self):
        return self.report["NormalRelease"]

    def cancel(self):
        return self.report["Cancel"]

    def stale_release(self):
        return self.report["StaleRelease"]

    def identity(self):
        return self.report["Identity"]

    def no_promotion(self):
        return self.report["NoPromotion"]

    def focus_cancel(self):
        return self.report["FocusCancel"]

    def cursors(self):
        return self.report["Cursors"]

    def fresh_contact(self):
        return self.report["FreshContact"]


class NativeClipboard:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_CLIPBOARD_REPORT"]) / "clipboard.json").read_text())

    def no_read(self):
        return self.report["NoRead"]

    def unicode_bytes(self):
        return self.report["UnicodeBytes"]

    def fifo(self):
        return self.report["FIFO"]

    def snapshot(self):
        return self.report["Snapshot"]

    def empty(self):
        return self.report["Empty"]

    def oversize(self):
        return self.report["Oversize"]

    def nul(self):
        return self.report["Nul"]

    def max_bytes(self):
        return self.report["MaxBytes"]


class NativeDrop:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_DROP_REPORT"]) / "drop.json").read_text())

    def outside(self): return self.report["Outside"]
    def occluded(self): return self.report["Occluded"]
    def top(self): return self.report["Top"]
    def serial(self): return self.report["Serial"]
    def files(self): return self.report["Files"]
    def oversize(self): return self.report["Oversize"]
    def retired(self): return self.report["Retired"]
    def text_bytes(self): return self.report["TextBytes"]


class NativeIME:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_IME_REPORT"]) / "ime.json").read_text())

    def unfocused(self): return self.report["Unfocused"]
    def retired(self): return self.report["Retired"]
    def canceled(self): return self.report["Canceled"]
    def oversize(self): return self.report["Oversize"]
    def duplicate(self): return self.report["Duplicate"]
    def results(self): return self.report["Results"]
    def bytes(self): return self.report["Bytes"]
    def blurred(self): return self.report["Blurred"]


class NativeVulkanWSI:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_VULKAN_REPORT"]) / "vulkan.json").read_text())

    def submitted(self): return self.report["Submitted"]
    def presented(self): return self.report["Presented"]
    def generations(self): return self.report["Generations"]
    def extent(self): return f'{self.report["Width"]}x{self.report["Height"]}'
    def validation(self): return self.report["ValidationErrors"]
    def red(self): return self.report["Red"][0]
    def blue(self): return self.report["Blue"][2]
    def clip(self): return min(self.report["Clip"][:3])
    def blend(self): return int(all(187 <= x <= 189 for x in self.report["Blend"][:3]))
    def green(self): return self.report["Green"][1]


class NativeVulkanRetained:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_VULKAN_RETAINED_REPORT"]) / "retained.json").read_text())

    def atlas_delta(self): return self.report["atlas_delta"]
    def warm_staging(self): return self.report["warm_staging"]
    def warm_geometry(self): return self.report["warm_geometry"]
    def warm_frames(self): return self.report["warm_frames"]
    def validation(self): return self.report["validation"]
    def exact_frames(self): return self.report["exact_frames"]


class CPUDeferred:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_CPU_DEFERRED_REPORT"]) / "cpu-deferred.json").read_text())

    def initial_bytes(self):
        return self.report["InitialBytes"]

    def deferred_bytes(self):
        return self.report["DeferredBytes"]

    def catchup_bytes(self):
        return self.report["CatchupBytes"]

    def resize_bytes(self):
        return self.report["ResizeBytes"]

    def motion_bytes(self):
        return self.report["MotionBytes"]

    def deferred_frames(self):
        return self.report["DeferredFrames"]

    def captures_suppressed(self):
        return self.report["CapturesSuppressed"]

    def exact(self):
        return int(self.report["Exact"])

    def idle(self):
        return int(self.report["Idle"])

    def prior_unchanged(self):
        return int(self.report["PriorUnchanged"])


class WaylandBuffers:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_REPORT"]) / "wayland.json").read_text())

    def initial(self): return self.report["Initial"]
    def first_slot(self): return self.report["FirstSlot"]
    def second_slot(self): return self.report["SecondSlot"]
    def third_slot(self): return self.report["ThirdSlot"]
    def deferred(self): return self.report["Deferred"]
    def catchup(self): return self.report["Catchup"]
    def resize(self): return self.report["Resize"]
    def fractional(self): return self.report["Fractional"]
    def commits(self): return self.report["Commits"]
    def releases(self): return self.report["Releases"]
    def max_busy(self): return self.report["MaxBusy"]
    def preconfigure_rejected(self): return int(self.report["PreconfigureRejected"])
    def exact(self): return int(self.report["Exact"])
    def wake(self): return int(self.report["Wake"])
    def suspension(self): return int(self.report["Suspension"])
    def no_busy_overwrite(self): return int(self.report["NoBusyOverwrite"])


class WaylandSeat:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_SEAT_REPORT"]) / "seat.json").read_text())

    def pointer_events(self): return self.report["PointerEvents"]
    def coalesced_motions(self): return self.report["CoalescedMotions"]
    def cancelled(self): return self.report["Cancelled"]
    def key_events(self): return self.report["KeyEvents"]
    def text_events(self): return self.report["TextEvents"]
    def repeats(self): return self.report["Repeats"]
    def long_text_bytes(self): return self.report["LongTextBytes"]
    def wheel(self): return self.report["Wheel"]
    def fractional_wheel(self): return self.report["FractionalWheel"]
    def compose(self): return int(self.report["Compose"])
    def shortcut(self): return int(self.report["Shortcut"])
    def alt_gr(self): return int(self.report["AltGr"])
    def focus_stops_repeat(self): return int(self.report["FocusStopsRepeat"])
    def fifo(self): return int(self.report["FIFO"])
    def cursor(self): return int(self.report["Cursor"])

    def touch_cancel_no_frame(self): return int(self.report["TouchCancelNoFrame"])
    def touch_id_reused(self): return int(self.report["TouchIDReused"])


class WaylandClipboard:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_CLIPBOARD_REPORT"]) / "clipboard.json").read_text())

    def confirmed(self): return int(self.report["Confirmed"])
    def rejected(self): return int(self.report["Rejected"])
    def stale_ignored(self): return int(self.report["StaleIgnored"])
    def no_gesture(self): return int(self.report["NoGesture"])
    def serial_consumed(self): return int(self.report["SerialConsumed"])
    def focus_cancelled(self): return int(self.report["FocusCancelled"])
    def timed_out(self): return int(self.report["TimedOut"])
    def too_large(self): return int(self.report["TooLarge"])
    def invalid_utf8(self): return int(self.report["InvalidUTF8"])
    def nul_rejected(self): return int(self.report["NULRejected"])
    def partial_read(self): return int(self.report["PartialRead"])
    def immutable_send(self): return int(self.report["ImmutableSend"])
    def broken_reader(self): return int(self.report["BrokenReader"])
    def reads(self): return self.report["Reads"]
    def writes(self): return self.report["Writes"]
    def bytes(self): return self.report["Bytes"]


class WaylandDrop:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_DROP_REPORT"]) / "drop.json").read_text())

    def files(self): return self.report["Files"]
    def text_bytes(self): return self.report["TextBytes"]
    def finished(self): return self.report["Finished"]
    def topmost(self): return int(self.report["Topmost"])
    def no_before_drop(self): return int(self.report["NoBeforeDrop"])
    def partial_read(self): return int(self.report["PartialRead"])
    def leave_after_drop(self): return int(self.report["LeaveAfterDrop"])
    def stale_receipt(self): return int(self.report["StaleReceipt"])
    def duplicate_receipt(self): return int(self.report["DuplicateReceipt"])
    def retired_zone(self): return int(self.report["RetiredZone"])
    def remote_uri(self): return int(self.report["RemoteURI"])
    def no_move(self): return int(self.report["NoMove"])
    def oversize(self): return int(self.report["Oversize"])
    def timeout(self): return int(self.report["Timeout"])
    def suspended(self): return int(self.report["Suspended"])
    def queued_expiry(self): return int(self.report["QueuedExpiry"])
    def no_fallthrough(self): return int(self.report["NoFallthrough"])
    def stale_revision(self): return int(self.report["StaleRevision"])


class WaylandGPUGeometry:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_GPU_REPORT"]) / "gpu.json").read_text())

    def preconfigure(self): return int(self.report["Preconfigure"])
    def configured(self): return int(self.report["Configured"])
    def resize_deferred(self): return int(self.report["ResizeDeferred"])
    def fractional(self): return int(self.report["Fractional"])
    def suspended(self): return int(self.report["Suspended"])
    def restored(self): return int(self.report["Restored"])
    def no_fake_handles(self): return int(self.report["NoFakeHandles"])
    def width(self): return self.report["Width"]
    def height(self): return self.report["Height"]
    def scale120(self): return self.report["Scale120"]
    def geometry_stages(self): return self.report["GeometryStages"]


class IMEComposition:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_IME_COMPOSITION_REPORT"]) / "composition.json").read_text())

    def visible(self): return int(self.report["Visible"])
    def semantic_unchanged(self): return int(self.report["SemanticUnchanged"])
    def candidate_moved(self): return int(self.report["CandidateMoved"])
    def underline(self): return int(self.report["Underline"])
    def private_by_default(self): return int(self.report["PrivateByDefault"])
    def explicit_surrounding(self): return int(self.report["ExplicitSurrounding"])
    def hidden_cursor(self): return int(self.report["HiddenCursor"])
    def clear_restores(self): return int(self.report["ClearRestores"])
    def scene_valid(self): return int(self.report["SceneValid"])
    def changed_pixels(self): return self.report["ChangedPixels"]


class WaylandIME:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_IME_REPORT"]) / "ime.json").read_text())

    def before_enter(self): return int(self.report["BeforeEnter"])
    def atomic(self): return int(self.report["Atomic"])
    def private_default(self): return int(self.report["PrivateDefault"])
    def actor_barrier(self): return int(self.report["ActorBarrier"])
    def same_serial(self): return int(self.report["SameSerial"])
    def same_generation_mismatch(self): return int(self.report["SameGenerationMismatch"])
    def deferred_state(self): return int(self.report["DeferredState"])
    def matching_done(self): return int(self.report["MatchingDone"])
    def retired_generation(self): return int(self.report["RetiredGeneration"])
    def offered_context(self): return int(self.report["OfferedContext"])
    def invalid_delete(self): return int(self.report["InvalidDelete"])
    def leave_clears(self): return int(self.report["LeaveClears"])
    def reenter(self): return int(self.report["Reenter"])
    def long_payload(self): return int(self.report["LongPayload"])
    def bounded_history(self): return int(self.report["BoundedHistory"])
    def unconsumed_keys(self): return int(self.report["XKBUnconsumed"])
    def repeated_state(self): return int(self.report["RepeatedState"])
    def queued_barrier(self): return int(self.report["QueuedBarrier"])
    def invalid_context(self): return int(self.report["InvalidContext"])
    def oversize(self): return int(self.report["Oversize"])
    def enables(self): return int(self.report["Enables"])
    def disables(self): return int(self.report["Disables"])
    def commits(self): return int(self.report["Commits"])
    def batches(self): return int(self.report["Batches"])
    def rejected(self): return int(self.report["Rejected"])


class WaylandDecoration:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_WAYLAND_DECOR_REPORT"]) / "decor.json").read_text())

    def client_geometry(self): return int(self.report["ClientGeometry"])
    def fractional(self): return int(self.report["Fractional"])
    def pixels(self): return int(self.report["Pixels"])
    def main_independent(self): return int(self.report["MainIndependent"])
    def reserved_before_commit(self): return int(self.report["ReservedBeforeCommit"])
    def backpressure(self): return int(self.report["Backpressure"])
    def latest_catchup(self): return int(self.report["LatestCatchup"])
    def maximize(self): return int(self.report["Maximize"])
    def fullscreen(self): return int(self.report["Fullscreen"])
    def server_side(self): return int(self.report["ServerSide"])
    def move(self): return int(self.report["Move"])
    def resize(self): return int(self.report["Resize"])
    def menu(self): return int(self.report["Menu"])
    def release_qualified(self): return int(self.report["ReleaseQualified"])
    def cancelled_touch(self): return int(self.report["CancelledTouch"])
    def no_gesture(self): return int(self.report["NoGesture"])
    def no_fallthrough(self): return int(self.report["NoFallthrough"])
    def close(self): return int(self.report["Close"])
    def double_click(self): return int(self.report["DoubleClick"])
    def tiny_geometry(self): return int(self.report["TinyGeometry"])
    def reservations(self): return int(self.report["Reservations"])
    def stages(self): return int(self.report["Stages"])
    def commits(self): return int(self.report["Commits"])
    def releases(self): return int(self.report["Releases"])
    def actions(self): return int(self.report["Actions"])


class NativeHostPreference:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_HOST_PREFERENCE_REPORT"]) / "preference.json").read_text())

    def session(self): return int(self.report["Session"])
    def display(self): return int(self.report["Display"])
    def inherited_socket(self): return int(self.report["InheritedSocket"])
    def explicit_x11(self): return int(self.report["ExplicitX11"])
    def no_wayland_build(self): return int(self.report["NoWaylandBuild"])
    def legacy_sdl(self): return int(self.report["LegacySDL"])
    def empty_hints(self): return int(self.report["EmptyHints"])
    def native_x11_fallback(self): return int(self.report["NativeX11Fallback"])
    def legacy_auto_fallback(self): return int(self.report["LegacyAutoFallback"])
    def no_gpu_to_cpu(self): return int(self.report["NoGPUToCPU"])
    def strict_native(self): return int(self.report["StrictNative"])
    def priority_native(self): return int(self.report["PriorityNative"])


class PortableIME:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_PORTABLE_IME_REPORT"]) / "portable-ime.json").read_text())

    def preedit(self): return int(self.report["Preedit"])
    def hidden(self): return int(self.report["Hidden"])
    def surrogate_rejected(self): return int(self.report["SurrogateRejected"])
    def selection(self): return int(self.report["Selection"])
    def unit_deletion(self): return int(self.report["UnitDeletion"])
    def scalar_deletion(self): return int(self.report["ScalarDeletion"])
    def replacement(self): return int(self.report["Replacement"])
    def disjoint_rejected(self): return int(self.report["DisjointRejected"])
    def range_overflow(self): return int(self.report["RangeOverflow"])
    def cursor_mode(self): return int(self.report["CursorMode"])
    def empty_commit(self): return int(self.report["EmptyCommit"])
    def wire_round_trip(self): return int(self.report["WireRoundTrip"])
    def corrupt_wire(self): return int(self.report["CorruptWire"])


class IMERanges:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_IME_RANGE_REPORT"]) / "ime-ranges.json").read_text())

    def mark_selection_independent(self): return int(self.report["MarkSelectionIndependent"])
    def mark_projection(self): return int(self.report["MarkProjection"])
    def exact_commit(self): return int(self.report["ExactCommit"])
    def revision_receipt(self): return int(self.report["RevisionReceipt"])
    def stale_revision(self): return int(self.report["StaleRevision"])
    def half_surrogate(self): return int(self.report["HalfSurrogate"])
    def explicit_empty(self): return int(self.report["ExplicitEmpty"])
    def directed_selection(self): return int(self.report["DirectedSelection"])
    def atomic_successor(self): return int(self.report["AtomicSuccessor"])
    def focus_handoff(self): return int(self.report["FocusHandoff"])
    def private_range(self): return int(self.report["PrivateRange"])
    def policy_veto(self): return int(self.report["PolicyVeto"])
    def empty_mark(self): return int(self.report["EmptyMark"])
    def snapshot_bounds(self): return int(self.report["SnapshotBounds"])
    def anchored_projection(self): return int(self.report["AnchoredProjection"])


class IMEOwner:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_IME_SHADOW_REPORT"]) / "ime-shadow.json").read_text())

    def nested_batch(self): return int(self.report["NestedBatch"])
    def synchronous_query(self): return int(self.report["SynchronousQuery"])
    def no_premature_commit(self): return int(self.report["NoPrematureCommit"])
    def preserved_mark(self): return int(self.report["PreservedMark"])
    def queued_behind_receipt(self): return int(self.report["QueuedBehindReceipt"])
    def stale_receipt(self): return int(self.report["StaleReceipt"])
    def exact_receipt(self): return int(self.report["ExactReceipt"])
    def rejected_receipt(self): return int(self.report["RejectedReceipt"])
    def half_surrogate(self): return int(self.report["HalfSurrogate"])
    def scalar_delete(self): return int(self.report["ScalarDelete"])
    def private_query(self): return int(self.report["PrivateQuery"])
    def cropped_range(self): return int(self.report["CroppedRange"])
    def empty_composition(self): return int(self.report["EmptyComposition"])
    def disjoint_cocoa(self): return int(self.report["DisjointCocoa"])
    def partial_remark(self): return int(self.report["PartialRemark"])
    def surrounding_delete(self): return int(self.report["SurroundingDelete"])
    def generation_retired(self): return int(self.report["GenerationRetired"])
    def query_boundaries(self): return int(self.report["QueryBoundaries"])
    def blind_receipt(self): return int(self.report["BlindReceipt"])
    def barrier_before_dispatch(self): return int(self.report["BarrierBeforeDispatch"])
    def barrier_without_receipt(self): return int(self.report["BarrierWithoutReceipt"])


class AndroidSurface:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_SURFACE_REPORT"]) / "android-surface.json").read_text())

    def first_full(self): return int(self.report["FirstFull"])
    def idle_skip(self): return int(self.report["IdleSkip"])
    def partial_damage(self): return int(self.report["PartialDamage"])
    def expanded_damage(self): return int(self.report["ExpandedDamage"])
    def invalid_damage(self): return int(self.report["InvalidDamage"])
    def deferred_recovery(self): return int(self.report["DeferredRecovery"])
    def same_size_epoch(self): return int(self.report["SameSizeEpoch"])
    def stale_attach_consumed(self): return int(self.report["StaleAttachConsumed"])
    def stale_frame_rejected(self): return int(self.report["StaleFrameRejected"])
    def resize_while_blocked(self): return int(self.report["ResizeWhileBlocked"])
    def lease_survives(self): return int(self.report["LeaseSurvives"])
    def stale_post_not_published(self): return int(self.report["StalePostNotPublished"])
    def old_destroy_safe(self): return int(self.report["OldDestroySafe"])
    def destroy_drains(self): return int(self.report["DestroyDrains"])
    def previous_resize_drains(self): return int(self.report["PreviousResizeDrains"])
    def closed_rejects(self): return int(self.report["ClosedRejects"])
    def density_validated(self): return int(self.report["DensityValidated"])
    def exact_pixels(self): return int(self.report["ExactPixels"])


class AndroidFont:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_FONT_REPORT"]) / "android-font.json").read_text())

    def utf16(self): return int(self.report["UTF16"])

    def boundaries(self): return int(self.report["Boundaries"])

    def bidi(self): return int(self.report["Bidi"])

    def faces(self): return int(self.report["Faces"])

    def surrogate_rejected(self): return int(self.report["SurrogateRejected"])

    def nan_rejected(self): return int(self.report["NaNRejected"])

    def truncated_rejected(self): return int(self.report["TruncatedRejected"])

    def oversize_rejected(self): return int(self.report["OversizeRejected"])

    def packing(self): return int(self.report["Packing"])

    def stride_rejected(self): return int(self.report["StrideRejected"])

    def same_desktop_mask(self): return int(self.report["SameDesktopMask"])

    def cache_hit(self): return int(self.report["CacheHit"])

    def face_isolation(self): return int(self.report["FaceIsolation"])

    def phase_isolation(self): return int(self.report["PhaseIsolation"])

    def size_isolation(self): return int(self.report["SizeIsolation"])

    def failure_rejected(self): return int(self.report["FailureRejected"])

    def retry(self): return int(self.report["Retry"])

    def clipped_pixels(self): return int(self.report["ClippedPixels"])

    def idle(self): return int(self.report["Idle"])

    def eviction_bound(self): return int(self.report["EvictionBound"])

    def retained_pixels(self): return int(self.report["RetainedPixels"])

class GeometryABI:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_GEOMETRY_ABI_REPORT"]) / "geometry-abi.json").read_text())

    def exact(self): return self.report["Exact"]
    def no_copy(self): return self.report["NoCopy"]
    def vertex_bytes(self): return self.report["VertexBytes"]
    def index_bytes(self): return self.report["IndexBytes"]

class PortableCPUScene:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_CPU_SCENE_REPORT"]) / "cpu-scene.json").read_text())

    def exact_frames(self): return self.report["ExactFrames"]
    def changed_frames(self): return self.report["ChangedFrames"]
    def idle_frames(self): return self.report["IdleFrames"]
    def dpi(self): return self.report["DPI"]
    def semantic(self): return self.report["Semantic"]

class HostedProgram:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_HOSTED_PROGRAM_REPORT"]) / "hosted-program.json").read_text())
    def posts(self): return self.report["Posts"]
    def deferred(self): return self.report["Deferred"]
    def controls(self): return self.report["Controls"]
    def last_revision(self): return self.report["LastRevision"]
    def input_after_present(self): return self.report["InputAfterPresent"]
    def pixels(self): return self.report["Pixels"]
    def closed(self): return self.report["Closed"]


class AndroidAppHost:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_APP_HOST_REPORT"]) / "android-app-host.json").read_text())

    def suspended(self): return int(self.report["Suspended"])

    def attach(self): return int(self.report["Attach"])

    def before_present(self): return int(self.report["BeforePresent"])

    def after_present(self): return int(self.report["AfterPresent"])

    def coalesced_move(self): return int(self.report["CoalescedMove"])

    def logical_ordered(self): return int(self.report["LogicalOrdered"])

    def secondary_release_rejected(self): return int(self.report["SecondaryReleaseRejected"])

    def exposure_latched(self): return int(self.report["ExposureLatched"])

    def exposure_waits(self): return int(self.report["ExposureWaits"])

    def exposure_receipt(self): return int(self.report["ExposureReceipt"])

    def exposure_during_post(self): return int(self.report["ExposureDuringPost"])

    def old_ticket_only(self): return int(self.report["OldTicketOnly"])

    def new_ticket_waits(self): return int(self.report["NewTicketWaits"])

    def new_ticket_receipt(self): return int(self.report["NewTicketReceipt"])

    def replacement(self): return int(self.report["Replacement"])

    def old_input_rejected(self): return int(self.report["OldInputRejected"])

    def stale_post_rejected(self): return int(self.report["StalePostRejected"])

    def new_epoch_presented(self): return int(self.report["NewEpochPresented"])

    def new_touch(self): return int(self.report["NewTouch"])

    def resize_cancels(self): return int(self.report["ResizeCancels"])

    def cancel_before_input(self): return int(self.report["CancelBeforeInput"])

    def overflow_cancel(self): return int(self.report["OverflowCancel"])

    def drain_pending(self): return int(self.report["DrainPending"])

    def destroy_drained(self): return int(self.report["DestroyDrained"])

    def close(self): return int(self.report["Close"])

    def closed_rejects(self): return int(self.report["ClosedRejects"])


class AndroidAppTouch:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_APP_TOUCH_REPORT"]) / "android-app-touch.json").read_text())

    def switch(self): return int(self.report["Switch"])

    def slider(self): return int(self.report["Slider"])

    def reset_volume(self): return int(self.report["ResetVolume"])

    def count(self): return int(self.report["Count"])

    def pixels(self): return int(self.report["Pixels"])

    def ime_commit(self): return int(self.report["IMECommit"])
    def ime_pixels(self): return int(self.report["IMEPixels"])

    def failed_cut(self): return int(self.report["FailedCut"])
    def confirmed_cut(self): return int(self.report["ConfirmedCut"])
    def unicode_paste(self): return int(self.report["UnicodePaste"])

    def physical_keys(self): return int(self.report["PhysicalKeys"])

    def limited_i_m_e(self): return int(self.report["LimitedIME"])

    def dead_key(self): return int(self.report["DeadKey"])

    def limited_delete(self): return int(self.report["LimitedDelete"])

    def icon_pixels(self): return int(self.report["IconPixels"])

class AndroidIME:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_IME_REPORT"]) / "android-ime.json").read_text())

    def before_present(self): return int(self.report["BeforePresent"])

    def opened(self): return int(self.report["Opened"])

    def nested(self): return int(self.report["Nested"])

    def marked(self): return int(self.report["Marked"])

    def shadow(self): return int(self.report["Shadow"])

    def inner_end(self): return int(self.report["InnerEnd"])

    def outer_end(self): return int(self.report["OuterEnd"])

    def batch_dispatched(self): return int(self.report["BatchDispatched"])

    def queued(self): return int(self.report["Queued"])

    def receipt_preserves_shadow(self): return int(self.report["ReceiptPreservesShadow"])

    def second_dispatched(self): return int(self.report["SecondDispatched"])

    def rejected_retires(self): return int(self.report["RejectedRetires"])

    def ordered_touch(self): return int(self.report["OrderedTouch"])

    def stale_focus_blocked(self): return int(self.report["StaleFocusBlocked"])

    def focus_lost(self): return int(self.report["FocusLost"])

    def replacement(self): return int(self.report["Replacement"])

    def surrogate_reject(self): return int(self.report["SurrogateReject"])

    def codepoint_delete(self): return int(self.report["CodepointDelete"])

    def detached_reject(self): return int(self.report["DetachedReject"])

    def private_undisclosed(self): return int(self.report["PrivateUndisclosed"])

    def exposure_queues(self): return int(self.report["ExposureQueues"])

    def exposure_delivers(self): return int(self.report["ExposureDelivers"])

    def same_surface_resize(self): return int(self.report["SameSurfaceResize"])

    def resize_while_editing(self): return int(self.report["ResizeWhileEditing"])

    def resize_receipt(self): return int(self.report["ResizeReceipt"])


class AndroidClipboard:
    def set_fixture(self, fixture: str):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_CLIPBOARD_REPORT"]) / "android-clipboard.json").read_text())

    def ordered_admission(self): return int(self.report["OrderedAdmission"])

    def native_take(self): return int(self.report["NativeTake"])

    def exact_i_d(self): return int(self.report["ExactID"])

    def write_receipt(self): return int(self.report["WriteReceipt"])

    def unicode_paste(self): return int(self.report["UnicodePaste"])

    def stale_cut(self): return int(self.report["StaleCut"])

    def invalid_u_t_f8(self): return int(self.report["InvalidUTF8"])


class AndroidKeyboard:
    def set_fixture(self, fixture: str):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_KEYBOARD_REPORT"]) / "android-keyboard.json").read_text())

    def presentation_gate(self): return int(self.report["PresentationGate"])

    def navigation(self): return int(self.report["Navigation"])

    def modifiers(self): return int(self.report["Modifiers"])

    def control_space(self): return int(self.report["ControlSpace"])

    def editor_text(self): return int(self.report["EditorText"])

    def single_unicode_event(self): return int(self.report["SingleUnicodeEvent"])

    def no_dead_or_invalid(self): return int(self.report["NoDeadOrInvalid"])

    def ordered_lanes(self): return int(self.report["OrderedLanes"])

    def f_i_f_o(self): return int(self.report["FIFO"])

    def shortcut(self): return int(self.report["Shortcut"])

    def stale_generation(self): return int(self.report["StaleGeneration"])

    def retired_connection(self): return int(self.report["RetiredConnection"])

    def space_after_focus(self): return int(self.report["SpaceAfterFocus"])

    def space_at_delivery(self): return int(self.report["SpaceAtDelivery"])

    def bounded_f_i_f_o(self): return int(self.report["BoundedFIFO"])

    def lost_drops_keys(self): return int(self.report["LostDropsKeys"])

    def touch_cancel_keeps_keys(self): return int(self.report["TouchCancelKeepsKeys"])


class AndroidLimitedIME:
    def set_fixture(self, fixture: str):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_LIMITED_REPORT"]) / "limited-ime.json").read_text())

    def no_query(self): return int(self.report["NoQuery"])

    def no_guessed_range(self): return int(self.report["NoGuessedRange"])

    def nested_atomic(self): return int(self.report["NestedAtomic"])

    def preedit_only(self): return int(self.report["PreeditOnly"])

    def queued_finish(self): return int(self.report["QueuedFinish"])

    def finish_once(self): return int(self.report["FinishOnce"])

    def followup_unicode(self): return int(self.report["FollowupUnicode"])

    def receipt_token(self): return int(self.report["ReceiptToken"])

    def multiple_batch_commits(self): return int(self.report["MultipleBatchCommits"])

    def combined_commit(self): return int(self.report["CombinedCommit"])

    def rejected_drops(self): return int(self.report["RejectedDrops"])

    def no_replay(self): return int(self.report["NoReplay"])

    def cropped_undisclosed(self): return int(self.report["CroppedUndisclosed"])

    def cropped_blind(self): return int(self.report["CroppedBlind"])

    def cropped_receipt(self): return int(self.report["CroppedReceipt"])

    def mode_change_queued(self): return int(self.report["ModeChangeQueued"])

    def mode_change_retires(self): return int(self.report["ModeChangeRetires"])

    def bounded_pending(self): return int(self.report["BoundedPending"])

    def focus_retires(self): return int(self.report["FocusRetires"])

    def nested_delete(self): return int(self.report["NestedDelete"])

    def typed_delete(self): return int(self.report["TypedDelete"])

    def delete_queued(self): return int(self.report["DeleteQueued"])

    def scalar_delete(self): return int(self.report["ScalarDelete"])

    def delete_no_disclosure(self): return int(self.report["DeleteNoDisclosure"])

    def delete_after_commit_rejected(self): return int(self.report["DeleteAfterCommitRejected"])

    def only_prior_commit(self): return int(self.report["OnlyPriorCommit"])


class AndroidDeadKey:
    def set_fixture(self, fixture: str):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_DEAD_REPORT"]) / "dead-key.json").read_text())

    def no_unfocused_mark(self): return int(self.report["NoUnfocusedMark"])

    def no_marker_event(self): return int(self.report["NoMarkerEvent"])

    def native_combination(self): return int(self.report["NativeCombination"])

    def atomic_fallback(self): return int(self.report["AtomicFallback"])

    def accent_space(self): return int(self.report["AccentSpace"])

    def repeated_marker(self): return int(self.report["RepeatedMarker"])

    def device_isolation(self): return int(self.report["DeviceIsolation"])

    def navigation_cancels(self): return int(self.report["NavigationCancels"])

    def touch_cancels(self): return int(self.report["TouchCancels"])

    def same_session(self): return int(self.report["SameSession"])

    def same_editor_retains(self): return int(self.report["SameEditorRetains"])

    def same_editor_delivery(self): return int(self.report["SameEditorDelivery"])

    def focus_retires_queued(self): return int(self.report["FocusRetiresQueued"])

    def no_cross_focus(self): return int(self.report["NoCrossFocus"])

    def i_m_e_accent(self): return int(self.report["IMEAccent"])

    def i_m_e_connection_retired(self): return int(self.report["IMEConnectionRetired"])

    def native_commit_cancels(self): return int(self.report["NativeCommitCancels"])

    def no_duplicate_after_commit(self): return int(self.report["NoDuplicateAfterCommit"])

    def native_failure(self): return int(self.report["NativeFailure"])

    def surface_retires_accent(self): return int(self.report["SurfaceRetiresAccent"])

    def no_cross_surface(self): return int(self.report["NoCrossSurface"])

class PortableIcons:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ICON_PARITY_REPORT"]) / "icon-parity.json").read_text())

    def cases(self): return int(self.report["Cases"])
    def mean_error(self): return int(self.report["MAE"] <= .012)
    def ink_error(self): return int(self.report["Relative"] <= .06)


class AndroidAccessibility:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_ACCESS_REPORT"]) / "android-access.json").read_text())

    def attach(self): return int(self.report["Attach"])

    def before_present(self): return int(self.report["BeforePresent"])

    def presented(self): return int(self.report["Presented"])

    def detached(self): return int(self.report["Detached"])

    def wire(self): return int(self.report["Wire"])

    def exact(self): return int(self.report["Exact"])

    def one_flight(self): return int(self.report["OneFlight"])

    def actor_intent(self): return int(self.report["ActorIntent"])

    def barrier(self): return int(self.report["Barrier"])

    def post_gap(self): return int(self.report["PostGap"])

    def receipt(self): return int(self.report["Receipt"])

    def stale_revision(self): return int(self.report["StaleRevision"])

    def queued_stale(self): return int(self.report["QueuedStale"])

    def disabled(self): return int(self.report["Disabled"])

    def focus_retired(self): return int(self.report["FocusRetired"])

    def focus_event(self): return int(self.report["FocusEvent"])

    def focus_new_i_d(self): return int(self.report["FocusNewID"])

    def queue_before_resize(self): return int(self.report["QueueBeforeResize"])

    def resize(self): return int(self.report["Resize"])

    def retired_queue(self): return int(self.report["RetiredQueue"])

    def epoch_new_i_d(self): return int(self.report["EpochNewID"])

    def invalid_bounds(self): return int(self.report["InvalidBounds"])

    def detach(self): return int(self.report["Detach"])


class AndroidAccessibilityApp:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_ACCESS_APP_REPORT"]) / "android-access-app.json").read_text())

    def discoverable(self): return int(self.report["Discoverable"])

    def actor(self): return int(self.report["Actor"])

    def checked(self): return int(self.report["Checked"])

    def pixels(self): return int(self.report["Pixels"])

    def stable_i_d(self): return int(self.report["StableID"])

    def private(self): return int(self.report["Private"])

    def stale(self): return int(self.report["Stale"])

    def resize(self): return int(self.report["Resize"])

    def scale(self): return int(self.report["Scale"])

    def new_action(self): return int(self.report["NewAction"])

    def roles(self): return int(self.report["Roles"])
    def range(self): return int(self.report["Range"])
    def increment(self): return int(self.report["Increment"])
    def decrement(self): return int(self.report["Decrement"])
    def reset_action(self): return int(self.report["Reset"])
    def invalid(self): return int(self.report["Invalid"])

    def choice_roles(self): return int(self.report["ChoiceRoles"])
    def mixed_wire(self): return int(self.report["MixedWire"])
    def mixed_to_checked(self): return int(self.report["MixedToChecked"])
    def checked_to_unchecked(self): return int(self.report["CheckedToUnchecked"])
    def radio_exclusive(self): return int(self.report["RadioExclusive"])
    def selected_noop(self): return int(self.report["SelectedNoop"])
    def choice_model(self): return int(self.report["ChoiceModel"])
    def choice_pixel_regions(self): return int(self.report["ChoicePixelRegions"])
    def choice_stale(self): return int(self.report["ChoiceStale"])
    def one_choice_commit(self): return int(self.report["OneChoiceCommit"])


class AndroidAccessibilitySelect:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_ACCESS_SELECT_REPORT"]) / "android-access-select.json").read_text())
    def trigger(self): return int(self.report["Trigger"])
    def private_value(self): return int(self.report["PrivateValue"])
    def wrong_action(self): return int(self.report["WrongAction"])
    def options(self): return int(self.report["Options"])
    def modal_isolation(self): return int(self.report["ModalIsolation"])
    def popup_pixels(self): return int(self.report["PopupPixels"])
    def clipped_bounds(self): return int(self.report["ClippedBounds"])
    def option_action(self): return int(self.report["OptionAction"])
    def choose(self): return int(self.report["Choose"])
    def focus_restore(self): return int(self.report["FocusRestore"])
    def changed_value_pixels(self): return int(self.report["ChangedValuePixels"])
    def fresh_ids(self): return int(self.report["FreshIds"])
    def stale_revision(self): return int(self.report["StaleRevision"])
    def select_current(self): return int(self.report["SelectCurrent"])
    def cancel_preserves(self): return int(self.report["CancelPreserves"])
    def privacy_after(self): return int(self.report["PrivacyAfter"])


class AndroidRegistration:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_REGISTER_REPORT"]) / "registration.json").read_text())
    def missing(self): return int(self.report["Missing"])
    def nil_rejected(self): return int(self.report["NilRejected"])
    def registered(self): return int(self.report["Registered"])
    def lazy(self): return int(self.report["Lazy"])
    def duplicate_rejected(self): return int(self.report["DuplicateRejected"])
    def first_frame(self): return int(self.report["FirstFrame"])
    def first_changes(self): return int(self.report["FirstChanges"])
    def one_start(self): return int(self.report["OneStart"])
    def fresh_session(self): return int(self.report["FreshSession"])
    def factory_failure(self): return int(self.report["FactoryFailure"])


class AndroidOutputLock:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_LOCK_REPORT"]) / "output-lock.json").read_text())
    def owner(self): return int(self.report["owner"])
    def external(self): return int(self.report["external"])
    def app(self): return int(self.report["app"])
    def font(self): return int(self.report["font"])
    def surface(self): return int(self.report["surface"])
    def prior(self): return int(self.report["prior"])
    def distinct(self): return int(self.report["distinct"])
    def exit(self): return int(self.report["exit"])


class AndroidFontStyle:
    def set_fixture(self, fixture):
        if fixture != "native":
            raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_FONT_STYLE_REPORT"]) / "font-style.json").read_text())
    def default(self): return int(self.report["Default"])
    def canonical(self): return int(self.report["Canonical"])
    def float32_equivalent(self): return int(self.report["Float32Equivalent"])
    def mono(self): return int(self.report["Mono"])
    def named(self): return int(self.report["Named"])
    def invalid_rejected(self): return int(self.report["InvalidRejected"])
    def wire_canonical(self): return int(self.report["WireCanonical"])
    def run_cache(self): return int(self.report["RunCache"])
    def axis_isolation(self): return int(self.report["AxisIsolation"])
    def family_isolation(self): return int(self.report["FamilyIsolation"])
    def mask_reuse(self): return int(self.report["MaskReuse"])
    def face_isolation(self): return int(self.report["FaceIsolation"])
    def failure(self): return int(self.report["Failure"])
    def failure_not_cached(self): return int(self.report["FailureNotCached"])
    def dpi(self): return int(self.report["DPI"])
    def scene_pixels(self): return int(self.report["ScenePixels"])
    def idle(self): return int(self.report["Idle"])
    def run_eviction(self): return int(self.report["RunEviction"])
    def retained_mask(self): return int(self.report["RetainedMask"])

class AndroidBundledFonts:
    def set_fixture(self, fixture):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_BUNDLED_FONT_REPORT"]) / "bundled-font.json").read_text())
    def registered(self): return int(self.report["Register"])
    def immutable(self): return int(self.report["Immutable"])
    def duplicate(self): return int(self.report["Duplicate"])
    def namespace(self): return int(self.report["Namespace"])
    def malformed(self): return int(self.report["Malformed"])
    def index(self): return int(self.report["Index"])
    def atomic(self): return int(self.report["Atomic"])
    def size(self): return int(self.report["Size"])
    def second(self): return int(self.report["Second"])
    def concurrent(self): return int(self.report["Concurrent"])
    def frozen(self): return int(self.report["Frozen"])
    def wire(self): return int(self.report["Wire"])

class AndroidFontRecovery:
    def set_fixture(self, fixture):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_FONT_RECOVERY_REPORT"]) / "font-recovery.json").read_text())
    def current_post(self): return int(self.report["CurrentPost"])
    def exact_diagnostic(self): return int(self.report["ExactDiagnostic"])
    def committed_once(self): return int(self.report["CommittedOnce"])
    def last_good_pixels(self): return int(self.report["LastGoodPixels"])
    def retired_input(self): return int(self.report["RetiredInput"])
    def resize(self): return int(self.report["Resize"])
    def old_receipt_rejected(self): return int(self.report["OldReceiptRejected"])
    def no_fake_post(self): return int(self.report["NoFakePost"])
    def explicit_correction(self): return int(self.report["ExplicitCorrection"])
    def new_semantics(self): return int(self.report["NewSemantics"])
    def new_focus(self): return int(self.report["NewFocus"])
    def new_editor_receipt(self): return int(self.report["NewEditorReceipt"])
    def continued_edit(self): return int(self.report["ContinuedEdit"])
    def no_replay(self): return int(self.report["NoReplay"])
    def new_action(self): return int(self.report["NewAction"])
    def drain(self): return int(self.report["Drain"])
    def preedit_not_committed(self): return int(self.report["PreeditNotCommitted"])
    def preedit_refocus(self): return int(self.report["PreeditRefocus"])
    def preedit_retired(self): return int(self.report["PreeditRetired"])
    def generic(self): return int(self.report["Generic"])
    def strict(self): return int(self.report["Strict"])
    def decline(self): return int(self.report["Decline"])
    def bounded(self): return int(self.report["Bounded"])
    def unclassified(self): return int(self.report["Unclassified"])

class AndroidColorGlyph:
    def set_fixture(self, fixture):
        if fixture != "native": raise ValueError(fixture)
        self.report = json.loads((Path(os.environ["VOA_ANDROID_COLOR_GLYPH_REPORT"]) / "android-color-glyph.json").read_text())
    def color_wire(self): return int(self.report["ColorWire"])
    def non_premul(self): return int(self.report["NonPremul"])
    def bounded(self): return int(self.report["Bounded"])
    def truncated(self): return int(self.report["Truncated"])
    def color_face(self): return int(self.report["ColorFace"])
    def invalid_face(self): return int(self.report["InvalidFace"])
    def mixed_run(self): return int(self.report["MixedRun"])
    def tint_isolation(self): return int(self.report["TintIsolation"])
    def plain_key(self): return int(self.report["PlainKey"])
    def scene(self): return int(self.report["Scene"])
    def intrinsic(self): return int(self.report["Intrinsic"])
    def idle(self): return int(self.report["Idle"])
    def eviction(self): return int(self.report["Eviction"])
