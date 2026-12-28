package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

type model struct {
	textSelecting               bool
	textRow, textStart, textEnd int
	textLine                    string
	dir                         string
	entries                     []entry
	filteredEntries             []entry
	searchQuery                 string
	searchActive                bool
	searchCurrentDirOnly        bool
	searchDefaultLocal          bool
	searching                   bool
	searchGeneration            uint64
	searchErrors                int
	searchQueue                 []string
	searchQueued                map[string]bool
	searchGroups                map[string][]entry
	cursor                      int
	offset                      int
	width                       int
	height                      int
	mode                        sortMode
	reverse                     bool
	columns                     []columnID
	status                      []string
	showSummary                 bool
	disableDirectorySizes       bool
	sizeCache                   *directorySizeCache
	quickLook                   quickLookMode
	columnsDialog               bool
	loading                     bool
	loadGeneration              uint64
	showHelp                    bool
	useCreationTime             bool
	openPrompt                  bool
	openPromptPath              string
	openPromptName              string
	ignoredEntries              map[string]bool
	hideDotfiles                bool
	dateFormat                  *compiledDateFormat
	relativeFormat              bool
	relativeTimeFormat          *compiledDateFormat
	returnTargetDir             string
	returnFromDir               string
	returnSymlinkPath           string
	selectAfterLoad             string
	pluginColumns               []pluginColumn
	pluginHotkeys               []pluginHotkey
	pluginPromptHotkey          *pluginHotkey
	pluginPromptEntry           entry
	pluginConfirm               bool
	pluginInputActive           bool
	pluginInput                 string
	flash                       string
	flashSeq                    int
	warning                     string
	err                         string
}

type loadedMsg struct {
	generation        uint64
	dir               string
	entries           []entry
	returnTargetDir   string
	returnFromDir     string
	returnSymlinkPath string
	err               error
}

type recursiveSearchMsg struct {
	generation uint64
	dir        string
	entries    []entry
	children   []string
	err        error
}

type openResultMsg struct {
	err error
}

type quickLookResultMsg struct {
	err error
}

type flashClearMsg struct {
	seq int
}

type pluginResultMsg struct {
	label  string
	err    error
	reload bool
}

func runPluginHotkeyCmd(hotkey pluginHotkey, item entry, dir, input string) tea.Cmd {
	label := hotkey.label()
	return func() tea.Msg {
		return pluginResultMsg{label: label, err: runPluginCommand(hotkey, item, dir, input), reload: hotkey.reload}
	}
}

var (
	mutedStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	symlinkStyle       = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#2188ff", Dark: "#79c0ff"})
	symlinkTargetStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#737373", Dark: "#8b949e"})
	directoryStyle     = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{
		Light: "#007d9c",
		Dark:  "#58c4dc",
	})
	selectedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#102a43", Dark: "#ffffff"}).
			Background(lipgloss.AdaptiveColor{Light: "#c9e8ff", Dark: "#005f87"})
	helpLabelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#007d9c", Dark: "#58c4dc"})
	helpKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#2188ff", Dark: "#79c0ff"})
	helpTitleStyle = lipgloss.NewStyle().Bold(true)
)

func newModel(dir string, mode sortMode, reverse bool) model {
	config := defaultConfig()
	config.mode = mode
	config.reverse = reverse
	return newModelWithConfig(dir, config)
}

func newModelWithConfig(dir string, config appConfig) model {
	absolute, err := filepath.Abs(dir)
	initialErr := ""
	if err != nil {
		initialErr = err.Error()
		absolute = dir
	}
	dateFormat := compileDateFormat(config.dateFormat)
	return model{
		dir: absolute, mode: config.mode, reverse: config.reverse,
		useCreationTime: config.useCreationTime, columns: append([]columnID(nil), config.columns...),
		status: append([]string{}, config.status...), showSummary: config.showSummary,
		disableDirectorySizes: config.disableDirectorySizes,
		sizeCache:             &directorySizeCache{},
		searchDefaultLocal:    config.searchCurrentDirOnly,
		quickLook:             config.quickLook,
		ignoredEntries:        ignoredEntrySet(config.ignoredEntries),
		dateFormat:            dateFormat,
		relativeFormat:        config.relativeFormat,
		relativeTimeFormat:    relativeTimeFormatter(dateFormat),
		pluginColumns:         pluginColumnsOf(config.plugins),
		pluginHotkeys:         pluginHotkeysOf(config.plugins),
		warning:               strings.Join(config.pluginWarnings, " · "),
		loading:               true, err: initialErr,
	}
}

// runPendingPlugin starts the hotkey waiting in the confirm/input prompt with
// the value the user typed, and clears the prompt state.
func (m *model) runPendingPlugin() tea.Cmd {
	hotkey := *m.pluginPromptHotkey
	item := m.pluginPromptEntry
	input := m.pluginInput
	m.clearPluginPrompt()
	return runPluginHotkeyCmd(hotkey, item, m.dir, input)
}

func (m *model) clearPluginPrompt() {
	m.pluginPromptHotkey = nil
	m.pluginPromptEntry = entry{}
	m.pluginConfirm = false
	m.pluginInputActive = false
	m.pluginInput = ""
}

func (m *model) clearSymlinkReturn() {
	m.returnTargetDir = ""
	m.returnFromDir = ""
	m.returnSymlinkPath = ""
}

// allColumns lists the built-in columns followed by any plug-in columns; it
// drives the columns dialog and --columns validation order.
func (m model) allColumns() []columnID {
	columns := append([]columnID(nil), availableColumns...)
	for _, column := range m.pluginColumns {
		columns = append(columns, column.id)
	}
	return columns
}

func (m model) pluginColumnByID(id columnID) *pluginColumn {
	for i := range m.pluginColumns {
		if m.pluginColumns[i].id == id {
			return &m.pluginColumns[i]
		}
	}
	return nil
}

func (m model) selectedPluginColumns() []pluginColumn {
	var columns []pluginColumn
	for _, column := range m.pluginColumns {
		if containsColumn(m.columns, column.id) {
			columns = append(columns, column)
		}
	}
	return columns
}

func (m model) pluginHotkeyByKey(key string) *pluginHotkey {
	for i := range m.pluginHotkeys {
		if m.pluginHotkeys[i].key == key {
			return &m.pluginHotkeys[i]
		}
	}
	return nil
}

func symlinkBrowseDirectory(item entry) (string, error) {
	target, err := filepath.EvalSymlinks(item.path)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", item.path, err)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve target path: %w", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("inspect target %q: %w", target, err)
	}
	if info.IsDir() {
		return target, nil
	}
	return filepath.Dir(target), nil
}

func (m model) Init() tea.Cmd {
	return m.load()
}

func (m *model) startLoad() tea.Cmd {
	m.loadGeneration++
	m.loading = true
	m.err = ""
	if m.searchActive {
		m.resetSearchScan()
	}
	return m.load()
}

