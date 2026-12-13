package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"gopkg.in/yaml.v3"
)

// plugInRawBase serves the repository's plug-ins directory from the main
// branch; tests override it with a local server. The catalog itself is
// catalog.yml inside that directory.
var plugInRawBase = "https://raw.githubusercontent.com/anga83/lx/main/plug-ins/"

// storePlugIn is one catalog plug-in together with its local installation
// state. active means the plug-in file exists (.yml), disabled means a
// disabled copy exists (.yml.off); both can be true when the user kept a
// disabled copy next to an active one.
type storePlugIn struct {
	file         string
	name         string
	version      string
	localVersion string
	description  string
	dependencies pluginDependencies
	active       bool
	disabled     bool
	checked      bool
	note         string
}

type catalogFile struct {
	PlugIns []string `yaml:"plug-ins"`
}

func formatPlugInDependencies(dependencies pluginDependencies) string {
	var parts []string
	if len(dependencies.Mandatory) > 0 {
		var mandatory []string
		for _, name := range dependencies.Mandatory {
			if _, err := exec.LookPath(name); err != nil {
				mandatory = append(mandatory, name+" (missing)")
			} else {
				mandatory = append(mandatory, name)
			}
		}
		parts = append(parts, "required: "+strings.Join(mandatory, ", "))
	}
	if len(dependencies.Optional) > 0 {
		var available []string
		for _, name := range dependencies.Optional {
			if _, err := exec.LookPath(name); err == nil {
				available = append(available, name)
			}
		}
		if len(available) == 0 {
			parts = append(parts, "optional tools: none found")
		} else {
			parts = append(parts, "optional available: "+strings.Join(available, ", "))
		}
	}
	return strings.Join(parts, "; ")
}

// parsePlugInMeta decodes a plug-in file's YAML with the same strictness as
// the engine, for callers that only need the metadata (name, version,
// description).
func parsePlugInMeta(data []byte) (pluginFile, error) {
	var raw pluginFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil {
		return pluginFile{}, err
	}
	return raw, nil
}

// ensurePluginDirectory returns the plug-ins directory, creating it when it
// does not exist yet, so both plug-in commands work on a fresh installation.
func ensurePluginDirectory() (string, error) {
	if dir, ok := pluginDirectory(); ok {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	dir := filepath.Join(home, ".config", "lx", "plug-ins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create plug-ins directory %s: %w", dir, err)
	}
	return dir, nil
}

// curlDownload fetches a URL with curl, like the self-update does.
func curlDownload(url string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("curl", "-LsSf", url)
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("download %s: %s", url, detail)
	}
	if len(output) == 0 {
		return nil, fmt.Errorf("download %s: empty response", url)
	}
	return output, nil
}

// fetchCatalog downloads the catalog and returns the listed plug-in file
// names, validated so a catalog entry can never escape the plug-ins
// directory.
func fetchCatalog() ([]string, error) {
	data, err := curlDownload(plugInRawBase + "catalog.yml")
	if err != nil {
		return nil, err
	}
	var catalog catalogFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&catalog); err != nil {
		return nil, fmt.Errorf("parse catalog: %w", err)
	}
	var names []string
	seen := make(map[string]bool)
	for _, entry := range catalog.PlugIns {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		extension := filepath.Ext(entry)
		if !strings.EqualFold(extension, ".yml") && !strings.EqualFold(extension, ".yaml") {
			return nil, fmt.Errorf("catalog entry %q is not a .yml or .yaml file", entry)
		}
		if filepath.Base(entry) != entry {
			return nil, fmt.Errorf("catalog entry %q must be a plain file name", entry)
		}
		if seen[entry] {
			return nil, fmt.Errorf("duplicate catalog entry %q", entry)
		}
		seen[entry] = true
		names = append(names, entry)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("catalog lists no plug-ins")
	}
	return names, nil
}

