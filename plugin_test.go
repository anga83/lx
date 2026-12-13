package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLoadPluginFileParsesColumnsAndHotkeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.yml")
	content := `name: demo
description: demo plug-in
columns:
  - id: demo
    header: DEMO
    value: sha256
    truncate: 8
    width: 12
hotkeys:
  - key: z
    description: demo action
    command: touch "{name}.done"
    reload: true
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	plug, _, err := loadPluginFile(path)
	if err != nil {
		t.Fatalf("loadPluginFile: %v", err)
	}
	if plug.name != "demo" || plug.description != "demo plug-in" {
		t.Fatalf("plug-in metadata = %q/%q", plug.name, plug.description)
	}
	if len(plug.columns) != 1 || len(plug.hotkeys) != 1 {
		t.Fatalf("plug-in = %#v", plug)
	}
	column := plug.columns[0]
	if column.id != "demo" || column.header != "DEMO" || column.value != pluginValueSHA256 ||
		column.truncate != 8 || column.width != 12 {
		t.Fatalf("column = %#v", column)
	}
	hotkey := plug.hotkeys[0]
	if hotkey.key != "z" || hotkey.description != "demo action" || hotkey.reload != true {
		t.Fatalf("hotkey = %#v", hotkey)
	}
	if !strings.Contains(hotkey.command, "{name}") {
		t.Fatalf("hotkey command = %q", hotkey.command)
	}
}

func TestLoadPluginFileDefaultsAndTruncateOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bare.yaml")
	content := `columns:
  - id: bare
    value: md5
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	plug, _, err := loadPluginFile(path)
	if err != nil {
		t.Fatalf("loadPluginFile: %v", err)
	}
	if plug.name != "bare" {
		t.Fatalf("name = %q, want the file name", plug.name)
	}
	if len(plug.columns) != 1 {
		t.Fatalf("columns = %#v", plug.columns)
	}
	column := plug.columns[0]
	if column.header != "BARE" || column.truncate != 0 || column.width != 0 {
		t.Fatalf("column = %#v, want derived header and unset truncate/width", column)
	}
}

func TestLoadPluginFileRejectsInvalidPlugIns(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown field", "columns:\n  - id: a\n    value: md5\n    bogus: 1\n", "field bogus not found"},
		{"bad value type", "columns:\n  - id: a\n    value: crc32\n", "value must be one of"},
		{"builtin column", "columns:\n  - id: size\n    value: md5\n", "built-in column"},
		{"bad id", "columns:\n  - id: Has Space\n    value: md5\n", "lowercase letters"},
		{"negative truncate", "columns:\n  - id: a\n    value: md5\n    truncate: -1\n", "truncate"},
		{"invalid dependency path", "dependencies:\n  mandatory: [/usr/bin/zip]\n", "must be a command name"},
		{"duplicate dependency", "dependencies:\n  mandatory: [zip]\n  optional: [zip]\n", "listed as both or repeated"},
		{"missing command", "hotkeys:\n  - key: z\n    description: nothing\n", "command is required"},
		{"duplicate column", "columns:\n  - id: a\n    value: md5\n  - id: a\n    value: md5\n", "duplicate column"},
		{"empty hotkey key", "hotkeys:\n  - key: \"\"\n    command: true\n", "key is required"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "broken.yml")
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := loadPluginFile(path); err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("loadPluginFile(%q) error = %v, want it to contain %q", test.content, err, test.wantErr)
			}
		})
	}
}

func TestComputePluginColumnValue(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	item := entry{name: "hello.txt", path: file}

	tests := []struct {
		value    string
		truncate int
		want     string
	}{
		{pluginValueMD5, 0, "5d41402abc4b2a76b9719d911017c592"},
		{pluginValueMD5, 7, "5d41402"},
		{pluginValueMD5, 99, "5d41402abc4b2a76b9719d911017c592"},
		{pluginValueSHA1, 0, "aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d"},
		{pluginValueSHA256, 8, "2cf24dba"},
	}
	for _, test := range tests {
		column := pluginColumn{id: "hash", value: test.value, truncate: test.truncate}
		if got := computePluginColumnValue(item, column, nil, "."); got != test.want {
			t.Errorf("computePluginColumnValue(%s, truncate=%d) = %q, want %q", test.value, test.truncate, got, test.want)
		}
	}

	directory := entry{name: "sub", path: filepath.Join(dir, "sub"), isDir: true}
	column := pluginColumn{id: "hash", value: pluginValueMD5}
	if got := computePluginColumnValue(directory, column, nil, "."); got != "-" {
		t.Errorf("directory value = %q, want \"-\"", got)
	}

	if got := computePluginColumnValue(entry{name: "gone", path: filepath.Join(dir, "gone")}, column, nil, "."); got != "ERR" {
		t.Errorf("missing file value = %q, want \"ERR\"", got)
	}
}

