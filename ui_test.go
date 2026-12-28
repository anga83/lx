package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

func TestDirectorySizesStayCachedUntilRecount(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	nested := filepath.Join(child, "nested")
	empty := filepath.Join(child, "empty")
	for _, path := range []string{nested, empty} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(nested, "file.txt")
	write(data, "abc")

	m := newModel(root, sortByName, false)
	loaded, _ := m.Update(m.Init()())
	m = loaded.(model)
	press := func(key tea.KeyMsg) {
		t.Helper()
		updated, cmd := m.Update(key)
		if cmd == nil {
			t.Fatal("expected a directory load")
		}
		updated, _ = updated.Update(cmd())
		m = updated.(model)
		if m.err != "" {
			t.Fatal(m.err)
		}
	}
	assertSize := func(name string, want int64) {
		t.Helper()
		for _, item := range m.visibleEntries() {
			if item.name == name {
				if item.size != want {
					t.Fatalf("%s size = %d, want %d", name, item.size, want)
				}
				return
			}
		}
		t.Fatalf("%s missing from %s", name, m.dir)
	}
	assertSize("child", 3)
	write(data, "longer-content")
	write(filepath.Join(empty, "new.txt"), "new")

	enter := tea.KeyMsg{Type: tea.KeyEnter}
	back := tea.KeyMsg{Type: tea.KeyBackspace}
	m.cursor = 1
	press(enter)
	assertSize("nested", 3)
	assertSize("empty", 0)
	press(back)
	assertSize("child", 3)
	press(tea.KeyMsg{Type: tea.KeyCtrlR})
	assertSize("child", int64(len("longer-content")+len("new")))

	m.cursor = 1
	press(enter)
	assertSize("nested", int64(len("longer-content")))
	assertSize("empty", int64(len("new")))
	press(back)
	assertSize("child", int64(len("longer-content")+len("new")))
}

func TestInteractiveLoadsSkipDisabledPluginColumns(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "sample.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.plugins = []plugin{{columns: []pluginColumn{{
		id: "sample", header: "SAMPLE", value: pluginValueCommand, command: "echo ran",
	}}}}
	m := newModelWithConfig(root, config)
	send := func(msg tea.Msg) {
		t.Helper()
		updated, cmd := m.Update(msg)
		for cmd != nil {
			updated, cmd = updated.Update(cmd())
		}
		m = updated.(model)
	}
	assertPluginValue := func(name, want string) {
		t.Helper()
		for _, item := range m.visibleEntries() {
			if item.name == name {
				if got := item.pluginValues["sample"]; got != want {
					t.Fatalf("%s plug-in value = %q, want %q", name, got, want)
				}
				return
			}
		}
		t.Fatalf("%s missing from listing", name)
	}

	send(m.Init()())
	assertPluginValue("child", "")
	send(keyRunes('/'))
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sample")})
	assertPluginValue("sample.txt", "")
	send(tea.KeyMsg{Type: tea.KeyEscape})

	send(keyRunes('v'))
	send(keyRunes('8')) // Enable the first plug-in column.
	assertPluginValue("child", "ran")
	send(tea.KeyMsg{Type: tea.KeyEscape})
	send(keyRunes('/'))
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sample")})
	assertPluginValue("sample.txt", "ran")
}

func TestInteractiveLoadsOnlySelectedMetadata(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.columns = []columnID{columnName}
	m := newModelWithConfig(root, config)
	loaded := m.Init()().(loadedMsg)
	item := loaded.entries[len(loaded.entries)-1]
	if item.path == "" || item.rights != "" || item.owner != "" || item.hasCreationTime {
		t.Fatalf("unexpected metadata for hidden columns: %+v", item)
	}
	config.columns = append(config.columns, columnRights, columnOwner)
	m = newModelWithConfig(root, config)
	loaded = m.Init()().(loadedMsg)
	item = loaded.entries[len(loaded.entries)-1]
	if item.rights == "" || item.owner == "" {
		t.Fatalf("visible metadata missing: %+v", item)
	}
}

