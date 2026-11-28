package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

func TestFormatSize(t *testing.T) {
	tests := []struct {
		size int64
		want string
	}{
		{size: 0, want: "0 B"},
		{size: 999, want: "999 B"},
		{size: 1024, want: "1.0 KB"},
		{size: 1258291, want: "1.2 MB"},
	}
	for _, test := range tests {
		if got := formatSize(test.size); got != test.want {
			t.Errorf("formatSize(%d) = %q, want %q", test.size, got, test.want)
		}
	}
}

func TestDirectorySizeIsRecursiveAndDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(root, "a.txt"):          "1234",
		filepath.Join(nested, ".hidden-file"): "56789",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("not counted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(nested, "link")); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}

	got, err := directorySize(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != int64(len("1234")+len("56789")) {
		t.Fatalf("directorySize() = %d, want %d", got, len("1234")+len("56789"))
	}
}

func TestLoadEntriesIncludesDotfilesAndRecursiveDirectorySize(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "nested.txt"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := loadEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	var hiddenFound, folderFound bool
	for _, item := range entries {
		switch item.name {
		case ".secret":
			hiddenFound = true
		case "folder":
			folderFound = true
			if item.size != 5 {
				t.Errorf("folder size = %d, want 5", item.size)
			}
		}
	}
	if !hiddenFound || !folderFound {
		t.Fatalf("expected hidden file and folder in entries: %#v", entries)
	}
}

func TestSortEntriesModesAndReverse(t *testing.T) {
	base := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		mode    sortMode
		reverse bool
		want    []string
	}{
		{name: "name", mode: sortByName, want: []string{"a.go", "b.txt", "c.txt"}},
		{name: "type", mode: sortByType, want: []string{"a.go", "b.txt", "c.txt"}},
		{name: "modified newest first", mode: sortByModified, want: []string{"c.txt", "b.txt", "a.go"}},
		{name: "size largest first", mode: sortBySize, want: []string{"b.txt", "c.txt", "a.go"}},
		{name: "size reverse", mode: sortBySize, reverse: true, want: []string{"a.go", "c.txt", "b.txt"}},
	}
	items := []entry{
		{name: "b.txt", size: 12, modTime: base.Add(time.Hour)},
		{name: "a.go", size: 2, modTime: base},
		{name: "c.txt", size: 8, modTime: base.Add(2 * time.Hour)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			copyOfItems := append([]entry(nil), items...)
			sortEntries(copyOfItems, test.mode, test.reverse)
			got := make([]string, len(copyOfItems))
			for i, item := range copyOfItems {
				got[i] = item.name
			}
			if strings.Join(got, ",") != strings.Join(test.want, ",") {
				t.Fatalf("sort result = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTruncateFilenamePreservesExtensionWithinWidth(t *testing.T) {
	const width = 15
	name := "quarterly-report-2026.pdf"
	prefix, extension, truncated := truncateFilename(name, width)
	if !truncated || extension != ".pdf" {
		t.Fatalf("truncateFilename() = (%q, %q, %t), expected a truncated name preserving .pdf", prefix, extension, truncated)
	}
	if got := runewidth.StringWidth(prefix) + 3 + runewidth.StringWidth(extension); got > width {
		t.Fatalf("truncated width = %d, exceeds %d", got, width)
	}
	rendered := renderFilename(name, name, false, width)
	if !strings.Contains(rendered, ".pdf") || lipgloss.Width(rendered) > width {
		t.Fatalf("rendered truncated name does not preserve its extension within width: %q", rendered)
	}
}

func TestViewKeepsColumnsWithinTerminalWidth(t *testing.T) {
	for _, width := range []int{40, 20, 8, 4} {
		m := model{
			dir:    "/tmp",
			width:  width,
			height: 10,
			mode:   sortByName,
			entries: []entry{{
				name:    "long-filename-to-truncate.tar.gz",
				size:    1024 * 1024,
				modTime: time.Date(2025, time.January, 2, 3, 4, 0, 0, time.Local),
			}},
		}
		for i, line := range strings.Split(m.View(), "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Errorf("width %d line %d has display width %d: %q", width, i, got, line)
			}
		}
	}
}

func TestSortKeysChangeSortMode(t *testing.T) {
	m := model{mode: sortByName, entries: []entry{{name: "a"}, {name: "b"}}}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if got := updated.(model).mode; got != sortBySize {
		t.Fatalf("sort key selected %q, want %q", got, sortBySize)
	}
}

func TestDotfilesSortAsExtensionless(t *testing.T) {
	if got := fileExtension(".env"); got != "" {
		t.Fatalf("fileExtension(.env) = %q, want empty extension", got)
	}
	if got := fileExtension(".config.json"); got != ".json" {
		t.Fatalf("fileExtension(.config.json) = %q, want .json", got)
	}
}
