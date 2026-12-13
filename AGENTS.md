# Repository Guidelines

## Project Structure

`lx` is a Go terminal file browser. Application source and Go tests live in the repository root; files with platform-specific behavior use Go filename suffixes such as `_windows.go`, `_darwin.go`, and `_other.go`. Example plug-ins and their format documentation are in `plug-ins/`. `README.md` documents usage and configuration, while `CHANGELOG.md` records user-facing changes. Keep new tests beside the code they cover and use temporary directories/files so tests do not leave user data in the repository.

## Build, Test, and Development

Use Go 1.24 or newer.

- `go build -o lx .` builds the executable in the repository root.
- `go test ./...` runs all package tests.
- `go test -run TestName ./...` runs matching tests while iterating.
- `go run . [flags] [directory]` runs the application without a separate build.
- `gofmt -w path/to/file.go` formats changed Go files; format all Go files with `gofmt -w *.go` when needed.

Run relevant tests after changes, and use the full test suite before submitting broader changes.

## Coding Style and Naming

Follow standard Go conventions: tabs for indentation, exported identifiers in `PascalCase`, unexported identifiers in `camelCase`, and concise package-level names. Keep platform-specific code behind Go filename constraints and build tags when needed. Name tests `Test...` and keep plug-in examples as descriptive YAML files in `plug-ins/`. Prefer focused changes that match existing patterns and avoid introducing dependencies without a clear need.

## Testing Guidelines

Tests use Go's built-in `testing` package and follow the `*_test.go` naming convention. Cover observable behavior and edge cases, including platform-specific behavior where practical. Do not rely on a developer's personal configuration or files; create isolated fixtures with `t.TempDir()` and clean up any external resources. Check `go test ./...` before proposing a change.

## Commits and Pull Requests

Recent commits use short imperative subjects, often prefixed with the feature area (for example, `Git plug-in:` or `Columns dialog:`). Keep each commit focused and explain user-visible changes in the subject. Pull requests should summarize the behavior change, note relevant flags/configuration or platform effects, link related issues when available, and include terminal screenshots or recordings for visible UI changes. Mention the tests and build commands run.

## Documentation and Configuration

Update `README.md` or `CHANGELOG.md` when a change affects user-facing behavior, flags, configuration, plug-ins, or installation. Keep examples consistent with the supported YAML formats and avoid committing personal configuration, generated binaries, or test data.
