# lx

`lx` is an interactive, three-column file browser for the terminal.

![Screenshot](./boron.png)

## Features

- Shows hidden files and directories by default.
- Displays recursive directory sizes without following symlinks.
- Sorts by name, modified or creation date, extension, and size; supports
  reversing the sort order.
- Shows file dates when available and reports errors for unreadable entries.
- Opens directories in the browser and asks before opening files with the
  system default application.
- Filters the current directory live with `/`: plain text matches a
  case-insensitive substring, while glob patterns such as `*.pdf` match
  filenames case-insensitively.

## Requirements

- Go 1.23 or newer

## Build and run

```sh
go build -o lx .
./lx [flags] [directory]
```

The current directory is used when no directory argument is provided.

| Flag | Description |
| --- | --- |
| `--sort <mode>` | Initial sort: `name`, `modified`, `type`, or `size` (default: `name`) |
| `--reverse` | Reverse the selected sort's default direction |
| `-v`, `--version` | Print the version and exit |
| `--help` | Show command-line help |

## Keyboard shortcuts

| Key | Action |
| --- | --- |
| `↑` / `↓` | Move the selection; also navigate search results |
| `j` / `k` | Move down / up when not searching |
| `Enter` | Open a directory, or ask before opening a file |
| `Backspace` | Go to the parent directory; while searching, delete the last query character and exit search when empty |
| `/` | Start a live search in the current directory |
| `Esc` | Clear and exit search; otherwise close help |
| `n` / `d` / `t` / `s` | Sort by name / displayed date / type / size |
| `c` / `m` | Use creation / modification dates |
| `r` | Reverse the current sort order |
| `Ctrl+R` | Reload the current directory |
| `?` | Toggle help |
| `q` / `Ctrl+C` | Quit |

During search, printable keys are added to the query instead of triggering
their usual shortcuts. Search does not require confirmation: results update as
you type, and `Enter` can be used immediately. Opening a directory ends the
search. Clicking a row selects it.

Creation dates are shown when the operating system and filesystem provide
them; otherwise the date cell displays `—`. Unreadable entries are marked and
their errors are shown in the status line when selected.