func (m model) load() tea.Cmd {
	dir := m.dir
	useCreationTime := m.useCreationTime
	computeDirectorySizes := !m.disableDirectorySizes && containsColumn(m.columns, columnSize)
	options := fullEntryLoadOptions(m.columns, m.mode, m.useCreationTime, m.selectedPluginColumns())
	options.directorySizes = computeDirectorySizes
	options.sizeCache = m.sizeCache
	returnTargetDir := m.returnTargetDir
	returnFromDir := m.returnFromDir
	returnSymlinkPath := m.returnSymlinkPath
	return func() tea.Msg {
		entries, err := readEntries(dir, options)
		if err == nil {
			if dir == returnTargetDir && returnFromDir != "" && returnSymlinkPath != "" {
				entries = append(entries, entry{
					name: "← return to symlink location", path: returnFromDir, isReturn: true,
				})
			}
			sortEntriesWithDateSource(entries, m.mode, m.reverse, useCreationTime)
		}
		return loadedMsg{
			generation: m.loadGeneration, dir: dir, entries: entries,
			returnTargetDir: returnTargetDir, returnFromDir: returnFromDir,
			returnSymlinkPath: returnSymlinkPath, err: err,
		}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		if msg.generation != m.loadGeneration || msg.dir != m.dir || msg.returnTargetDir != m.returnTargetDir ||
			msg.returnFromDir != m.returnFromDir || msg.returnSymlinkPath != m.returnSymlinkPath {
			return m, nil
		}
		m.loading = false
		m.err = ""
		if msg.err != nil {
			m.err = msg.err.Error()
			m.entries = nil
			m.filteredEntries = nil
			m.cursor, m.offset = 0, 0
			return m, nil
		}
		m.entries = msg.entries
		m.filteredEntries = nil
		m.cursor, m.offset = 0, 0
		sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
		if m.selectAfterLoad != "" {
			m.keepSelection(m.selectAfterLoad)
			m.selectAfterLoad = ""
		}
		if m.searchActive && m.searchQuery != "" {
			cmd := m.refreshSearch()
			return m, cmd
		}
		return m, nil
	case recursiveSearchMsg:
		if msg.generation != m.searchGeneration || !m.searching {
			return m, nil
		}
		selectedPath := ""
		if m.cursor >= 0 && m.cursor < len(m.filteredEntries) {
			selectedPath = m.filteredEntries[m.cursor].path
		}
		if msg.err == nil {
			m.searchGroups[filepath.Clean(msg.dir)] = msg.entries
			for _, child := range msg.children {
				child = filepath.Clean(child)
				if !m.searchQueued[child] {
					m.searchQueued[child] = true
					m.searchQueue = append(m.searchQueue, child)
				}
			}
		} else {
			m.searchErrors++
		}
		m.filteredEntries = m.flattenSearchRows()
		if selectedPath != "" {
			for i := range m.filteredEntries {
				if m.filteredEntries[i].path == selectedPath {
					m.cursor = i
					break
				}
			}
		}
		m.keepCursorVisible()
		return m, m.nextRecursiveSearch()
	case openResultMsg:
		if msg.err != nil {
			m.err = "Could not open file: " + msg.err.Error()
		}
	case quickLookResultMsg:
		if msg.err != nil {
			m.err = "Could not preview with Quick Look: " + msg.err.Error()
		}
	case pluginResultMsg:
		if msg.err != nil {
			m.flash = "Could not run " + msg.label + ": " + msg.err.Error()
		} else {
			m.flash = msg.label + " finished"
		}
		m.flashSeq++
		clear := flashClearCmd(m.flashSeq)
		if msg.err == nil && msg.reload {
			cmd := m.startLoad()
			return m, tea.Batch(cmd, clear)
		}
		return m, clear
	case clipboardResultMsg:
		if msg.err != nil {
			m.flash = "Could not copy " + msg.label + ": " + msg.err.Error()
		} else {
			m.flash = "Copied " + msg.label + " to clipboard"
		}
		m.flashSeq++
		return m, flashClearCmd(m.flashSeq)
	case flashClearMsg:
		if msg.seq == m.flashSeq {
			m.flash = ""
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			m.textSelecting = false
			m.textLine = ""
			row := msg.Y - 3
			if !m.loading && m.err == "" && row >= 0 && row < m.listHeight() && m.offset+row < len(m.visibleEntries()) {
				m.cursor = m.offset + row
			} else {
				lines := strings.Split(m.View(), "\n")
				if msg.Y >= 0 && msg.Y < len(lines) {
					m.textSelecting = true
					m.textRow, m.textStart, m.textEnd = msg.Y, msg.X, msg.X
					m.textLine = ansi.Strip(lines[msg.Y])
				}
			}
		} else if m.textSelecting && msg.Action == tea.MouseActionMotion {
			m.textEnd = msg.X
		} else if m.textSelecting && msg.Action == tea.MouseActionRelease {
			m.textSelecting = false
			m.textEnd = msg.X
			selected := selectedText(m.textLine, m.textStart, m.textEnd)
			if selected != "" {
				return m, copyEntryCmd(selected, "text")
			}
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepCursorVisible()
		return m, tea.ClearScreen
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		// The startup warning (plug-in hotkey conflicts) disappears as soon
		// as the user interacts.
		m.warning = ""
		if m.openPrompt {
			switch strings.ToLower(msg.String()) {
			case "y", "enter":
				path := m.openPromptPath
				m.openPrompt = false
				m.openPromptPath, m.openPromptName = "", ""
				m.err = ""
				return m, openFileCmd(path)
			case "n", "esc", "escape":
				m.openPrompt = false
				m.openPromptPath, m.openPromptName = "", ""
			}
			return m, nil
		}
		if m.pluginPromptHotkey != nil {
			// A plug-in hotkey is waiting: either for a y/n confirmation or
			// for the value of its input: prompt.
			if m.pluginConfirm {
				switch strings.ToLower(msg.String()) {
				case "y", "enter":
					m.pluginConfirm = false
					if m.pluginPromptHotkey.input != "" {
						m.pluginInputActive = true
						m.pluginInput = ""
						return m, nil
					}
					return m, m.runPendingPlugin()
				case "n", "esc", "escape":
					m.clearPluginPrompt()
				}
				return m, nil
			}
			if m.pluginInputActive {
				switch msg.String() {
				case "esc", "escape":
					m.clearPluginPrompt()
				case "enter":
					return m, m.runPendingPlugin()
				case "backspace":
					runes := []rune(m.pluginInput)
					if len(runes) > 0 {
						m.pluginInput = string(runes[:len(runes)-1])
					}
				default:
					if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
						m.pluginInput += string(msg.Runes)
					} else if msg.String() == " " {
						m.pluginInput += " "
					}
				}
				return m, nil
			}
		}
		if m.columnsDialog {
			switch msg.String() {
			case "esc", "escape", "enter", "v":
				m.columnsDialog = false
				return m, nil
			default:
				if key := columnDialogIndex(msg.String(), len(m.allColumns())); key >= 0 {
					id := m.allColumns()[key]
					hadColumn := containsColumn(m.columns, id)
					hadSize := containsColumn(m.columns, columnSize)
					hadPluginColumn := m.pluginColumnByID(id) != nil && containsColumn(m.columns, id)
					m.toggleColumn(id)
					if !hadColumn && (id == columnCreation || id == columnRights || id == columnOwner) {
						return m, m.startLoad()
					}
					if id == columnSize && !hadSize && !m.disableDirectorySizes {
						cmd := m.startLoad()
						return m, cmd
					}
					// Newly shown plug-in columns need their values, which
					// are computed during the directory load.
					if m.pluginColumnByID(id) != nil && !hadPluginColumn {
						cmd := m.startLoad()
						return m, cmd
					}
				}
				return m, nil
			}
		}
		if m.searchActive {
			switch msg.String() {
			case "esc", "escape":
				m.closeSearch()
				m.cursor, m.offset = 0, 0
				return m, nil
			case "ctrl+t":
				m.searchCurrentDirOnly = !m.searchCurrentDirOnly
				cmd := m.refreshSearch()
				return m, cmd
			case "backspace":
				query := []rune(m.searchQuery)
				if len(query) > 0 {
					query = query[:len(query)-1]
				}
				m.searchQuery = string(query)
				if m.searchQuery == "" {
					m.closeSearch()
					m.cursor, m.offset = 0, 0
					return m, nil
				}
				cmd := m.refreshSearch()
				return m, cmd
			}
			if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
				cmd := m.setSearchQuery(m.searchQuery + string(msg.Runes))
				return m, cmd
			}
			if msg.String() == " " {
				cmd := m.setSearchQuery(m.searchQuery + " ")
				return m, cmd
			}
		}
		if hotkey := m.pluginHotkeyByKey(msg.String()); hotkey != nil {
			entries := m.visibleEntries()
			if m.loading || m.err != "" || m.cursor >= len(entries) ||
				entries[m.cursor].isParent || entries[m.cursor].isReturn {
				return m, nil
			}
			selected := entries[m.cursor]
			if !hotkey.runsOn(selected) {
				// The if: condition excludes this entry kind; tell the user
				// instead of silently doing nothing.
				m.flash = fmt.Sprintf("%s only runs on %ss", hotkey.label(), hotkey.runOn)
				m.flashSeq++
				return m, flashClearCmd(m.flashSeq)
			}
			if hotkey.confirm || hotkey.input != "" {
				copied := *hotkey
				m.pluginPromptHotkey = &copied
				m.pluginPromptEntry = selected
				if hotkey.confirm {
					m.pluginConfirm = true
				} else {
					m.pluginInputActive = true
					m.pluginInput = ""
				}
				return m, nil
			}
			return m, runPluginHotkeyCmd(*hotkey, selected, m.dir, "")
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			m.keepCursorVisible()
		case "down", "j":
			if m.cursor < len(m.visibleEntries())-1 {
				m.cursor++
			}
			m.keepCursorVisible()
		case "enter":
			if m.loading || m.err != "" {
				return m, nil
			}
			entries := m.visibleEntries()
			if m.cursor < len(entries) && (entries[m.cursor].isDir || entries[m.cursor].isReturn) {
				selected := entries[m.cursor]
				m.closeSearch()
				switch {
				case selected.isReturn:
					m.selectAfterLoad = m.returnSymlinkPath
				case selected.isParent:
					m.selectAfterLoad = m.dir
				default:
					m.selectAfterLoad = ""
				}
				m.clearSymlinkReturn()
				m.dir = selected.path
				cmd := m.startLoad()
				return m, cmd
			}
			if m.cursor < len(entries) && !entries[m.cursor].isDir {
				m.openPrompt = true
				m.openPromptPath = entries[m.cursor].path
				m.openPromptName = entries[m.cursor].name
			}
		case "backspace":
			parent := filepath.Dir(m.dir)
			if parent != m.dir {
				m.clearSymlinkReturn()
				m.selectAfterLoad = m.dir
				m.dir = parent
				cmd := m.startLoad()
				return m, cmd
			}
		case "tab":
			entries := m.visibleEntries()
			if m.loading || m.err != "" || m.cursor >= len(entries) || !entries[m.cursor].isSymlink {
				return m, nil
			}
			targetDir, err := symlinkBrowseDirectory(entries[m.cursor])
			if err != nil {
				m.err = "Could not follow symlink: " + err.Error()
				return m, nil
			}
			m.returnTargetDir = targetDir
			m.returnFromDir = m.dir
			m.returnSymlinkPath = entries[m.cursor].path
			m.selectAfterLoad = ""
			m.dir = targetDir
			m.closeSearch()
			cmd := m.startLoad()
			return m, cmd
		case " ":
			entries := m.visibleEntries()
			if supportsQuickLook(runtime.GOOS) && m.quickLook != quickLookNone && !m.loading && m.err == "" &&
				m.cursor >= 0 && m.cursor < len(entries) {
				return m, quickLookCmd(entries[m.cursor].path, m.quickLook)
			}
		case "/":
			m.searchActive = true
			m.searchCurrentDirOnly = m.searchDefaultLocal
			m.cursor, m.offset = 0, 0
		case "n":
			m.setSort(sortByName)
		case "d":
			m.setSort(sortByModified)
			if m.useCreationTime && !containsColumn(m.columns, columnCreation) {
				return m, m.startLoad()
			}
		case "t":
			m.setSort(sortByType)
		case "s":
			m.setSort(sortBySize)
		case "c":
			m.useCreationTime = true
			if m.mode == sortByModified && !containsColumn(m.columns, columnCreation) {
				return m, m.startLoad()
			}
			sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
			m.cursor, m.offset = 0, 0
		case "m":
			m.useCreationTime = false
			sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
			m.cursor, m.offset = 0, 0
		case "r":
			m.reverse = !m.reverse
			sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
			m.cursor = 0
			m.offset = 0
		case "ctrl+r":
			// In-flight commands retain the previous cache and cannot
			// repopulate the new one with totals from before the recount.
			m.sizeCache = &directorySizeCache{}
			cmd := m.startLoad()
			return m, cmd
		case ".":
			selected := ""
			entries := m.visibleEntries()
			if m.cursor < len(entries) {
				selected = entries[m.cursor].path
			}
			m.hideDotfiles = !m.hideDotfiles
			m.keepSelection(selected)
		case "?":
			m.showHelp = !m.showHelp
		case "v":
			m.columnsDialog = true
		case "u":
			m.showSummary = !m.showSummary
			m.keepCursorVisible()
		case "y", "Y":
			entries := m.visibleEntries()
			if m.loading || m.err != "" || m.cursor >= len(entries) {
				return m, nil
			}
			text, label := copySelection(entries[m.cursor], msg.String() == "y")
			return m, copyEntryCmd(text, label)
		case "esc", "escape":
			if m.showHelp {
				m.showHelp = false
			}
		}
	}
	return m, nil
}

