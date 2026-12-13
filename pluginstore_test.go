package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// withPlugInStoreServer serves a catalog and plug-in files from a local
// server. The files map keys URLs relative to the plug-ins base.
func withPlugInStoreServer(t *testing.T, files map[string]string) {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is not available")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/plug-ins/")
		if content, ok := files[name]; ok {
			fmt.Fprint(w, content)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	old := plugInRawBase
	plugInRawBase = server.URL + "/plug-ins/"
	t.Cleanup(func() { plugInRawBase = old })
}

const md5PlugInYML = "name: md5\nversion: v0.2\ndescription: MD5 hash column\ncolumns:\n  - id: md5\n    value: md5\n"
const zipPlugInYML = "name: zip\nversion: v0.1\ndescription: Zip hotkey\nhotkeys:\n  - key: z\n    command: zip -r \"{name}.zip\" \"{name}\"\n"

func TestPlugInDialogShowsDependencyAvailability(t *testing.T) {
	bin := t.TempDir()
	name := "unzip"
	content := []byte("#!/bin/sh\nexit 0\n")
	if runtime.GOOS == "windows" {
		name += ".exe"
		content = nil // LookPath only checks that the Windows executable exists.
	}
	if err := os.WriteFile(filepath.Join(bin, name), content, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	model := newPlugInDialog("Install plug-ins", []storePlugIn{{
		name: "zip", dependencies: pluginDependencies{
			Mandatory: []string{"zip"}, Optional: []string{"unzip", "unrar"},
		},
	}}, nil)
	view := model.View()
	for _, want := range []string{"required: zip (missing)", "optional available: unzip"} {
		if !strings.Contains(view, want) {
			t.Errorf("plug-in dialog missing dependency information %q:\n%s", want, view)
		}
	}
}

func TestFetchCatalogValidatesEntries(t *testing.T) {
	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n  - zip.yml\n",
	})
	names, err := fetchCatalog()
	if err != nil {
		t.Fatalf("fetchCatalog: %v", err)
	}
	if len(names) != 2 || names[0] != "md5.yml" || names[1] != "zip.yml" {
		t.Errorf("fetchCatalog = %v, want [md5.yml zip.yml]", names)
	}

	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - ../evil.yml\n",
	})
	if _, err := fetchCatalog(); err == nil || !strings.Contains(err.Error(), "plain file name") {
		t.Errorf("path traversal error = %v, want \"plain file name\"", err)
	}

	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n  - md5.yml\n",
	})
	if _, err := fetchCatalog(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate error = %v, want \"duplicate\"", err)
	}

	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "unknown-field: yes\n",
	})
	if _, err := fetchCatalog(); err == nil {
		t.Error("unknown catalog fields should fail loudly")
	}
}

func TestCollectStorePlugInsLocalState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "lx", "plug-ins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// md5 is installed and active, zip is installed but disabled, git is a
	// catalog entry without a local copy.
	if err := os.WriteFile(filepath.Join(dir, "md5.yml"), []byte(strings.Replace(md5PlugInYML, "v0.2", "v0.1", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zip.yml.off"), []byte(zipPlugInYML), 0o600); err != nil {
		t.Fatal(err)
	}
	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n  - zip.yml\n  - git.yml\n",
		"md5.yml":     md5PlugInYML,
		"zip.yml":     zipPlugInYML,
		"git.yml":     "name: git\nversion: v0.2\ndescription: Git column\ncolumns:\n  - id: git\n    value: git\n",
	})

	items, err := collectStorePlugIns()
	if err != nil {
		t.Fatalf("collectStorePlugIns: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("collectStorePlugIns = %d items, want 3", len(items))
	}
	if !items[0].active || items[0].disabled || items[0].localVersion != "v0.1" || items[0].version != "v0.2" {
		t.Errorf("md5 state = %+v, want active with local v0.1 and remote v0.2", items[0])
	}
	if !items[0].checked {
		t.Errorf("md5 checked = false, want true: the plug-in is installed")
	}
	if items[1].active || !items[1].disabled || !items[1].checked {
		t.Errorf("zip state = %+v, want downloaded-but-disabled and checked", items[1])
	}
	if items[2].active || items[2].disabled || items[2].checked {
		t.Errorf("git state = %+v, want not installed and unchecked", items[2])
	}
}

func TestComparePlugInVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.1", "v0.2", -1, true},
		{"v0.2", "v0.10", -1, true},
		{"1.0", "1.0.1", -1, true},
		{"v1", "v1.0.0", 0, true},
		{"v0.2", "v0.1", 1, true},
		{"", "v1.0", 0, false},
		{"v1.0", "beta", 0, false},
		{"next", "", 0, false},
	}
	for _, item := range cases {
		got, ok := comparePlugInVersions(item.a, item.b)
		if got != item.want || ok != item.ok {
			t.Errorf("comparePlugInVersions(%q, %q) = %d, %v; want %d, %v", item.a, item.b, got, ok, item.want, item.ok)
		}
	}
}

func TestUpdateCandidatesOnlyOffersNewer(t *testing.T) {
	items := []storePlugIn{
		{file: "md5.yml", name: "md5", version: "v0.2", localVersion: "v0.1", active: true, checked: true},
		{file: "zip.yml", name: "zip", version: "v0.1", localVersion: "v0.1", active: true},
		{file: "git.yml", name: "git", version: "v0.2", disabled: true},
		{file: "lines.yml", name: "lines", version: "v0.3", active: true},
	}
	items[3].localVersion = "future"
	candidates := updateCandidates(items)
	if len(candidates) != 1 || candidates[0].name != "md5" {
		t.Fatalf("updateCandidates = %+v, want only md5", candidates)
	}
	if candidates[0].note != "v0.1 → v0.2" {
		t.Errorf("note = %q, want \"v0.1 → v0.2\"", candidates[0].note)
	}
}

func TestApplyPlugInSelectionInstallsDisablesAndReenables(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n  - zip.yml\n",
		"md5.yml":     md5PlugInYML,
		"zip.yml":     zipPlugInYML,
	})

	// Install two new plug-ins.
	items := []storePlugIn{
		{file: "md5.yml", name: "md5", version: "v0.2", checked: true},
		{file: "zip.yml", name: "zip", version: "v0.1", checked: true},
	}
	lines, err := applyPlugInSelection(items)
	if err != nil {
		t.Fatalf("applyPlugInSelection: %v", err)
	}
	dir, _ := pluginDirectory()
	if _, err := os.Stat(filepath.Join(dir, "md5.yml")); err != nil {
		t.Errorf("md5.yml was not installed: %v", err)
	}
	if len(lines) != 2 {
		t.Errorf("lines = %v, want two install lines", lines)
	}

	// Disable the installed plug-in; a stale .yml.off is overwritten.
	items = []storePlugIn{
		{file: "md5.yml", name: "md5", active: true, checked: true},
		{file: "zip.yml", name: "zip", active: true},
	}
	lines, err = applyPlugInSelection(items)
	if err != nil {
		t.Fatalf("applyPlugInSelection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "zip.yml")); !os.IsNotExist(err) {
		t.Errorf("zip.yml should be gone, stat = %v", err)
	}
	off, err := os.ReadFile(filepath.Join(dir, "zip.yml.off"))
	if err != nil {
		t.Fatalf("zip.yml.off: %v", err)
	}
	if string(off) != zipPlugInYML {
		t.Errorf("zip.yml.off = %q, want the plug-in YAML", off)
	}

	// Re-enable it: the disabled copy moves back, nothing is downloaded.
	items = []storePlugIn{{file: "zip.yml", name: "zip", disabled: true, checked: true}}
	lines, err = applyPlugInSelection(items)
	if err != nil {
		t.Fatalf("applyPlugInSelection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "zip.yml")); err != nil {
		t.Errorf("zip.yml was not re-enabled: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "zip.yml.off")); !os.IsNotExist(err) {
		t.Errorf("zip.yml.off should be gone, stat = %v", err)
	}
}

func TestApplyPlugInUpdatesKeepsDisabledState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n",
		"md5.yml":     strings.Replace(md5PlugInYML, "v0.2", "v0.3", 1),
	})
	dir, _ := ensurePluginDirectory()
	if err := os.WriteFile(filepath.Join(dir, "md5.yml.off"), []byte(md5PlugInYML), 0o600); err != nil {
		t.Fatal(err)
	}

	items := []storePlugIn{{file: "md5.yml", name: "md5", version: "v0.3", localVersion: "v0.2", disabled: true, checked: true}}
	lines, err := applyPlugInUpdates(items)
	if err != nil {
		t.Fatalf("applyPlugInUpdates: %v", err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "v0.3") {
		t.Errorf("lines = %v, want an update line mentioning v0.3", lines)
	}
	updated, err := os.ReadFile(filepath.Join(dir, "md5.yml.off"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "v0.3") {
		t.Errorf("md5.yml.off = %q, want the newer version", updated)
	}
}

func TestRunUpdatePlugInsWithoutCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	withPlugInStoreServer(t, map[string]string{
		"catalog.yml": "plug-ins:\n  - md5.yml\n",
		"md5.yml":     md5PlugInYML,
	})

	output := captureStdout(t, func() {
		if err := runUpdatePlugIns(); err != nil {
			t.Errorf("runUpdatePlugIns: %v", err)
		}
	})
	if !strings.Contains(output, "up to date") {
		t.Errorf("output = %q, want an up-to-date message", output)
	}
}

