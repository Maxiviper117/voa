# Run after verifying the archives, DLL hashes and final bin directory.
param(
    [Parameter(Mandatory)][string]$Sdk,
    [Parameter(Mandatory)][string]$TiffSource,
    [Parameter(Mandatory)][string]$Distribution
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$goRoot = go env GOROOT
if ($LASTEXITCODE) { throw 'Cannot locate the Go license' }

# Only select terms that apply to the binaries. Some archives also contain
# tools or alternative licenses. Shared texts are emitted once.
$rules = Import-Csv "$PSScriptRoot/notices.csv"
$packages = Import-Csv "$Distribution/runtime.csv" | Group-Object Package
$keys = $packages.Name -replace '^mingw-w64-ucrt-x86_64-', ''
if (!($keys -like 'SDL2-*')) { $rules = @($rules | Where-Object Package -NotLike 'SDL2-*') }
if ($keys -contains 'SDL3-3.4.22') {
    $rules = @($rules | Where-Object Package -NotLike 'SDL2-*') + @(
        [pscustomobject]@{ Package = 'SDL3-3.4.22'; Terms = 'Zlib'; Files = 'SDL3/LICENSE.txt' }
    )
}
if ($keys -contains 'local-blend2d') {
    $rules = @($rules) + @([pscustomobject]@{ Package = 'local-blend2d'; Terms = 'Zlib'; Files = '' })
}
$delta = Compare-Object $rules.Package $keys
if ($delta) { throw "Check notice coverage for $($delta.InputObject -join ', ')" }

$sections = [ordered]@{
    'Go runtime and standard library' = "$goRoot/LICENSE"
    'Heroicons' = "$root/internal/icons/assets/LICENSE-heroicons.txt"
    'Lucide and Feather' = "$root/internal/icons/assets/LICENSE-lucide.txt"
}
if ($keys -contains 'local-blend2d') {
    $sections['Blend2D'] = "$root/third_party/notices/Blend2D.txt"
    $sections['AsmJit'] = "$root/third_party/notices/AsmJit.txt"
}
$lines = @(
    'Voa third-party notices'
    'See LICENSE for Voa and runtime.csv for the exact DLL hashes.'
    ''
    'This software is based in part on the work of the Independent JPEG Group.'
    'This software is based in part on the work of the FreeType Team (https://freetype.org).'
    'Portions of this software are copyright (c) 2025 The FreeType Project. All rights reserved.'
    ''
    'This application uses the libraries identified below as LGPL.'
    'Those libraries and their use are covered by the GNU Lesser General Public'
    'License, version 2.1, reproduced below. You may replace them with compatible'
    'modified versions and reverse engineer the application to debug those changes.'
    ''
)
foreach ($package in $packages) {
    $key = $package.Name -replace '^mingw-w64-ucrt-x86_64-', ''
    $rule = $rules | Where-Object Package -eq $key
    if (!$rule.Terms) { throw "Missing license for $key" }
    $lines += "$key ($($rule.Terms)) - $($package.Group.File -join ', ')"
    # An empty Files field means the inventory or the credits above suffice.
    foreach ($file in ($rule.Files -split ' ')) {
        if (!$file) { continue }
        if ($file.StartsWith('@')) {
            # Supplemental notices absent from the MSYS2 binary archives.
            $sections[$file.Substring(1)] = Join-Path "$PSScriptRoot/notices" $file.Substring(1)
        } elseif ($key -like 'tiff-*.tar.gz') {
            $sections['libtiff'] = Join-Path $TiffSource $file
        } else {
            $title = switch ($file) {
                'cairo/COPYING-LGPL-2.1' { 'LGPL-2.1' }
                'lerc/LICENSE' { 'Apache-2.0' }
                default { $file }
            }
            $sections[$title] = Join-Path "$Sdk/share/licenses" $file
        }
    }
}
foreach ($section in $sections.GetEnumerator()) {
    $text = Get-Content -LiteralPath $section.Value -Raw -Encoding utf8
    if ([string]::IsNullOrWhiteSpace($text)) { throw "Empty notice at $($section.Value)" }
    $lines += @('', "=== $($section.Key) ===", '', $text.TrimEnd())
}
Copy-Item -LiteralPath "$root/LICENSE" -Destination "$Distribution/LICENSE"
$lines | Set-Content -LiteralPath "$Distribution/THIRD_PARTY_NOTICES.txt" -Encoding utf8
