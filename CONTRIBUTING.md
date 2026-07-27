# Contributing

Contributions are accepted under GPL-3.0-or-later.

1. Fork the repository and create a focused branch.
2. Run `gofmt` on changed Go files.
3. Run `go test ./...` and `go vet ./...`.
4. For UI or packaging changes, run `.\TEST-APP.cmd -Fresh` and complete `docs/TESTING.md`.
5. Do not commit generated binaries, caches, logs, exports, credentials, or signing material.
6. Describe behavioural and security implications in the pull request.

The Windows interface uses Win32 APIs directly. Release resources are generated with `go-winres` by `scripts/build-release.ps1`.