func TestGoingUpSelectsTheDirectoryJustLeft(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "child")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".hidden", "ahead.txt", "ignored.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []tea.KeyType{tea.KeyBackspace, tea.KeyEnter} {
		t.Run(key.String(), func(t *testing.T) {
			config := defaultConfig()
			config.ignoredEntries = []string{"ignored.txt"}
			m := newModelWithConfig(dir, config)
			m.hideDotfiles = true
			loaded, _ := m.Update(m.Init()())
			loading, cmd := loaded.Update(tea.KeyMsg{Type: key})
			if cmd == nil {
				t.Fatal("moving up did not load the parent")
			}
			loaded, _ = loading.Update(cmd())
			m = loaded.(model)
			if got := m.visibleEntries()[m.cursor].path; got != dir {
				t.Errorf("selected %q after moving up, want %q", got, dir)
			}
		})
	}
}

func TestDotfileToggleAffectsListingAndRecursiveSearch(t *testing.T) {
	root := t.TempDir()
	hiddenDir := filepath.Join(root, ".hidden")
	if err := os.Mkdir(hiddenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		filepath.Join(root, ".root.txt"),
		filepath.Join(root, ".ignored.txt"),
		filepath.Join(root, "visible.txt"),
		filepath.Join(hiddenDir, "nested.txt"),
	} {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	config := defaultConfig()
	config.ignoredEntries = []string{".ignored.txt"}
	m := newModelWithConfig(root, config)
	updated, _ := m.Update(m.Init()())
	m = updated.(model)
	assertNames := func(want string) {
		t.Helper()
		if got := strings.Join(names(m.visibleEntries()), ","); got != want {
			t.Fatalf("visible entries = %q, want %q", got, want)
		}
	}
	send := func(key tea.KeyMsg) {
		t.Helper()
		updated, cmd := m.Update(key)
		for cmd != nil {
			updated, cmd = updated.Update(cmd())
		}
		m = updated.(model)
	}
	assertNames("..,.hidden,.root.txt,visible.txt")
	m.cursor = len(m.visibleEntries()) - 1
	send(keyRunes('.'))
	assertNames("..,visible.txt")
	if m.visibleEntries()[m.cursor].name != "visible.txt" {
		t.Fatal("toggling dotfiles moved the selection off a visible entry")
	}
	send(keyRunes('/'))
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(".txt")})
	assertNames("visible.txt")

	send(tea.KeyMsg{Type: tea.KeyEscape})
	send(keyRunes('.'))
	send(keyRunes('/'))
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(".txt")})
	assertNames(".root.txt,visible.txt,.hidden,nested.txt")
}

func TestColumnLayoutKeepsNameAtNarrowWidths(t *testing.T) {
	m := model{columns: []columnID{columnSize, columnModified, columnRights, columnName}}
	layout := m.columnLayout(25)
	if len(layout) != 3 || layout[2].id != columnName {
		t.Fatalf("narrow layout omitted the Name column: %v", layout)
	}
}

func TestReloadIgnoresOldResultsAndBlocksOpeningOldSelection(t *testing.T) {
	m := newModel(t.TempDir(), sortByName, false)
	m.entries = []entry{{name: "old.txt"}}
	m.loading = false
	reload := tea.KeyMsg{Type: tea.KeyCtrlR}
	first, firstCmd := m.Update(reload)
	second, secondCmd := first.(model).Update(reload)
	m = second.(model)

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || updated.(model).openPrompt {
		t.Fatal("Enter selected an entry while loading")
	}
	updated, _ = m.Update(firstCmd())
	if !updated.(model).loading {
		t.Fatal("an earlier reload completed the current reload")
	}
	updated, _ = updated.(model).Update(secondCmd())
	if updated.(model).loading {
		t.Fatal("the current reload did not complete")
	}
}