// Command-based column values run once per entry during the directory load;
// their trimmed stdout becomes the value. "echo" and "exit" behave the same
// under sh and cmd.exe, so the tests run on every platform.
func TestComputePluginCommandValue(t *testing.T) {
	column := pluginColumn{id: "demo", value: pluginValueCommand, command: "echo {name}"}
	item := entry{name: "hello.txt", path: "/tmp/hello.txt"}

	if got := computePluginColumnValue(item, column, nil, "."); got != "hello.txt" {
		t.Errorf("placeholder value = %q, want \"hello.txt\"", got)
	}

	column.command = "echo hello"
	if got := computePluginColumnValue(item, column, nil, "."); got != "hello" {
		t.Errorf("echo value = %q, want \"hello\"", got)
	}
	column.command = "echo {name} in {dir}"
	got := computePluginColumnValue(item, column, nil, ".")
	if got != "hello.txt in ." {
		t.Errorf("placeholder value = %q, want \"hello.txt in .\"", got)
	}
	column.command = "echo hello"
	column.truncate = 3
	if got := computePluginColumnValue(item, column, nil, "."); got != "hel" {
		t.Errorf("truncated value = %q, want \"hel\"", got)
	}
	column.truncate = 0

	column.command = "exit 0"
	if got := computePluginColumnValue(item, column, nil, "."); got != "—" {
		t.Errorf("empty output value = %q, want \"—\"", got)
	}
	column.command = "exit 1"
	if got := computePluginColumnValue(item, column, nil, "."); got != "ERR" {
		t.Errorf("failing command value = %q, want \"ERR\"", got)
	}

	// Parent and return rows never run commands.
	column.command = "echo hello"
	if got := computePluginColumnValue(entry{isParent: true}, column, nil, "."); got != "" {
		t.Errorf("parent value = %q, want empty", got)
	}
}

// The optional version tag is stored with the plug-in and identifies it in
// error messages.
func TestLoadPluginFileVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.yml")
	valid := "name: demo\nversion: v0.2\ndescription: demo plug-in\ncolumns:\n  - id: demo\n    value: command\n    command: echo {name}\n"
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _, err := loadPluginFile(path)
	if err != nil {
		t.Fatalf("loadPluginFile: %v", err)
	}
	if p.version != "v0.2" {
		t.Errorf("version = %q, want \"v0.2\"", p.version)
	}
	if _, _, err := loadPluginFile(path); err != nil {
		t.Errorf("valid plug-in must load: %v", err)
	}

	// Errors identify the plug-in with its version tag.
	invalid := "name: demo\nversion: v0.2\ncolumns:\n  - id: size\n    value: md5\n"
	if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = loadPluginFile(path)
	if err == nil || !strings.Contains(err.Error(), "demo v0.2") {
		t.Errorf("error %v should identify the plug-in as \"demo v0.2\"", err)
	}
}

func TestBuildPluginColumnCommand(t *testing.T) {
	if _, err := buildPluginColumn("demo", "", pluginValueCommand, "", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "command is required") {
		t.Errorf("command column without command = %v, want an error", err)
	}
	column, err := buildPluginColumn("demo", "DEMO", pluginValueCommand, "echo {path}", nil, nil)
	if err != nil {
		t.Fatalf("buildPluginColumn: %v", err)
	}
	if column.command != "echo {path}" {
		t.Errorf("command = %q, want \"echo {path}\"", column.command)
	}
	if _, err := buildPluginColumn("demo", "", pluginValueMD5, "echo hi", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "only valid") {
		t.Errorf("command on a hash column = %v, want an error", err)
	}
	if _, err := buildPluginColumn("demo", "", "awk", "", nil, nil); err == nil ||
		!strings.Contains(err.Error(), "value must be one of") {
		t.Errorf("unknown value type = %v, want an error", err)
	}
}

func TestComputePluginValuesCachesAllColumns(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	columns := []pluginColumn{
		{id: "md5", value: pluginValueMD5},
		{id: "sha1", value: pluginValueSHA1},
	}
	item := entry{name: "hello.txt", path: file}
	values := computePluginValues(item, columns, nil, ".")
	if values["md5"] != "5d41402abc4b2a76b9719d911017c592" {
		t.Errorf("md5 value = %q", values["md5"])
	}
	if values["sha1"] != "aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d" {
		t.Errorf("sha1 value = %q", values["sha1"])
	}
	if computePluginValues(item, nil, nil, ".") != nil {
		t.Error("computePluginValues without columns should return nil")
	}
}

func TestExpandHotkeyCommand(t *testing.T) {
	item := entry{name: "report.pdf", path: "/tmp/docs/report.pdf"}
	got := expandHotkeyCommand("zip -r \"{name}.zip\" \"{name}\" --dir {dir} --path {path}", item, "/tmp/docs")
	want := `zip -r "report.pdf.zip" "report.pdf" --dir /tmp/docs --path /tmp/docs/report.pdf`
	if got != want {
		t.Errorf("expandHotkeyCommand = %q, want %q", got, want)
	}
}

// copyCommand returns a shell command that copies src to dst on the current
// platform: cp on Unix-like systems, copy in the Windows cmd.
func copyCommand(src, dst string) string {
	if runtime.GOOS == "windows" {
		return `copy /y "` + src + `" "` + dst + `"`
	}
	return `cp "` + src + `" "` + dst + `"`
}

