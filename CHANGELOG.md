# Changelog

## [Unreleased]

## [1.7.2] - 2026-12-28

### Changed

- Ctrl+R reloads the directory and refreshes cached directory sizes; Shift+R
  is no longer needed.
- Drag across title, status, or help text to copy it while entry clicks continue
  to select files.

### Fixed

- Redraw the terminal display when its size changes.

## [1.7.1] - 2026-12-27

### Fixed

- Skip disabled plug-in columns when loading directories and searching, so
  expensive plug-ins do not slow navigation when their columns are turned off.
- Load creation dates, permissions and owners only when needed for visible
  columns or date sorting.

## [1.7.0] - 2026-12-27

### Added

- Press Ctrl+T during a search to toggle subdirectories immediately. Set
  `search.recursive: false` to start each search in the current directory only.
- Press `.` to toggle dotfiles and dot-directories during a session. They are
  shown when lx starts.

### Changed

- Run executable files directly when opening them.
- Select the directory you just left when moving up with Backspace or `..`.
- Cache recursive directory sizes for the session, including subdirectories.
  Press Shift+R to clear the cache and recount the current listing.
- Print mode reads only the metadata needed for the displayed columns and
  sort order. Name-only output with the default sort skips per-file metadata
  and directory size scans and does not run hidden plug-in columns.

### Fixed

- Keep the required Name column visible when other columns fill the terminal.
- Ignore stale directory loads and prevent Enter from opening an old selection
  while a directory is loading.
- Allow Ctrl+C to quit from input prompts and dialogs.
- Resolve plug-in path placeholders correctly for relative print directories.

## [1.6.3] - 2026-12-23

### Fixed

- Use a consistent forward slash in recursive search directory headings across platforms.
- Truncate long symbolic link targets with an ellipsis to keep file rows within their column width.

### Documentation

- Explain Windows installation and `PATH` setup, symbolic link targets, and plug-in columns.

## [1.6.2] - 2026-12-14

### Added

- Add the optional `exif.yml` plug-in with EXIF and IPTC image metadata columns.
- Display symbolic link targets beside their names in the file list.

### Fixed

- Keep symbolic link rows aligned with the other columns.
- Restore directory markers on recursive search directory headings.
- Preserve the blue symbolic link color when an entry is selected.

## [1.6.1] - 2026-12-13

### Added

- The `zip` plug-in adds `Z` (Shift+Z) to extract ZIP, RAR, 7z, TAR, and
  related archives using available system tools. Plug-in YAML can document
  mandatory and optional command dependencies, which the plug-in store reports.
- `/` search now returns recursive matches progressively, grouped by directory.

### Fixed

- Kept columns aligned after unselected directory names with colored markers.

## [1.6.0] - 2026-12-13

### Changed

- Fixed plug-in variable resolution for hotkeys with `commands:` so resolving
  config overrides does not mutate the source plug-in commands.

### Fixed

- Updated the copy shortcut help test to match the displayed “copy absolute
  path” label.

## [1.5.7] - 2026-12-13

### Changed

- Extended generic YAML plug-ins with platform-specific commands, command environment variables, output formatting and bounded command concurrency. The Git and MD5 examples now use generic commands.

## [1.5.6] - 2026-12-13

### Changed

- Swapped the copy shortcuts: `y` copies the selected entry's name, while `Y`
  copies its absolute path.

## [1.5.5] - 2026-12-11

### Added

- Hotkey ergonomics (plug-in roadmap Phase 3): plug-in hotkeys gain `input:`
  (prompt for a value before running; it expands as `{input}`), `confirm:`
  (a y/n confirmation in the status line), `commands:` (a list of steps run
  sequentially with early exit; the error names the failing step), `if:
  file|dir` (run only for files or directories, with a hint otherwise), and
  `shell:` (interpreter override, for example PowerShell on Windows).
- Plug-in variables and templating (plug-in roadmap Phase 2): a `variables:`
  map in the
  plug-in YAML declares defaults that are substituted as `{name}` into column
  headers, column commands, and hotkey commands. Users tune a plug-in without
  editing its file, via `config.yml`:

  ```yaml
  plugins:
    md5:
      variables:
        hash-length: 8
  ```

  Unknown plug-ins or variables in `plugins:` are reported as warnings and
  ignored.

## [1.5.4] - 2026-12-11

### Added

- `--install-plug-ins` connects to the remote plug-in catalog (the same
  repository the self-update uses) and opens a checkbox dialog like the
  columns dialog: installed plug-ins start checked, unchecking one renames it
  to `.yml.off`, checking one downloads it into `~/.config/lx/plug-ins/`.
- `--update-plug-ins` offers downloads only for installed plug-ins whose
  remote version is newer than the installed one; disabled plug-ins are
  updated in place and stay disabled.
- `plug-ins/catalog.yml` lists the plug-ins offered by the two commands; it
  is skipped by the plug-in loader.
