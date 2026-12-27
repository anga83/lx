package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeIgnoredConfig(t *testing.T, content string) (appConfig, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadConfigFile(path)
}

func TestLoadConfigParsesIgnoredEntries(t *testing.T) {
	config, err := writeIgnoredConfig(t, "ignored_entries:\n  - .DS_Store\n  - node_modules\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".DS_Store", "node_modules"}
	if len(config.ignoredEntries) != len(want) {
		t.Fatalf("ignoredEntries = %v, want %v", config.ignoredEntries, want)
	}
	for i, name := range want {
		if config.ignoredEntries[i] != name {
			t.Fatalf("ignoredEntries = %v, want %v", config.ignoredEntries, want)
		}
	}
}

func TestLoadConfigIgnoresEmptyIgnoredEntries(t *testing.T) {
	config, err := writeIgnoredConfig(t, "ignored_entries: []\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(config.ignoredEntries) != 0 {
		t.Fatalf("empty ignored_entries = %v, want no entries", config.ignoredEntries)
	}
}

func TestLoadConfigRejectsInvalidIgnoredEntries(t *testing.T) {
	tests := map[string]string{
		"wildcard": "ignored_entries:\n  - *.log\n",
		"path":     "ignored_entries:\n  - some/dir\n",
		"empty":    "ignored_entries:\n  - \"\"\n",
	}
	for name, content := range tests {
		if _, err := writeIgnoredConfig(t, content); err == nil {
			t.Errorf("%s config was accepted, want an error", name)
		}
	}
}

func newIgnoredModel(entries []entry, ignored []string) model {
	m := newModelWithConfig(".", defaultConfig())
	m.entries = entries
	m.ignoredEntries = ignoredEntrySet(ignored)
	return m
}

func TestVisibleEntriesHidesIgnoredNames(t *testing.T) {
	entries := []entry{
		{name: "..", path: "/tmp", isDir: true, isParent: true},
		{name: ".DS_Store", path: "/tmp/.DS_Store"},
		{name: "notes.md", path: "/tmp/notes.md"},
		{name: "node_modules", path: "/tmp/node_modules", isDir: true},
	}
	m := newIgnoredModel(entries, []string{".DS_Store", "node_modules"})

	visible := m.visibleEntries()
	if len(visible) != 2 || visible[0].name != ".." || visible[1].name != "notes.md" {
		t.Fatalf("visibleEntries() = %v, want only .. and notes.md", names(visible))
	}
	// The ignored entries remain loaded for sizes and the summary.
	if len(m.entries) != 4 {
		t.Fatalf("m.entries = %v, want all 4 entries", names(m.entries))
	}
}

func TestSearchHidesIgnoredNames(t *testing.T) {
	entries := []entry{
		{name: ".DS_Store", path: "/tmp/.DS_Store"},
		{name: ".DS_Store.backup", path: "/tmp/.DS_Store.backup"},
		{name: "readme.md", path: "/tmp/readme.md"},
	}
	m := newIgnoredModel(entries, []string{".DS_Store"})
	m.searchActive = true
	m.loading = false
	m.setSearchQuery("ds_store")

	if got := names(m.filteredEntries); len(got) != 1 || got[0] != ".DS_Store.backup" {
		t.Fatalf("filteredEntries = %v, want only .DS_Store.backup", got)
	}
}

func TestSummaryCountsIgnoredEntries(t *testing.T) {
	entries := []entry{
		{name: ".DS_Store", path: "/tmp/.DS_Store", size: 4096},
		{name: "notes.md", path: "/tmp/notes.md", size: 100},
	}
	m := newIgnoredModel(entries, []string{".DS_Store"})

	summary := m.summary(m.summaryEntries())
	if !strings.Contains(summary, "2 Files") {
		t.Errorf("summary = %q, want both files counted", summary)
	}
	if !strings.Contains(summary, "4.1 KB") {
		t.Errorf("summary = %q, want the ignored entry's size included", summary)
	}
	if visible := m.visibleEntries(); len(visible) != 1 {
		t.Errorf("visibleEntries() = %v, want only notes.md", names(visible))
	}
}

func TestRunPrintModeHidesIgnoredEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".DS_Store"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.ignoredEntries = []string{".DS_Store"}

	var out bytes.Buffer
	if err := runPrintMode(root, config, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), ".DS_Store") {
		t.Errorf("print output should hide ignored entries:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "keep.txt") {
		t.Errorf("print output is missing keep.txt:\n%s", out.String())
	}
}

func names(entries []entry) []string {
	result := make([]string, len(entries))
	for i, item := range entries {
		result[i] = item.name
	}
	return result
}
