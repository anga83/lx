# Copilot instructions for lx

## Build, test, and lint

- Build: `go build -o lx .`
- Run: `go run . [flags] [directory]`
- Run all tests: `go test ./...`
- Run one test: `go test -run '^TestSortEntriesModesAndReverse$' .` (replace the test name as needed; `-run` also accepts slash-separated subtest names).
- Static checks: `go vet ./...`. There is no repository-specific lint configuration.

The module requires Go 1.24 or newer. `DEVELOPMENT.md` documents the native macOS Quick Look helper and release process. The release workflow cross-builds macOS arm64, Linux amd64/arm64, and Windows amd64/arm64 binaries. Release builds set `main.version` from the selected tag; the value in `main.go` is the fallback for ordinary builds.

## Architecture

`lx` is a single-package Go application. `main.go` parses flags, loads configuration, applies only explicitly supplied CLI overrides, then starts the Bubble Tea program with the model from `ui.go`.

The UI follows Bubble Tea's model/update/view flow. `model.Update` handles keyboard and mouse input and returns commands for asynchronous work; `model.View` renders state. Directory loads run through `loadEntries` in `files.go` and return `loadedMsg` values; the message carries its directory so results from a previous navigation target are ignored. Search keeps the loaded entries intact and renders a filtered view. Sorting and entry metadata live in `files.go`; column formatting, layout, and status rendering live in `ui.go`.

`config.go` owns defaults and YAML parsing for `~/.config/lx/config.yml` (also `%USERPROFILE%\\.config\\lx\\config.yml` on Windows). It validates known fields and supported values before the TUI starts. CLI `--sort` and `--reverse` override their matching settings only when explicitly passed. The ordered columns and status items are configuration-driven; consult `README.md` for the supported values and behavior.

Platform-specific behavior is separated with Go build tags. `quicklook_helper_darwin.go` implements the internal native macOS Quick Look helper, while `quicklook_helper_other.go` provides the non-macOS stub. `xattr_unix.go` and `xattr_other.go` similarly provide platform-specific extended-attribute support. Native Quick Look is experimental; `qlmanage` remains the default backend.

## Repository-specific conventions

- Keep filesystem enumeration and sorting independent from Bubble Tea rendering. `entry` in `files.go` is the shared record passed between those layers.
- Recursive directory sizes are computed only when the Size column is selected and directory sizing is enabled. `directorySize` uses `filepath.WalkDir` and counts regular files without following symlinks; preserve this behavior when changing size calculations.
- The parent-directory entry is kept first by the stable sorter. Creation time may be unavailable, so use the existing availability flag and date helpers rather than assuming every filesystem provides it.
- Keep platform implementations paired with complementary build constraints so the package builds on both Darwin and non-Darwin targets.
- UI columns, status actions, and their display order are configurable; interactive column/date/summary changes are temporary and are not written back to the config file.
- Tests use Go's standard `testing` package and are colocated in `*_test.go` files. Platform-specific tests use the same build tags as the implementation they exercise.
- Push to GitHub only when `main.version` in `main.go` has been bumped and the
  corresponding tagged release can build. Prepare a release by bumping the
  version in `main.go`, dating the new `CHANGELOG.md` section, and aligning the
  default manual-dispatch tag in `.github/workflows/release.yml`; then commit
  as `Release vX.Y.Z` and push the commit plus an annotated `vX.Y.Z` tag (the
  tag push triggers the release workflow). Do not push unreleased work.