// collectStorePlugIns downloads the catalog and every listed plug-in (to read
// name, version, and description) and merges the local installation state.
func collectStorePlugIns() ([]storePlugIn, error) {
	dir, err := ensurePluginDirectory()
	if err != nil {
		return nil, err
	}
	names, err := fetchCatalog()
	if err != nil {
		return nil, err
	}
	items := make([]storePlugIn, 0, len(names))
	for _, name := range names {
		data, err := curlDownload(plugInRawBase + name)
		if err != nil {
			return nil, err
		}
		meta, err := parsePlugInMeta(data)
		if err != nil {
			return nil, fmt.Errorf("remote plug-in %s: %w", name, err)
		}
		item := storePlugIn{file: name, description: meta.Description, dependencies: meta.Dependencies, version: strings.TrimSpace(meta.Version)}
		item.name = strings.TrimSpace(meta.Name)
		if item.name == "" {
			item.name = strings.TrimSuffix(name, filepath.Ext(name))
		}
		for _, candidate := range []string{name, name + ".off"} {
			local, err := os.ReadFile(filepath.Join(dir, candidate))
			if err != nil {
				continue
			}
			localMeta, err := parsePlugInMeta(local)
			if err != nil {
				// An unparseable local copy has no comparable version; it
				// still counts as installed.
				item.localVersion = ""
			} else {
				item.localVersion = strings.TrimSpace(localMeta.Version)
			}
			if strings.EqualFold(candidate, name) {
				item.active = true
			} else {
				item.disabled = true
			}
		}
		item.checked = item.active || item.disabled
		items = append(items, item)
	}
	return items, nil
}

// comparePlugInVersions compares two dotted version tags, ignoring an
// optional leading "v". It returns -1, 0, or 1; ok is false when either
// version cannot be parsed as numbers, so no update is offered for a plug-in
// without a comparable version tag.
func comparePlugInVersions(a, b string) (int, bool) {
	left, okA := parsePlugInVersion(a)
	right, okB := parsePlugInVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < len(left) || i < len(right); i++ {
		var l, r int
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if l < r {
			return -1, true
		}
		if l > r {
			return 1, true
		}
	}
	return 0, true
}

// parsePlugInVersion parses a version tag like "v0.2" or "1.10.1" into its
// numeric components; ok is false for empty or non-numeric versions.
func parsePlugInVersion(version string) ([]int, bool) {
	version = strings.TrimSpace(version)
	version = strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V")
	if version == "" {
		return nil, false
	}
	parts := strings.Split(version, ".")
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		numbers = append(numbers, number)
	}
	return numbers, true
}

// updateCandidates filters the catalog items down to the installed plug-ins
// whose remote version is newer than the installed one.
func updateCandidates(items []storePlugIn) []storePlugIn {
	var candidates []storePlugIn
	for _, item := range items {
		if !item.active && !item.disabled {
			continue
		}
		comparison, ok := comparePlugInVersions(item.version, item.localVersion)
		if !ok || comparison <= 0 {
			continue
		}
		item.note = fmt.Sprintf("%s → %s", item.localVersion, item.version)
		candidates = append(candidates, item)
	}
	return candidates
}

// applyPlugInSelection applies the dialog's checkbox state: a newly checked
// plug-in is downloaded (or re-enabled from its .yml.off copy), an unchecked
// installed plug-in is disabled by renaming it to .yml.off, overwriting an
// existing .yml.off. It returns one summary line per change.
func applyPlugInSelection(items []storePlugIn) ([]string, error) {
	dir, err := ensurePluginDirectory()
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, item := range items {
		path := filepath.Join(dir, item.file)
		offPath := path + ".off"
		label := item.name
		switch {
		case item.active && !item.checked:
			if err := replaceFile(path, offPath); err != nil {
				return lines, fmt.Errorf("disable %s: %w", item.name, err)
			}
			lines = append(lines, fmt.Sprintf("disabled %s (%s.off)", label, item.file))
		case !item.active && item.disabled && item.checked:
			if err := os.Rename(offPath, path); err != nil {
				return lines, fmt.Errorf("enable %s: %w", item.name, err)
			}
			lines = append(lines, fmt.Sprintf("enabled %s", label))
		case !item.active && !item.disabled && item.checked:
			data, err := curlDownload(plugInRawBase + item.file)
			if err != nil {
				return lines, err
			}
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return lines, fmt.Errorf("install %s: %w", item.name, err)
			}
			lines = append(lines, fmt.Sprintf("installed %s %s", label, item.version))
		}
	}
	return lines, nil
}

// applyPlugInUpdates downloads the checked candidates and overwrites the
// installed file, keeping the disabled state of a .yml.off copy.
func applyPlugInUpdates(items []storePlugIn) ([]string, error) {
	dir, err := ensurePluginDirectory()
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, item := range items {
		if !item.checked {
			continue
		}
		data, err := curlDownload(plugInRawBase + item.file)
		if err != nil {
			return lines, err
		}
		path := filepath.Join(dir, item.file)
		if item.disabled && !item.active {
			path += ".off"
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return lines, fmt.Errorf("update %s: %w", item.name, err)
		}
		lines = append(lines, fmt.Sprintf("updated %s to %s", item.name, item.version))
	}
	return lines, nil
}

// replaceFile renames source onto target, overwriting an existing target
// (os.Rename alone fails on Windows when the target exists).
func replaceFile(source, target string) error {
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(source, target)
}

