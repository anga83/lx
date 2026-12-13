package main

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestOSC52SequenceEncodesBase64(t *testing.T) {
	got := osc52Sequence("hello")
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("hello")) + "\x07"
	if got != want {
		t.Errorf("osc52Sequence = %q, want %q", got, want)
	}
}

func TestClipboardCommandPreferenceOrder(t *testing.T) {
	found := map[string]string{
		"/usr/bin/wl-copy": "wl-copy",
		"/usr/bin/xclip":   "xclip",
	}
	lookPath := func(name string) (string, error) {
		for path, tool := range found {
			if tool == name {
				return path, nil
			}
		}
		return "", errors.New("not found")
	}

	name, args, ok := clipboardCommand("linux", lookPath)
	if !ok || name != "/usr/bin/wl-copy" {
		t.Errorf("clipboardCommand = %q, %v, %v; want wl-copy preferred", name, args, ok)
	}

	delete(found, "/usr/bin/wl-copy")
	name, _, ok = clipboardCommand("linux", lookPath)
	if !ok || name != "/usr/bin/xclip" {
		t.Errorf("clipboardCommand = %q, %v, %v; want xclip fallback", name, args, ok)
	}
}

func TestClipboardCommandWindowsUsesClip(t *testing.T) {
	lookPath := func(name string) (string, error) {
		if name == "clip" {
			return "C:\\Windows\\clip.exe", nil
		}
		return "", errors.New("not found")
	}
	name, _, ok := clipboardCommand("windows", lookPath)
	if !ok || name != "C:\\Windows\\clip.exe" {
		t.Errorf("clipboardCommand on windows = %q, %v; want clip", name, ok)
	}
}

func TestClipboardCommandNoneAvailable(t *testing.T) {
	lookPath := func(string) (string, error) { return "", errors.New("not found") }
	if _, _, ok := clipboardCommand("linux", lookPath); ok {
		t.Error("clipboardCommand should report no backend without tools")
	}
}

func TestClipboardCommandForOSDarwinPrefersPbcopy(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	name, _, ok := clipboardCommandForOS("darwin")
	if !ok || filepath.Base(name) != "pbcopy" {
		t.Errorf("clipboardCommandForOS = %q, %v; want pbcopy", name, ok)
	}
}

func TestRunClipboardCommandWritesStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	file := filepath.Join(t.TempDir(), "out.txt")
	if err := runClipboardCommand("tee", []string{file}, "clipboard text", 5*time.Second); err != nil {
		t.Fatalf("runClipboardCommand: %v", err)
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(content) != "clipboard text" {
		t.Errorf("output = %q, want %q", content, "clipboard text")
	}
}

func TestRunClipboardCommandTimesOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	if err := runClipboardCommand("sleep", []string{"5"}, "", 50*time.Millisecond); err == nil {
		t.Error("runClipboardCommand should fail when the tool exceeds the timeout")
	}
}

func TestWriteOSC52Fallback(t *testing.T) {
	// The fallback must not fail when no terminal consumes the sequence.
	if err := writeOSC52("fallback"); err != nil {
		t.Errorf("writeOSC52: %v", err)
	}
}

func clipboardTestModel() model {
	m := newModel(".", sortByName, false)
	m.loading = false
	m.width, m.height = 80, 24
	m.entries = []entry{
		{name: "..", path: "/tmp/parent", isDir: true, isParent: true},
		{name: "notes.txt", path: "/tmp/parent/notes.txt"},
	}
	m.cursor = 1
	return m
}

func keyPress(key string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func TestCopySelectionLabels(t *testing.T) {
	item := entry{name: "notes.txt", path: "/tmp/parent/notes.txt"}
	if text, label := copySelection(item, true); text != item.name || label != "name" {
		t.Errorf("copySelection name = %q, %q", text, label)
	}
	if text, label := copySelection(item, false); text != item.path || label != "path" {
		t.Errorf("copySelection path = %q, %q", text, label)
	}
}

func TestCopyKeysReturnClipboardCommand(t *testing.T) {
	for _, key := range []string{"y", "Y"} {
		m := clipboardTestModel()
		updated, cmd := m.Update(keyPress(key))
		if cmd == nil {
			t.Errorf("key %q did not schedule a clipboard command", key)
			continue
		}
		if _, ok := updated.(model); !ok {
			t.Errorf("key %q did not return the model", key)
		}
	}
}

func TestCopyKeyWithoutSelection(t *testing.T) {
	m := clipboardTestModel()
	m.cursor = 99
	if _, cmd := m.Update(keyPress("y")); cmd != nil {
		t.Error("copy key beyond the list must not schedule a command")
	}
	m.loading = true
	m.cursor = 1
	if _, cmd := m.Update(keyPress("y")); cmd != nil {
		t.Error("copy key while loading must not schedule a command")
	}
}

func TestClipboardResultShowsFlash(t *testing.T) {
	m := clipboardTestModel()
	updated, cmd := m.Update(tea.Msg(clipboardResultMsg{label: "path"}))
	m = updated.(model)
	if m.flash != "Copied path to clipboard" {
		t.Errorf("flash = %q", m.flash)
	}
	if cmd == nil {
		t.Fatal("successful copy must schedule the flash clear")
	}
	if view := m.View(); !strings.Contains(view, "Copied path to clipboard") {
		t.Errorf("View missing flash: %q", view)
	}
}

func TestClipboardResultErrorFlash(t *testing.T) {
	m := clipboardTestModel()
	updated, _ := m.Update(tea.Msg(clipboardResultMsg{label: "name", err: errors.New("boom")}))
	m = updated.(model)
	if m.flash != "Could not copy name: boom" {
		t.Errorf("flash = %q", m.flash)
	}
}

func TestFlashClearRespectsSequence(t *testing.T) {
	m := clipboardTestModel()
	updated, _ := m.Update(tea.Msg(clipboardResultMsg{label: "path"}))
	m = updated.(model)
	seq := m.flashSeq

	updated, _ = m.Update(tea.Msg(flashClearMsg{seq: seq + 1}))
	m = updated.(model)
	if m.flash == "" {
		t.Error("a stale clear must not hide a newer flash")
	}

	updated, _ = m.Update(tea.Msg(flashClearMsg{seq: seq}))
	m = updated.(model)
	if m.flash != "" {
		t.Errorf("flash = %q, want cleared", m.flash)
	}
}

func TestFlashHiddenDuringSearch(t *testing.T) {
	m := clipboardTestModel()
	m.flash = "Copied path to clipboard"
	m.searchActive = true
	m.searchQuery = "no"
	if view := m.View(); strings.Contains(view, "Copied path to clipboard") {
		t.Error("flash must not override the search footer")
	}
}

func TestHelpListsCopyKeys(t *testing.T) {
	joined := strings.Join(newHelpModel().helpLines(80), "\n")
	for _, want := range []string{"copy absolute path", "copy name"} {
		if !strings.Contains(joined, want) {
			t.Errorf("help block missing %q", want)
		}
	}
}

func TestStatusBarCopyItem(t *testing.T) {
	if got := statusItemLabel("copy", 80); got != "y copy name" {
		t.Errorf("statusItemLabel(copy, 80) = %q", got)
	}
	if got := statusItemLabel("copy", 20); got != "y" {
		t.Errorf("statusItemLabel(copy, 20) = %q", got)
	}
}
