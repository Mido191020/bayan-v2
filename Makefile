.PHONY: verify arch-lint lint bench pgo-profile fuzz codegen build-matrix

verify: arch-lint lint
	go test -race -shuffle=on -vet=all -count=1 ./...

arch-lint:
	go-arch-lint check

lint:
	golangci-lint run
	govulncheck ./...

bench:
	go test -run=^$$ -bench=. -benchmem -count=10 ./internal/bidi ./internal/shaper ./internal/render

pgo-profile:
	@set -eu; \
	tmpdir=$$(mktemp -d ./cmd/bayan-v2/pgo.XXXXXXXX); \
	trap 'rm -f "$$tmpdir"/*.pprof "$$tmpdir"/*.test "$$tmpdir/default.pgo"; rmdir "$$tmpdir"' EXIT; \
	for pkg in bidi shaper render; do \
		case $$pkg in \
			bidi) set -- -run='^$$' -bench=. ;; \
			shaper) set -- -run=TestAllocs -count=1000 ;; \
			render) set -- -run=TestAllocs -count=30 ;; \
		esac; \
		go test "$$@" -o "$$tmpdir/$$pkg.test" -cpuprofile="$$tmpdir/$$pkg.pprof" ./internal/$$pkg; \
	done; \
	go tool pprof -proto "$$tmpdir"/*.pprof > "$$tmpdir/default.pgo"; \
	mv "$$tmpdir/default.pgo" cmd/bayan-v2/default.pgo

# Go loads seeds from each package's testdata/fuzz/<FuzzName>/ directory.
fuzz:
	go test -fuzz=FuzzVTToRender -fuzztime=30s ./internal/engine
	go test -fuzz=FuzzVTParser -fuzztime=30s ./internal/vt
	go test -fuzz=FuzzBidi -fuzztime=30s ./internal/bidi
	go test -fuzz=FuzzShaper -fuzztime=30s ./internal/shaper
	go test -fuzz=FuzzPreIsolate -fuzztime=30s ./internal/isolate

codegen:
	go generate ./...
	git diff --exit-code

build-matrix:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" ./cmd/bayan-v2
	CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -o bayan.wasm ./cmd/bayan-wasm
	node cmd/bayan-wasm/smoke.mjs bayan.wasm
