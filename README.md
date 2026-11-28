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

## Releases

Push a version tag such as `v1.0.0` to automatically create a GitHub Release
with compressed binaries and SHA-256 checksums for macOS arm64, Linux amd64,
and Linux arm64. To build an existing tag, run the `Release` workflow manually
from the Actions tab and enter the tag.

| Flag | Description |
| --- | --- |
| `--sort <mode>` | Initial sort: `name`, `modified`, `type`, or `size` (default: `name`) |
| `--reverse` | Reverse the selected sort's default direction |
| `--help` | Show command-line help |

Keyboard controls: `↑`/`↓` or `j`/`k` move the selection; clicking a row
selects it; `Enter` opens a directory or asks before opening a file with the
system default application; `Backspace` goes to the parent directory; `n`,
`d`, `t`, and `s` select name, displayed date, type, and size sorting; `c`
selects creation dates and `m` selects modification dates; `r` reverses the
order; `Ctrl+R` reloads; `?` toggles help; `q` quits.

Directory sizes sum regular files recursively without following symlinks.
Creation dates are shown when the operating system and filesystem provide
them; otherwise the date cell displays `—`. Unreadable entries are marked and
their errors are shown in the status line when selected.
