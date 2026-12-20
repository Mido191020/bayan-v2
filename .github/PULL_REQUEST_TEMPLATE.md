## Summary
<!-- Briefly describe what this PR does and why. -->

## Type of Change
- [ ] Bug fix (non-breaking change which fixes an issue)
- [ ] New feature (non-breaking change which adds functionality)
- [ ] Documentation / Governance update

## AI & Verification Checklist (Required)
- [ ] **No AI used:** I wrote all changes in this PR without AI assistance.
- [ ] **AI used:** I used AI tools and personally verified every line per [AI_POLICY.md](https://github.com/Mido191020/bayan-v2/blob/main/AI_POLICY.md).
- [ ] **Real Behavioral Tests:** Added/updated non-vacuous tests that fail without the fix and pass with it (or `N/A` for doc-only PRs).
- [ ] **Checks Pass:**
  - `gofmt -l .` is empty
  - `go vet ./...` passes
  - `go test -race ./...` passes
  - `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -o bayan.wasm ./cmd/bayan-wasm && node cmd/bayan-wasm/smoke.mjs bayan.wasm` passes