func (m *model) setSearchQuery(query string) tea.Cmd {
	m.searchQuery = query
	return m.refreshSearch()
}

func (m *model) resetSearchScan() {
	m.searchGeneration++
	m.searching = false
	m.searchErrors = 0
	m.searchQueue = nil
	m.searchQueued = nil
	m.searchGroups = nil
}

func (m *model) closeSearch() {
	m.resetSearchScan()
	m.searchActive = false
	m.searchQuery = ""
	m.filteredEntries = nil
}

func (m *model) refreshSearch() tea.Cmd {
	m.resetSearchScan()
	m.cursor, m.offset = 0, 0
	m.filteredEntries = nil
	if m.searchQuery == "" || m.loading {
		return nil
	}
	matches := filterEntries(m.entries, m.searchQuery)
	for _, item := range matches {
		if !item.isParent && !item.isReturn && !m.hiddenName(item.name) {
			m.filteredEntries = append(m.filteredEntries, item)
		}
	}
	if m.searchCurrentDirOnly {
		return nil
	}

	m.searchQueued = make(map[string]bool)
	m.searchGroups = make(map[string][]entry)
	m.searchGroups[filepath.Clean(m.dir)] = m.filteredEntries
	for _, item := range m.entries {
		if item.isDir && !item.isParent && !item.isReturn && !item.isSymlink && !m.hiddenName(item.name) {
			path := filepath.Clean(item.path)
			m.searchQueue = append(m.searchQueue, path)
			m.searchQueued[path] = true
		}
	}
	m.searching = len(m.searchQueue) > 0
	return m.nextRecursiveSearch()
}

