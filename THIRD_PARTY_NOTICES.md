# Third-party notices

The [MIT license](LICENSE) covers Voa’s original work. This inventory covers the embedded assets, Go runtime and Windows DLLs used by the demos. Follow the linked license texts for the exact grants, copyright notices, conditions and warranty disclaimers.

**Before distributing Windows binaries**, resolve the GPL terms of JBIG-KIT and provide the required corresponding source. The current build produces local test binaries. This inventory does not supply corresponding source or grant permission to redistribute the complete bundle under MIT alone.

## Code, icons and fonts

- [Go](https://go.dev/LICENSE) supplies the linked standard library and runtime. Retain the Go Authors’ [BSD-3-Clause notice](licenses/Go-LICENSE.txt) and [patent grant](licenses/Go-PATENTS.txt). The [module](go.mod) has no third-party Go modules. The native dependencies below enter through cgo.
- [Heroicons](https://github.com/tailwindlabs/heroicons) check and folder are embedded from `ui/icons/heroicons-*.svg`. Copyright (c) Tailwind Labs, Inc. Preserve the [MIT notice](ui/icons/LICENSE-heroicons.txt).
- [Lucide](https://github.com/lucide-icons/lucide) search and zap are embedded from `ui/icons/lucide-*.svg`. Copyright (c) 2026 Lucide Icons and Contributors. The [Lucide notice](ui/icons/LICENSE-lucide.txt) includes the ISC terms and the MIT notice for Feather-derived work, copyright (c) 2013-present Cole Bemis. Keep both. The locally named `voa-chevron-down.svg` uses the same path as [Lucide’s chevron-down](https://github.com/lucide-icons/lucide/blob/main/icons/chevron-down.svg) with a black stroke. Include the same notices for it as a precaution. The original import revisions are unrecorded.
- [The embed directive](ui/icons.go) includes the five SVGs only. Send the license files with binaries, even when distributing a single demo.
- [Font selection](ui/native.go) requests [Segoe UI](https://learn.microsoft.com/en-us/typography/font-list/segoe-ui) and [Consolas](https://learn.microsoft.com/en-us/typography/font-list/consolas) on Windows and [DejaVu Sans and DejaVu Sans Mono](https://dejavu-fonts.github.io/License.html) on Linux. Fontconfig may substitute other locally installed faces. The repository and Windows distribution contain no font files. The glyph atlas is built at runtime. Microsoft fonts remain subject to [Microsoft font redistribution terms](https://learn.microsoft.com/en-us/typography/fonts/font-faq). DejaVu carries Bitstream Vera and additional component notices. Check the actual font license before adding or copying font files.
- Linux uses system libraries. If you package them yourself, inventory the exact distribution builds, their dependencies and patches. The Windows versions below apply only to the pinned UCRT64 bundle.

## Windows runtime inventory

The [package hashes](windows/packages.sha256) pin 34 MSYS2 archives. The [runtime manifest](windows/runtime.csv) maps 44 DLLs to their package and SHA-256. Each package name links upstream and each version links to the preserved notices from its archive. The final version suffix is the MSYS2 package revision. The table identifies terms for the shipped libraries even when the same archive contains tools under other terms.

| Project and package version | Shipped DLLs | License or applicable terms |
| --- | --- | --- |
| [brotli](https://github.com/google/brotli) [1.2.0-1](licenses/windows/brotli-1.2.0-1/) | `libbrotlicommon.dll`, `libbrotlidec.dll` | MIT |
| [bzip2](https://sourceware.org/bzip2/) [1.0.8-3](licenses/windows/bzip2-1.0.8-3/) | `libbz2-1.dll` | bzip2 license |
| [cairo](https://cairographics.org/) [1.18.4-4](licenses/windows/cairo-1.18.4-4/) | `libcairo-2.dll`, `libcairo-gobject-2.dll` | LGPL-2.1 OR MPL-1.1 (use LGPL-2.1 here) |
| [expat](https://libexpat.github.io/) [2.7.5-1](licenses/windows/expat-2.7.5-1/) | `libexpat-1.dll` | MIT |
| [fontconfig](https://wiki.freedesktop.org/www/Software/fontconfig/) [2.17.1-1](licenses/windows/fontconfig-2.17.1-1/) | `libfontconfig-1.dll` | Fontconfig permissive license and file-specific notices |
| [freetype](https://www.freetype.org/) [2.14.2-1](licenses/windows/freetype-2.14.2-1/) | `libfreetype-6.dll` | FTL OR GPL-2.0-or-later (use FTL here) |
| [fribidi](https://github.com/fribidi/fribidi/) [1.0.16-1](licenses/windows/fribidi-1.0.16-1/) | `libfribidi-0.dll` | LGPL-2.1-or-later |
| [gcc-libs](https://gcc.gnu.org) [15.2.0-13](licenses/windows/gcc-libs-15.2.0-13/) | `libgcc_s_seh-1.dll`, `libstdc++-6.dll` | GPL-3.0-or-later WITH GCC-exception-3.1 for both runtimes |
| [gdk-pixbuf2](https://gitlab.gnome.org/GNOME/gdk-pixbuf) [2.44.5-1](licenses/windows/gdk-pixbuf2-2.44.5-1/) | `libgdk_pixbuf-2.0-0.dll` | LGPL-2.1-or-later |
| [gettext-runtime](https://www.gnu.org/software/gettext/) [1.0-1](licenses/windows/gettext-runtime-1.0-1/) | `libintl-8.dll` | LGPL-2.1-or-later for libintl |
| [glib2](https://gitlab.gnome.org/GNOME/glib) [2.88.0-1](licenses/windows/glib2-2.88.0-1/) | `libgio-2.0-0.dll`, `libglib-2.0-0.dll`, `libgmodule-2.0-0.dll`, `libgobject-2.0-0.dll` | LGPL-2.1-or-later |
| [graphite2](https://github.com/silnrsi/graphite) [1.3.14-3](licenses/windows/graphite2-1.3.14-3/) | `libgraphite2.dll` | LGPL-2.1-or-later (MPL and GPL alternatives in COPYING) |
| [harfbuzz](https://harfbuzz.github.io/) [13.2.1-1](licenses/windows/harfbuzz-13.2.1-1/) | `libharfbuzz-0.dll` | Old MIT (see COPYING for exact terms) |
| [jbigkit](https://www.cl.cam.ac.uk/~mgk25/jbigkit/) [2.1-5](licenses/windows/jbigkit-2.1-5/) | `libjbig-0.dll` | **GPL-2.0-or-later** (see distribution warning) |
| [lerc](https://github.com/Esri/lerc) [4.1.0-1](licenses/windows/lerc-4.1.0-1/) | `libLerc.dll` | Apache-2.0 |
| [libdatrie](https://linux.thai.net/projects/datrie) [0.2.14-1](licenses/windows/libdatrie-0.2.14-1/) | `libdatrie-1.dll` | LGPL-2.1-or-later |
| [libdeflate](https://github.com/ebiggers/libdeflate) [1.25-1](licenses/windows/libdeflate-1.25-1/) | `libdeflate.dll` | MIT |
| [libffi](https://sourceware.org/libffi) [3.5.2-1](licenses/windows/libffi-3.5.2-1/) | `libffi-8.dll` | MIT |
| [libiconv](https://www.gnu.org/software/libiconv/) [1.19-1](licenses/windows/libiconv-1.19-1/) | `libiconv-2.dll` | LGPL-2.1-or-later for the library |
| [libjpeg-turbo](https://libjpeg-turbo.org/) [3.1.3-1](licenses/windows/libjpeg-turbo-3.1.3-1/) | `libjpeg-8.dll` | IJG, BSD-3-Clause and Zlib terms by component |
| [libpng](https://www.libpng.org/pub/png/libpng.html) [1.6.55-1](licenses/windows/libpng-1.6.55-1/) | `libpng16-16.dll` | PNG Reference Library License v2 and retained earlier notices |
| [librsvg](https://gitlab.gnome.org/GNOME/librsvg) [2.62.0-1](licenses/windows/librsvg-2.62.0-1/) | `librsvg-2-2.dll` | LGPL-2.1-or-later plus Rust dependencies below |
| [libthai](https://linux.thai.net/projects/libthai) [0.1.30-1](licenses/windows/libthai-0.1.30-1/) | `libthai-0.dll` | LGPL-2.1-or-later |
| [libtiff](https://libtiff.gitlab.io/libtiff/) [4.7.1-1](licenses/windows/libtiff-4.7.1-1/) | `libtiff-6.dll` | libtiff license (includes publicity restriction) |
| [libwebp](https://developers.google.com/speed/webp/) [1.6.0-1](licenses/windows/libwebp-1.6.0-1/) | `libsharpyuv-0.dll`, `libwebp-7.dll` | BSD-3-Clause |
| [libwinpthread](https://www.mingw-w64.org/) [13.0.0.r560.g3197fc7d6-1](licenses/windows/libwinpthread-13.0.0.r560.g3197fc7d6-1/) | `libwinpthread-1.dll` | MIT and Lockless BSD-style terms (see below) |
| [libxml2](https://gitlab.gnome.org/GNOME/libxml2/-/wikis/home) [2.15.2-1](licenses/windows/libxml2-2.15.2-1/) | `libxml2-16.dll` | MIT and separate permissive dict.c and list.c notices |
| [pango](https://www.pango.org/) [1.56.4-3](licenses/windows/pango-1.56.4-3/) | `libpango-1.0-0.dll`, `libpangocairo-1.0-0.dll`, `libpangoft2-1.0-0.dll`, `libpangowin32-1.0-0.dll` | LGPL-2.0-or-later (use 2.1 here) |
| [pcre2](https://pcre.org/) [10.47-1](licenses/windows/pcre2-10.47-1/) | `libpcre2-8-0.dll` | BSD-3-Clause WITH PCRE2-exception and BSD-2-Clause for SLJIT |
| [pixman](https://gitlab.freedesktop.org/pixman/pixman) [0.46.4-1](licenses/windows/pixman-0.46.4-1/) | `libpixman-1-0.dll` | MIT family (multiple notices) |
| [SDL2](https://libsdl.org/) [2.32.10-1](licenses/windows/SDL2-2.32.10-1/) | `SDL2.dll` | Zlib |
| [xz](https://tukaani.org/xz) [5.8.2-1](licenses/windows/xz-5.8.2-1/) | `liblzma-5.dll` | 0BSD for liblzma |
| [zlib](https://www.zlib.net/) [1.3.2-2](licenses/windows/zlib-1.3.2-2/) | `zlib1.dll` | Zlib |
| [zstd](https://facebook.github.io/zstd/) [1.5.7-1](licenses/windows/zstd-1.5.7-1/) | `libzstd.dll` | BSD-3-Clause OR GPL-2.0-or-later (use BSD here) |

This software is based in part on the work of the Independent JPEG Group.

This software is based in part on the work of the FreeType Team. Portions of this software are copyright © 2025 The FreeType Project (https://freetype.org). All rights reserved.

### Component-specific checks

- The GCC package README assigns the runtime exception to libgcc and libstdc++. Its LGPL entry concerns libquadmath, which is absent. The gettext runtime COPYING identifies libintl as LGPL. XZ’s COPYING assigns 0BSD to liblzma. The package-level tool licenses do not describe these DLLs.
- Pango ships the Library GPL v2 text and [permits later versions](https://github.com/GNOME/pango/blob/1.56.4/pango/pango-context.c). The [libdatrie source](https://github.com/tlwg/libdatrie/blob/v0.2.14/datrie/trie.c) specifies LGPL 2.1 or later. Cairo’s COPYING expressly allows LGPL 2.1. The LGPL guidance below uses version 2.1 for these libraries.
- The winpthreads package metadata says MIT and BSD-3-Clause-Clear. Its COPYING contains the mingw-w64 MIT grant and the Lockless Inc. three-clause notice. Preserve both verbatim. The PCRE2 directory includes the [SLJIT notice](https://github.com/zherczeg/sljit/blob/45f910b78c6605ebf5b53d3ec7cb00f2312fe417/LICENSE) from its pinned submodule. The libxml2 directory includes additional notices from [dict.c](https://github.com/GNOME/libxml2/blob/v2.15.2/dict.c) and [list.c](https://github.com/GNOME/libxml2/blob/v2.15.2/list.c).
- [librsvg’s Rust inventory and notices](licenses/librsvg-rust.txt) cover 140 resolved normal dependencies. The [MSYS2 recipe](https://github.com/msys2/MINGW-packages/blob/e5383b2da7f9df5c36c9aa281c8a3390dd30ec96/mingw-w64-librsvg/PKGBUILD) matches the archive’s build metadata. Using the [2.62.0 source](https://download.gnome.org/sources/librsvg/2.62/librsvg-2.62.0.tar.xz), the recipe’s windows-sys downgrade and the Windows GNU target with capi and pixbuf enabled reproduced all 78 crate versions visible in the DLL’s registry paths. The list excludes build-only and procedural macro dependencies. It is a reconstruction, not an exact linker map.
- Rust entries with a slash between MIT and Apache-2.0 offer alternatives. The inventory groups identical texts. Five archives lack standalone root license files. For fxhash 0.2.1, mac 0.1.1 and winapi-x86_64-pc-windows-gnu 0.4.0 use their Apache-2.0 option. For cssparser-color 0.3.0 and selectors 0.31.0 use MPL-2.0. Both license texts appear in the inventory. Retain Unicode data notices and any applicable Apache NOTICE files.

## Redistributing binaries

1. **Review JBIG-KIT first.** The PE imports include `librsvg-2-2.dll → libgdk_pixbuf-2.0-0.dll → libtiff-6.dll → libjbig-0.dll`. Markus Kuhn’s [2.1 source](https://www.cl.cam.ac.uk/~mgk25/jbigkit/download/jbigkit-2.1.tar.gz), file `libjbig/jbig.c`, permits GPL version 2 or later. The [author’s licensing guidance](https://www.cl.cam.ac.uk/~mgk25/jbigkit/) addresses linked combinations and commercial licensing. Dynamic linking alone does not settle the scope of GPL obligations. For a GPL-covered combination, choose a compatible GPL version, license the covered whole accordingly and supply its complete corresponding source under that version. Alternatively obtain suitable commercial rights or rebuild the dependency chain without JBIG and recheck the imports. Removing the DLL alone breaks the chain.
2. **Supply notices.** Include Voa’s LICENSE, this document, the two icon notices, the complete licenses directory and the runtime manifest. Preserve copyright and permission notices, disclaimers, attribution and non-endorsement clauses. Mark modifications as required. Give prominent notice that the program uses the LGPL libraries listed above and that they are covered by the [LGPL 2.1](licenses/windows/cairo-1.18.4-4/cairo/COPYING-LGPL-2.1). If the program displays copyright notices during execution, include the library notices and direct users to the license copy there.
3. **Distribute LGPL library source.** Under section 4, accompany the DLLs with the complete corresponding machine-readable library source, including local changes, MSYS2 patches, interface definitions and scripts controlling compilation and installation. For downloads, offer equivalent access to the matching source from the same place. Package hashes and upstream project links alone do not meet this requirement. Preserve change notices and dates for modified files.
4. **Allow replacement and debugging.** Under section 6, permit modifications for the user’s own use and reverse engineering to debug those modifications. For the shared-library route under 6(b), load replaceable DLLs at runtime and ensure an interface-compatible modified build works. Do not impose runtime hash locks or contractual restrictions that block this. Build-time checks verify inputs. If static linking or another change prevents replacement, use another permitted route such as 6(a), including the application source or linkable object files and materials needed to relink with a modified library. Section 6 does not cancel section 4 for DLLs distributed alongside the application.
5. **Check other source duties.** The [GCC Runtime Library Exception](licenses/windows/gcc-libs-15.2.0-13/gcc-libs/COPYING.RUNTIME) allows eligible combinations with independent modules. Check eligibility and satisfy GPLv3 section 6 for copies of the runtime libraries themselves. For [MPL 2.0](https://www.mozilla.org/en-US/MPL/2.0/) components in librsvg, tell recipients how to obtain matching covered source, including changes. The affected crates are [cssparser](https://crates.io/crates/cssparser/0.35.0), [cssparser-color](https://crates.io/crates/cssparser-color/0.3.0), [dtoa-short](https://crates.io/crates/dtoa-short/0.3.5) and [selectors](https://crates.io/crates/selectors/0.31.0). Keep that source available under MPL 2.0.
6. **Recheck the actual distribution.** Match each shipped file to the manifest, examine transitive imports and verify the final build’s statically incorporated code and toolchain notices. Repeat this review after any dependency, linking or packaging change. No complete source bundle, commercial JBIG license or test of modified DLL replacement is provided here.
