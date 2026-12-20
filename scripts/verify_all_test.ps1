# Run with pwsh -NoProfile -File scripts/verify_all_test.ps1. No compiler or network required.
$ErrorActionPreference = 'Stop'
$fixture = Join-Path ([IO.Path]::GetTempPath()) ("bayan verifier " + [guid]::NewGuid())
$original = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
New-Item -ItemType Directory -Path $fixture | Out-Null
Copy-Item -LiteralPath "$PSScriptRoot/verify_all.ps1" -Destination $fixture
Push-Location $fixture
try {
    # Model native exit codes, and record the paths handed to the compiler and Node.
    function Invoke-StubSuccess { $global:LASTEXITCODE = 0 }
    function Invoke-StubGo {
        $step = $args[0]
        if ($step -eq 'build') {
            $step = $env:GOOS
            $index = [array]::IndexOf($args, '-o')
            if ($index -ge 0) {
                $path = $args[$index + 1]
                $outputs.Add($path)
                Set-Content -LiteralPath $path -Value 'built'
            }
        }
        $global:LASTEXITCODE = if ($step -eq $fail) { 23 } else { 0 }
    }
    function Invoke-StubNode {
        if ((Get-Content -LiteralPath $args[1]) -ne 'built') { throw 'Smoke test missed build output' }
        $global:LASTEXITCODE = if ($fail -eq 'node') { 23 } else { 0 }
    }

    Set-Alias -Scope Script -Name git -Value Invoke-StubSuccess
    Set-Alias -Scope Script -Name python -Value Invoke-StubSuccess
    Set-Alias -Scope Script -Name go -Value Invoke-StubGo
    Set-Alias -Scope Script -Name node -Value Invoke-StubNode

    foreach ($fail in 'generate', 'list', 'test', 'linux', 'wasip1', 'node', 'run', 'none') {
        $outputs = [Collections.Generic.List[string]]::new()
        $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = 'freebsd', $null, '1'
        $files = 'bayan-v2.exe', 'bayan-v2', 'bayan.wasm'
        Set-Content -LiteralPath $files -Value 'keep'
        & ./verify_all.ps1 6>$null
        $expected = if ($fail -eq 'none') { 0 } else { 23 }
        if ($LASTEXITCODE -ne $expected) { throw "$fail returned $LASTEXITCODE, expected $expected" }
        if ($env:GOOS -ne 'freebsd' -or $null -ne $env:GOARCH -or $env:CGO_ENABLED -ne '1') {
            throw "$fail changed the caller's environment"
        }
        foreach ($file in $files) {
            if ((Get-Content -LiteralPath $file) -ne 'keep') { throw "$fail changed $file" }
        }
        if ($fail -eq 'none' -and $outputs.Count -ne 7) { throw 'Expected six native outputs and one WASM' }
        foreach ($output in $outputs) {
            if (Test-Path -LiteralPath $output) { throw "$fail left $output behind" }
        }
    }
    Write-Host 'Verifier regression checks passed'
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $original
    Pop-Location
    foreach ($file in 'verify_all.ps1', 'bayan-v2.exe', 'bayan-v2', 'bayan.wasm') {
        Remove-Item -LiteralPath (Join-Path $fixture $file) -Force -ErrorAction SilentlyContinue
    }
    [IO.Directory]::Delete($fixture)
}