func (m *model) nextRecursiveSearch() tea.Cmd {
	if len(m.searchQueue) == 0 {
		m.searching = false
		return nil
	}
	dir := m.searchQueue[0]
	m.searchQueue = m.searchQueue[1:]
	generation := m.searchGeneration
	query := m.searchQuery
	computeDirectorySizes := !m.disableDirectorySizes && containsColumn(m.columns, columnSize)
	mode, reverse, useCreationTime := m.mode, m.reverse, m.useCreationTime
	columns := m.selectedPluginColumns()
	options := fullEntryLoadOptions(m.columns, m.mode, m.useCreationTime, nil)
	hiddenName, sizeCache := m.hiddenName, m.sizeCache
	return func() tea.Msg {
		entries, children, err := scanSearchDirectory(dir, query, computeDirectorySizes, columns, hiddenName, sizeCache, options)
		sortEntriesWithDateSource(entries, mode, reverse, useCreationTime)
		return recursiveSearchMsg{generation: generation, dir: dir, entries: entries, children: children, err: err}
	}
}

// flattenSearchRows presents root matches first, then matching folders in a
// directory tree. Ancestors are included as headings so deeply nested results
// retain their hierarchy even when an intermediate folder has no direct hit.
func (m model) flattenSearchRows() []entry {
	root := filepath.Clean(m.dir)
	nodes := make(map[string]bool)
	for dir, entries := range m.searchGroups {
		if dir == root || len(entries) == 0 {
			continue
		}
		for current := dir; current != root && current != filepath.Dir(current); current = filepath.Dir(current) {
			relative, err := filepath.Rel(root, current)
			if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
				break
			}
			nodes[current] = true
		}
	}
	children := make(map[string][]string)
	for node := range nodes {
		parent := filepath.Dir(node)
		children[parent] = append(children[parent], node)
	}
	rows := make([]entry, 0)
	for _, match := range m.searchGroups[root] {
		// A matching directory that also contains recursive hits is shown once
		// as the group heading below, rather than duplicated at level zero.
		if match.isDir && nodes[filepath.Clean(match.path)] {
			continue
		}
		rows = append(rows, match)
	}
	var appendDirectory func(string, int)
	appendDirectory = func(parent string, depth int) {
		dirs := children[parent]
		sort.Strings(dirs)
		for _, dir := range dirs {
			name := filepath.Base(dir)
			rows = append(rows, entry{name: name, path: dir, isDir: true, isSearchHeader: true, searchDepth: depth})
			for _, match := range m.searchGroups[dir] {
				// The heading doubles as the result when the directory itself
				// matches and it also contains deeper search results.
				if match.isDir && nodes[filepath.Clean(match.path)] {
					continue
				}
				match.searchDepth = depth + 1
				rows = append(rows, match)
			}
			appendDirectory(dir, depth+1)
		}
	}
	appendDirectory(root, 0)
	return rows
}

