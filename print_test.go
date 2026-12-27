package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPrintModeListsEntriesWithoutParentRow(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"a.txt":        "1234",
		".hidden-file": "56789",
		"b-notes.md":   "x",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	if err := runPrintMode(root, defaultConfig(), &out); err != nil {
		t.Fatal(err)
	}
	printed := out.String()

	if strings.Contains(printed, "\n..") || strings.HasPrefix(printed, "..") {
		t.Errorf("print output contains a parent row:\n%s", printed)
	}
	if !strings.Contains(printed, "NAME") {
		t.Errorf("print output is missing the column header:\n%s", printed)
	}
	for _, want := range []string{"a.txt", ".hidden-file", "b-notes.md", "subdir/"} {
		if !strings.Contains(printed, want) {
			t.Errorf("print output is missing %q:\n%s", want, printed)
		}
	}
	// Dotfiles are shown by default, like in the interactive view.
	if !strings.Contains(printed, ".hidden-file") {
		t.Errorf("print output should include dotfiles:\n%s", printed)
	}
	// No command footer.
	if strings.Contains(printed, "q quit") || strings.Contains(printed, "search") {
		t.Errorf("print output should not include the command footer:\n%s", printed)
	}
}

func TestRunPrintModeRespectsConfiguredSortAndColumns(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"aaa.txt": strings.Repeat("a", 20000),
		"bb.txt":  "b",
		"c.log":   "cc",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	config := defaultConfig()
	config.mode = sortBySize
	config.columns = []columnID{columnName, columnSize}

	var out bytes.Buffer
	if err := runPrintMode(root, config, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected header plus 3 rows, got %d lines:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], "SIZE") {
		t.Errorf("expected SIZE column header, got %q", lines[0])
	}
	wantOrder := []string{"aaa.txt", "c.log", "bb.txt"}
	for i, want := range wantOrder {
		if !strings.Contains(lines[i+1], want) {
			t.Errorf("row %d = %q, want it to contain %q", i+1, lines[i+1], want)
		}
	}
}

func TestRunPrintModeReportsUnreadableDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	var out bytes.Buffer
	if err := runPrintMode(missing, defaultConfig(), &out); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}

func TestRunPrintModeOnlyRunsVisiblePluginColumns(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("sub", "sample.txt"), []byte("sample contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.columns = []columnID{columnName}
	config.plugins = []plugin{{columns: []pluginColumn{{
		id: "sample", header: "SAMPLE", value: pluginValueCommand,
		command: `cat "{path}" && touch marker`,
		platformCommands: map[string]string{
			"windows": `type "{path}" && echo ran > marker`,
		},
	}}}}
	var out bytes.Buffer
	if err := runPrintMode("sub", config, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("sub", "marker")); !os.IsNotExist(err) {
		t.Fatalf("hidden plug-in wrote a marker or stat failed: %v", err)
	}
	config.columns = append(config.columns, "sample")
	out.Reset()
	if err := runPrintMode("sub", config, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "sample contents") {
		t.Errorf("visible plug-in could not read the file through {path}: %q", out.String())
	}
}
