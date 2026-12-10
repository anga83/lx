package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestLoadConfigUsesDefaultsAndOverridesOnlySpecifiedFields(t *testing.T) {
	missing, err := loadConfigFile(filepath.Join(t.TempDir(), "missing.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(missing, defaultConfig()) {
		t.Fatalf("missing config = %#v, want defaults %#v", missing, defaultConfig())
	}

	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("sort:\n  by: size\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	partial, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantPartial := defaultConfig()
	wantPartial.mode = sortBySize
	if !reflect.DeepEqual(partial, wantPartial) {
		t.Fatalf("partial config = %#v, want %#v", partial, wantPartial)
	}

	content := `sort:
  by: size
  date: creation
  reverse: true
columns: [name, creation, modified, rights]
status: [search, " <> ", quit]
summary:
  enabled: true
quicklook: native
directory-size: true
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.mode != sortBySize || !got.useCreationTime || !got.reverse || !got.showSummary ||
		got.disableDirectorySizes || got.quickLook != quickLookNative {
		t.Fatalf("loaded config has incorrect scalar settings: %#v", got)
	}
	if want := []columnID{columnName, columnCreation, columnModified, columnRights}; !reflect.DeepEqual(got.columns, want) {
		t.Fatalf("columns = %v, want %v", got.columns, want)
	}
	if want := []string{"search", " <> ", "quit"}; !reflect.DeepEqual(got.status, want) {
		t.Fatalf("status = %v, want %v", got.status, want)
	}

	if err := os.WriteFile(path, []byte("directory-size: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	disabled, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !disabled.disableDirectorySizes {
		t.Fatal("directory-size: false did not disable directory sizing")
	}
}

func TestLoadConfigTreatsEmptyFilesAsDefaults(t *testing.T) {
	for _, content := range []string{"", " \n\t  "} {
		path := filepath.Join(t.TempDir(), "config.yml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		config, err := loadConfigFile(path)
		if err != nil {
			t.Fatalf("loadConfigFile(%q): %v", content, err)
		}
		if !reflect.DeepEqual(config, defaultConfig()) {
			t.Fatalf("loadConfigFile(%q) = %#v, want defaults %#v", content, config, defaultConfig())
		}
	}
}

func TestLoadConfigAcceptsDisabledQuickLook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("quicklook: none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.quickLook != quickLookNone {
		t.Fatalf("quicklook mode = %q, want %q", config.quickLook, quickLookNone)
	}
}

func TestLoadConfigAllowsOnlyNameColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("columns: [name]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(config.columns, []columnID{columnName}) {
		t.Fatalf("columns = %v, want only Name", config.columns)
	}
}

func TestLoadConfigRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "unknown sort", content: "sort:\n  by: newest\n"},
		{name: "unknown quicklook mode", content: "quicklook: other\n"},
		{name: "name column required", content: "columns: [size, modified]\n"},
		{name: "unknown column", content: "columns: [name, size, modified, magic]\n"},
		{name: "unknown field", content: "other: true\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfigFile(path); err == nil {
				t.Fatal("invalid configuration was accepted")
			}
		})
	}
}

func TestLoadConfigAllowsEmptyStatusLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("status: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.status == nil || len(config.status) != 0 {
		t.Fatalf("status = %#v, want explicitly empty list", config.status)
	}
	if got := newModelWithConfig(".", config).footer(80); got != "" {
		t.Fatalf("empty status line rendered as %q", got)
	}
}

func TestLoadEntriesCollectsRightsAndOwner(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data.txt")
	if err := os.WriteFile(path, []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}
	entries, err := loadEntries(root, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range entries {
		if item.name != "data.txt" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(item.rights, info.Mode().String()) {
			t.Fatalf("rights = %q, want prefix %q", item.rights, info.Mode().String())
		}
		if item.owner == "" {
			t.Fatal("owner metadata is empty")
		}
		return
	}
	t.Fatal("loaded entries do not contain data.txt")
}

func TestCLIOverridesOnlyExplicitConfigValues(t *testing.T) {
	config := defaultConfig()
	config.mode = sortBySize
	config.reverse = true
	got, err := applyCLIOverrides(config, "modified", true, false, false, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.mode != sortByModified || !got.reverse {
		t.Fatalf("sort-only override = mode %q, reverse %t", got.mode, got.reverse)
	}
	got, err = applyCLIOverrides(config, "", false, false, true, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.mode != sortBySize || got.reverse {
		t.Fatalf("reverse=false override = mode %q, reverse %t", got.mode, got.reverse)
	}
	if _, err := applyCLIOverrides(config, "invalid", true, false, false, "", false); err == nil {
		t.Fatal("invalid explicit sort mode was accepted")
	}
}

func TestColumnLayoutRespectsOrderAndAvailableWidth(t *testing.T) {
	m := model{
		width: 40,
		columns: []columnID{
			columnName, columnSize, columnModified, columnCreation,
			columnType, columnRights, columnOwner,
		},
		entries: []entry{{name: "document.pdf", size: 12, rights: "-rw-r--r--", owner: "alice"}},
	}
	if got := len(m.columnLayout(20)); got != 3 {
		t.Fatalf("columns at width 20 = %d, want the first 3 configured columns", got)
	}
	if got := len(m.columnLayout(40)); got <= 3 {
		t.Fatalf("columns at width 40 = %d, want additional columns", got)
	}
	if got := len(m.columnLayout(100)); got != 7 {
		t.Fatalf("columns at width 100 = %d, want all 7", got)
	}
	for _, columns := range [][]columnID{{columnName}, {columnName, columnSize}} {
		if got := len((model{columns: columns}).columnLayout(80)); got != len(columns) {
			t.Errorf("column layout for %v has %d columns", columns, got)
		}
	}
	header := m.renderHeader(m.columnLayout(100))
	if strings.Index(header, "NAME") > strings.Index(header, "SIZE") ||
		strings.Index(header, "SIZE") > strings.Index(header, "MODIFIED") ||
		strings.Index(header, "MODIFIED") > strings.Index(header, "CREATION") {
		t.Fatalf("column headers do not follow configured order: %s", header)
	}
	view := m.View()
	for i, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > m.width {
			t.Errorf("line %d has width %d, exceeds %d: %q", i, got, m.width, line)
		}
	}
}

func TestColumnSelectionIsTemporaryAndKeepsName(t *testing.T) {
	m := model{columns: []columnID{columnName, columnSize, columnModified}}
	updated, _ := m.Update(keyRunes('v'))
	m = updated.(model)
	if !m.columnsDialog {
		t.Fatal("v did not open column selection")
	}
	updated, _ = m.Update(keyRunes('4'))
	m = updated.(model)
	if len(m.columns) != 4 || m.columns[3] != columnCreation {
		t.Fatalf("toggle added columns %v, want Creation appended", m.columns)
	}
	updated, _ = m.Update(keyRunes('1'))
	m = updated.(model)
	if len(m.columns) != 4 || !containsColumn(m.columns, columnName) {
		t.Fatalf("column selection removed Name: %v", m.columns)
	}
	updated, _ = m.Update(keyRunes('2'))
	m = updated.(model)
	updated, _ = m.Update(keyRunes('3'))
	m = updated.(model)
	updated, _ = m.Update(keyRunes('4'))
	m = updated.(model)
	if len(m.columns) != 1 || !containsColumn(m.columns, columnName) {
		t.Fatalf("column selection did not preserve only Name: %v", m.columns)
	}
	_, cmd := m.Update(keyRunes('q'))
	if cmd != nil {
		t.Fatal("q in the column selector unexpectedly triggered a command")
	}
}

func TestAddingSizeColumnReloadsWithDirectorySizes(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "nested.txt"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := model{
		dir:           root,
		columns:       []columnID{columnName, columnModified, columnType},
		columnsDialog: true,
	}
	withoutSize := m.load()().(loadedMsg)
	for _, item := range withoutSize.entries {
		if item.name == "folder" && item.size != 0 {
			t.Fatalf("folder size without the Size column = %d, want 0", item.size)
		}
	}

	updated, cmd := m.Update(keyRunes('2'))
	loadedModel := updated.(model)
	if !loadedModel.loading || cmd == nil {
		t.Fatal("adding the Size column did not start a directory reload")
	}
	loaded := cmd().(loadedMsg)
	for _, item := range loaded.entries {
		if item.name == "folder" {
			if item.size != 5 {
				t.Fatalf("folder size after adding Size = %d, want 5", item.size)
			}
			return
		}
	}
	t.Fatal("reloaded entries do not contain folder")
}

func TestDisabledDirectorySizesShowPlaceholder(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "nested.txt"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := model{
		dir:                   root,
		columns:               []columnID{columnName, columnSize, columnModified},
		disableDirectorySizes: true,
	}
	loaded := m.load()().(loadedMsg)
	if loaded.err != nil {
		t.Fatal(loaded.err)
	}
	var folderFound bool
	for _, item := range loaded.entries {
		if item.name != "folder" {
			continue
		}
		folderFound = true
		if item.size != 0 {
			t.Fatalf("folder size with directory-size: false = %d, want 0", item.size)
		}
		if got := m.columnValue(item, columnSize, 10); got != "-" {
			t.Fatalf("directory Size cell = %q, want dash", got)
		}
	}
	if !folderFound {
		t.Fatal("loaded entries do not contain folder")
	}
	if got := m.columnValue(entry{name: "file.txt", size: 4}, columnSize, 10); got != "4  B" {
		t.Fatalf("file Size cell = %q, want file size", got)
	}
}

func TestConfigurableStatusAndSummaryUseVisibleEntries(t *testing.T) {
	m := model{
		status: []string{"search", " :: ", "quit"},
		entries: []entry{
			{name: "..", isDir: true, isParent: true, size: 100},
			{name: "match.txt", size: 4},
			{name: "other.txt", size: 20},
			{name: "folder", isDir: true, size: 10},
		},
		searchQuery: "match",
	}
	m.filteredEntries = filterEntries(m.entries, m.searchQuery)
	if got, want := m.footer(100), "/ search :: q quit"; got != want {
		t.Fatalf("footer = %q, want %q", got, want)
	}
	if got := m.summary(m.visibleEntries()); !strings.Contains(got, "1 Files") || !strings.Contains(got, "Total Size: 4  B") {
		t.Fatalf("filtered summary = %q, want one matching file totaling 4 bytes", got)
	}
	if got := m.summary(nil); got != "Total Size: 0  B" {
		t.Fatalf("empty summary = %q, want only total size", got)
	}
}

func TestStatusCanExposeColumnsReloadAndSummaryActions(t *testing.T) {
	m := model{status: []string{"columns", " | ", "reload", " | ", "summary"}}
	if got, want := m.footer(100), "Columns v | Reload Ctrl+R | Summary u"; got != want {
		t.Fatalf("footer = %q, want %q", got, want)
	}
}

func TestSummaryHotkeyTemporarilyTogglesVisibility(t *testing.T) {
	m := model{showSummary: false}
	updated, _ := m.Update(keyRunes('u'))
	m = updated.(model)
	if !m.showSummary {
		t.Fatal("u did not enable the summary")
	}
	updated, _ = m.Update(keyRunes('u'))
	if updated.(model).showSummary {
		t.Fatal("second u did not hide the summary")
	}
}

func TestHelpListsTemporarySummaryToggle(t *testing.T) {
	m := model{width: 80, height: 24, showHelp: true}
	view := m.View()
	for _, action := range []string{"v columns", "Ctrl+R reload", "u summary"} {
		if !strings.Contains(view, action) {
			t.Errorf("help view does not show %q", action)
		}
	}
}

func TestDefaultFooterPreservesResponsiveLegacyText(t *testing.T) {
	m := model{status: defaultConfig().status}
	tests := []struct {
		width int
		want  string
	}{
		{width: 100, want: "/ search · Sort: n name · d date · t type · s size · c created · m modified · r reverse | Enter open · Backspace parent · ? help · q quit"},
		{width: 58, want: "/ search · Sort: n/d/t/s · c/m date · r reverse | Enter open · Backspace parent · ? help"},
		{width: 38, want: "/ search · Sort n/d/t/s/r · c/m date | Enter open · Backspace parent · ?"},
		{width: 20, want: "/ search · Sort n/d/t/s/r · c/m date | Enter open · Backspace parent"},
	}
	for _, test := range tests {
		if got := m.footer(test.width); got != test.want {
			t.Errorf("footer(%d) = %q, want %q", test.width, got, test.want)
		}
	}
}

func TestSummaryIsRenderedAboveStatusAndUsesSearchResults(t *testing.T) {
	m := model{
		width:           80,
		height:          12,
		showSummary:     true,
		columns:         defaultConfig().columns,
		status:          []string{"quit"},
		searchQuery:     "match",
		entries:         []entry{{name: "match.txt", size: 4}, {name: "other.txt", size: 20}},
		filteredEntries: []entry{{name: "match.txt", size: 4}},
	}
	lines := strings.Split(m.View(), "\n")
	summaryIndex, statusIndex := -1, -1
	for i, line := range lines {
		if strings.Contains(line, "Total Size:") {
			summaryIndex = i
		}
		if strings.Contains(line, "q quit") {
			statusIndex = i
		}
	}
	if summaryIndex < 0 || !strings.Contains(lines[summaryIndex], "1 Files") ||
		!strings.Contains(lines[summaryIndex], "Total Size: 4  B") {
		t.Fatalf("summary line does not reflect filtered entries: %q", lines)
	}
	if statusIndex <= summaryIndex {
		t.Fatalf("status line index %d is not after summary index %d", statusIndex, summaryIndex)
	}
}

func keyRunes(value rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{value}}
}
