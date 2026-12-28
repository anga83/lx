# lx

`lx` is an interactive file browser for the terminal.

![Screenshot](./boron.png)

## Features

- Shows hidden files and directories by default.
- Displays recursive directory sizes without following symlinks.
- Displays an ordered, configurable set of file metadata columns.
- Sorts by name, modified or creation date, extension, and size; supports
  reversing the sort order.
- Shows file dates when available and reports errors for unreadable entries.
- Opens directories in the browser and asks before opening files with the
  system default application.
- Copies the selected entry's full path with `y`, or just its name with `Y`,
  to the clipboard (`pbcopy`, `wl-copy`, `xclip`, `xsel`, or `clip`; falls
  back to the OSC 52 escape sequence, which also works over SSH).
- Displays symbolic links in light blue, with their targets beside their names.
  Press `Tab` on a link to follow it; the temporary
  `← return to symlink location` row returns and restores selection.
- On macOS, press `Space` to preview the selected file or directory in Quick
  Look without leaving `lx`.
- Filters the current directory live with `/`: plain text matches a
  case-insensitive substring, while glob patterns such as `*.pdf` match
  filenames case-insensitively.
- Prints a non-interactive directory listing with `--print` (or `-p`) when you
  want the column view without starting the browser, for example in scripts;
  `--sort`, `--reverse`, and `--columns` override the configuration for a
  single run.
- Hides configured files and directories such as `.DS_Store` via
  `ignored_entries` in the configuration file.
- Renders the Creation and Modified columns with a configurable
  `date-format` (for example `DD.MM.YYYY HH:mm`) and optional
  `relative-format` labels for today and yesterday.
