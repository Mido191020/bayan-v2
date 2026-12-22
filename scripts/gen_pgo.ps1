# Windows-native PGO profile generator for cmd/bayan-v2 (no GNU Make or /tmp/ dependency).
# Usage: pwsh -NoProfile -File scripts/gen_pgo.ps1
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$outPath = Join-Path $repoRoot "cmd/bayan-v2/default.pgo"
$tmpDir = Join-Path ([IO.Path]::GetTempPath()) ("bayan-pgo-" + [guid]::NewGuid().ToString("N"))

New-Item -ItemType Directory -Path $tmpDir | Out-Null
Push-Location $repoRoot
try {
    $profiles = [Collections.Generic.List[string]]::new()
    $runs = @(
        @{ Name = "bidi";   Pkg = "./internal/bidi";   Args = @("-run=^$", "-bench=.") },
        @{ Name = "shaper"; Pkg = "./internal/shaper"; Args = @("-run=TestAllocs", "-count=1000") },
        @{ Name = "render"; Pkg = "./internal/render"; Args = @("-run=TestAllocs", "-count=30") }
    )

    foreach ($r in $runs) {
        $profFile = Join-Path $tmpDir ($r.Name + ".pprof")
        $testBin = Join-Path $tmpDir ($r.Name + ".test.exe")
        Write-Host "Profiling $($r.Pkg)..."
        & go test @($r.Args) "-o" $testBin "-cpuprofile=$profFile" $r.Pkg
        if ($LASTEXITCODE -ne 0) {
            throw "go test profiling failed for $($r.Pkg) with exit code $LASTEXITCODE"
        }
        $profiles.Add($profFile)
    }

    $mergedTmp = Join-Path $tmpDir "default.pgo"
    Write-Host "Merging profiles into $outPath..."
    $pprofArgs = @("tool", "pprof", "-proto", "-output", $mergedTmp) + $profiles.ToArray()
    & go @pprofArgs
    if ($LASTEXITCODE -ne 0) {
        throw "go tool pprof -proto failed with exit code $LASTEXITCODE"
    }

    Move-Item -LiteralPath $mergedTmp -Destination $outPath -Force
    Write-Host "Generated $outPath ($( (Get-Item -LiteralPath $outPath).Length ) bytes)"
} finally {
    Pop-Location
    Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
