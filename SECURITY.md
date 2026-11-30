# Security

Tier: single-user local tool and rendering library (Go test assertion
library).

`is` is a Go standard-library test assertion package (`is.go`,
`label.go`) imported only by Go tests. It reads caller source files
during test failures to print argument labels, and makes no network
requests or subprocess calls.

## Adversaries

1. A compromised dependency in `tools.mod`.
2. Crafted test source files causing panics or unbounded reads in
   `label.go` during a test failure.

## Accepted risks

Resolve scanner findings in these areas as `accepted_risk` instead of
adding defensive code:

- **Test-only execution**: `is` runs only inside `go test` binaries on
  developer workstations or CI runners, never in production services.
- **Local source file reads**: `label.go` reads the caller's Go source
  file reported by `runtime.Caller` to extract the assertion label.
  Path confinement and symlink TOCTOU guards on local test source files
  are out of scope.
- **Local user or runner compromise**: An attacker who runs commands as
  the test runner already owns the process and files.