func TestRunPluginCommand(t *testing.T) {
	dir := t.TempDir()
	item := entry{name: "hello.txt", path: filepath.Join(dir, "hello.txt")}
	if err := os.WriteFile(item.path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	hotkey := pluginHotkey{command: copyCommand("{name}", "{name}.copy")}
	if err := runPluginCommand(hotkey, item, dir, ""); err != nil {
		t.Fatalf("runPluginCommand: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello.txt.copy")); err != nil {
		t.Fatalf("command did not create the copy: %v", err)
	}

	failing := pluginHotkey{command: `exit 3`}
	err := runPluginCommand(failing, item, dir, "")
	if err == nil || !strings.Contains(err.Error(), "3") {
		t.Errorf("failing command error = %v, want the command's exit status", err)
	}

	missing := pluginHotkey{command: `lx-plugin-definitely-not-on-path-xyz`}
	if err := runPluginCommand(missing, item, dir, ""); err == nil {
		t.Error("missing binary should fail")
	}
}

func TestLoadPluginsDirectoryHandling(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	// No plug-ins directory at all: no plug-ins, no error.
	plugins, _, err := loadPlugins()
	if err != nil || plugins != nil {
		t.Fatalf("loadPlugins without directory = %v, %v; want nil, nil", plugins, err)
	}

	// Case-insensitive directory name; only .yml/.yaml files load.
	dir := filepath.Join(home, ".config", "lx", "Plug-Ins")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("zip.yml", "hotkeys:\n  - key: z\n    description: zip\n    command: zip -r \"{name}.zip\" \"{name}\"\n")
	write("md5.yaml", "columns:\n  - id: md5\n    value: md5\n")
	write("disabled.yml.off", "columns:\n  - id: broken\n    value: not-a-value\n")
	write("README.md", "documentation")

	plugins, _, err = loadPlugins()
	if err != nil {
		t.Fatalf("loadPlugins: %v", err)
	}
	if len(plugins) != 2 {
		t.Fatalf("loadPlugins = %#v, want 2 plug-ins", plugins)
	}
	if plugins[0].name != "md5" || plugins[1].name != "zip" {
		t.Errorf("plug-ins = %q, %q; want md5, zip", plugins[0].name, plugins[1].name)
	}

	// A second plug-in reusing the md5 column is rejected.
	write("again.yml", "columns:\n  - id: md5\n    value: md5\n")
	if _, _, err := loadPlugins(); err == nil || !strings.Contains(err.Error(), "already defined") {
		t.Errorf("duplicate column error = %v, want \"already defined\"", err)
	}
}

func TestShippedDemoPlugInsAreValid(t *testing.T) {
	for _, name := range []string{"zip.yml", "md5.yml", "git.yml"} {
		plug, _, err := loadPluginFile(filepath.Join("plug-ins", name))
		if err != nil {
			t.Errorf("shipped plug-in %s: %v", name, err)
			continue
		}
		if len(plug.columns) == 0 && len(plug.hotkeys) == 0 {
			t.Errorf("shipped plug-in %s defines nothing", name)
		}
	}
}

func TestZipPlugInDeclaresDependenciesAndExtractionHotkey(t *testing.T) {
	plug, _, err := loadPluginFile(filepath.Join("plug-ins", "zip.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if plug.version != "v0.4" || !strings.Contains(plug.description, "extract") {
		t.Errorf("zip metadata = version %q description %q", plug.version, plug.description)
	}
	if !slices.Equal(plug.dependencies.Mandatory, []string{"zip"}) {
		t.Errorf("mandatory dependencies = %v, want [zip]", plug.dependencies.Mandatory)
	}
	wantOptional := []string{"unzip", "unrar", "7z", "7zz", "unar", "bsdtar", "tar"}
	if !slices.Equal(plug.dependencies.Optional, wantOptional) {
		t.Errorf("optional dependencies = %v, want %v", plug.dependencies.Optional, wantOptional)
	}
	var extract *pluginHotkey
	for i := range plug.hotkeys {
		if plug.hotkeys[i].key == "Z" {
			extract = &plug.hotkeys[i]
		}
	}
	if extract == nil || !extract.reload || extract.runOn != "file" || !strings.Contains(extract.description, "extract") {
		t.Fatalf("extract hotkey = %#v, want Z, file-only, reload-enabled extraction", extract)
	}
}

func TestZipPlugInExtractionSelectsAvailableTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tests the POSIX extraction command")
	}
	plug, _, err := loadPluginFile(filepath.Join("plug-ins", "zip.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var extract pluginHotkey
	for _, hotkey := range plug.hotkeys {
		if hotkey.key == "Z" {
			extract = hotkey
		}
	}

	bin := t.TempDir()
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	for _, tool := range []string{"unzip", "unrar", "7z", "tar"} {
		path := filepath.Join(bin, tool)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$LX_TEST_ARGS\"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LX_TEST_ARGS", argsFile)

	for _, test := range []struct {
		extension string
		tool      string
	}{
		{"zip", "unzip"},
		{"rar", "unrar"},
		{"7z", "7z"},
		{"tar.gz", "tar"},
	} {
		t.Run(test.extension, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "sample."+test.extension)
			if err := os.WriteFile(archive, []byte("archive"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runPluginCommand(extract, entry{name: filepath.Base(archive), path: archive}, filepath.Dir(archive), ""); err != nil {
				t.Fatalf("extract command: %v", err)
			}
			args, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(args), archive) {
				t.Errorf("%s did not receive archive path %q: %q", test.tool, archive, args)
			}
			if test.tool == "unzip" && !strings.Contains(string(args), "-n") {
				t.Errorf("unzip should avoid overwriting existing files: %q", args)
			}
			if _, err := os.Stat(strings.TrimSuffix(archive, "."+test.extension)); err != nil {
				t.Errorf("extraction destination was not created: %v", err)
			}
		})
	}
}

func TestGitStatusColumn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", "ignored.txt\n")
	write("tracked.txt", "one\n")
	write("sub/inner.txt", "inner\n")
	write("cleandir/f.txt", "clean\n")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init")
	git("add", ".gitignore", "tracked.txt", "sub/inner.txt", "cleandir/f.txt")
	git("-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-m", "init")

	// Worktree modification, a staged file, an untracked and an ignored one.
	write("tracked.txt", "one\ntwo\n")
	write("sub/inner.txt", "inner changed\n")
	write("staged.txt", "staged\n")
	write("untracked.txt", "new\n")
	write("ignored.txt", "hidden\n")
	git("add", "staged.txt")

	info := newGitInfo(dir)
	if !info.ok {
		t.Fatal("expected dir to be recognized as a git repository")
	}
	column := pluginColumn{id: "git", value: pluginValueGit}
	tests := []struct {
		name string
		item entry
		want string
	}{
		{"modified file", entry{name: "tracked.txt", path: filepath.Join(dir, "tracked.txt")}, "mod"},
		{"staged file", entry{name: "staged.txt", path: filepath.Join(dir, "staged.txt")}, "stg"},
		{"untracked file", entry{name: "untracked.txt", path: filepath.Join(dir, "untracked.txt")}, "new"},
		{"ignored file", entry{name: "ignored.txt", path: filepath.Join(dir, "ignored.txt")}, "ign"},
		{"clean file", entry{name: ".gitignore", path: filepath.Join(dir, ".gitignore")}, "ok"},
		{"directory aggregates", entry{name: "sub", path: filepath.Join(dir, "sub"), isDir: true}, "mod"},
		{"clean directory", entry{name: "cleandir", path: filepath.Join(dir, "cleandir"), isDir: true}, "ok"},
	}
	for _, test := range tests {
		if got := computePluginColumnValue(test.item, column, info, dir); got != test.want {
			t.Errorf("%s: git value = %q, want %q", test.name, got, test.want)
		}
	}

	// Outside a repository everything shows "-".
	plain := newGitInfo(t.TempDir())
	if plain.ok {
		t.Fatal("a plain temp directory must not be detected as a repository")
	}
	if got := computePluginColumnValue(entry{name: "x", path: filepath.Join(dir, "x")}, column, plain, dir); got != "-" {
		t.Errorf("git value outside a repository = %q, want \"-\"", got)
	}

	// Nil gitInfo (feature not requested) behaves like a non-repository.
	if got := computePluginColumnValue(entry{name: "x", path: filepath.Join(dir, "x")}, column, nil, dir); got != "-" {
		t.Errorf("git value with nil gitInfo = %q, want \"-\"", got)
	}
}

