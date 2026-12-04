# Changelog

## [1.4.0] - 2026-12-04

### Added

- Highlight symbolic links and follow them with `Tab`; a temporary return row
  restores the original directory and symlink selection.
- Support `quicklook: none` to disable Quick Look on macOS.
- Allow one or two configured columns while requiring the Name column.
- Treat empty and whitespace-only configuration files as the default config.
- Build and validate Windows amd64 and arm64 releases.

### Improved

- Avoid unnecessary recursive directory-size work when the Size column is not
  selected.
- Expand the README with symlink, configuration, and release-note documentation.
