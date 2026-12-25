param(
    [string]$MSYS2 = 'C:\msys64',
    [string]$Demos = 'kitchen behaviorlab studio workspace saas tasks unified',
    [switch]$SDL3GPU,
    [switch]$SDL2Legacy,
    [string]$Blend2DPrefix = ''
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
[string[]]$packages = foreach ($demo in ($Demos.Trim() -split '\s+')) {
    if ($demo -notmatch '^[a-z0-9_-]+$' -or !(Test-Path -LiteralPath "$root\cmd\$demo\main.go")) {
        throw "Unknown demo: $demo"
    }
    "./cmd/$demo"
}
$cache = Join-Path $root 'dist\windows-deps'
# Keep previous SDK contents out of discovery when dependencies change.
$sdk = Join-Path $cache (Get-FileHash "$PSScriptRoot\packages.sha256").Hash.Substring(0, 12)
$nativeOnly = !$SDL2Legacy -and !$SDL3GPU
if ($SDL2Legacy -and $SDL3GPU) { throw 'Choose one legacy SDL backend' }
$distribution = 'dist/windows'
$buildFlags = @()
if ($nativeOnly) {
    $distribution = 'dist/windows-native'
    $sdk += '-native'
    $buildFlags += '-tags=nativevulkan'
}
if ($Blend2DPrefix -and !$SDL3GPU) { throw 'Blend2D requires -SDL3GPU' }
$archives = Get-Content "$PSScriptRoot\packages.sha256"
if ($nativeOnly) { $archives = @($archives -notmatch '-SDL2-') } elseif ($SDL2Legacy) { $buildFlags += '-tags=legacysdl' }
if ($SDL3GPU) {
    $distribution = 'dist/windows-sdl3gpu'
    if ($Blend2DPrefix) {
        $distribution = 'dist/windows-blend2d'
        $buildFlags += '-tags=sdl3gpu,blend2d'
    } else {
        $buildFlags += '-tags=sdl3gpu'
    }
    $sdk += '-gpu-' + (Get-FileHash "$PSScriptRoot\sdl3.sha256").Hash.Substring(0, 12)
    $archives = @($archives -notmatch '-SDL2-') + @(Get-Content "$PSScriptRoot\sdl3.sha256")
}
$prefix = Join-Path $sdk 'ucrt64'
$toolchain = Join-Path $MSYS2 'ucrt64\bin'
$env:Path = "$toolchain;$env:Path"
$env:CC = 'gcc'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '1'
if ($nativeOnly -and !(Test-Path "$MSYS2\ucrt64\include\vulkan\vulkan.h")) { throw 'Install mingw-w64-ucrt-x86_64-vulkan-headers for the native GPU build' }

# Extract the native SDK and runtime files. Leave pacman's
# installed packages alone, even when its repository has moved on.
New-Item -Force -ItemType Directory $sdk | Out-Null
foreach ($line in $archives) {
    $hash, $name = $line -split '\s+'
    $isTiff = $name -like 'tiff-*.tar.gz'
    $isSDL3 = $name -like 'SDL3-devel-*-mingw.tar.gz'
    $mirror = if ($isSDL3) {
        $version = $name -replace '^SDL3-devel-|\-mingw\.tar\.gz$', ''
        "https://github.com/libsdl-org/SDL/releases/download/release-$version"
    } elseif ($isTiff) { 'https://download.osgeo.org/libtiff' } else { 'https://repo.msys2.org/mingw/ucrt64' }
    $archive = Join-Path $MSYS2 "var\cache\pacman\pkg\$name"
    if (!(Test-Path $archive)) {
        $archive = Join-Path $cache $name
        if (!(Test-Path $archive)) {
            Invoke-WebRequest -UseBasicParsing "$mirror/$name" -OutFile "$archive.part"
            Move-Item -LiteralPath "$archive.part" -Destination $archive
        }
    }
    if ((Get-FileHash $archive).Hash -ne $hash) { throw "Checksum mismatch for $name" }
    if ($isSDL3) {
        $base = "SDL3-$version/x86_64-w64-mingw32"
        New-Item -Force -ItemType Directory $prefix | Out-Null
        & "$MSYS2\usr\bin\bsdtar.exe" -xf $archive -C $prefix --strip-components 2 "$base/include" "$base/lib/libSDL3.dll.a" "$base/bin/SDL3.dll" "$base/share/licenses/SDL3"
    } elseif ($isTiff) {
        $tiffArchive = $name
        $tiffSource = Join-Path $sdk ($name -replace '\.tar\.gz$', '')
        & "$MSYS2\usr\bin\bsdtar.exe" -xf $archive -C $sdk
    } else {
        & "$MSYS2\usr\bin\bsdtar.exe" -xf $archive -C $sdk '--include=ucrt64' '--exclude=ucrt64/share' '--exclude=*.exe' '--exclude=*.dll.debug'
        if ($LASTEXITCODE) { throw "Extraction failed for $name" }
        & "$MSYS2\usr\bin\bsdtar.exe" -xf $archive -C $sdk ucrt64/share/licenses
    }
    if ($LASTEXITCODE) { throw "Extraction failed for $name" }
}
$tiffBuild = Join-Path $sdk 'build-tiff'
cmake -S "$PSScriptRoot\tiff" -B $tiffBuild -G Ninja "-DSDK:PATH=$prefix" "-DTIFF_SOURCE:PATH=$tiffSource" `
    -DCMAKE_C_COMPILER=gcc -DCMAKE_CXX_COMPILER=g++ -DCMAKE_BUILD_TYPE=Release
if ($LASTEXITCODE) { throw 'libtiff configuration failed' }
cmake --build $tiffBuild --target tiff
if ($LASTEXITCODE) { throw 'libtiff build failed' }
Copy-Item "$tiffBuild\bin\libtiff-6.dll" "$prefix\bin"

$include = "$prefix/include".Replace('\','/')
$lib = "$prefix/lib".Replace('\','/')
$env:CGO_CFLAGS = '"-I' + $include + '"'
$env:CGO_LDFLAGS = '"-L' + $lib + '"'
if ($Blend2DPrefix) {
    $blendInclude = (Join-Path $Blend2DPrefix 'include').Replace('\','/')
    $blendLib = (Join-Path $Blend2DPrefix 'lib').Replace('\','/')
    $env:CGO_CXXFLAGS = '"-I' + $include + '" "-I' + $blendInclude + '"'
    $env:CGO_LDFLAGS += ' "-L' + $blendLib + '"'
}

$env:Path = "$root\$distribution\bin;$env:Path"
Push-Location $root
try {
    $runtime = Import-Csv "$PSScriptRoot\runtime.csv"
    if ($nativeOnly) { $runtime = @($runtime | Where-Object File -ne 'SDL2.dll') }
    if ($SDL3GPU) {
        $runtime = @($runtime | Where-Object File -ne 'SDL2.dll') + @(Import-Csv "$PSScriptRoot\sdl3-runtime.csv")
    }
    if ($Blend2DPrefix) {
        $blendDLL = Join-Path $Blend2DPrefix 'bin\libblend2d.dll'
        if (!(Test-Path $blendDLL)) { $blendDLL = Join-Path $Blend2DPrefix 'bin\blend2d.dll' }
        if (!(Test-Path $blendDLL)) { throw "Missing $blendDLL" }
        $blendName = Split-Path $blendDLL -Leaf
        Copy-Item $blendDLL "$prefix\bin\$blendName" -Force
        $runtime += [PSCustomObject]@{File=$blendName; Package='local-blend2d'; SHA256=(Get-FileHash $blendDLL).Hash.ToLowerInvariant()}
    }
    foreach ($item in $runtime) {
        $source = Join-Path "$prefix\bin" $item.File
        # The source hash is pinned. The DLL hash depends on the local compiler.
        if ($item.Package -eq $tiffArchive -and $item.File -eq 'libtiff-6.dll') {
            $item.SHA256 = (Get-FileHash $source).Hash.ToLowerInvariant()
        } elseif ((Get-FileHash $source).Hash -ne $item.SHA256) { throw "Unexpected DLL $source" }
    }
    go build -trimpath @buildFlags -o "$distribution/bin/" @packages
    if ($LASTEXITCODE) { throw 'Go build failed' }
    foreach ($item in $runtime) {
        Copy-Item -LiteralPath (Join-Path "$prefix\bin" $item.File) -Destination "$distribution/bin"
    }
    # Retire the old generated DLL outside the distribution on upgrades.
    if (Test-Path -LiteralPath "$distribution/bin/libjbig-0.dll") {
        Move-Item -LiteralPath "$distribution/bin/libjbig-0.dll" -Destination $cache -Force
    }
    # Check the actual PE imports, including indirect dependencies. A globally
    # installed codec could otherwise mask a broken package on a developer PC.
    $dlls = Get-ChildItem "$distribution/bin" -Filter *.dll -File
    if (Compare-Object $runtime.File $dlls.Name) { throw 'Packaged DLLs differ from runtime.csv' }
    $binaries = $dlls + @(Get-ChildItem "$distribution/bin" -Filter *.exe -File)
    $imports = & "$toolchain\objdump.exe" -p $binaries.FullName | Select-String 'DLL Name:'
    if ($LASTEXITCODE -or !$imports) { throw 'Failed to inspect packaged binaries' }
    if ($imports -match 'jbig' -or $dlls.Name -match 'jbig') { throw 'Unexpected JBIG dependency' }
    if ($nativeOnly -and ($imports -match 'SDL[23]\.dll' -or $dlls.Name -match 'SDL[23]\.dll')) {
        throw 'Native-only binaries must neither import nor package SDL'
    }
    if ($SDL3GPU -and ($imports -match 'SDL2\.dll' -or !($imports -match 'SDL3\.dll'))) {
        throw 'GPU executables must import SDL3 without SDL2'
    }
    $runtime | Export-Csv "$distribution/runtime.csv" -NoTypeInformation -Encoding utf8
    New-Item -Force -ItemType Directory "$distribution/etc/fonts" | Out-Null
    Copy-Item "$PSScriptRoot\fonts.conf" "$distribution/etc/fonts"
    & "$PSScriptRoot\notices.ps1" -Sdk $prefix -TiffSource $tiffSource -Distribution "$root\$distribution"
    if ($Blend2DPrefix) {
        New-Item -Force -ItemType Directory "$distribution/licenses" | Out-Null
        Copy-Item "$root/third_party/notices/Blend2D.txt", "$root/third_party/notices/AsmJit.txt" "$distribution/licenses"
    }
} finally {
    Pop-Location
}