func TestConfigAcceptsPlugInColumns(t *testing.T) {
	plugins := []plugin{{name: "md5", columns: []pluginColumn{{id: "md5", header: "MD5", value: pluginValueMD5}}}}
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("columns: [name, md5]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path, plugins...)
	if err != nil {
		t.Fatalf("loadConfigFile: %v", err)
	}
	if len(config.columns) != 2 || config.columns[1] != "md5" {
		t.Fatalf("columns = %v, want [name md5]", config.columns)
	}
	if len(config.plugins) != 1 || config.plugins[0].name != "md5" {
		t.Fatalf("plugins = %#v, want the md5 plug-in", config.plugins)
	}
	if _, err := loadConfigFile(path); err == nil || !strings.Contains(err.Error(), "unknown column") {
		t.Errorf("without the plug-in the column must be rejected, got %v", err)
	}
}

// A missing or empty config.yml must not discard the loaded plug-ins: the
// early returns in loadConfigFile previously dropped them, which made plug-ins
// silently unusable on a fresh installation.
func TestLoadConfigFileKeepsPlugInsWithoutConfigFile(t *testing.T) {
	plugins := []plugin{
		{name: "md5", columns: []pluginColumn{{id: "md5", header: "MD5", value: pluginValueMD5}}},
		{name: "zip", hotkeys: []pluginHotkey{{key: "z", command: "zip -r x.zip x"}}},
	}
	path := filepath.Join(t.TempDir(), "config.yml")
	for name, content := range map[string]string{
		"missing file": "\x00missing",
		"empty file":   "",
		"blank file":   "\n  \n",
	} {
		t.Run(name, func(t *testing.T) {
			if content != "\x00missing" {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			config, err := loadConfigFile(path, plugins...)
			if err != nil {
				t.Fatalf("loadConfigFile: %v", err)
			}
			if len(config.plugins) != 2 {
				t.Fatalf("plugins = %#v, want both plug-ins kept", config.plugins)
			}
			if len(pluginColumnIDs(config.plugins)) != 1 || len(pluginHotkeysOf(config.plugins)) != 1 {
				t.Fatalf("plug-in columns/hotkeys lost: %v / %v", pluginColumnIDs(config.plugins), pluginHotkeysOf(config.plugins))
			}
		})
	}
}

func TestHelpSectionsPlugInsRow(t *testing.T) {
	m := newModel(".", sortByName, false)
	for _, section := range m.helpSections() {
		if section.label == "Plug-ins" {
			t.Error("help must not show a Plug-ins row without plug-in hotkeys")
		}
	}
	m.pluginHotkeys = []pluginHotkey{{key: "z", description: "zip selection", command: "zip -r x.zip x"}}
	var found bool
	for _, section := range m.helpSections() {
		if section.label == "Plug-ins" {
			found = true
			if len(section.pairs) != 1 || section.pairs[0].key != "z" || section.pairs[0].desc != "zip selection" {
				t.Errorf("Plug-ins pairs = %#v, want the zip hotkey", section.pairs)
			}
		}
	}
	if !found {
		t.Error("help must show a Plug-ins row when a plug-in defines a hotkey")
	}
}

// Hotkey conflicts are not fatal: the conflicting hotkey is skipped, the rest
// of the plug-in loads, and the conflict is reported as a warning.
func TestLoadPluginsHotkeyConflictWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "lx", "plug-ins")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("aaa.yml", "name: first\nversion: v0.2\nhotkeys:\n  - key: z\n    description: zip\n    command: zip -r x.zip x\n")
	write("zzz.yml", "name: second\nhotkeys:\n  - key: q\n    command: echo built-in conflict\n  - key: z\n    command: echo plug-in conflict\n  - key: x\n    command: echo kept\n")

	plugins, warnings, err := loadPlugins()
	if err != nil {
		t.Fatalf("loadPlugins: %v", err)
	}
	if len(plugins) != 2 {
		t.Fatalf("loadPlugins = %#v, want 2 plug-ins", plugins)
	}
	var second *plugin
	for i := range plugins {
		if plugins[i].name == "second" {
			second = &plugins[i]
		}
	}
	if second == nil {
		t.Fatal("the plug-in with conflicting hotkeys must still load")
	}
	if len(second.hotkeys) != 1 || second.hotkeys[0].key != "x" {
		t.Errorf("second plug-in hotkeys = %#v, want only \"x\" kept", second.hotkeys)
	}
	joined := strings.Join(warnings, " · ")
	for _, want := range []string{
		`hotkey "q" is already used by a built-in key`,
		`hotkey "z" is already used by plug-in first v0.2`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings = %q, want it to contain %q", joined, want)
		}
	}

	// The warning is shown in the status line until the first keypress.
	config := defaultConfig()
	config.plugins = plugins
	config.pluginWarnings = warnings
	m := newModelWithConfig(".", config)
	if !strings.Contains(m.View(), "Warning: plug-in second: hotkey") {
		t.Errorf("view should show the plug-in warning:\n%s", m.View())
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m2 := updated.(model)
	if m2.warning != "" {
		t.Errorf("warning = %q, want it cleared after a keypress", m2.warning)
	}
}

