# Contributing to bayan-v2

Thank you for your interest in contributing to **bayan-v2**!

## License & Contributions

Bayan v2 source code is [MIT licensed](./LICENSE). No Contributor License Agreement is required. By submitting a pull request, you agree that your contributions will be licensed under the same MIT License (inbound = outbound).

## Before You Start

- Read our [Code of Conduct](./CODE_OF_CONDUCT.md) and [AI-Assisted Contribution Policy](./AI_POLICY.md).
- `main` is protected. All changes must be submitted via a Pull Request and pass all required CI checks (`verify (ubuntu-latest)`, `verify (macos-latest)`, `verify (windows-latest)`).
- Keep the binary **pure-Go (`CGO_ENABLED=0`)** with zero external C/runtime dependencies (no `net/http` imports, no CGO).
- **Windows Defender safety rule:** Never add `-s -w`, UPX, or garble to Windows `.exe` builds.

## Development Workflow

1. Fork the repository and create a feature or fix branch from `main`.
2. Ensure Go tests, vet, and WASM checks pass locally:
   ```sh
   go vet ./...
   go test -race ./...
   GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -o bayan.wasm ./cmd/bayan-wasm
   node cmd/bayan-wasm/smoke.mjs bayan.wasm
   ```
   On Windows, run `pwsh -NoProfile -File scripts/verify_all.ps1` from the repository root for the full matrix (Go, a C compiler for race tests, Node.js 22+, Python with PyYAML, and Git). Run `pwsh -NoProfile -File scripts/verify_all_test.ps1` to check the verifier’s failure handling.
3. Keep commits focused and follow [Conventional Commits](https://www.conventionalcommits.org/) (e.g., `feat:`, `fix:`, `docs:`, `chore:`).
4. Open a Pull Request against `main` using the PR template, with a clear description of the change and test results.

## Security Issues

Please do not report security vulnerabilities in public issues or PRs. See [SECURITY.md](./SECURITY.md).
