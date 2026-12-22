param(
    [string]$MSYS2 = 'C:\msys64',
    [string]$Demos = 'kitchen behaviorlab unified'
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
$prefix = Join-Path $sdk 'ucrt64'
$toolchain = Join-Path $MSYS2 'ucrt64\bin'
$env:Path = "$toolchain;$env:Path"
$env:CC = 'gcc'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '1'

# Extract the native SDK and runtime files. Leave pacman's
# installed packages alone, even when its repository has moved on.
New-Item -Force -ItemType Directory $sdk | Out-Null
foreach ($line in Get-Content "$PSScriptRoot\packages.sha256") {
    $hash, $name = $line -split '\s+'
    $isTiff = $name -like 'tiff-*.tar.gz'
    $mirror = if ($isTiff) { 'https://download.osgeo.org/libtiff' } else { 'https://repo.msys2.org/mingw/ucrt64' }
    $archive = Join-Path $MSYS2 "var\cache\pacman\pkg\$name"
    if (!(Test-Path $archive)) {
        $archive = Join-Path $cache $name
        if (!(Test-Path $archive)) {
            Invoke-WebRequest -UseBasicParsing "$mirror/$name" -OutFile "$archive.part"
            Move-Item -LiteralPath "$archive.part" -Destination $archive
        }
    }
    if ((Get-FileHash $archive).Hash -ne $hash) { throw "Checksum mismatch for $name" }
    if ($isTiff) {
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

$env:Path = "$root\dist\windows\bin;$env:Path"
Push-Location $root
try {
    $runtime = Import-Csv "$PSScriptRoot\runtime.csv"
    foreach ($item in $runtime) {
        $source = Join-Path "$prefix\bin" $item.File
        # The source hash is pinned. The DLL hash depends on the local compiler.
        if ($item.Package -eq $tiffArchive -and $item.File -eq 'libtiff-6.dll') {
            $item.SHA256 = (Get-FileHash $source).Hash.ToLowerInvariant()
        } elseif ((Get-FileHash $source).Hash -ne $item.SHA256) { throw "Unexpected DLL $source" }
    }
    go build -trimpath -o dist/windows/bin/ @packages
    if ($LASTEXITCODE) { throw 'Go build failed' }
    foreach ($item in $runtime) {
        Copy-Item -LiteralPath (Join-Path "$prefix\bin" $item.File) -Destination dist/windows/bin
    }
    # Retire the old generated DLL outside the distribution on upgrades.
    if (Test-Path -LiteralPath 'dist/windows/bin/libjbig-0.dll') {
        Move-Item -LiteralPath 'dist/windows/bin/libjbig-0.dll' -Destination $cache -Force
    }
    # Check the actual PE imports, including indirect dependencies. A globally
    # installed codec could otherwise mask a broken package on a developer PC.
    $dlls = Get-ChildItem dist/windows/bin -Filter *.dll -File
    if (Compare-Object $runtime.File $dlls.Name) { throw 'Packaged DLLs differ from runtime.csv' }
    $binaries = $dlls + @(Get-ChildItem dist/windows/bin -Filter *.exe -File)
    $imports = & "$toolchain\objdump.exe" -p $binaries.FullName | Select-String 'DLL Name:'
    if ($LASTEXITCODE -or !$imports) { throw 'Failed to inspect packaged binaries' }
    if ($imports -match 'jbig' -or $dlls.Name -match 'jbig') { throw 'Unexpected JBIG dependency' }
    $runtime | Export-Csv dist/windows/runtime.csv -NoTypeInformation -Encoding utf8
    New-Item -Force -ItemType Directory dist/windows/etc/fonts | Out-Null
    Copy-Item "$PSScriptRoot\fonts.conf" dist/windows/etc/fonts
    & "$PSScriptRoot\notices.ps1" -Sdk $prefix -TiffSource $tiffSource -Distribution "$root\dist\windows"
} finally {
    Pop-Location
}