func TestPluginHotkeyRunsFromUpdate(t *testing.T) {
	dir := t.TempDir()
	item := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(item, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	command := `touch "{name}.done"`
	if runtime.GOOS == "windows" {
		command = `type nul > "{name}.done"`
	}
	config.plugins = []plugin{{name: "toucher", hotkeys: []pluginHotkey{{
		key: "z", description: "touch a marker", command: command,
	}}}}
	m := newModelWithConfig(dir, config)
	entries, err := loadEntries(dir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.entries = entries
	m.loading = false
	m.width, m.height = 80, 24
	// entries[0] is the parent row; select the file so the hotkey has a target.
	for i, item := range entries {
		if item.name == "note.txt" {
			m.cursor = i
		}
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if cmd == nil {
		t.Fatal("pressing a plug-in hotkey should return a command")
	}
	result, ok := cmd().(pluginResultMsg)
	if !ok {
		t.Fatalf("hotkey command returned %#v, want pluginResultMsg", cmd())
	}
	if result.err != nil {
		t.Fatalf("hotkey failed: %v", result.err)
	}
	if _, err := os.Stat(item + ".done"); err != nil {
		t.Fatalf("hotkey command did not create the marker file: %v", err)
	}
	m2 := updated.(model)
	updated, _ = m2.Update(result)
	m3 := updated.(model)
	if !strings.Contains(m3.flash, "touch a marker finished") {
		t.Errorf("flash = %q, want the hotkey confirmation", m3.flash)
	}

	// Built-in keys are never shadowed: q still quits.
	_, quitCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if quitCmd == nil {
		t.Fatal("q should still return a command")
	}
	if _, ok := quitCmd().(tea.QuitMsg); !ok {
		t.Errorf("q returned %#v, want tea.QuitMsg", quitCmd())
	}
}

func TestPluginHotkeyIgnoredWithoutSelection(t *testing.T) {
	dir := t.TempDir()
	config := defaultConfig()
	config.plugins = []plugin{{name: "noop", hotkeys: []pluginHotkey{{
		key: "z", description: "noop", command: "true",
	}}}}
	m := newModelWithConfig(dir, config)
	m.loading = true
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}}); cmd != nil {
		t.Error("hotkeys must be ignored while the directory is loading")
	}
}

func TestColumnsDialogTogglesPlugInColumn(t *testing.T) {
	config := defaultConfig()
	config.plugins = []plugin{{name: "md5", columns: []pluginColumn{{
		id: "md5", header: "MD5", value: pluginValueMD5,
	}}}}
	m := newModelWithConfig(".", config)
	m.columnsDialog = true
	m.width, m.height = 80, 24

	// The plug-in column is listed after the seven built-ins: key 8.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'8'}})
	m2 := updated.(model)
	if !containsColumn(m2.columns, "md5") {
		t.Fatalf("columns = %v, want md5 added", m2.columns)
	}
	if cmd == nil {
		t.Fatal("enabling a plug-in column should trigger a directory reload")
	}
	view := m2.View()
	if !strings.Contains(view, "MD5") {
		t.Errorf("columns dialog should list the plug-in column:\n%s", view)
	}
}

// The dialog is navigated by single keypresses: after "1"–"9" the columns
// continue with "a"–"z" so more than nine columns stay reachable.
func TestColumnsDialogLetterKeys(t *testing.T) {
	plugins := make([]plugin, 0, 5)
	for i := 0; i < 5; i++ {
		id := columnID(fmt.Sprintf("plugcol%d", i))
		plugins = append(plugins, plugin{name: string(id), columns: []pluginColumn{{
			id: id, header: strings.ToUpper(string(id)), value: pluginValueMD5,
		}}})
	}
	config := defaultConfig()
	config.plugins = plugins
	m := newModelWithConfig(".", config)
	m.columnsDialog = true
	m.width, m.height = 80, 40

	if got := len(m.allColumns()); got != 12 {
		t.Fatalf("allColumns = %d, want 12", got)
	}
	if _, ok := columnDialogKey(11); !ok {
		t.Fatal("column 12 should have a dialog key")
	}
	if key, _ := columnDialogKey(9); key != "a" {
		t.Errorf("columnDialogKey(9) = %q, want \"a\"", key)
	}

	// The fourth plug-in column ("plugcol3", overall index 10) is selected
	// with "b".
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m2 := updated.(model)
	if !containsColumn(m2.columns, "plugcol3") {
		t.Fatalf("columns = %v, want plugcol3 added via key b", m2.columns)
	}
	if containsColumn(m2.columns, "plugcol0") {
		t.Errorf("key b must select the eleventh column, not the first")
	}

	// Out-of-range letters and "0" select nothing.
	m3 := newModelWithConfig(".", config)
	m3.columnsDialog = true
	for _, key := range []rune{'0', 'd', 'z'} {
		updated, _ := m3.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
		m4 := updated.(model)
		if len(m4.columns) != len(m3.columns) {
			t.Errorf("key %q must not change the columns", key)
		}
	}

	view := m3.View()
	if !strings.Contains(view, "toggle 1-9,a-z") {
		t.Errorf("columns dialog header should mention letter keys:\n%s", view)
	}
	// Overall index 9 (the third plug-in column) is labeled with key "a".
	if !strings.Contains(view, "a [ ] PLUGCOL2") {
		t.Errorf("tenth column should be labeled with key a:\n%s", view)
	}
}

