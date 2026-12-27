package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/djherbis/times"
	"github.com/mattn/go-runewidth"
)

func TestFormatSize(t *testing.T) {
	tests := []struct {
		size int64
		want string
	}{
		{size: 0, want: "0  B"},
		{size: 999, want: "999  B"},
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

	got, err := (&directorySizeCache{}).size(root)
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

	entries, err := loadEntries(root, true, nil)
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

func TestLoadEntriesCanSkipRecursiveDirectorySizes(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "nested.txt"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "top-level.txt"), []byte("1234"), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := loadEntries(root, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var folderFound, fileFound bool
	for _, item := range entries {
		switch item.name {
		case "folder":
			folderFound = true
			if item.size != 0 {
				t.Errorf("folder size = %d, want 0 when recursive sizing is skipped", item.size)
			}
		case "top-level.txt":
			fileFound = true
			if item.size != 4 {
				t.Errorf("file size = %d, want 4 when recursive directory sizing is skipped", item.size)
			}
		}
	}
	if !folderFound || !fileFound {
		t.Fatalf("loaded entries do not contain the expected folder and file: %#v", entries)
	}
}

func TestLoadEntriesIdentifiesSymlinksAndDirectoryTargets(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "target")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(targetDir, "file.txt")
	if err := os.WriteFile(targetFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(root, "directory-link")
	fileLink := filepath.Join(root, "file-link")
	if err := os.Symlink(targetDir, dirLink); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if err := os.Symlink(targetFile, fileLink); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}

	entries, err := loadEntries(root, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path  string
		isDir bool
	}{
		{path: dirLink, isDir: true},
		{path: fileLink, isDir: false},
	} {
		found := false
		for _, item := range entries {
			if item.path == test.path {
				found = true
				if !item.isSymlink || item.isDir != test.isDir {
					t.Errorf("entry %q = symlink %t, directory %t; want symlink true, directory %t",
						test.path, item.isSymlink, item.isDir, test.isDir)
				}
				break
			}
		}
		if !found {
			t.Errorf("entries do not contain symlink %q", test.path)
		}
	}
}

func TestParentAndSymlinkReturnRowsLeaveMetadataColumnsBlank(t *testing.T) {
	m := model{}
	layout := []columnLayout{
		{id: columnName, width: 28},
		{id: columnSize, width: 8},
		{id: columnModified, width: 16},
	}
	items := []entry{
		{name: "..", isDir: true, isParent: true, size: 1024, modTime: time.Now()},
		{name: "← return to symlink location", isReturn: true, size: 1024, modTime: time.Now()},
	}
	for _, item := range items {
		for _, selected := range []bool{false, true} {
			name := fit(item.name, layout[0].width)
			if item.isParent {
				if selected {
					name = renderFilenameWithMarkerStyle(item.name, item.isDir, layout[0].width, false)
				} else {
					name = renderFilename(item.name, item.isDir, layout[0].width)
				}
			}
			want := strings.Join([]string{
				name,
				strings.Repeat(" ", layout[1].width),
				strings.Repeat(" ", layout[2].width),
			}, columnGap(layout))
			if got := m.renderEntry(item, layout, selected); got != want {
				t.Errorf("renderEntry(%q, selected=%t) = %q, want %q", item.name, selected, got, want)
			}
		}
	}
}

func TestSymlinkNameUsesItsOwnStyle(t *testing.T) {
	item := entry{name: "link", isSymlink: true}
	layout := []columnLayout{{id: columnName, width: 10}}
	for _, selected := range []bool{false, true} {
		got := (model{}).renderEntry(item, layout, selected)
		name := renderFilename(item.name, false, 10)
		if selected {
			name = renderFilenameWithMarkerStyle(item.name, false, 10, false)
		}
		want := symlinkStyle.Render(name)
		if got != want {
			t.Errorf("symlink name (selected=%t) = %q, want styled value %q", selected, got, want)
		}
	}
}

func TestDirectoryRowsKeepFollowingColumnsAligned(t *testing.T) {
	m := model{}
	layout := []columnLayout{
		{id: columnName, width: 18},
		{id: columnSize, width: 8},
		{id: columnModified, width: 12},
	}
	items := []entry{
		{name: "folder", isDir: true},
		{name: "link", isSymlink: true, symlinkTarget: "target"},
	}
	wantWidth := layout[0].width + layout[1].width + layout[2].width + lipgloss.Width(columnGap(layout))*(len(layout)-1)
	for _, item := range items {
		for _, selected := range []bool{false, true} {
			row := m.renderEntry(item, layout, selected)
			if got := lipgloss.Width(row); got != wantWidth {
				t.Errorf("row %q width with selected=%t is %d, want %d: %q", item.name, selected, got, wantWidth, row)
			}
		}
	}
}

func TestTabFollowsSymlinksAndReturnRestoresSelection(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	dirTarget := filepath.Join(root, "directory-target")
	fileTargetDir := filepath.Join(root, "file-target")
	for _, path := range []string{sourceDir, dirTarget, fileTargetDir} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	targetFile := filepath.Join(fileTargetDir, "file.txt")
	if err := os.WriteFile(targetFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(sourceDir, "directory-link")
	fileLink := filepath.Join(sourceDir, "file-link")
	if err := os.Symlink(dirTarget, dirLink); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if err := os.Symlink(targetFile, fileLink); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}

	for _, test := range []struct {
		linkPath   string
		targetPath string
	}{
		{linkPath: dirLink, targetPath: dirTarget},
		{linkPath: fileLink, targetPath: fileTargetDir},
	} {
		resolvedTarget, err := filepath.EvalSymlinks(test.targetPath)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := loadEntries(sourceDir, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		m := model{dir: sourceDir, columns: []columnID{columnName}, entries: entries}
		for i, item := range m.entries {
			if item.path == test.linkPath {
				m.cursor = i
				break
			}
		}

		updated, command := m.Update(tea.KeyMsg{Type: tea.KeyTab})
		m = updated.(model)
		if command == nil || m.dir != resolvedTarget {
			t.Fatalf("Tab navigated to %q with command %t, want %q", m.dir, command != nil, resolvedTarget)
		}
		loaded := command().(loadedMsg)
		updated, _ = m.Update(loaded)
		m = updated.(model)
		if len(m.entries) < 2 || !m.entries[0].isReturn ||
			m.entries[0].name != "← return to symlink location" || !m.entries[1].isParent {
			t.Fatalf("return row is not first in %q: %#v", m.dir, m.entries)
		}

		updated, command = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = updated.(model)
		if command == nil || m.dir != sourceDir || m.returnTargetDir != "" {
			t.Fatalf("return entry did not navigate back and clear: %#v", m)
		}
		loaded = command().(loadedMsg)
		updated, _ = m.Update(loaded)
		m = updated.(model)
		if m.cursor >= len(m.entries) || m.entries[m.cursor].path != test.linkPath {
			t.Fatalf("return did not restore symlink selection: cursor %d, entries %#v", m.cursor, m.entries)
		}
	}
}

func TestTabSymlinkReturnRowDisappearsAfterNavigatingElsewhere(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	targetDir := filepath.Join(root, "target")
	childDir := filepath.Join(targetDir, "child")
	for _, path := range []string{sourceDir, targetDir, childDir} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(sourceDir, "link")
	if err := os.Symlink(targetDir, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	resolvedChild, err := filepath.EvalSymlinks(childDir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := loadEntries(sourceDir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := model{dir: sourceDir, columns: []columnID{columnName}, entries: entries}
	for i, item := range m.entries {
		if item.path == link {
			m.cursor = i
			break
		}
	}
	updated, command := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(model)
	updated, _ = m.Update(command().(loadedMsg))
	m = updated.(model)
	for i, item := range m.entries {
		if item.path == resolvedChild {
			m.cursor = i
			break
		}
	}
	updated, command = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if command == nil || m.dir != resolvedChild || m.returnTargetDir != "" {
		t.Fatalf("navigating elsewhere retained the return destination: %#v", m)
	}
	updated, _ = m.Update(command().(loadedMsg))
	m = updated.(model)
	for _, item := range m.entries {
		if item.isReturn {
			t.Fatal("return row remained after navigating elsewhere")
		}
	}
}

func TestFilterEntriesUsesSubstringAndCaseInsensitiveGlobs(t *testing.T) {
	entries := []entry{
		{name: "Report.PDF", size: 12},
		{name: "notes-pdf.txt", size: 34},
		{name: "image.png", size: 56},
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "plain substring", query: "pdf", want: []string{"Report.PDF", "notes-pdf.txt"}},
		{name: "glob extension", query: "*.pdf", want: []string{"Report.PDF"}},
		{name: "glob question mark", query: "image.???", want: []string{"image.png"}},
		{name: "malformed glob", query: "[", want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := filterEntries(entries, test.query)
			names := make([]string, len(got))
			for i, item := range got {
				names[i] = item.name
			}
			if strings.Join(names, ",") != strings.Join(test.want, ",") {
				t.Fatalf("filterEntries(%q) = %v, want %v", test.query, names, test.want)
			}
		})
	}

	if entries[0].size != 12 || len(entries) != 3 {
		t.Fatal("filtering changed the source entries")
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
	rendered := renderFilename(name, false, width)
	if !strings.Contains(rendered, ".pdf") || lipgloss.Width(rendered) > width {
		t.Fatalf("rendered truncated name does not preserve its extension within width: %q", rendered)
	}
}

func TestDirectoryMarkerDistinguishesFolders(t *testing.T) {
	folder := renderFilename("folder", true, 12)
	file := renderFilename("file.txt", false, 12)
	if !strings.HasPrefix(folder, "›") || !strings.HasSuffix(strings.TrimRight(folder, " "), "/") {
		t.Fatalf("directory name lacks its marker or slash: %q", folder)
	}
	if strings.Contains(file, "›") {
		t.Fatalf("regular file unexpectedly has a directory marker: %q", file)
	}
	selectedFolder := renderFilenameWithMarkerStyle("folder", true, 12, false)
	if !strings.HasPrefix(selectedFolder, "›") || strings.Contains(selectedFolder, "\x1b") {
		t.Fatalf("selected folder marker is not styled as part of the selected row: %q", selectedFolder)
	}
	searchHeader := (model{}).renderEntry(entry{name: "folder", isDir: true, isSearchHeader: true},
		[]columnLayout{{id: columnName, width: 20}}, false)
	if !strings.Contains(searchHeader, "› folder/") {
		t.Fatalf("search directory header lacks its marker: %q", searchHeader)
	}
}

func TestRenderSymlinkNameTruncatesLongTarget(t *testing.T) {
	got := renderSymlinkName(entry{
		name:          "link",
		isSymlink:     true,
		symlinkTarget: filepath.Join("very", "long", "target", "path", "file.txt"),
	}, 24, false)
	if width := runewidth.StringWidth(got); width > 24 {
		t.Fatalf("rendered symlink width = %d, want at most 24: %q", width, got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("long symlink target is missing its truncation marker: %q", got)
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

func TestHelpShowsVersionAndClosesWithEscape(t *testing.T) {
	m := model{width: 80, height: 20, showHelp: true}
	if !strings.Contains(m.View(), "Help · lx v"+version) {
		t.Fatal("help view does not show the application version")
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if updated.(model).showHelp {
		t.Fatal("Escape did not close the help view")
	}
}

func TestSortKeysChangeSortMode(t *testing.T) {
	m := model{mode: sortByName, entries: []entry{{name: "a"}, {name: "b"}}}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if got := updated.(model).mode; got != sortBySize {
		t.Fatalf("sort key selected %q, want %q", got, sortBySize)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if got := updated.(model).mode; got != sortByModified {
		t.Fatalf("date sort key selected %q, want %q", got, sortByModified)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if !updated.(model).useCreationTime {
		t.Fatal("creation date selection did not turn on")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if updated.(model).useCreationTime {
		t.Fatal("modified date selection did not turn on")
	}
}

func TestSearchFiltersLiveAndKeepsNavigationKeysAvailable(t *testing.T) {
	m := model{
		entries: []entry{
			{name: "quiet.txt", size: 100},
			{name: "Report.PDF", size: 200},
			{name: "notes-pdf.txt", size: 300},
		},
		mode: sortByName,
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(model)
	if !m.searchActive {
		t.Fatal("slash did not start search")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("PDF")})
	m = updated.(model)
	if m.searchQuery != "PDF" || len(m.visibleEntries()) != 2 {
		t.Fatalf("search result = query %q with %d entries, want PDF and 2 entries", m.searchQuery, len(m.visibleEntries()))
	}
	if m.entries[0].size != 100 || m.entries[1].size != 200 || m.entries[2].size != 300 {
		t.Fatal("search modified the cached source entries")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(model)
	if m.cursor != 1 {
		t.Fatalf("down arrow selected row %d, want 1", m.cursor)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(model)
	if m.cursor != 1 {
		t.Fatalf("down arrow moved beyond filtered results to row %d", m.cursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(model)
	if m.searchQuery != "PD" || len(m.visibleEntries()) != 2 {
		t.Fatalf("backspace result = query %q with %d entries, want PD and 2 entries", m.searchQuery, len(m.visibleEntries()))
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = updated.(model)
	if m.searchQuery != "PDq" || !m.searchActive {
		t.Fatalf("q shortcut was not treated as search input: query %q, active %t", m.searchQuery, m.searchActive)
	}
}

func TestSearchBackspaceAndEscapeEndSearch(t *testing.T) {
	m := model{entries: []entry{{name: "file.pdf"}}}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("pdf")})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(model)
	if m.searchActive || m.searchQuery != "" || len(m.visibleEntries()) != 1 {
		t.Fatal("removing the final query character did not restore the unfiltered list")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("pdf")})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated.(model)
	if m.searchActive || m.searchQuery != "" || len(m.visibleEntries()) != 1 {
		t.Fatal("Escape did not clear and end search")
	}
}

func TestRecursiveSearchStreamsHierarchicalResultsAndOpensDirectory(t *testing.T) {
	root := t.TempDir()
	write := func(path, contents string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("root-target.txt", "root")
	write("Alpha/ordinary.txt", "no match")
	write("Alpha/Nested/deep-target.txt", "deep")
	write("Beta/target.txt", "beta")

	entries, err := loadEntries(root, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := model{dir: root, entries: entries, searchQuery: "target", searchActive: true, mode: sortByName}
	cmd := m.refreshSearch()
	if len(m.filteredEntries) != 1 || m.filteredEntries[0].name != "root-target.txt" {
		t.Fatalf("initial results = %#v, want the level-0 result before scanning subdirectories", m.filteredEntries)
	}
	if !m.searching || cmd == nil {
		t.Fatal("search should report that recursive scanning is still running")
	}

	for cmd != nil {
		message, ok := cmd().(recursiveSearchMsg)
		if !ok {
			t.Fatalf("search command returned %T, want recursiveSearchMsg", cmd())
		}
		updated, next := m.Update(message)
		m, cmd = updated.(model), next
	}
	if m.searching {
		t.Fatal("search should report completion after all directories were scanned")
	}

	var got []string
	for _, item := range m.filteredEntries {
		prefix := strings.Repeat(" ", item.searchDepth*2)
		kind := "match"
		if item.isSearchHeader {
			kind = "dir"
		}
		got = append(got, kind+":"+prefix+item.name)
	}
	want := []string{
		"match:root-target.txt",
		"dir:Alpha",
		"dir:  Nested",
		"match:    deep-target.txt",
		"dir:Beta",
		"match:  target.txt",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("recursive rows = %v, want %v", got, want)
	}

	for i, item := range m.filteredEntries {
		if item.isSearchHeader && item.name == "Alpha" {
			m.cursor = i
			break
		}
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	opened := updated.(model)
	if cmd == nil || opened.dir != filepath.Join(root, "Alpha") || opened.searchActive || opened.searchQuery != "" {
		t.Fatalf("Enter on directory heading: dir=%q active=%t query=%q cmd=%v", opened.dir, opened.searchActive, opened.searchQuery, cmd != nil)
	}
}

func TestSearchScopeToggleAppliesImmediatelyAndResets(t *testing.T) {
	for _, recursive := range []bool{true, false} {
		t.Run(fmt.Sprintf("recursive=%t", recursive), func(t *testing.T) {
			root := t.TempDir()
			configPath := filepath.Join(t.TempDir(), "config.yml")
			if err := os.WriteFile(configPath, fmt.Appendf(nil, "search:\n  recursive: %t\n", recursive), 0o600); err != nil {
				t.Fatal(err)
			}
			config, err := loadConfigFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			child := filepath.Join(root, "subdirectory")
			if err := os.Mkdir(child, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{filepath.Join(root, "root-match"), filepath.Join(child, "child-match")} {
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			m := newModelWithConfig(root, config)
			initial, _ := m.Update(m.Init()())
			m = initial.(model)
			send := func(key tea.KeyMsg) tea.Cmd {
				updated, cmd := m.Update(key)
				m = updated.(model)
				return cmd
			}
			toggle := tea.KeyMsg{Type: tea.KeyCtrlT}
			assertRootOnly := func() {
				t.Helper()
				if m.searchQuery != "match" || len(m.visibleEntries()) != 1 || m.visibleEntries()[0].name != "root-match" {
					t.Fatalf("scope change lost the query or root result: %q, %v", m.searchQuery, names(m.visibleEntries()))
				}
			}
			send(keyRunes('/'))
			pending := send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("match")})
			assertRootOnly()
			if (pending != nil) != recursive {
				t.Fatal("configured default did not determine whether to scan")
			}
			if recursive {
				message := pending()
				if cmd := send(toggle); cmd != nil || m.searching {
					t.Fatal("current-directory scope scheduled recursive work")
				}
				updated, cmd := m.Update(message)
				m = updated.(model)
				assertRootOnly()
				if cmd != nil || !m.searchCurrentDirOnly {
					t.Fatal("stale recursive result changed the current search")
				}
			}
			if pending = send(toggle); pending == nil {
				t.Fatal("enabling recursive scope did not schedule a scan")
			}
			for pending != nil {
				updated, next := m.Update(pending())
				m, pending = updated.(model), next
			}
			if got := strings.Join(names(m.visibleEntries()), ","); got != "root-match,subdirectory,child-match" {
				t.Fatalf("recursive results = %q", got)
			}
			if recursive {
				send(toggle)
				assertRootOnly()
			}
			send(tea.KeyMsg{Type: tea.KeyEscape})
			send(keyRunes('/'))
			if m.searchCurrentDirOnly == recursive {
				t.Fatal("a new search did not restore the configured scope")
			}
		})
	}
}

func TestOpeningFilteredDirectoryEndsSearch(t *testing.T) {
	m := model{
		dir:     "/tmp",
		entries: []entry{{name: "folder", path: "/tmp/folder", isDir: true}},
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("fold")})
	m = updated.(model)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || m.dir != "/tmp/folder" || m.searchActive || m.searchQuery != "" {
		t.Fatalf("opening filtered directory left wrong state: dir=%q active=%t query=%q", m.dir, m.searchActive, m.searchQuery)
	}
}

func TestEnterOnFileShowsOpenConfirmationAndNoCancels(t *testing.T) {
	m := model{entries: []entry{{name: "document.pdf", path: "/tmp/document.pdf"}}}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updatedModel := updated.(model)
	if !updatedModel.openPrompt {
		t.Fatal("Enter on a file did not open the confirmation prompt")
	}
	if updatedModel.openPromptPath != "/tmp/document.pdf" {
		t.Fatalf("prompt path = %q, want /tmp/document.pdf", updatedModel.openPromptPath)
	}
	updated, _ = updatedModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if updated.(model).openPrompt {
		t.Fatal("No did not cancel the open confirmation")
	}
}

func TestFooterStaysCompactAtNarrowWidths(t *testing.T) {
	m := model{mode: sortByName}
	for _, width := range []int{80, 50, 30, 10} {
		footer := fit(m.footer(width), width)
		if lipgloss.Width(footer) > width {
			t.Errorf("width %d footer has display width %d: %q", width, lipgloss.Width(footer), footer)
		}
	}
}

func TestDateSortUsesSelectedDateAndKeepsMissingCreationTimesLast(t *testing.T) {
	base := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	items := []entry{
		{name: "mod-new", modTime: base.Add(3 * time.Hour), creationTime: base.Add(time.Hour), hasCreationTime: true},
		{name: "created-new", modTime: base.Add(time.Hour), creationTime: base.Add(3 * time.Hour), hasCreationTime: true},
		{name: "unavailable", modTime: base.Add(2 * time.Hour)},
	}
	tests := []struct {
		name        string
		useCreation bool
		reverse     bool
		want        []string
	}{
		{name: "modification date", want: []string{"mod-new", "unavailable", "created-new"}},
		{name: "creation date", useCreation: true, want: []string{"created-new", "mod-new", "unavailable"}},
		{name: "creation date ascending", useCreation: true, reverse: true, want: []string{"mod-new", "created-new", "unavailable"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			copyOfItems := append([]entry(nil), items...)
			sortEntriesWithDateSource(copyOfItems, sortByModified, test.reverse, test.useCreation)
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

func TestClickSelectsVisibleRow(t *testing.T) {
	m := model{
		entries: []entry{{name: "first"}, {name: "second"}, {name: "third"}},
		height:  10,
	}
	updated, _ := m.Update(tea.MouseMsg(tea.MouseEvent{
		X:      2,
		Y:      4,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	}))
	if got := updated.(model).cursor; got != 1 {
		t.Fatalf("click selected row %d, want 1", got)
	}
}

func TestFileCreationTimeWhenSupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "created.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fileTimes, err := times.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fileTimes.HasBirthTime() {
		t.Skip("the operating system or filesystem does not provide a birth time")
	}
	created, available := fileCreationTime(path)
	if !available || created.IsZero() {
		t.Fatalf("fileCreationTime() = (%v, %t), expected an available timestamp", created, available)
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
