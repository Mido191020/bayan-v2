# AI-Assisted Contribution Policy

We welcome thoughtful contributions—including those assisted by AI tools—provided the human author takes full responsibility for correctness, security, and maintainability.

## Requirements for AI-Assisted PRs

1. **Mandatory Disclosure:** Disclose any AI tool usage in the Pull Request description (using the PR template checkbox).
2. **Human Verification:** You must personally read, understand, and verify every line of code in your diff.
3. **Real Behavioral Tests:** Every behavioral change or bug fix must include a real, non-vacuous test (TDD preferred) that fails without the fix and passes with it.
4. **Pure-Go & Minimal Dependencies:** Do not introduce unnecessary external dependencies in `go.mod`, `net/http` imports, CGO, or speculative abstractions.
5. **No Drive-By Slop:** Keep PRs focused, minimal, and free of unrelated formatting or doc churn.