func TestPlugInDialogTogglesAndApplies(t *testing.T) {
	var received []storePlugIn
	apply := func(items []storePlugIn) ([]string, error) {
		received = items
		return []string{"applied"}, nil
	}
	model := newPlugInDialog("Plug-ins", []storePlugIn{
		{file: "md5.yml", name: "md5", checked: true},
		{file: "zip.yml", name: "zip"},
	}, apply)

	key := func(runes ...rune) tea.KeyMsg {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: runes}
	}
	update := func(m plugInDialogModel, msg tea.Msg) (plugInDialogModel, tea.Cmd) {
		next, cmd := m.Update(msg)
		return next.(plugInDialogModel), cmd
	}
	// "1" unchecks the pre-checked plug-in, "2" checks the new one.
	var cmd tea.Cmd
	model, _ = update(model, key('1'))
	model, cmd = update(model, key('2'))
	if model.items[0].checked || !model.items[1].checked {
		t.Fatalf("items after toggling = %+v", model.items)
	}
	if cmd != nil {
		t.Fatal("a toggle must not start applying")
	}
	model, cmd = update(model, tea.KeyMsg{Type: tea.KeyEnter})
	if !model.busy || cmd == nil {
		t.Fatal("Enter must start applying")
	}
	result := cmd().(plugInApplyMsg)
	if len(result.lines) != 1 || result.lines[0] != "applied" {
		t.Errorf("apply result = %+v, want [applied]", result)
	}
	if len(received) != 2 || received[0].checked || !received[1].checked {
		t.Errorf("applied items = %+v", received)
	}
	model, _ = update(model, result)
	final := model
	if final.result == nil || final.err != "" {
		t.Errorf("final dialog = %+v, want the apply result and no error", final)
	}
}

// captureStdout runs fn while capturing everything it prints to stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = old }()
	fn()
	writer.Close()
	var builder strings.Builder
	if _, err := io.Copy(&builder, reader); err != nil {
		t.Fatal(err)
	}
	return builder.String()
}

func TestLoadPluginsIgnoresCatalog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on the HOME environment variable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "lx", "plug-ins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A catalog file copied from the repository must not be parsed as a
	// plug-in, even though its content is not valid plug-in YAML.
	if err := os.WriteFile(filepath.Join(dir, "catalog.yml"), []byte("plug-ins:\n  - md5.yml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "md5.yml"), []byte(md5PlugInYML), 0o600); err != nil {
		t.Fatal(err)
	}
	plugins, _, err := loadPlugins()
	if err != nil {
		t.Fatalf("loadPlugins: %v", err)
	}
	if len(plugins) != 1 || plugins[0].name != "md5" {
		t.Errorf("loadPlugins = %+v, want only md5", plugins)
	}
}
