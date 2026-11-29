package main

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestQuickLookIsAvailableOnlyOnMacOS(t *testing.T) {
	tests := []struct {
		goos string
		want bool
	}{
		{goos: "darwin", want: true},
		{goos: "linux", want: false},
		{goos: "windows", want: false},
	}
	for _, test := range tests {
		if got := supportsQuickLook(test.goos); got != test.want {
			t.Errorf("supportsQuickLook(%q) = %t, want %t", test.goos, got, test.want)
		}
	}
}

func TestQuickLookCommandPreservesFileAndDirectoryPaths(t *testing.T) {
	for _, path := range []string{"/tmp/a file.txt", "/tmp/a directory"} {
		message := quickLookCmd(path)().(quickLookRequestMsg)
		if message.path != path {
			t.Errorf("quickLookCmd(%q) path = %q, want %q", path, message.path, path)
		}
	}
}

func TestQuickLookRequestRunsOutsideModelUpdate(t *testing.T) {
	m := model{dir: "/tmp", cursor: 1}
	updated, command := m.Update(quickLookRequestMsg{path: "/tmp/preview file.pdf"})
	if command == nil {
		t.Fatal("Quick Look request did not return a command")
	}
	got := updated.(model)
	if got.dir != m.dir || got.cursor != m.cursor {
		t.Fatalf("Quick Look request changed navigation or selection: dir=%q cursor=%d", got.dir, got.cursor)
	}
}

func TestSpaceStartsQuickLookForSelectedEntryOnlyOnMacOS(t *testing.T) {
	items := []entry{
		{name: "preview.pdf", path: "/tmp/preview.pdf"},
		{name: "folder", path: "/tmp/folder", isDir: true},
	}
	for _, item := range items {
		m := model{dir: "/tmp", entries: []entry{item}, cursor: 0}
		updated, command := m.Update(keyRunes(' '))
		got := updated.(model)
		if supportsQuickLook(runtime.GOOS) && command == nil {
			t.Errorf("Space did not preview selected entry %q on macOS", item.name)
		}
		if !supportsQuickLook(runtime.GOOS) && command != nil {
			t.Errorf("Space previewed selected entry %q on non-macOS", item.name)
		}
		if got.dir != m.dir || got.cursor != m.cursor {
			t.Errorf("Quick Look changed navigation or selection for %q: dir=%q cursor=%d", item.name, got.dir, got.cursor)
		}
	}
}

func TestSpaceRemainsSearchInputAndDoesNotPreviewDuringSearch(t *testing.T) {
	m := model{
		searchActive: true,
		searchQuery:  "file",
		entries:      []entry{{name: "file name.txt", path: "/tmp/file name.txt"}},
	}
	updated, command := m.Update(keyRunes(' '))
	got := updated.(model)
	if command != nil {
		t.Fatal("Space started Quick Look while searching")
	}
	if got.searchQuery != "file " {
		t.Fatalf("search query = %q, want trailing space preserved", got.searchQuery)
	}
}

func TestSpaceWithNoSelectionDoesNotStartQuickLook(t *testing.T) {
	if !supportsQuickLook(runtime.GOOS) {
		t.Skip("Quick Look is only supported on macOS")
	}
	m := model{}
	updated, command := m.Update(keyRunes(' '))
	if command != nil || updated.(model).err != "" {
		t.Fatal("Space with no selection unexpectedly started preview or set an error")
	}
}

func TestQuickLookErrorsAreReportedInTheView(t *testing.T) {
	m := model{width: 80}
	updated, _ := m.Update(quickLookResultMsg{err: errors.New("preview failed")})
	got := updated.(model)
	if !strings.Contains(got.View(), "Could not preview with Quick Look: preview failed") {
		t.Fatal("Quick Look failure was not displayed")
	}
}
