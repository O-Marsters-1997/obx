# Go

Load the `go-idiomatic` skill before editing Go and `go-testing` before editing tests.

## Commands

- `just build`, `just test`, `just test-e2e`, `just lint`, `just fmt`, `just tidy`
- `just lint` runs golangci-lint in Docker at the version pinned in `just/go.just`. Keep it in
  step with `.github/workflows/ci.yml`.

## Layout

- `cmd/<bin>/` holds thin entrypoints, `internal/` holds the packages. No Go package sits at the
  top level.
- `internal/commands` is the CLI. `internal/vault` opens the folder and does all the reading and
  writing. `internal/note` parses and edits one note's text, and `internal/links` works out where
  links lead. Neither of those two touches the disk.
- `internal/obsidian` is the generated contract ([contract.md](contract.md)).
- Test data sits in the `testdata/` of the package that owns it.
- `e2e/` drives built binaries with testscript. `e2e/tests/*.txtar` are the scripts and run under
  `-tags=e2e`. Every `cmd/*` is built with that tag first.

## Rules

- Code in `internal/vault` changes the disk only inside `index.change` (`change.go`), which
  refreshes the vault and announces Events. Never call `scan` yourself.
- Tests compare with `cmp.Diff`, never `reflect.DeepEqual`, and never wait with `time.Sleep`.
- Imports are grouped stdlib, third party, then this module.