// Phase 2 plug-in variables: a plug-in declares defaults in a variables: map,
// the config's plugins: key overrides them per plug-in, and the resolved
// values are substituted into column headers, column commands, and hotkey
// commands. The per-entry placeholders and shell braces are left alone.
func TestPlugInVariablesDefaultsAndOverrides(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "lx", "plug-ins")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := `name: var_demo
version: v0.1
variables:
  hash-length: 8
  label: LEN
columns:
  - id: vhash
    header: "MD5-{label}"
    value: command
    command: echo "{path}" | awk '{print substr($1, 1, {hash-length})}'
hotkeys:
  - key: o
    command: echo "{label} {hash-length} {dir} {unknown}"
`
	path := filepath.Join(dir, "var_demo.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	plugins, _, err := loadPlugins()
	if err != nil {
		t.Fatalf("loadPlugins: %v", err)
	}
	if len(plugins) != 1 {
		t.Fatalf("loadPlugins = %#v, want the var_demo plug-in", plugins)
	}
	if plugins[0].variables["hash-length"] != "8" || plugins[0].variables["label"] != "LEN" {
		t.Fatalf("variables = %#v, want hash-length 8 and label LEN", plugins[0].variables)
	}
	// Raw commands are untouched at load time; substitution happens when the
	// config resolves the variables.
	if !strings.Contains(plugins[0].columns[0].command, "{hash-length}") {
		t.Fatalf("command = %q, want the raw template", plugins[0].columns[0].command)
	}

	configPath := filepath.Join(home, ".config", "lx", "config.yml")
	// Without a plugins: key the defaults apply.
	config, err := loadConfigFile(configPath, plugins...)
	if err != nil {
		t.Fatalf("loadConfigFile: %v", err)
	}
	column := config.plugins[0].columns[0]
	if column.header != "MD5-LEN" {
		t.Errorf("header = %q, want the substituted default", column.header)
	}
	if !strings.Contains(column.command, "substr($1, 1, 8)") {
		t.Errorf("command = %q, want {hash-length} replaced by the default 8", column.command)
	}
	if !strings.Contains(column.command, `awk '{print substr($1, 1, 8)}'`) {
		t.Errorf("command = %q, want shell braces and $1 preserved", column.command)
	}
	if !strings.Contains(column.command, `"{path}"`) {
		t.Errorf("command = %q, want the {path} placeholder preserved", column.command)
	}
	hotkey := config.plugins[0].hotkeys[0]
	if hotkey.command != `echo "LEN 8 {dir} {unknown}"` {
		t.Errorf("hotkey command = %q, want {label}/{hash-length} replaced and {dir}/{unknown} preserved", hotkey.command)
	}

	// The plugins: key overrides the defaults; unquoted YAML scalars work.
	override := "plugins:\n  var_demo:\n    variables:\n      hash-length: 32\n      label: FULL\n"
	if err := os.WriteFile(configPath, []byte(override), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err = loadConfigFile(configPath, plugins...)
	if err != nil {
		t.Fatalf("loadConfigFile with overrides: %v", err)
	}
	if len(config.pluginWarnings) != 0 {
		t.Errorf("warnings = %q, want none", config.pluginWarnings)
	}
	column = config.plugins[0].columns[0]
	if column.header != "MD5-FULL" || !strings.Contains(column.command, "substr($1, 1, 32)") {
		t.Errorf("header/command = %q / %q, want the overridden variables applied", column.header, column.command)
	}
}

func TestPlugInVariableResolutionDoesNotMutateRawCommands(t *testing.T) {
	raw := []plugin{{
		name:      "demo",
		variables: map[string]string{"label": "default"},
		hotkeys: []pluginHotkey{{
			key:      "z",
			commands: []string{"echo {label}", "echo {name}"},
		}},
	}}

	first := append([]plugin(nil), raw...)
	applyPluginVariables(first, map[string]map[string]string{
		"demo": {"label": "first"},
	}, "test")
	if got := strings.Join(raw[0].hotkeys[0].commands, " | "); got != "echo {label} | echo {name}" {
		t.Fatalf("raw commands were mutated: %q", got)
	}

	resolved := append([]plugin(nil), raw...)
	applyPluginVariables(resolved, map[string]map[string]string{
		"demo": {"label": "second"},
	}, "test")
	if got := strings.Join(resolved[0].hotkeys[0].commands, " | "); got != "echo second | echo {name}" {
		t.Errorf("resolved commands = %q, want current override and entry placeholder", got)
	}
}

// Overrides for unknown plug-ins or unknown variables must not abort the
// start: a plug-in can be disabled (renamed to .yml.off) while its config
// block stays behind. They are reported as warnings instead.
func TestPlugInVariablesUnknownOverridesWarn(t *testing.T) {
	plugins := []plugin{
		{name: "known", variables: map[string]string{"threshold": "10"}},
	}
	path := filepath.Join(t.TempDir(), "config.yml")
	content := "plugins:\n  gone:\n    variables:\n      threshold: 5\n  known:\n    variables:\n      threshold: 20\n      typo: 1\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path, plugins...)
	if err != nil {
		t.Fatalf("loadConfigFile: %v", err)
	}
	joined := strings.Join(config.pluginWarnings, " · ")
	for _, want := range []string{
		`variables for unknown plug-in "gone" are ignored`,
		`plug-in known: unknown variable "typo" is ignored`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings = %q, want them to contain %q", joined, want)
		}
	}
	if len(config.plugins) != 1 || len(config.plugins[0].columns) != 0 {
		t.Errorf("plugins = %#v, want the known plug-in kept without columns", config.plugins)
	}
}

