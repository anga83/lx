package main

import (
	"regexp"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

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
	if len(lines) != 6 {
		t.Fatalf("compact help has %d lines, want 6", len(lines))
	}
	if !strings.HasPrefix(lines[0], "Help · lx v") {
		t.Errorf("compact help title = %q, want prefix \"Help · lx v\"", lines[0])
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