var ansiSequence = regexp.MustCompile("\x1b\\[[0-9;]*m")

func visibleWidth(line string) int {
	return runewidth.StringWidth(ansiSequence.ReplaceAllString(line, ""))
}

func newHelpModel() model {
	m := newModel(".", sortByName, false)
	m.quickLook = quickLookQLManage
	return m
}

func TestHelpLinesContainsAllSections(t *testing.T) {
	joined := strings.Join(newHelpModel().helpLines(80), "\n")
	for _, want := range []string{
		"Navigation", "Search", "Sort", "View", "General",
		"move", "open", "parent", "follow link", "select",
		"filter", "clear", "columns", "summary", "reload",
		"name", "date", "type", "size", "creation", "modified", "reverse",
		"quit", "close help", "Ctrl+R",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("help block missing %q", want)
		}
	}
}

func TestHelpLinesQuickLookAvailability(t *testing.T) {
	joined := strings.Join(newHelpModel().helpLines(80), "\n")
	if supportsQuickLook(runtime.GOOS) {
		if !strings.Contains(joined, "quick look") {
			t.Error("help block should list quick look where supported")
		}
		return
	}
	if strings.Contains(joined, "quick look") {
		t.Error("help block should not list quick look where unsupported")
	}
}

func TestHelpLinesRespectWidth(t *testing.T) {
	m := newHelpModel()
	for _, width := range []int{32, 33, 40, 57, 58, 64, 80, 100, 120, 200} {
		for i, line := range m.helpLines(width) {
			if got := visibleWidth(line); got > width {
				t.Errorf("width %d: help line %d has visible width %d: %q", width, i, got, line)
			}
		}
	}
}

func TestHelpLinesCompactFallback(t *testing.T) {
	lines := newHelpModel().helpLines(30)
	if len(lines) != 7 {
		t.Fatalf("compact help has %d lines, want 7", len(lines))
	}
	if !strings.HasPrefix(lines[0], "Help · lx v") {
		t.Errorf("compact help title = %q, want prefix \"Help · lx v\"", lines[0])
	}
	if !strings.Contains(strings.Join(lines, "\n"), ". dotfiles") {
		t.Fatal("compact help omitted the dotfile or recount shortcut")
	}
}

func TestListHeightSubtractsHelpHeight(t *testing.T) {
	m := newHelpModel()
	m.height, m.width = 40, 80
	base := m.listHeight()
	if base != 35 {
		t.Fatalf("listHeight without help = %d, want 35", base)
	}
	m.showHelp = true
	want := 35 - len(m.helpLines(80))
	if got := m.listHeight(); got != want {
		t.Fatalf("listHeight with help = %d, want %d", got, want)
	}
	if want >= base {
		t.Fatalf("help must shrink the list: base %d, with help %d", base, want)
	}
}

func TestHelpViewRendersHelpBlock(t *testing.T) {
	m := newHelpModel()
	m.height, m.width = 30, 80
	m.loading = false
	m.showHelp = true
	view := m.View()
	if !strings.Contains(view, "Navigation") {
		t.Error("View with showHelp missing Navigation section")
	}
	for i, line := range strings.Split(view, "\n") {
		if got := visibleWidth(line); got > 80 {
			t.Errorf("view line %d has visible width %d: %q", i, got, line)
		}
	}
	t.Logf("rendered help view at 80x30:\n%s", view)
}

func TestSelectedText(t *testing.T) {
	for _, tc := range []struct {
		line       string
		start, end int
		want       string
	}{
		{"lx  /tmp/demo", 4, 7, "/tmp"},
		{"lx  /tmp/demo", 7, 4, "/tmp"},
		{"äö abc", 0, 1, "äö"},
		{"hello", 2, 2, ""},
	} {
		if got := selectedText(tc.line, tc.start, tc.end); got != tc.want {
			t.Errorf("selectedText(%q, %d, %d) = %q, want %q", tc.line, tc.start, tc.end, got, tc.want)
		}
	}
}
