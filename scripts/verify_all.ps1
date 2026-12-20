$ErrorActionPreference = "Stop"
$original = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
# Every compiler invocation writes to the same private scratch file, never the checkout.
$artifact = [IO.Path]::GetTempFileName()
try {
    $env:GOOS = $null
    $env:GOARCH = $null
    Write-Host "=== 1. go generate drift check ==="
    go generate ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    git diff --exit-code -- internal/ucd/tables_gen.go
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== 2. Zero net/http dependency check ==="
    $deps = go list -deps ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    if ($deps -match "^net/http$") {
        Write-Error "Forbidden net/http dependency found!"
        exit 1
    }

    Write-Host "=== 3. Full race + shuffle + vet test suite ==="
    $env:CGO_ENABLED = "1"
    go test -race -shuffle=on -vet=all -count=1 ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== 4. Zero-alloc & latency gates (no -race) ==="
    $env:CGO_ENABLED = "0"
    go test -run "TestAllocs|TestLatency" -count=1 ./internal/ucd ./internal/bidi ./internal/width ./internal/shaper ./internal/render
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== 5. T001-T015 Torture 100 chunk-invariance & a11y purity ==="
    go test -run TestParityTorture100 -count=1 ./internal/parity
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== 6. C30 Windows build-flag & env check ==="
    python -c "import yaml, sys; d=yaml.safe_load(open('.goreleaser.yaml')); bad=[b.get('id') for b in d.get('builds',[]) if 'windows' in b.get('goos',[]) and any('-s -w' in str(x) for x in b.get('ldflags',[]))]; sys.exit(1 if bad else 0)"
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== 7. 6-target CGO_ENABLED=0 cross-compilation + wasip1/wasm L1 ==="
    $targets = @(
        @{GOOS="windows"; GOARCH="amd64"},
        @{GOOS="windows"; GOARCH="arm64"},
        @{GOOS="linux";   GOARCH="amd64"},
        @{GOOS="linux";   GOARCH="arm64"},
        @{GOOS="darwin";  GOARCH="amd64"},
        @{GOOS="darwin";  GOARCH="arm64"}
    )
    foreach ($t in $targets) {
        $env:GOOS = $t.GOOS
        $env:GOARCH = $t.GOARCH
        Write-Host "Building $($t.GOOS)/$($t.GOARCH)..."
        go build -trimpath -o $artifact ./cmd/bayan-v2
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }

    $env:GOOS = "wasip1"
    $env:GOARCH = "wasm"
    Write-Host "Building wasip1/wasm L1 + cmd/bayan-wasm..."
    go build ./internal/ucd ./internal/bidi ./internal/width ./internal/shaper ./internal/security ./internal/isolate ./internal/grid ./internal/vt ./internal/render
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go build -buildmode=c-shared -trimpath -o $artifact ./cmd/bayan-wasm
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "Running cmd/bayan-wasm/smoke.mjs..."
    node cmd/bayan-wasm/smoke.mjs $artifact
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    # The architecture checker runs on the host, never on the last cross target.
    $env:GOOS = $null
    $env:GOARCH = $null

    Write-Host "=== 8. go-arch-lint DAG check (pinned to match .github/workflows/ci.yml) ==="
    go run github.com/fe3dback/go-arch-lint@v1.19.3 check
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== ALL VERIFICATION GATES PASSED (EXIT 0) ==="
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $original
    Remove-Item -LiteralPath $artifact -Force -ErrorAction SilentlyContinue
}
