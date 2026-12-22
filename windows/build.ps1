param([string]$MSYS2 = 'C:\msys64')
$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot '..'
$cache = Join-Path $root 'dist\windows-deps'
$prefix = Join-Path $cache 'ucrt64'
$toolchain = Join-Path $MSYS2 'ucrt64\bin'
$env:Path = "$toolchain;$env:Path"
$env:CC = 'gcc'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '1'

# Extract the native SDK and runtime files. Leave pacman's
# installed packages alone, even when its repository has moved on.
New-Item -Force -ItemType Directory $cache | Out-Null
foreach ($line in Get-Content "$PSScriptRoot\packages.sha256") {
    $hash, $name = $line -split '\s+'
    $archive = Join-Path $MSYS2 "var\cache\pacman\pkg\$name"
    if (!(Test-Path $archive)) {
        $archive = Join-Path $cache $name
        if (!(Test-Path $archive)) {
            Invoke-WebRequest -UseBasicParsing "https://repo.msys2.org/mingw/ucrt64/$name" -OutFile "$archive.part"
            Move-Item -LiteralPath "$archive.part" -Destination $archive
        }
    }
    if ((Get-FileHash $archive).Hash -ne $hash) { throw "Checksum mismatch for $name" }
    & "$MSYS2\usr\bin\bsdtar.exe" -xf $archive -C $cache '--include=ucrt64' '--exclude=ucrt64/share' '--exclude=*.exe' '--exclude=*.dll.debug'
    if ($LASTEXITCODE) { throw "Extraction failed for $name" }
}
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
        if ((Get-FileHash $source).Hash -ne $item.SHA256) { throw "Unexpected DLL $source" }
    }
    go build -trimpath -o dist/windows/bin/ ./cmd/kitchen ./cmd/behaviorlab ./cmd/unified
    if ($LASTEXITCODE) { throw 'Go build failed' }
    foreach ($item in $runtime) {
        Copy-Item -LiteralPath (Join-Path "$prefix\bin" $item.File) -Destination dist/windows/bin
    }
    New-Item -Force -ItemType Directory dist/windows/etc/fonts | Out-Null
    Copy-Item "$PSScriptRoot\fonts.conf" dist/windows/etc/fonts
} finally {
    Pop-Location
}
