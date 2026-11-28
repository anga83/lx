# lx

`lx` is an interactive, three-column file browser for the terminal. It shows
hidden entries by default, displays recursive file sizes for directories, and
supports sorting by name, modification time, extension, or size.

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
| `--help` | Show command-line help |

Keyboard controls: `↑`/`↓` or `j`/`k` move the selection; `Enter` opens a
directory; `Backspace` goes to its parent; `n`, `m`, `t`, and `s` select
name, modification date, type, and size sorting; `r` reverses the order;
`Ctrl+R` reloads; `?` toggles help; `q` quits.

Directory sizes sum regular files recursively without following symlinks.
Unreadable entries are marked and their errors are shown in the status line
when selected.