func (m model) visibleEntries() []entry {
	if m.searchQuery != "" {
		return m.filteredEntries
	}
	if !m.hideDotfiles && len(m.ignoredEntries) == 0 {
		return m.entries
	}
	kept := make([]entry, 0, len(m.entries))
	for _, item := range m.entries {
		if !item.isParent && !item.isReturn && m.hiddenName(item.name) {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

func (m model) hiddenName(name string) bool {
	return m.ignoredEntries[name] || (m.hideDotfiles && strings.HasPrefix(name, "."))
}

func (m *model) keepSelection(path string) {
	entries := m.visibleEntries()
	m.cursor = min(m.cursor, max(0, len(entries)-1))
	m.offset = min(m.offset, max(0, len(entries)-m.listHeight()))
	if path != "" {
		for i, item := range entries {
			if item.path == path {
				m.cursor = i
				break
			}
		}
	}
	m.keepCursorVisible()
}

// summaryEntries mirrors the summary's existing semantics: it covers all
// loaded entries, or the search results when a search is active. Ignored
// entries are still counted here.
func (m model) summaryEntries() []entry {
	if m.searchQuery == "" {
		return m.entries
	}
	return m.filteredEntries
}

func (m *model) setSort(mode sortMode) {
	m.mode = mode
	m.reverse = false
	sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
	m.cursor = 0
	m.offset = 0
}

// columnDialogKey returns the key label for the dialog position of a column:
// "1"–"9" followed by "a"–"z", since two-digit numbers are no single keypress.
// ok is false beyond the 35 selectable positions.
func columnDialogKey(index int) (string, bool) {
	switch {
	case index >= 0 && index < 9:
		return string(rune('1' + index)), true
	case index >= 9 && index < 9+26:
		return string(rune('a' + index - 9)), true
	default:
		return "", false
	}
}

// columnDialogIndex maps a dialog key press back to the column index, or -1
// when the key selects nothing ("0", unused letters, multi-byte keys).
func columnDialogIndex(key string, count int) int {
	if len(key) != 1 {
		return -1
	}
	var index int
	switch c := key[0]; {
	case c >= '1' && c <= '9':
		index = int(c - '1')
	case c >= 'a' && c <= 'z':
		index = 9 + int(c-'a')
	default:
		return -1
	}
	if index >= count {
		return -1
	}
	return index
}

// columnDialogHint describes the selectable key range for the dialog header.
func columnDialogHint(count int) string {
	if count <= 9 {
		return fmt.Sprintf("toggle 1-%d", count)
	}
	return "toggle 1-9,a-z"
}

func (m *model) toggleColumn(id columnID) {
	if !containsColumn(m.columns, columnName) {
		m.columns = append([]columnID{columnName}, m.columns...)
	}
	for i, current := range m.columns {
		if current == id {
			if id != columnName {
				m.columns = append(m.columns[:i], m.columns[i+1:]...)
			}
			return
		}
	}
	m.columns = append(m.columns, id)
}

func (m *model) keepCursorVisible() {
	rows := m.listHeight()
	if rows < 1 {
		rows = 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	} else if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
}

func (m model) listHeight() int {
	height := m.height - 5
	if m.showHelp {
		height -= len(m.helpLines(m.viewWidth()))
	}
	if m.showSummary {
		height--
	}
	if m.columnsDialog {
		height -= len(m.allColumns()) + 2
	}
	if m.openPrompt {
		height--
	}
	if height < 1 {
		return 1
	}
	return height
}

func (m model) View() string {
	width := m.viewWidth()
	title := fmt.Sprintf("lx  %s  [%s%s]", m.dir, m.sortLabel(), reverseLabel(m.reverse))
	lines := []string{fit(title, width), ""}
	entries := m.visibleEntries()
	layout := m.columnLayout(width)
	header := m.renderHeader(layout)
	lines = append(lines, header)

	if m.loading {
		lines = append(lines, "Loading directory...")
	} else if m.err != "" {
		lines = append(lines, "Error: "+fit(m.err, max(1, width-7)))
	} else {
		if m.searchQuery != "" && len(entries) == 0 {
			if m.searching {
				lines = append(lines, "Searching…")
			} else {
				lines = append(lines, "No matches")
			}
		} else {
			start := min(m.offset, len(entries))
			end := min(len(entries), start+m.listHeight())
			for i := start; i < end; i++ {
				item := entries[i]
				row := m.renderEntry(item, layout, i == m.cursor)
				if i == m.cursor {
					row = selectedStyle.Render(row)
				}
				lines = append(lines, row)
			}
		}
	}

	if m.showSummary && !m.loading && m.err == "" {
		lines = append(lines, m.summary(m.summaryEntries()))
	}
	lines = append(lines, "")
	status := m.footer(width)
	if m.searchActive {
		scope := "recursive"
		if m.searchCurrentDirOnly {
			scope = "current directory"
		}
		status = "Search (" + scope + ") · Ctrl+T scope · "
		switch {
		case m.searchQuery == "":
			status += "type to filter · Esc cancel"
		case m.searching:
			status += m.searchQuery + " · scanning… · Esc clear"
		case m.searchErrors > 0:
			status += fmt.Sprintf("%s · %d folders skipped · Esc clear", m.searchQuery, m.searchErrors)
		default:
			status += m.searchQuery + " · ↑/↓ navigate · Esc clear"
		}
	}
	if entries := m.visibleEntries(); m.cursor < len(entries) && entries[m.cursor].err != "" {
		if m.searchActive {
			status += " · Error: " + entries[m.cursor].err
		} else {
			status = "Error: " + entries[m.cursor].err
		}
	}
	if m.warning != "" {
		status = "Warning: " + fit(m.warning, max(0, width-9))
	}
	if m.flash != "" && !m.searchActive {
		status = m.flash
	}
	if m.showHelp {
		lines = append(lines, m.helpLines(width)...)
	}
	if m.columnsDialog {
		columns := m.allColumns()
		lines = append(lines, fit(fmt.Sprintf("Columns · %s · Enter/Esc done (Name required)", columnDialogHint(len(columns))), width))
		for i, id := range columns {
			marker := "[ ]"
			if containsColumn(m.columns, id) {
				marker = "[x]"
			}
			key, _ := columnDialogKey(i)
			lines = append(lines, fit(fmt.Sprintf("%s %s %s", key, marker, m.columnLabel(id)), width))
		}
	}
	if m.openPrompt {
		status = fmt.Sprintf("Open %q with default application?  y yes · n no", m.openPromptName)
	}
	if m.pluginPromptHotkey != nil {
		switch {
		case m.pluginConfirm:
			status = fmt.Sprintf("Run %q?  y yes · n no", m.pluginPromptHotkey.label())
		case m.pluginInputActive:
			status = fmt.Sprintf("%s: %s · Enter run · Esc cancel", m.pluginPromptHotkey.input, m.pluginInput)
		}
	}
	lines = append(lines, fit(status, width))
	if m.textLine != "" && m.textRow >= 0 && m.textRow < len(lines) && m.textStart != m.textEnd {
		start, end := min(m.textStart, m.textEnd), max(m.textStart, m.textEnd)
		var before, selected, after strings.Builder
		col := 0
		for _, r := range m.textLine {
			w := runewidth.RuneWidth(r)
			if col < start {
				before.WriteRune(r)
			} else if col <= end {
				selected.WriteRune(r)
			} else {
				after.WriteRune(r)
			}
			col += w
		}
		lines[m.textRow] = before.String() + lipgloss.NewStyle().Reverse(true).Render(selected.String()) + after.String()
	}
	return strings.Join(lines, "\n")
}

func selectedText(line string, a, b int) string {
	if a == b {
		return ""
	}
	start, end := min(a, b), max(a, b)
	var result strings.Builder
	col := 0
	for _, r := range line {
		if col >= start && col <= end {
			result.WriteRune(r)
		}
		col += runewidth.RuneWidth(r)
	}
	return strings.TrimRight(result.String(), " ")
}

func (m model) viewWidth() int {
	if m.width < 1 {
		return 80
	}
	return m.width
}

type helpPair struct {
	key  string
	desc string
}

type helpSection struct {
	label string
	pairs []helpPair
}

// helpSections lists every interactive key, grouped by topic. The Quick Look
// pair is only included where the feature is actually available so the help
// always matches reality.
func (m model) helpSections() []helpSection {
	sections := []helpSection{
		{label: "Navigation", pairs: []helpPair{
			{"↑/↓ j/k", "move"},
			{"Enter", "open"},
			{"Backspace", "parent"},
			{"Tab", "follow link"},
			{"click", "select"},
			{"y", "copy name"},
			{"Y", "copy absolute path"},
		}},
		{label: "Search", pairs: []helpPair{
			{"/", "filter"},
			{"Ctrl+T", "toggle scope"},
			{"↑/↓", "navigate"},
			{"Backspace", "edit"},
			{"Esc", "clear"},
		}},
		{label: "Sort", pairs: []helpPair{
			{"n", "name"},
			{"d", "date"},
			{"t", "type"},
			{"s", "size"},
			{"c", "creation"},
			{"m", "modified"},
			{"r", "reverse"},
		}},
		{label: "View", pairs: []helpPair{
			{"v", "columns"},
			{"u", "summary"},
			{".", "toggle dotfiles"},
			{"Ctrl+R", "reload"},
		}},
		{label: "General", pairs: []helpPair{
			{"q", "quit"},
			{"?/Esc", "close help"},
		}},
	}
	if len(m.pluginHotkeys) > 0 {
		pairs := make([]helpPair, 0, len(m.pluginHotkeys))
		for _, hotkey := range m.pluginHotkeys {
			description := hotkey.description
			if description == "" {
				description = "plug-in"
			}
			pairs = append(pairs, helpPair{hotkey.key, description})
		}
		sections = append(sections, helpSection{label: "Plug-ins", pairs: pairs})
	}
	if supportsQuickLook(runtime.GOOS) && m.quickLook != quickLookNone {
		sections[0].pairs = append(sections[0].pairs, helpPair{"Space", "quick look"})
	}
	return sections
}

// helpLines renders the help block, one section per row: a bold accent label
// followed by "key description" pairs joined by " · ". Pairs wrap onto
// continuation lines that align with the first pair, so the block fits any
// terminal width. Below 32 columns it falls back to the compact prose form.
func (m model) helpLines(width int) []string {
	if width < 32 {
		return []string{
			fit("Help · lx v"+version, width),
			fit("Move ↑/↓ or j/k · Select click · Open Enter · Parent Backspace · Follow symlink Tab", width),
			fit("Search / · Ctrl+T scope · Esc clear", width),
			fit("Sort n name · d date · t type · s size · c creation · m modified · r reverse", width),
			fit("Columns v · Reload Ctrl+R · Summary u · Copy y name · Y path", width),
			fit(". dotfiles", width),
			fit("Close ?/Esc · Quit q", width),
		}
	}
	title := helpTitleStyle.Render("Help") + mutedStyle.Render(" · lx v"+version)
	lines := []string{title, ""}
	labelWidth := 0
	sections := m.helpSections()
	for _, section := range sections {
		labelWidth = max(labelWidth, runewidth.StringWidth(section.label))
	}
	indent := labelWidth + 2
	available := width - indent
	for _, section := range sections {
		for i, row := range wrapHelpPairs(section.pairs, available) {
			line := strings.Repeat(" ", indent)
			if i == 0 {
				line = helpLabelStyle.Render(padRight(section.label, labelWidth)) + "  "
			}
			for j, pair := range row {
				if j > 0 {
					line += mutedStyle.Render(" · ")
				}
				keyWidth := runewidth.StringWidth(pair.key)
				desc := pair.desc
				if keyWidth+1+runewidth.StringWidth(desc) > available {
					desc = fit(desc, max(0, available-keyWidth-1))
				}
				line += helpKeyStyle.Render(pair.key) + " " + mutedStyle.Render(desc)
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// wrapHelpPairs splits pairs into rows that fit within available columns,
// keeping at least one pair per row.
func wrapHelpPairs(pairs []helpPair, available int) [][]helpPair {
	if len(pairs) == 0 {
		return nil
	}
	rows := [][]helpPair{}
	row := []helpPair{}
	rowWidth := 0
	for _, pair := range pairs {
		pairWidth := runewidth.StringWidth(pair.key) + 1 + runewidth.StringWidth(pair.desc)
		addition := pairWidth
		if len(row) > 0 {
			addition += 3 // " · " separator
		}
		if len(row) > 0 && rowWidth+addition > available {
			rows = append(rows, row)
			row, rowWidth = nil, 0
			addition = pairWidth
		}
		row = append(row, pair)
		rowWidth += addition
	}
	return append(rows, row)
}

type columnLayout struct {
	id    columnID
	width int
}

func (m model) columnLayout(width int) []columnLayout {
	columns := m.columns
	if len(columns) == 0 {
		columns = []columnID{columnName}
	}
	gap := 2
	if width < 5 {
		gap = 0
	}
	count := min(3, len(columns))
	for count < len(columns) {
		candidateWidth := gap * count
		hasName := false
		for _, id := range columns[:count+1] {
			candidateWidth += minimumColumnWidth(id)
			hasName = hasName || id == columnName
		}
		if hasName {
			candidateWidth += 7
		}
		if candidateWidth > width {
			break
		}
		count++
	}
	columns = columns[:count]
	if !containsColumn(columns, columnName) {
		columns = append(slices.Clone(columns[:count-1]), columnName)
	}

	widths := make([]int, len(columns))
	totalMinimum := 0
	for i, id := range columns {
		widths[i] = minimumColumnWidth(id)
		totalMinimum += widths[i]
	}
	gapWidth := gap * (len(columns) - 1)
	available := max(len(columns), width-gapWidth)
	if totalMinimum > available {
		for i := range widths {
			widths[i] = 1
		}
		totalMinimum = len(widths)
	}
	extra := available - totalMinimum
	nameIndex := -1
	for i, id := range columns {
		if id == columnName {
			nameIndex = i
			break
		}
	}
	nameReserve := 0
	if nameIndex >= 0 {
		nameReserve = min(8, extra)
	}
	for i, id := range columns {
		if i == nameIndex {
			continue
		}
		additional := min(max(0, preferredColumnWidth(m, id)-widths[i]), max(0, extra-nameReserve))
		widths[i] += additional
		extra -= additional
	}
	if nameIndex >= 0 {
		widths[nameIndex] += extra
	} else if extra > 0 && len(widths) > 0 {
		widths[0] += extra
	}

	layout := make([]columnLayout, len(columns))
	for i, id := range columns {
		layout[i] = columnLayout{id: id, width: widths[i]}
	}
	return layout
}

func minimumColumnWidth(id columnID) int {
	switch id {
	case columnSize:
		return 4
	case columnModified, columnCreation:
		return 5
	case columnType:
		return 4
	case columnRights:
		return 10
	default:
		return 1
	}
}

func preferredColumnWidth(m model, id columnID) int {
	// A plug-in column may pin its width; otherwise it is measured like the
	// built-in columns.
	if column := m.pluginColumnByID(id); column != nil && column.width > 0 {
		return column.width
	}
	capWidth := 40
	switch id {
	case columnSize:
		capWidth = 10
	case columnModified, columnCreation:
		capWidth = 16
		if m.dateFormat != nil {
			// A configured format renders at a fixed width; allow the column
			// to grow to the format's widest realistic value.
			sample := dateSampleTime()
			capWidth = max(capWidth, runewidth.StringWidth(m.dateFormat.format(sample))+2)
			if m.relativeFormat && m.relativeTimeFormat != nil {
				capWidth = max(capWidth, runewidth.StringWidth("Yesterday, "+m.relativeTimeFormat.format(sample))+2)
			}
		}
	case columnType:
		capWidth = 12
	case columnRights:
		capWidth = 12
	case columnOwner:
		capWidth = 20
	}
	preferred := runewidth.StringWidth(m.columnHeader(id))
	for _, item := range m.entries {
		preferred = max(preferred, runewidth.StringWidth(m.columnValue(item, id, 16)))
	}
	return min(preferred, capWidth)
}

func (m model) renderHeader(layout []columnLayout) string {
	cells := make([]string, len(layout))
	for i, column := range layout {
		header := m.columnHeader(column.id)
		if column.id == columnSize {
			cells[i] = padLeft(header, column.width)
		} else {
			cells[i] = padRight(header, column.width)
		}
	}
	return strings.Join(cells, columnGap(layout))
}

func columnGap(layout []columnLayout) string {
	if len(layout) < 2 {
		return ""
	}
	width := 2
	for _, column := range layout {
		if column.width == 1 {
			width = 0
			break
		}
	}
	return strings.Repeat(" ", width)
}

func (m model) renderEntry(item entry, layout []columnLayout, selected bool) string {
	cells := make([]string, len(layout))
	for i, column := range layout {
		if column.id != columnName && (item.isParent || item.isReturn || item.isSearchHeader) {
			cells[i] = strings.Repeat(" ", column.width)
			continue
		}
		if column.id == columnName {
			indent := strings.Repeat("  ", item.searchDepth)
			nameWidth := max(0, column.width-runewidth.StringWidth(indent))
			var name string
			if item.isSearchHeader {
				name = directoryStyle.Bold(true).Render(fit("› "+item.name+"/", nameWidth))
			} else if item.isReturn {
				name = fit(item.name, nameWidth)
			} else if item.isSymlink {
				name = renderSymlinkName(item, nameWidth, selected)
			} else if selected {
				name = renderFilenameWithMarkerStyle(item.name, item.isDir, nameWidth, false)
			} else {
				name = renderFilename(item.name, item.isDir, nameWidth)
			}
			// renderFilename already accounts for the directory marker and
			// returns the requested visible width. Do not truncate its styled
			// ANSI output again with runewidth.Truncate, which counts escape
			// sequences as printable text and shifts every later column left.
			cells[i] = indent + name
			continue
		}
		value := fit(m.columnValue(item, column.id, column.width), column.width)
		if column.id == columnSize {
			cells[i] = padLeft(value, column.width)
		} else {
			cells[i] = padRight(value, column.width)
		}
	}
	return strings.Join(cells, columnGap(layout))
}

func renderSymlinkName(item entry, width int, selected bool) string {
	if item.symlinkTarget == "" {
		if selected {
			return symlinkStyle.Render(renderFilenameWithMarkerStyle(item.name, item.isDir, width, false))
		}
		return symlinkStyle.Render(renderFilename(item.name, item.isDir, width))
	}
	if width < 1 {
		return ""
	}
	// Keep a readable name while giving the target the remaining space.
	targetSuffix := " -> " + item.symlinkTarget
	nameWidth := min(runewidth.StringWidth(item.name)+1, max(1, width/2))
	nameWidth = min(nameWidth, width)
	targetWidth := width - nameWidth
	if targetWidth > 0 {
		name := renderFilename(item.name, item.isDir, nameWidth)
		if selected {
			name = renderFilenameWithMarkerStyle(item.name, item.isDir, nameWidth, false)
		}
		target := fitWithEllipsis(targetSuffix, targetWidth)
		targetPadding := strings.Repeat(" ", max(0, targetWidth-runewidth.StringWidth(target)))
		return symlinkStyle.Render(name) + symlinkTargetStyle.Render(target) + targetPadding
	}
	if selected {
		return symlinkStyle.Render(renderFilenameWithMarkerStyle(item.name, item.isDir, width, false))
	}
	return symlinkStyle.Render(renderFilename(item.name, item.isDir, width))
}

func fitWithEllipsis(text string, width int) string {
	if width < 1 {
		return ""
	}
	if runewidth.StringWidth(text) <= width {
		return text
	}
	return runewidth.Truncate(text, width, "…")
}

func (m model) columnValue(item entry, id columnID, width int) string {
	switch id {
	case columnSize:
		if item.err != "" {
			return "ERR"
		}
		if item.isDir && m.disableDirectorySizes {
			return "-"
		}
		return formatSize(item.size)
	case columnModified, columnCreation:
		useCreationTime := id == columnCreation
		date, available := entryDate(item, useCreationTime)
		if !available {
			return "—"
		}
		return m.formatDateColumn(date, width)
	case columnType:
		if item.isDir {
			return "DIR"
		}
		if extension := fileExtension(item.name); extension != "" {
			return extension
		}
		return "—"
	case columnRights:
		return item.rights
	case columnOwner:
		if item.owner == "" {
			return "—"
		}
		return item.owner
	default:
		if column := m.pluginColumnByID(id); column != nil {
			return item.pluginValues[id]
		}
		return item.name
	}
}

func (m model) columnHeader(id columnID) string {
	switch id {
	case columnName:
		return "NAME"
	case columnSize:
		return "SIZE"
	case columnModified:
		return "MODIFIED"
	case columnCreation:
		return "CREATION"
	case columnType:
		return "TYPE"
	case columnRights:
		return "RIGHTS"
	case columnOwner:
		return "OWNER"
	default:
		if column := m.pluginColumnByID(id); column != nil {
			return column.header
		}
		return strings.ToUpper(string(id))
	}
}

func (m model) columnLabel(id columnID) string {
	switch id {
	case columnName:
		return "Name"
	case columnSize:
		return "Size"
	case columnModified:
		return "Modified"
	case columnCreation:
		return "Creation"
	case columnType:
		return "Type"
	case columnRights:
		return "Rights"
	case columnOwner:
		return "Owner"
	default:
		if column := m.pluginColumnByID(id); column != nil {
			return column.header
		}
		return string(id)
	}
}

func containsColumn(columns []columnID, id columnID) bool {
	for _, column := range columns {
		if column == id {
			return true
		}
	}
	return false
}

// formatDateColumn renders a date value: relative labels for today and
// yesterday when enabled, otherwise the configured or width-adaptive default
// date format.
func (m model) formatDateColumn(date time.Time, width int) string {
	if m.relativeFormat && m.relativeTimeFormat != nil {
		if label, ok := relativeDateLabel(date, m.relativeTimeFormat); ok {
			return label
		}
	}
	if m.dateFormat != nil {
		return m.dateFormat.format(date)
	}
	return date.Format(dateFormatForWidth(width))
}

func dateFormatForWidth(width int) string {
	switch {
	case width >= 16:
		return "2006-01-02 15:04"
	case width >= 11:
		return "01-02 15:04"
	case width >= 5:
		return "01-02"
	default:
		return "02"
	}
}

func renderFilename(name string, isDir bool, width int) string {
	return renderFilenameWithMarkerStyle(name, isDir, width, true)
}

func renderFilenameWithMarkerStyle(name string, isDir bool, width int, colorDirectory bool) string {
	marker := " "
	suffix := ""
	if isDir {
		if colorDirectory {
			marker = directoryStyle.Render("›")
		} else {
			marker = "›"
		}
		suffix = "/"
	}
	if width < 1 {
		return ""
	}
	if width == 1 {
		return marker
	}
	return marker + renderName(name, suffix, width-1)
}

func renderName(name, suffix string, width int) string {
	nameWidth := filenameWidth(name)
	suffixWidth := len(suffix) // The directory suffix is empty or '/'.
	if nameWidth+suffixWidth <= width {
		return name + suffix + strings.Repeat(" ", width-nameWidth-suffixWidth)
	}
	available := width - suffixWidth
	if available < 1 {
		return fit(name+suffix, width)
	}
	if available < 3 {
		return padRight(fit(name, available)+suffix, width)
	}
	prefix, extension, truncated := truncateFilename(name, available)
	if !truncated {
		return padRight(prefix+extension+suffix, width)
	}
	return prefix + mutedStyle.Render("...") + extension + suffix + strings.Repeat(" ", max(0, width-runewidth.StringWidth(prefix)-3-runewidth.StringWidth(extension)-runewidth.StringWidth(suffix)))
}

func filenameWidth(name string) int {
	for i := 0; i < len(name); i++ {
		if name[i] < ' ' || name[i] > '~' {
			return runewidth.StringWidth(name)
		}
	}
	return len(name)
}

func (m model) sortLabel() string {
	if m.mode == sortByModified {
		return "date"
	}
	return string(m.mode)
}

func (m model) footer(width int) string {
	status := m.status
	if status == nil {
		status = defaultConfig().status
	}
	if slices.Equal(status, defaultConfig().status) {
		switch {
		case width >= 100:
			return "/ search · Sort: n name · d date · t type · s size · c created · m modified · r reverse | Enter open · Backspace parent · ? help · q quit"
		case width >= 58:
			return "/ search · Sort: n/d/t/s · c/m date · r reverse | Enter open · Backspace parent · ? help"
		case width >= 38:
			return "/ search · Sort n/d/t/s/r · c/m date | Enter open · Backspace parent · ?"
		default:
			return "/ search · Sort n/d/t/s/r · c/m date | Enter open · Backspace parent"
		}
	}
	parts := make([]string, len(status))
	for i, item := range status {
		parts[i] = statusItemLabel(item, width)
	}
	return strings.Join(parts, "")
}

func statusItemLabel(item string, width int) string {
	switch item {
	case "search":
		return "/ search"
	case "sort":
		if width >= 100 {
			return "Sort: n name · d date · t type · s size"
		}
		if width >= 58 {
			return "Sort: n/d/t/s"
		}
		return "Sort n/d/t/s"
	case "date":
		if width >= 100 {
			return "c created · m modified"
		}
		return "c/m date"
	case "reverse":
		if width >= 58 {
			return "r reverse"
		}
		return "r"
	case "open":
		if width >= 38 {
			return "Enter open"
		}
		return "Enter"
	case "parent":
		if width >= 38 {
			return "Backspace parent"
		}
		return "Backspace"
	case "help":
		if width >= 38 {
			return "? help"
		}
		return "?"
	case "quit":
		if width >= 38 {
			return "q quit"
		}
		return "q"
	case "columns":
		return "Columns v"
	case "reload":
		if width >= 38 {
			return "Reload Ctrl+R"
		}
		return "Ctrl+R"
	case "summary":
		if width >= 38 {
			return "Summary u"
		}
		return "u"
	case "copy":
		if width >= 38 {
			return "y copy name"
		}
		return "y"
	default:
		return item
	}
}

func (m model) summary(entries []entry) string {
	directories, files := 0, 0
	var total int64
	for _, item := range entries {
		if item.isParent || item.isReturn || item.isSearchHeader {
			continue
		}
		if item.isDir {
			directories++
		} else {
			files++
		}
		total += item.size
	}
	counts := make([]string, 0, 2)
	if directories > 0 {
		counts = append(counts, fmt.Sprintf("%d Directories", directories))
	}
	if files > 0 {
		counts = append(counts, fmt.Sprintf("%d Files", files))
	}
	summary := "Total Size: " + formatSize(total)
	if len(counts) == 0 {
		return summary
	}
	return strings.Join(counts, ", ") + " · " + summary
}

func openFileCmd(path string) tea.Cmd {
	return func() tea.Msg {
		command := openFileExec(path, runtime.GOOS)
		return openResultMsg{err: command.Start()}
	}
}

// copySelection returns the clipboard text and its status-line label for the
// selected entry: the bare name when nameOnly is true, otherwise the full path.
func copySelection(item entry, nameOnly bool) (string, string) {
	if nameOnly {
		return item.name, "name"
	}
	return item.path, "path"
}

// flashClearCmd hides the status-line confirmation two seconds after it
// appeared; a newer flash supersedes the pending clear via its sequence
// number.
func flashClearCmd(seq int) tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return flashClearMsg{seq: seq}
	})
}

func openFileExec(path, goos string) *exec.Cmd {
	switch goos {
	case "windows":
		if strings.EqualFold(filepath.Ext(path), ".exe") {
			return exec.Command(path)
		}
		return exec.Command("cmd", "/c", "start", "", path)
	case "linux":
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return exec.Command(path)
		}
		return exec.Command("xdg-open", path)
	case "darwin":
		return exec.Command("open", path)
	default:
		return exec.Command("xdg-open", path)
	}
}

func supportsQuickLook(goos string) bool {
	return goos == "darwin"
}

func quickLookExec(path string, mode quickLookMode) (*exec.Cmd, error) {
	if mode == "" {
		mode = quickLookQLManage
	}
	switch mode {
	case quickLookQLManage:
		return exec.Command("qlmanage", "-p", path), nil
	case quickLookNative:
		executable, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("locate lx executable: %w", err)
		}
		return exec.Command(executable, quickLookHelperFlag, path), nil
	case quickLookNone:
		return nil, fmt.Errorf("Quick Look is disabled")
	default:
		return nil, fmt.Errorf("unsupported Quick Look mode %q", mode)
	}
}

func quickLookCmd(path string, mode quickLookMode) tea.Cmd {
	return func() tea.Msg {
		command, err := quickLookExec(path, mode)
		if err != nil {
			return quickLookResultMsg{err: err}
		}
		return quickLookResultMsg{err: command.Run()}
	}
}

func truncateFilename(name string, width int) (prefix, extension string, truncated bool) {
	if runewidth.StringWidth(name) <= width {
		return name, "", false
	}
	if width < 3 {
		return runewidth.Truncate(name, width, ""), "", true
	}

	extension = fileExtension(name)
	extensionWidth := runewidth.StringWidth(extension)
	if extensionWidth > width-3 {
		extension = ""
		extensionWidth = 0
	}
	prefixWidth := width - 3 - extensionWidth
	prefix = runewidth.Truncate(strings.TrimSuffix(name, extension), prefixWidth, "")
	if prefix == "" && extension == "" {
		return runewidth.Truncate(name, width-3, ""), "", true
	}
	return prefix, extension, true
}

func fit(text string, width int) string {
	if width < 1 {
		return ""
	}
	return runewidth.Truncate(text, width, "")
}

func padRight(text string, width int) string {
	text = fit(text, width)
	return text + strings.Repeat(" ", max(0, width-runewidth.StringWidth(text)))
}

func padLeft(text string, width int) string {
	text = fit(text, width)
	return strings.Repeat(" ", max(0, width-runewidth.StringWidth(text))) + text
}

func reverseLabel(reverse bool) string {
	if reverse {
		return " reversed"
	}
	return ""
}