- Extends itself with plug-ins: YAML files in `~/.config/lx/plug-ins/` can add
  columns (built-in hashes, git status, or any shell command's output) and
  hotkeys that run shell commands on the selected entry. See
  `plug-ins/Plug-ins.md` for the format; `plug-ins/` ships working examples.

## Install

Install or update the latest release for macOS or Linux with one command:

```sh
curl -LsSf https://raw.githubusercontent.com/anga83/lx/main/install.sh | sh
```

The script detects your platform (darwin/linux, amd64/arm64), verifies the
SHA-256 checksum, and installs `lx` into a writable directory on `PATH`. An
existing `lx` installation is updated in place; otherwise the script uses the
first writable candidate from `/usr/local/bin`, `/opt/homebrew/bin`, and
`~/.local/bin` (created when missing). Once installed, `lx --update` (or
`lx -u`) re-runs the script to update to the latest release.

Two environment variables are available:

```sh
# Pin a specific release instead of the latest one
curl -LsSf https://raw.githubusercontent.com/anga83/lx/main/install.sh | LX_VERSION=v1.4.4 sh

# Choose a different install directory
curl -LsSf https://raw.githubusercontent.com/anga83/lx/main/install.sh | LX_INSTALL_DIR=~/.local/bin sh
```

Windows is not covered by the script; download a matching
`lx_<version>_windows_<arch>.zip` from the
[releases page](https://github.com/anga83/lx/releases/latest). Choose `amd64`
for most 64-bit PCs or `arm64` for Windows on ARM. Extract `lx.exe` and move
it to a folder such as `%LOCALAPPDATA%\Programs\lx`. Add that folder to your
user `Path` in Windows Settings under **Environment Variables**, then open a
new terminal and run `lx --version` to check the installation.

## Build and run

Building requires [Go](https://go.dev/dl/) 1.24 or newer:

```sh
go build -o lx .
./lx [flags] [directory]
```

The current directory is used when no directory argument is provided. On
Windows, run the downloaded or built `lx.exe` the same way.

| Flag | Description |
| --- | --- |
| `-p`, `--print` | Print the directory listing non-interactively and exit |
| `-u`, `--update` | Run the install script to update lx to the latest release |
| `--install-plug-ins` | Connect to the remote plug-in catalog and install or disable plug-ins in a checkbox dialog |
| `--update-plug-ins` | Offer updates for installed plug-ins whose remote version is newer |
| `--sort <mode>` | Initial sort: `name`, `modified`, `type`, or `size` (overrides `sort.by`) |
| `--reverse` | Reverse the selected sort's default direction (overrides `sort.reverse`) |
| `--columns <list>` | Comma-separated built-in or plug-in column IDs to show (overrides `columns`; must include `name`) |
| `-v`, `--version` | Print the version and exit |
| `--help` | Show command-line help |

## Keyboard shortcuts

| Key | Action |
| --- | --- |
| `↑` / `↓` | Move the selection; also navigate search results |
| `j` / `k` | Move down / up when not searching |
| `Enter` | Open a directory, or ask before opening a file |
| `Tab` | Follow the selected symlink (file links navigate to the target's parent) |
| `y` / `Y` | Copy the selected entry's name / absolute path to the clipboard |
| `Space` | Preview the selected file or directory in Quick Look (macOS; not while searching) |
| `Backspace` | Go to the parent directory and select the directory you left; while searching, delete the last query character and exit search when empty |
| `.` | Toggle files and directories whose names start with a dot (shown at launch) |
| `/` | Start a live search in the current directory |
| `Ctrl+T` | Toggle between the current directory and all subdirectories during a search |
| `Esc` | Clear and exit search; otherwise close help |
| `n` / `d` / `t` / `s` | Sort by name / displayed date / type / size |
| `c` / `m` | Use creation / modification dates |
| `r` | Reverse the current sort order |
| `Ctrl+R` | Clear the directory size cache and reload the current directory |
| `v` | Open temporary column selection |
| `u` | Temporarily toggle the summary line |
| `?` | Toggle help |
| `q` / `Ctrl+C` | Quit |

During search, printable keys are added to the query instead of triggering
their usual shortcuts. Search does not require confirmation: results update as
you type, and `Enter` can be used immediately. Opening a directory ends the
search. Searches include subdirectories by default. `Ctrl+T` immediately
applies the other scope to the current query. Each new search starts with the
configured scope. Use the arrow keys or click a row to select it.

Creation dates are shown when the operating system and filesystem provide
them; otherwise the date cell displays `—`. Unreadable entries are marked and
their errors are shown in the status line when selected.

## Configuration

`lx` works out of the box and needs no configuration file; you only need one
if you want to override the defaults permanently. Temporary changes to the
columns and sorting are available at any time without a configuration file.

`lx` reads `~/.config/lx/config.yml` on macOS and Linux, or
`%USERPROFILE%\.config\lx\config.yml` on Windows, if it exists. Create the
directory and file yourself; omitted settings use the defaults shown below.
Invalid YAML or unsupported values are reported before the TUI starts.
Explicit `--sort` and `--reverse` flags override their matching config values.

```yaml
# sort.by: name, modified, type, or size; sort.date: modified or creation.
# sort.reverse is a boolean and defaults to false.
sort:
  by: name
  date: modified
  reverse: false

# Ordered columns; include name and use distinct values from:
# name, size, modified, creation, type, rights, owner.
columns:
  - name
  - size
  - modified

# Set false to disable recursive directory sizes even when Size is shown.
# Defaults to true; when omitted or true, sizes are loaded only if Size is selected.
directory-size: true

# Set false to start each search in the current directory only.
# Ctrl+T temporarily switches scope while searching.
search:
  recursive: true

# Hide files or directories from the list view by exact name only.
# No wildcards and no paths, just full file or directory names with their
# extension. An empty list shows everything. Ignored entries still count
# toward directory sizes and the summary. For example, to hide the
# macOS .DS_Store files:
# ignored_entries:
#   - .DS_Store

# Custom date format for the Creation and Modified columns, written in the
# common pattern notation: e.g. yyyy-MM-dd HH:mm (default), DD.MM.YYYY HH:mm,
# EEEE, MMMM d, yyyy, or M/d/yy h:mm a. Patterns are matched
# case-insensitively except for M (month), m (minute), and S (fraction of
# second). Invalid patterns silently fall back to the default format.
date-format: yyyy-MM-dd HH:mm

# Set true to render dates from today and yesterday as "Today, 05:06" and
# "Yesterday, 05:06", like the macOS Finder. When the configured date format
# contains an "a" field, the relative times use AM/PM instead of the 24-hour
# clock. Defaults to false.
relative-format: false

# Ordered status actions and literal text/separators. Available actions:
# search, sort, date, reverse, open, parent, help, quit,
# columns, reload, summary, copy.
status:
  - search
  - " · "
  - sort
  - " · "
  - date
  - " · "
  - reverse
  - " | "
  - open
  - " · "
  - parent
  - " · "
  - help
  - " · "
  - quit

# Set enabled to true to show counts and total size; defaults to false.
summary:
  enabled: false

# Quick Look is macOS-only. Choose qlmanage, native, or none.
# Defaults to qlmanage; none disables Quick Look.
quicklook: qlmanage
```

The `qlmanage` backend may show a Dock icon and a `[DEBUG]` label, but does not
need Accessibility permission for the terminal. The native backend avoids
those `qlmanage` artifacts; macOS may require granting Accessibility access to
the terminal application in System Settings under Privacy & Security >
Accessibility. The native backend uses the experimental in-process Quick Look
panel helper (launched as a separate `lx` process) and may be less reliable on
some macOS versions.

The available columns are `name`, `size`, `modified`, `creation`, `type`,
`rights`, and `owner`. The list order is the display order, must contain
distinct values, and must include `name`; any number of the other columns may
be omitted. Additional columns are shown when the terminal is wide enough; the
first three configured columns remain visible at narrower widths. `type`
shows `DIR` for directories and a file's extension otherwise. `rights` shows
the file mode (and `@` for extended attributes on macOS); `owner` shows the
account name when available.

## Plug-ins

Plug-ins are plain YAML files that add columns and hotkeys. lx loads every
`.yml`/`.yaml` file from `~/.config/lx/plug-ins/` (the folder name is matched
case-insensitively); rename a file to another extension, for example
`zip.yml.off`, to disable it. Plug-in columns are off by default and can be
added to the `columns` list above, passed to `--columns`, or toggled in the
columns dialog (`v`). Plug-in hotkeys act on the selected entry and appear in
the help (`?`). Four examples ship in the repository's `plug-ins/` directory:
`zip.yml` adds `z` to create ZIP files and `Z` (Shift+Z) to extract supported
archive formats, `md5.yml` adds an
optional MD5 column, `git.yml` adds an optional column with each entry's
git status, and `lines.yml` demonstrates a command-based column that counts
lines. Plug-ins can declare `variables:` with defaults that you override per
plug-in from `config.yml` (`plugins:` key), so a shipped plug-in can be tuned
without editing its file. Hotkeys can ask for a value (`input:`), require a
confirmation, chain several commands, and run only for files or directories.
Commands can select an operating system, receive entry data in environment
variables and format column output. The Git and MD5 examples require Python 3
(MD5 requires Python 3.11 or newer); the Git example also requires Git.
Plug-ins can list mandatory and optional command-line dependencies; the plug-in
store shows missing required tools and available optional tools.
The format and trust model are documented in
[`plug-ins/Plug-ins.md`](plug-ins/Plug-ins.md).

Instead of copying files by hand, `lx --install-plug-ins` connects to the
plug-in catalog in the repository (like `--update` does for lx itself),
lists every catalog plug-in with a checkbox, and pre-checks the ones already
installed. Unchecking an installed plug-in renames it to `.yml.off`, checking
a new one downloads it into `~/.config/lx/plug-ins/`. `lx --update-plug-ins`
compares the installed plug-ins' versions with the catalog and offers an
update only where the remote version is newer.

The `date-format` setting customizes how the `modified` and `creation` columns
render dates. Supported pattern fields are `yyyy`/`yy` (year), `MMMM`/`MMM`/
`MM`/`M` (month name, short name, 2-digit, numeric), `EEEE`/`EEE` (weekday
name/short), `dd`/`d` (day), `HH`/`hh`/`h` (hour), `mm`/`m` (minutes),
`ss`/`s` (seconds), `a` (AM/PM), `SSS` (milliseconds), `zzz` (time zone
abbreviation), and `XXX` (offset such as `+01:00`). Hour fields render the
24-hour clock unless the pattern also contains an `a` field, which selects the
12-hour clock. Literal text can be written directly or quoted with single
quotes (`'at'`); an unterminated quote or a pattern without any date or time
field is invalid and silently uses the default format. A configured format is
rendered as specified regardless of the column width and may be truncated on
narrow terminals.

With `relative-format` enabled, files and directories dated today or yesterday
show `Today, 05:06` and `Yesterday, 05:06` (or `Today, 5:06 AM` when the
configured date format contains an `a` field); all other dates keep the
configured or default format. Relative labels use the local calendar day.

The `status` list is also ordered. Its special entries are `search`, `sort`,
`date`, `reverse`, `open`, `parent`, `help`, `quit`, `columns`, `reload`, and
`summary`; any other string is rendered literally, so custom separators and
text can be inserted. This changes the status-line display only, not the
actual keyboard shortcuts. The default status line does not include `columns`,
`reload`, or `summary`. Set `status: []` to hide the default status text.

The `ignored_entries` list hides matching files and directories from the list
view and from `--print`; you cannot navigate into an ignored directory. Only
plain, complete file or directory names are supported — no wildcards and no
absolute or relative paths — and an empty list disables the feature. Ignored
entries remain part of the loaded directory: recursive directory sizes, the
summary counts, and the summary total size are unaffected.

When `summary.enabled` is `true`, `lx` shows direct directory/file counts and
the total size above the status line. With a search active, the summary covers
only the matching entries. Directory sizes are recursive. Press `u` during a
session to temporarily toggle the summary. Changes to the summary, columns,
sorting, and date source are not saved when quitting.

Press `.` outside search to show or hide dotfiles and dot-directories for the
rest of the session. Hidden dot-directories are skipped in recursive searches,
and `ignored_entries` still applies. The summary for the unfiltered directory
and its recursive size calculations continue to include dotfiles.

Recursive directory sizes are loaded only while the `size` column is selected;
when it is hidden, directories sort as size zero if sorting by size. With
`directory-size: false`, directory Size cells show `-` even when the column is
selected. File sizes are always available. The first size calculation caches
the totals for every subdirectory it scans. Moving between directories reuses
those totals during the current session. After files change on disk, press
`Ctrl+R` outside search to clear the session cache and recount the current
listing. Other directories are measured again when needed.

## Release checks

GitHub Actions runs the Go tests and checks the executable from Command Prompt
and PowerShell on Windows. The Release workflow runs these same checks on the
tagged commit before publishing downloads. The Windows workflow also runs
automatically on branch pushes and pull requests.

Drag across text in the title, status, or help lines to select and copy it
to the clipboard when the mouse button is released. Clicking an entry selects it.
For native terminal selection, turn off mouse reporting in the terminal; in
Apple Terminal, Command-R toggles it. Turn it back on for entry clicks.
