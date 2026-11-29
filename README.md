# lx

`lx` is an interactive, three-column file browser for the terminal. It shows
hidden entries by default, displays recursive file sizes for directories, and
supports sorting by name, date, extension, or size.
Directories are marked with a subtle `›` before their names.

![Screenshot](./boron.png)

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

Keyboard controls: `↑`/`↓` or `j`/`k` move the selection; clicking a row
selects it; `Enter` opens a directory or asks before opening a file with the
system default application; `Backspace` goes to the parent directory; `/`
starts a live search in the current directory. Plain text matches any part of
a name case-insensitively; glob patterns such as `*.pdf` match filenames
case-insensitively. Type to filter without confirming; arrow keys and `Enter`
remain available to navigate results. While searching, `Backspace` removes the
last query character and exits search when the query becomes empty; `Esc`
clears the filter immediately. Opening a directory ends the search. Outside
search, `n`, `d`, `t`, and `s` select name, displayed date, type, and size
sorting; `c` selects creation dates, `m` modification dates, and `r` reverses
the order. `Ctrl+R` reloads; `?` toggles help; `q` quits.
Printable shortcut keys are treated as search input while searching; `Ctrl+C`
still quits.

Directory sizes sum regular files recursively without following symlinks.
Creation dates are shown when the operating system and filesystem provide
them; otherwise the date cell displays `—`. Unreadable entries are marked and
their errors are shown in the status line when selected.
