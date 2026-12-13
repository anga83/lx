# Writing lx plug-ins

A plug-in is a single YAML file. To activate it, put it into
`~/.config/lx/plug-ins/` (the folder name is case-insensitive). Only files
ending in `.yml` or `.yaml` are loaded; rename a file to anything else (for
example `zip.yml.off`) to disable it, and keep documentation such as this file
in the same folder. lx fails to start with a clear error message if a plug-in
file is invalid, so agents should validate the YAML before delivering it.

A plug-in may define columns, hotkeys, or both. Column ids and hotkey keys
must not collide with built-ins or with each other: duplicate columns abort
the start with an error, while a hotkey that is already used by a built-in
key or another plug-in is skipped and reported as a warning in the status
line (until the first keypress); the rest of the plug-in still loads.

## Installing plug-ins from the repository

`lx --install-plug-ins` downloads `plug-ins/catalog.yml` from the
repository's main branch (the same remote the self-update uses), fetches
every listed plug-in to read its name, version, and description, and opens a
checkbox dialog like the columns dialog (`v`): keys `1`–`9` and `a`–`z`
toggle a plug-in, `Enter` applies, `Esc` cancels. Plug-ins already on disk
start checked; unchecking one renames it to `.yml.off` (overwriting an
existing `.yml.off`), checking a disabled one moves the `.yml.off` copy back,
and checking a new one downloads it into `~/.config/lx/plug-ins/`.
`lx --update-plug-ins` compares the installed plug-ins' `version:` tags with
the catalog and offers a download only where the remote version number is
newer; disabled (`.yml.off`) plug-ins are updated in place and stay disabled.

To publish a plug-in in the catalog, add it to this directory and list its
file name in `plug-ins/catalog.yml` — the catalog only names files, the
metadata comes from the plug-in files themselves.

## Schema

```yaml
name: my-plugin        # optional, defaults to the file name without extension
version: v0.1          # optional free-form version tag, shown in error messages
description: One line  # optional

dependencies:           # optional, commands used by this plug-in
  mandatory: [zip]      # required for the main feature; missing tools are noted in the store
  optional: [unzip, 7z] # extra tools enable additional formats/features

variables:             # optional, see "Variables" below
  hash-length: "8"     # defaults, overridable from config.yml

columns:
  - id: mycolumn       # required, [a-z0-9_-]+, must not be a built-in column
    header: MYCOLUMN   # optional, defaults to the uppercased id
    value: md5         # required, one of: md5, sha1, sha256, git, command
    command: wc -l < "$LX_PATH"  # command fallback for value: command
    command_by_os:             # optional platform-specific override
      windows: echo example
    format: "Commit: {value}" # optional output template
    replace:                   # optional Go regular expression substitution
      pattern: "^old"
      with: "new"
    prefix: "["                # optional
    suffix: "]"                # optional
    truncate: 7        # optional int: show only the first N hash characters
    width: 32          # optional int: fixed column width, auto-sized if omitted

hotkeys:
  - key: z             # required, must not be a built-in key or another
                       # plug-in's key; conflicts are skipped with a warning
    description: zip selection  # optional, shown in the help and status line
    command: zip -r "{name}.zip" "{name}"  # required (or commands: below),
                       # run through sh -c (cmd /c on Windows)
    command_by_os:     # optional override for the selected OS
      windows: echo example
    commands:          # optional alternative to command: steps run
      - mkdir -p out   # sequentially in the browsed directory and the first
      - cp "{name}" out/  # failing step aborts the list
    input: Branch name # optional: ask for a value first; it expands as
                       # {input} in the command(s)
    confirm: true      # optional: require a y/n confirmation before running
    if: dir            # optional: only run for files ("file") or
                       # directories ("dir")
    shell: pwsh -NoProfile -Command  # optional interpreter override
    reload: true       # optional, re-read the directory after the command succeeds
```

## Command-based column values

`value: command` turns any shell command into a column — the same mechanism as
hotkeys, but for values. lx runs the command once per entry during the
directory load (at most eight commands at once across directory loads, with a 5-second per-command timeout), trims the
output, and shows it in the column. The `{path}`, `{name}`, and `{dir}`
placeholders expand like in hotkey commands; the command runs in the browsed
directory. Empty output renders as `—`; a failed or killed command renders as
`ERR`, except that output is still shown when the command printed a value
before exiting non-zero (so value-printing commands like `grep -c` work).

```yaml
name: lines
version: v0.1
columns:
  - id: lines
    header: LINES
    value: command
    command: wc -l < "$LX_PATH"
    width: 7
```

**Trust:** a plug-in with `value: command` or a hotkey runs commands you chose
to install — treat installing one exactly like copy-pasting a shell alias.
Read the YAML before activating it.

## Variables

A plug-in can declare variables with defaults in a `variables:` map and use
them as `{name}` placeholders in column headers, column commands, and hotkey
commands. Variable names follow the column id rules (lowercase letters,
digits, dashes, underscores) and must not be `path`, `name`, or `dir`, which
stay reserved for the per-entry placeholders. Substitution happens when lx
loads the configuration, before the per-entry placeholders expand; anything
that is not a declared variable — including shell brace expressions such as
`awk '{print $1}'` — is left untouched.

