# Writing lx plug-ins

A plug-in is a single YAML file. To activate it, put it into
`~/.config/lx/plug-ins/` (the folder name is case-insensitive). Only files
ending in `.yml` or `.yaml` are loaded; rename a file to anything else (for
example `zip.yml.off`) to disable it, and keep documentation such as this file
in the same folder. lx fails to start with a clear error message if a plug-in
file is invalid, so agents should validate the YAML before delivering it.

A plug-in may define columns, hotkeys, or both. Column ids and hotkey keys
must not collide with built-ins or with each other.

## Schema

```yaml
name: my-plugin        # optional, defaults to the file name without extension
description: One line  # optional

columns:
  - id: mycolumn       # required, [a-z0-9_-]+, must not be a built-in column
    header: MYCOLUMN   # optional, defaults to the uppercased id
    value: md5         # required, one of: md5, sha1, sha256, git
    truncate: 7        # optional int: show only the first N hash characters
    width: 32          # optional int: fixed column width, auto-sized if omitted

hotkeys:
  - key: z             # required, must not be a built-in key
    description: zip selection  # optional, shown in the help and status line
    command: zip -r "{name}.zip" "{name}"  # required, run through sh -c (cmd /c on Windows)
    reload: true       # optional, re-read the directory after the command succeeds
```

## Semantics

- Column values are computed per directory load, in the background. Files are
  hashed by content; directories show `-`; unreadable files show `ERR`.
- `value: git` shows each entry's git status: `mod` (modified in the working
  tree), `stg` (staged changes), `new` (untracked), `ign` (ignored), or `ok`
  (unchanged, i.e. committed in the current state). Outside a git repository
  every row shows `-`.
  Directories aggregate the most significant status of their contents. The
  status is gathered once per directory load via `git status --porcelain`;
  git must be on PATH.
- Columns are off by default. Enable one by adding its id to `columns` in
  `~/.config/lx/config.yml`, or toggle it in the columns dialog (`v`).
- Hotkeys act on the currently selected entry and are ignored while loading,
  in search mode, or when no entry is selected.
- In a hotkey command, `{path}` expands to the entry's full path, `{name}` to
  its file name, and `{dir}` to the browsed directory. The command runs in the
  browsed directory. Quote placeholders yourself, as in the example above.
- `reload: true` refreshes the listing after the command succeeds, for
  commands that create, change, or delete files.
- Hotkey commands run with the user's shell; there is no multi-select and no
  input dialog in this version. Keep commands non-interactive.

## Minimal examples

Zip the selected entry (hotkey `z`):

```yaml
name: zip
hotkeys:
  - key: z
    description: zip selection
    command: zip -r "{name}.zip" "{name}"
    reload: true
```

SHA-256 column truncated to 8 characters (enable `sha256` in your config's
`columns` list):

```yaml
name: sha256
columns:
  - id: sha256
    header: SHA256
    value: sha256
    truncate: 8
```
