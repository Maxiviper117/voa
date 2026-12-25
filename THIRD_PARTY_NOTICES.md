# Third-party notices

Voa’s original code is [MIT-licensed](LICENSE). The [embedded SVGs](internal/icons/icons.go) retain their own terms.

| Icons | Attribution and license |
| --- | --- |
| Check and folder | Tailwind Labs, Inc. · [Heroicons MIT license](internal/icons/assets/LICENSE-heroicons.txt) |
| Search, zap and the matching chevron-down path | Lucide Icons and Contributors · [Lucide ISC and Feather MIT notices](internal/icons/assets/LICENSE-lucide.txt), including Cole Bemis |

Keep both icon notices with copies of the icons, including compiled applications. Voa uses system fonts and ships no font files.

## Redistributing binaries

The optional Windows SDL3 GPU build uses [SDL 3.4.22](https://github.com/libsdl-org/SDL/releases/tag/release-3.4.22) under the zlib license. Its separate `dist/windows-sdl3gpu/` distribution includes `bin/SDL3.dll`, the matching runtime manifest and the upstream SDL3 license in the generated notices. The same redistribution requirements below apply to the shared libraries in this build.

The [Windows build](windows/build.ps1) generates `dist/windows-native/THIRD_PARTY_NOTICES.txt` for the native distribution (or `dist/windows/THIRD_PARTY_NOTICES.txt` for explicit legacy SDL2) for the DLLs in `runtime.csv`, the Go runtime and the icons. Include it and `LICENSE` with the binaries. The [notice rules](windows/notices.csv) select terms for the shipped components. [Supplemental notices](windows/notices/) cover code omitted from the package notices. Check Linux packages separately if you redistribute them. The native X11 input method adapter dynamically links [xcb-imdkit](https://github.com/fcitx/xcb-imdkit) (LGPL-2.1-only and its upstream component notices). Linux distributions should use the system package; when bundling it, retain the exact upstream notices and supply corresponding library source under its license.

**The notices alone do not satisfy source obligations.** Before distributing Windows binaries, supply the corresponding source for the libraries that require it.

- Under [LGPL 2.1 sections 4 and 6](https://www.gnu.org/licenses/old-licenses/lgpl-2.1.html), provide matching library source, patches and build scripts. For downloads, offer equivalent access from the same place. Keep DLLs replaceable with compatible modified builds. Permit modification for the user’s own use and reverse engineering to debug those changes. If you display copyright notices in the app, include the library notices and direct users to the license.
- Follow [GPLv3 section 6](https://www.gnu.org/licenses/gpl-3.0.html#section6) for the GCC runtime DLLs. The [GCC runtime exception](https://www.gnu.org/licenses/gcc-exception-3.1.html) covers eligible combinations with independent modules.
- Keep [MPL 2.0](https://www.mozilla.org/MPL/2.0/) covered source available and tell recipients how to obtain it. The generated notices identify the covered Rust components in librsvg and link to their sources.

The optional native Wayland host uses the system [Wayland client library](https://wayland.freedesktop.org/) (MIT) and generated XDG shell, viewporter, fractional-scale, XDG-decoration and text-input-v3 client protocol declarations from wayland-protocols 1.44. The generated files in `internal/platform/wayland/` retain their upstream copyright and permissive license text. Include those notices if distributing the generated sources or a bundled library.