// Invalid variable declarations in the plug-in YAML abort the load of that
// plug-in with a clear error, like the rest of the schema validation.
func TestPlugInVariablesValidation(t *testing.T) {
	tests := []struct {
		name     string
		variable string
		want     string
	}{
		{"reserved name", "path: x", `variable name "path" is reserved`},
		{"bad pattern", "Hash-Len: x", `variable name "Hash-Len" must be lowercase`},
		{"empty value", "len:", `variable "len" must have a value`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "demo.yml")
			content := "name: demo\nvariables:\n  " + test.variable + "\n"
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, _, err := loadPluginFile(path)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("loadPluginFile error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

// Phase 3 hotkey ergonomics: validation of the new hotkey fields.
func TestBuildPluginHotkeyErgonomics(t *testing.T) {
	tests := []struct {
		name    string
		hotkey  pluginHotkey
		wantErr string
	}{
		{"command and commands", pluginHotkey{key: "z", command: "true", commands: []string{"true"}}, "either command or commands"},
		{"neither command nor commands", pluginHotkey{key: "z"}, "command is required"},
		{"empty commands entry", pluginHotkey{key: "z", commands: []string{"true", "  "}}, "must not contain empty entries"},
		{"bad if value", pluginHotkey{key: "z", command: "true", runOn: "symlink"}, "if must be file or dir"},
		{"valid command list", pluginHotkey{key: "z", commands: []string{"true", " true "}}, ""},
		{"valid everything", pluginHotkey{key: "z", commands: []string{"true"}, input: "Name?", confirm: true, shell: "sh -c", runOn: "dir", reload: true}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := test.hotkey
			got, err := buildPluginHotkey(h.key, h.description, h.command, h.commands, h.input, h.confirm, h.shell, h.runOn, h.reload)
			if test.wantErr == "" {
				if err != nil {
					t.Fatalf("buildPluginHotkey: %v", err)
				}
				if len(h.commands) > 0 && len(got.commands) != len(h.commands) {
					t.Errorf("commands = %q, want %q preserved", got.commands, h.commands)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("buildPluginHotkey error = %v, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestPluginHotkeyRunsOn(t *testing.T) {
	file := entry{name: "f.txt", path: "/tmp/f.txt"}
	dir := entry{name: "d", path: "/tmp/d", isDir: true}
	tests := []struct {
		runOn string
		file  bool
		dir   bool
	}{
		{"", true, true},
		{"file", true, false},
		{"dir", false, true},
	}
	for _, test := range tests {
		hotkey := pluginHotkey{runOn: test.runOn}
		if got := hotkey.runsOn(file); got != test.file {
			t.Errorf("runOn %q on a file = %v, want %v", test.runOn, got, test.file)
		}
		if got := hotkey.runsOn(dir); got != test.dir {
			t.Errorf("runOn %q on a directory = %v, want %v", test.runOn, got, test.dir)
		}
	}
}

// A commands: list runs sequentially and stops at the first failure; earlier
// steps' effects persist and the error names the failed step.
func TestRunPluginCommandList(t *testing.T) {
	dir := t.TempDir()
	item := entry{name: "hello.txt", path: filepath.Join(dir, "hello.txt")}
	if err := os.WriteFile(item.path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	hotkey := pluginHotkey{
		commands: []string{
			copyCommand("{name}", "first.copy"),
			"exit 1",
			copyCommand("{name}", "third.copy"),
		},
	}
	err := runPluginCommand(hotkey, item, dir, "")
	if err == nil || !strings.Contains(err.Error(), "step 2") {
		t.Fatalf("runPluginCommand error = %v, want the failing step named", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "first.copy")); err != nil {
		t.Errorf("the first step's effect must persist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "third.copy")); !os.IsNotExist(err) {
		t.Errorf("steps after the failure must not run: %v", err)
	}
}

// The {input} placeholder expands to the value typed at the input: prompt.
func TestRunPluginCommandInput(t *testing.T) {
	dir := t.TempDir()
	item := entry{name: "hello.txt", path: filepath.Join(dir, "hello.txt")}
	if err := os.WriteFile(item.path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	hotkey := pluginHotkey{command: copyCommand("{name}", "{input}"), input: "Target"}
	if err := runPluginCommand(hotkey, item, dir, "renamed.txt"); err != nil {
		t.Fatalf("runPluginCommand: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "renamed.txt")); err != nil {
		t.Fatalf("command did not use the input value: %v", err)
	}
}

// The shell: override replaces the platform default interpreter.
func TestRunPluginCommandShellOverride(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shell override")
	}
	dir := t.TempDir()
	item := entry{name: "hello.txt", path: filepath.Join(dir, "hello.txt")}
	if err := os.WriteFile(item.path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	hotkey := pluginHotkey{command: copyCommand("{name}", "shelled.txt"), shell: "sh -c"}
	if err := runPluginCommand(hotkey, item, dir, ""); err != nil {
		t.Fatalf("runPluginCommand with shell override: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "shelled.txt")); err != nil {
		t.Fatalf("shell override did not run the command: %v", err)
	}
}

// confirm: and input: turn the hotkey into a two-step flow: y confirms, the
// typed value becomes {input}, Esc cancels.
func TestPluginHotkeyConfirmAndInputFlow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	command := `touch "{input}"`
	if runtime.GOOS == "windows" {
		command = `type nul > "{input}"`
	}
	config.plugins = []plugin{{name: "creator", hotkeys: []pluginHotkey{{
		key: "z", description: "create a file", command: command,
		input: "New file", confirm: true,
	}}}}
	m := newModelWithConfig(dir, config)
	entries, err := loadEntries(dir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.entries = entries
	m.loading = false
	m.width, m.height = 80, 24
	for i, item := range entries {
		if item.name == "note.txt" {
			m.cursor = i
		}
	}

	// First press: only the confirmation appears.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if cmd != nil {
		t.Fatal("a confirming hotkey must not run before y")
	}
	m2 := updated.(model)
	if !strings.Contains(m2.View(), `Run "create a file"?`) {
		t.Errorf("view should ask for confirmation:\n%s", m2.View())
	}
	// n cancels.
	updated, cmd = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd != nil {
		t.Fatal("n must cancel the prompt")
	}
	m2 = updated.(model)
	if m2.pluginPromptHotkey != nil {
		t.Fatal("n must clear the prompt")
	}
	// Second round: y moves to the input prompt, the typed value runs.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	m2 = updated.(model)
	updated, cmd = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd != nil {
		t.Fatal("y on a confirming hotkey with input: must open the prompt first")
	}
	m2 = updated.(model)
	if !m2.pluginInputActive || !strings.Contains(m2.View(), "New file: ") {
		t.Errorf("y should open the input prompt:\n%s", m2.View())
	}
	for _, r := range "made.txt" {
		updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m2 = updated.(model)
	}
	updated, cmd = m2.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter should run the hotkey")
	}
	result, ok := cmd().(pluginResultMsg)
	if !ok {
		t.Fatalf("hotkey command returned %#v, want pluginResultMsg", cmd())
	}
	if result.err != nil {
		t.Fatalf("hotkey failed: %v", result.err)
	}
	if _, err := os.Stat(filepath.Join(dir, "made.txt")); err != nil {
		t.Fatalf("the input value did not reach the command: %v", err)
	}
	m3 := updated.(model)
	if m3.pluginPromptHotkey != nil || m3.pluginInput != "" {
		t.Errorf("running the hotkey must clear the prompt state")
	}
}

// The if: condition excludes entry kinds with a status-line hint instead of
// running or silently ignoring the hotkey.
func TestPluginHotkeyIfGuard(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.plugins = []plugin{{name: "filer", hotkeys: []pluginHotkey{{
		key: "z", description: "only files", command: "true", runOn: "file",
	}}}}
	m := newModelWithConfig(dir, config)
	entries, err := loadEntries(dir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.entries = entries
	m.loading = false
	m.width, m.height = 80, 24
	for i, item := range entries {
		if item.name == "sub" {
			m.cursor = i
		}
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if cmd == nil {
		t.Fatal("the guard should still return the flash-clear command")
	}
	if _, isResult := cmd().(pluginResultMsg); isResult {
		t.Fatal("a hotkey excluded by its if: must not run on a directory")
	}
	m2 := updated.(model)
	if !strings.Contains(m2.flash, "only runs on files") {
		t.Errorf("flash = %q, want the if: hint", m2.flash)
	}
}

func TestGenericPluginEnvironmentAndFormatting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "x\"; touch injected; ä")
	content := `variables:
  greeting: hello
columns:
  - id: custom
    value: command
    command: 'printf "%s" "$LX_NAME"'
    replace:
      pattern: '^x'
      with: 'ö'
    format: '<{value}>'
    prefix: '['
    suffix: ']'
    truncate: 4
hotkeys:
  - key: z
    command: 'printf "%s" "$LX_INPUT" > "$LX_DIR/result"'
    input: Value
`
	manifest := filepath.Join(dir, "test.yml")
	if err := os.WriteFile(manifest, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	p, _, err := loadPluginFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	plugins := []plugin{p}
	applyPluginVariables(plugins, nil, "test")
	item := entry{name: filepath.Base(path), path: path}
	if got := computePluginColumnValue(item, plugins[0].columns[0], nil, dir); got != "[<ö\"" {
		t.Fatalf("formatted value %q", got)
	}
	input := `"; touch injected; echo "`
	if err := runPluginCommand(plugins[0].hotkeys[0], item, dir, input); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "result"))
	if err != nil || string(data) != input {
		t.Fatalf("input = %q, err = %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "injected")); !os.IsNotExist(err) {
		t.Fatalf("unexpected injected file: %v", err)
	}
}

func TestGenericPluginPlatformValidation(t *testing.T) {
	if err := validatePlatformCommands(map[string]string{"bad": "echo"}); err == nil {
		t.Fatal("unknown platform accepted")
	}
	if err := validatePlatformCommands(map[string]string{"linux": " "}); err == nil {
		t.Fatal("empty command accepted")
	}
	if got := selectPlatformCommand("fallback", map[string]string{runtime.GOOS: "selected"}); got != "selected" {
		t.Fatal(got)
	}
	if got := selectPlatformCommand("fallback", nil); got != "fallback" {
		t.Fatal(got)
	}
}

func TestShippedCommandColumns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Python launcher availability varies")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git: %v: %s", err, out)
		}
	}
	run("init", "-q")
	name := "special ' file.txt"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	item := entry{name: name, path: path}
	for _, test := range []struct{ name, want string }{{"md5", "5d41402abc4b2a76b9719d911017c592"}, {"git", "new"}} {
		p, _, err := loadPluginFile(filepath.Join("plug-ins", test.name+".yml"))
		if err != nil {
			t.Fatal(err)
		}
		if got := computePluginColumnValue(item, p.columns[0], nil, dir); got != test.want {
			t.Errorf("%s got %q want %q", test.name, got, test.want)
		}
	}
}
