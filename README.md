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
- Displays symbolic links in light blue. Press `Tab` on a link to follow it;
  the temporary `← return to symlink location` row returns and restores selection.
- On macOS, press `Space` to preview the selected file or directory in Quick
  Look without leaving `lx`.
- Filters the current directory live with `/`: plain text matches a
  case-insensitive substring, while glob patterns such as `*.pdf` match
  filenames case-insensitively.
- Prints a non-interactive directory listing with `--print` (or `-p`) when you
  want the column view without starting the browser, for example in scripts.
- Hides configured files and directories such as `.DS_Store` via
  `ignored_entries` in the configuration file.

## Build and run

```sh
go build -o lx .
./lx [flags] [directory]
```

The current directory is used when no directory argument is provided.

Windows release downloads contain `lx.exe` for amd64 and arm64. The same
executable works in Command Prompt and PowerShell. From the directory
containing the executable:

```powershell
.\lx.exe --version
.\lx.exe C:\Users\Alice\Documents
```

In Command Prompt, use `.\lx.exe` from that directory, or `lx.exe` if its
directory is on `PATH`:

```bat
.\lx.exe --version
lx.exe C:\Users\Alice\Documents
```

| Flag | Description |
| --- | --- |
| `-p`, `--print` | Print the directory listing non-interactively and exit |
| `--sort <mode>` | Initial sort: `name`, `modified`, `type`, or `size` (overrides `sort.by`) |
| `--reverse` | Reverse the selected sort's default direction (overrides `sort.reverse`) |
| `-v`, `--version` | Print the version and exit |
| `--help` | Show command-line help |

## Keyboard shortcuts

| Key | Action |
| --- | --- |
| `↑` / `↓` | Move the selection; also navigate search results |
| `j` / `k` | Move down / up when not searching |
| `Enter` | Open a directory, or ask before opening a file |
| `Tab` | Follow the selected symlink (file links navigate to the target's parent) |
| `Space` | Preview the selected file or directory in Quick Look (macOS; not while searching) |
| `Backspace` | Go to the parent directory; while searching, delete the last query character and exit search when empty |
| `/` | Start a live search in the current directory |
| `Esc` | Clear and exit search; otherwise close help |
| `n` / `d` / `t` / `s` | Sort by name / displayed date / type / size |
| `c` / `m` | Use creation / modification dates |
| `r` | Reverse the current sort order |
| `Ctrl+R` | Reload the current directory |
| `v` | Open temporary column selection |
| `u` | Temporarily toggle the summary line |
| `?` | Toggle help |
| `q` / `Ctrl+C` | Quit |

During search, printable keys are added to the query instead of triggering
their usual shortcuts. Search does not require confirmation: results update as
you type, and `Enter` can be used immediately. Opening a directory ends the
search. Clicking a row selects it.

Creation dates are shown when the operating system and filesystem provide
them; otherwise the date cell displays `—`. Unreadable entries are marked and
their errors are shown in the status line when selected.

## Configuration

`lx` reads `~/.config/lx/config.yml` on macOS and Linux, or
`%USERPROFILE%\.config\lx\config.yml` on Windows, if it exists. Create the
directory and file yourself; omitted settings use the defaults shown below.
Invalid YAML or unsupported values are reported before the TUI starts.
Explicit `--sort` and `--reverse` flags override their matching config values.
Quick Look is macOS-only; its backend setting is at the end of the example.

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

# Hide files or directories from the list view by exact name only.
# No wildcards and no paths, just full file or directory names with their
# extension. An empty list shows everything. Ignored entries still count
# toward directory sizes and the summary. For example, to hide the
# macOS .DS_Store files:
# ignored_entries:
#   - .DS_Store

# Ordered status actions and literal text/separators. Available actions:
# search, sort, date, reverse, open, parent, help, quit,
# columns, reload, summary.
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
only the matching entries. Directory sizes are recursive; the summary adds
the sizes of the visible entries. Press `u` during a session to temporarily
toggle the summary; changes to the summary, columns, sorting, and date source
are not saved when quitting.

Recursive directory sizes are loaded only while the `size` column is selected.
When it is hidden, directory sizes are not computed (and directories sort as
size zero if sorting by size). Set `directory-size: false` to disable recursive
directory sizing even when the column is selected; directory Size cells then
show `-`. File sizes are always available. The default is `true`, preserving
the usual recursive sizes when `size` is selected.

## Requirements

- Go 1.24 or newer

## Release notes

Major and minor releases use curated entries from `CHANGELOG.md`; patch
releases use GitHub's automatically generated release notes.