- Command-based plug-in columns (plug-in roadmap Phase 1): `value: command`
  with a `command:` template (`{path}`, `{name}`, `{dir}`) runs once per
  entry during the directory load — parallelized, with a 5-second per-entry
  timeout — and shows the trimmed stdout; empty output renders as `—`. The
  new `lines.yml` demo plug-in counts lines this way.
- Optional `version:` tag in plug-in YAML, shown when a plug-in is named in
  an error or warning message. The shipped plug-ins move to v0.2.
- Hotkey conflicts between plug-ins, or with a built-in key, no longer abort
  the start: the conflicting hotkey is skipped and a warning is shown in the
  status line until the first keypress.

### Fixed

- The columns dialog (`v`) continues with the letters `a`–`z` past the ninth
  column, so more than nine columns stay toggleable by single keypresses.
- The git plug-in column shows `ok` for unchanged (committed) entries and
  directories, distinct from the `-` shown outside a git repository.

## [1.5.3] - 2026-12-10

### Fixed

- Fix plug-ins being silently discarded when no `config.yml` exists (or it is
  empty): `loadConfigFile` returned before attaching the loaded plug-ins, so
  on a fresh installation plug-in columns and hotkeys never appeared and
  `--columns` rejected plug-in column ids.

## [1.5.2] - 2026-12-10

### Added

- Ship a third demo plug-in: `git.yml` adds an optional column with each
  entry's git status (`mod`, `stg`, `new`, or `ign`; `—` for unchanged
  entries, `-` outside a git repository). Directories aggregate the most
  significant status of their contents. The status is gathered once per
  directory load; the new `git` column value type is available to user
  plug-ins as well.

### Fixed

- Fix plug-in hotkey execution on Windows: commands now reach `cmd.exe` with
  the plug-in's own quoting intact (the previous `cmd /c` invocation let Go's
  argument escaping rewrite embedded quotes, corrupting commands such as
  `zip -r "{name}.zip" "{name}"`). The release binaries of v1.5.1 already
  contain the cross-compiled Windows executables; only the Windows CI test
  job was affected.

## [1.5.1] - 2026-12-10

### Added

- Add plug-in support: YAML files in `~/.config/lx/plug-ins/` (folder name
  matched case-insensitively) can contribute additional columns and hotkeys.
  Only `.yml`/`.yaml` files are loaded, so plug-ins can be disabled by
  renaming them and documentation can live in the same folder. Plug-in
  columns are off by default and are enabled via the config's `columns` list,
  `--columns`, or the columns dialog; hotkeys act on the selected entry, run
  a shell command with `{path}`/`{name}`/`{dir}` placeholders, and can reload
  the directory afterwards. Ship `zip.yml` (hotkey `z` zips the selected
  entry) and `md5.yml` (optional MD5 column with an optional `truncate`
  setting) in `plug-ins/`, together with `Plug-ins.md` describing the format.

## [1.5.0] - 2026-12-06

### Added

- Add `--columns` as a command-line override of the configured column list
  (comma-separated, case-insensitive, `name` required). Together with the
  existing `--sort` and `--reverse`, a single `lx -p` run can be fully
  customized for scripts and pipes without touching the configuration file.
- Add `--update` (or `-u`) to run the install script from the repository and
  update an existing installation to the latest release. The script is
  downloaded to a temporary file first so download failures are reported
  reliably; Windows binaries point to the releases page instead.

## [1.4.5] - 2026-12-06

### Added

- Copy the selected entry to the clipboard: `y` copies the full path, `Y`
  copies only the name. Uses `pbcopy`, `wl-copy`, `xclip`, `xsel`, or `clip`
  when available and falls back to the OSC 52 escape sequence, which also
  works in SSH sessions. The status line confirms the copy for two seconds,
  and a `copy` status-bar item is available for custom configurations.
- Provide `install.sh`, linked in the README as a one-line install command.
  It picks the latest release for the running platform (macOS/Linux,
  amd64/arm64), verifies the SHA-256 checksum, updates an existing
  installation in place, and installs into the first writable candidate from
  `/usr/local/bin`, `/opt/homebrew/bin`, and `~/.local/bin`. `LX_VERSION` and
  `LX_INSTALL_DIR` override the release and target directory.

## [1.4.4] - 2026-12-06

### Changed

- Redesign the in-app help overlay (`?`): shortcuts are now grouped into
  labeled sections with highlighted keys, wrap to the terminal width, and the
  block height adapts dynamically. The status bar is unchanged. Below 32
  columns the previous compact help text is still used.

## [1.4.3] - 2026-12-06

### Added

- Make the Creation and Modified date columns configurable with `date-format`
  using common pattern notation (for example `DD.MM.YYYY HH:mm` or
  `M/d/yy h:mm a`). Patterns are matched case-insensitively except for
  `M`/`m` and `S`/`s`; invalid patterns silently use the default format.
- Add `relative-format` to render dates from today and yesterday as
  `Today, 05:06` and `Yesterday, 05:06`, using AM/PM when the configured
  date format contains an `a` field.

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
