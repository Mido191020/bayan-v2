# Contributing to bayan-v2

Thank you for your interest in contributing to **bayan-v2**!

## Before You Start

1. **Contributor License Agreement (CLA):** All external contributors must agree to the [CLA.md](./CLA.md) before their pull request can be merged. This protects both open-source users and commercial/OEM licensing (`COMMERCIAL_LICENSE.md`).
2. **Branch Protection:** `main` is protected. All changes must be submitted via a Pull Request and pass all required CI checks (`verify (ubuntu-latest)`, `verify (macos-latest)`, `verify (windows-latest)`).

## Development Workflow

1. Fork the repository and create a feature or fix branch from `main`.
2. Ensure Go (`CGO_ENABLED=0`) builds and tests pass locally:
   ```sh
   go test ./...
   ```
3. Keep commits focused and follow [Conventional Commits](https://www.conventionalcommits.org/) (e.g., `feat:`, `fix:`, `docs:`, `chore:`).
4. Open a Pull Request against `main` with a clear description of the change and test results.

## Security Issues

Please do not report security vulnerabilities in public issues or PRs. See [SECURITY.md](./SECURITY.md).
