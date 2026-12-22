param([string]$Dxc = "dxc")
Push-Location $PSScriptRoot
try {
    foreach ($entry in "vertex", "fragment") {
        $target = if ($entry -eq "vertex") { "vs_6_0" } else { "ps_6_0" }
        & $Dxc -T $target -E $entry -Qstrip_debug -Qstrip_reflect -Fo "$entry.dxil" motion.hlsl
        if ($LASTEXITCODE) { throw "DXIL compilation failed" }
        & $Dxc -T $target -E $entry -spirv -Fo "$entry.spv" motion.hlsl
        if ($LASTEXITCODE) { throw "SPIR-V compilation failed" }
    }
} finally {
    Pop-Location
}