// --- interactive plug-in dialog ---------------------------------------------
//
// The dialog works like the columns dialog: every row has a checkbox that a
// single keypress (1-9, then a-z) toggles; Enter applies the selection and
// Esc cancels. Unlike the columns dialog the changes are applied when the
// dialog is confirmed, not on every toggle, so a confirmation only downloads
// what the user actually chose.

type plugInDialogModel struct {
	title  string
	items  []storePlugIn
	apply  func([]storePlugIn) ([]string, error)
	busy   bool
	result []string
	err    string
	width  int
}

type plugInApplyMsg struct {
	lines []string
	err   string
}

func newPlugInDialog(title string, items []storePlugIn, apply func([]storePlugIn) ([]string, error)) plugInDialogModel {
	return plugInDialogModel{title: title, items: items, apply: apply, width: 80}
}

func (m plugInDialogModel) Init() tea.Cmd { return nil }

func (m plugInDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyMsg:
		if m.busy {
			if msg.Type == tea.KeyCtrlC {
				return m, tea.Quit
			}
			return m, nil
		}
		switch msg.String() {
		case "esc", "escape", "ctrl+c":
			return m, tea.Quit
		case "enter":
			m.busy = true
			return m, applyPlugInsCmd(m)
		default:
			if index := columnDialogIndex(msg.String(), len(m.items)); index >= 0 {
				m.items[index].checked = !m.items[index].checked
			}
		}
	case plugInApplyMsg:
		m.busy = false
		m.result = msg.lines
		m.err = msg.err
		return m, tea.Quit
	}
	return m, nil
}

func applyPlugInsCmd(m plugInDialogModel) tea.Cmd {
	items := m.items
	apply := m.apply
	return func() tea.Msg {
		lines, err := apply(items)
		message := plugInApplyMsg{lines: lines}
		if err != nil {
			message.err = err.Error()
		}
		return message
	}
}

func (m plugInDialogModel) View() string {
	width := m.width
	if width < 1 {
		width = 80
	}
	lines := []string{fit(m.title, width), ""}
	for i, item := range m.items {
		marker := "[ ]"
		if item.checked {
			marker = "[x]"
		}
		key, _ := columnDialogKey(i)
		label := fmt.Sprintf("%s %s %s", key, marker, item.name)
		if item.version != "" {
			label += " " + item.version
		}
		if item.note != "" {
			label += "  " + item.note
		}
		if item.description != "" {
			label += "  " + item.description
		}
		if dependencyNote := formatPlugInDependencies(item.dependencies); dependencyNote != "" {
			label += "  " + dependencyNote
		}
		lines = append(lines, fit(label, width))
	}
	status := "Enter apply · Esc cancel"
	if m.busy {
		status = "Applying..."
	} else if m.err != "" {
		status = "Error: " + m.err
	}
	lines = append(lines, "", fit(status, width))
	return strings.Join(lines, "\n")
}

// runPlugInDialog runs the dialog and prints the applied changes.
func runPlugInDialog(title string, items []storePlugIn, apply func([]storePlugIn) ([]string, error)) error {
	program := tea.NewProgram(newPlugInDialog(title, items, apply))
	model, err := program.Run()
	if err != nil {
		return err
	}
	dialog := model.(plugInDialogModel)
	for _, line := range dialog.result {
		fmt.Println(line)
	}
	if dialog.err != "" {
		return fmt.Errorf("%s", dialog.err)
	}
	return nil
}

// runInstallPlugIns connects to the remote repository and opens the plug-in
// dialog with every catalog plug-in, pre-checking the installed ones.
func runInstallPlugIns() error {
	items, err := collectStorePlugIns()
	if err != nil {
		return err
	}
	for i := range items {
		if items[i].disabled && !items[i].active {
			items[i].note = "installed (off)"
		} else if items[i].active {
			items[i].note = "installed"
		}
	}
	return runPlugInDialog("Plug-ins · checked stays installed, unchecked is disabled (.yml.off)", items, applyPlugInSelection)
}

// runUpdatePlugIns offers updates only for installed plug-ins whose remote
// version is newer; without candidates nothing is downloaded.
func runUpdatePlugIns() error {
	items, err := collectStorePlugIns()
	if err != nil {
		return err
	}
	candidates := updateCandidates(items)
	if len(candidates) == 0 {
		fmt.Println("All installed plug-ins are up to date.")
		return nil
	}
	for i := range candidates {
		candidates[i].checked = true
	}
	return runPlugInDialog(fmt.Sprintf("Plug-in updates · %d of your plug-ins have a newer version", len(candidates)), candidates, applyPlugInUpdates)
}