Users tune a plug-in without editing its file, from `config.yml` under a
`plugins:` key. Plain YAML scalars work as well as quoted strings:

```yaml
plugins:
  my-plugin:
    variables:
      hash-length: 8
```

An override for an unknown plug-in or an unknown variable does not abort the
start (a plug-in can be disabled while its config block stays behind); it is
reported as a warning in the status line and ignored.

```yaml
name: zip
version: v0.2
variables:
  compression: "9"
hotkeys:
  - key: z
    description: zip selection
    command: zip -{compression} -r "{name}.zip" "{name}"
    reload: true
```

## Hotkey ergonomics

Beyond a plain `command:`, a hotkey can ask, guard, chain, and switch the
interpreter:

- `input: <prompt>` asks for a value before running; the typed value expands
  as `{input}` in the command or command list — quote it yourself, like the
  other placeholders. `Enter` runs, `Esc` cancels.
- `confirm: true` asks `Run "<description>"?` first: `y`/`Enter` runs,
  `n`/`Esc` cancels. With both `confirm:` and `input:`, lx asks first and
  then prompts for the value.
- `commands:` is a list of steps run sequentially in the browsed directory;
  the first failing step aborts the list and the error names it
  (`step 2: ...`). Use either `command:` or `commands:`, not both.
- `if: file` or `if: dir` runs the hotkey only for files or directories; on
  the other kind the status line shows a hint instead of running it.
- `shell:` overrides the interpreter: the string is split on spaces and the
  command is passed as its single final argument — for example
  `shell: pwsh -NoProfile -Command` on Windows. The default is `sh -c` on
  Unix-like systems and `cmd /c` on Windows.
- Plug-in variables (see above) are substituted into `command:`, `commands:`,
  and the `input:` prompt text.
- `dependencies:` documents command-line tools used by the plug-in. `mandatory`
  lists tools required by its main feature; `optional` lists tools that add
  formats or extra capabilities. The plug-in store reports missing mandatory
  tools and which optional tools are available. Commands still select tools
  at runtime, so the metadata does not install or block plug-ins.

The shipped `zip` plug-in uses `z` to create a ZIP archive and `Z` (Shift+Z)
to extract an archive into a sibling folder. Creating ZIP archives requires
`zip` on Unix-like systems; extraction uses available tools in this order as
appropriate for the format: `unzip`, `unrar`, `7z`/`7zz`, `unar`, `bsdtar`, or
`tar`. On Windows, PowerShell handles ZIP files, while `7z`/`7zz` and `tar`
support additional formats.

## Semantics

- Column values are computed per directory load, in the background. Hash
  values are computed by content; directories show `-`; unreadable files show
  `ERR`. Command-based columns (`value: command`) run once per entry with a
  5-second timeout and show the trimmed stdout (see above).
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
- Plug-in variables are resolved once when the configuration loads — defaults
  from the plug-in's `variables:` map, overridden per plug-in by the
  `plugins:` key in `config.yml` — and substituted into column headers,
  column commands, and hotkey commands before the per-entry placeholders
  expand.
- In a hotkey command, `{path}` expands to the entry's full path, `{name}` to
  its file name, and `{dir}` to the browsed directory. The command runs in the
  browsed directory. Legacy placeholders are substituted into shell code; use the environment variables below for untrusted names and input.
- `reload: true` refreshes the listing after the command succeeds, for
  commands that create, change, or delete files.
- Hotkey commands run with the user's shell or the hotkey's `shell:` override.
  `input:` and `confirm:` prompts happen in the status line. Keep commands
  non-interactive; there is no multi-select in this version.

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

## Command environment and output formatting

Every command receives `LX_PATH` (absolute entry path), `LX_NAME` (entry name),
`LX_DIR` (absolute directory) and `LX_INPUT` (hotkey input, otherwise empty).
Each declared variable is also exposed as `LX_VAR_` followed by the uppercase
hexadecimal UTF-8 bytes of its name: `greeting` is
`LX_VAR_6772656574696E67`. The resolved configuration override is used. Refer
to these values through the shell's environment syntax, such as `"$LX_PATH"`
in POSIX shells or `$env:LX_PATH` in PowerShell. Use an appropriate shell;
Windows cmd expansion can interpret special characters even inside quotes.
Legacy `{path}`, `{name}`, `{dir}`, `{input}` and variable substitutions insert
text into shell code and should only be used with trusted values.

`command_by_os` maps `darwin`, `linux`, and `windows` to command strings. The
matching command overrides `command`; the latter is the fallback on other
platforms. With no matching command or fallback, the action reports an error.
For hotkeys, `command_by_os` cannot be combined with `commands`.

Command column output is trimmed; nonempty output is transformed by `replace`
(Go regular expression `pattern` and replacement `with`), then `format`
(replacing `{value}`), then `prefix` and `suffix`, then `truncate` Unicode
characters. Empty output and command errors retain their usual placeholders.

The Git example requires Git and Python 3; MD5 requires Python 3.11 or newer.
On Windows both use the Python launcher (`py -3`). Each cell starts a process,
so enabling these columns can slow down large directories. Older built-in value
types remain supported for existing plug-ins.
