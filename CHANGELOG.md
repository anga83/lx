# Changelog

## [1.4.2] - 2026-12-06

### Added

- Support an `ignored_entries` list in the configuration file to hide files
  and directories by exact name from the list view and `--print`. Ignored
  entries still count toward directory sizes and the summary.

## [1.4.1] - 2026-12-05

### Added

- Support `--print` (or `-p`) to print a single non-interactive directory
  listing with the configured column view and exit, without the parent row,
  summary, or command footer.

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
