package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

type model struct {
	dir             string
	entries         []entry
	filteredEntries []entry
	searchQuery     string
	searchActive    bool
	cursor          int
	offset          int
	width           int
	height          int
	mode            sortMode
	reverse         bool
	loading         bool
	showHelp        bool
	useCreationTime bool
	openPrompt      bool
	openPromptPath  string
	openPromptName  string
	err             string
}

type loadedMsg struct {
	dir     string
	entries []entry
	err     error
}

type openResultMsg struct {
	err error
}

var (
	mutedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	directoryStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{
		Light: "#007d9c",
		Dark:  "#58c4dc",
	})
	selectedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#102a43", Dark: "#ffffff"}).
			Background(lipgloss.AdaptiveColor{Light: "#c9e8ff", Dark: "#005f87"})
)

func newModel(dir string, mode sortMode, reverse bool) model {
	absolute, err := filepath.Abs(dir)
	initialErr := ""
	if err != nil {
		initialErr = err.Error()
		absolute = dir
	}
	return model{dir: absolute, mode: mode, reverse: reverse, loading: true, err: initialErr}
}

func (m model) Init() tea.Cmd {
	return m.load()
}

func (m model) load() tea.Cmd {
	dir := m.dir
	useCreationTime := m.useCreationTime
	return func() tea.Msg {
		entries, err := loadEntries(dir)
		if err == nil {
			sortEntriesWithDateSource(entries, m.mode, m.reverse, useCreationTime)
		}
		return loadedMsg{dir: dir, entries: entries, err: err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		if msg.dir != m.dir {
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
		return m, nil
	case openResultMsg:
		if msg.err != nil {
			m.err = "Could not open file: " + msg.err.Error()
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && !m.loading && m.err == "" {
			row := msg.Y - 3
			if row >= 0 && row < m.listHeight() {
				index := m.offset + row
				if index < len(m.visibleEntries()) {
					m.cursor = index
				}
			}
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepCursorVisible()
	case tea.KeyMsg:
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
		if m.searchActive {
			switch msg.String() {
			case "esc", "escape":
				m.searchActive = false
				m.searchQuery = ""
				m.filteredEntries = nil
				m.cursor, m.offset = 0, 0
				return m, nil
			case "backspace":
				query := []rune(m.searchQuery)
				if len(query) > 0 {
					query = query[:len(query)-1]
				}
				m.searchQuery = string(query)
				if m.searchQuery == "" {
					m.searchActive = false
					m.filteredEntries = nil
				} else {
					m.filteredEntries = filterEntries(m.entries, m.searchQuery)
				}
				m.cursor, m.offset = 0, 0
				return m, nil
			}
			if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
				m.setSearchQuery(m.searchQuery + string(msg.Runes))
				return m, nil
			}
			if msg.String() == " " {
				m.setSearchQuery(m.searchQuery + " ")
				return m, nil
			}
		}
		switch msg.String() {
		case "ctrl+c", "q":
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
			entries := m.visibleEntries()
			if m.cursor < len(entries) && entries[m.cursor].isDir {
				m.dir = entries[m.cursor].path
				m.loading = true
				m.err = ""
				m.searchActive = false
				m.searchQuery = ""
				m.filteredEntries = nil
				return m, m.load()
			}
			if m.cursor < len(entries) && !entries[m.cursor].isDir {
				m.openPrompt = true
				m.openPromptPath = entries[m.cursor].path
				m.openPromptName = entries[m.cursor].name
			}
		case "backspace":
			parent := filepath.Dir(m.dir)
			if parent != m.dir {
				m.dir = parent
				m.loading = true
				m.err = ""
				return m, m.load()
			}
		case "/":
			m.searchActive = true
			m.searchQuery = ""
			m.filteredEntries = nil
			m.cursor, m.offset = 0, 0
		case "n":
			m.setSort(sortByName)
		case "d":
			m.setSort(sortByModified)
		case "t":
			m.setSort(sortByType)
		case "s":
			m.setSort(sortBySize)
		case "c":
			m.useCreationTime = true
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
			m.loading = true
			m.err = ""
			return m, m.load()
		case "?":
			m.showHelp = !m.showHelp
		case "esc", "escape":
			if m.showHelp {
				m.showHelp = false
			}
		}
	}
	return m, nil
}

func (m *model) setSearchQuery(query string) {
	m.searchQuery = query
	m.filteredEntries = filterEntries(m.entries, query)
	m.cursor, m.offset = 0, 0
}

func (m model) visibleEntries() []entry {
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
		height -= 5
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
	width := m.width
	if width < 1 {
		width = 80
	}
	title := fmt.Sprintf("lx  %s  [%s%s]", m.dir, m.sortLabel(), reverseLabel(m.reverse))
	lines := []string{fit(title, width), ""}
	entries := m.visibleEntries()
	nameWidth, sizeWidth, dateWidth, gap := m.columns(width)
	header := padRight("NAME", nameWidth) + strings.Repeat(" ", gap) +
		padLeft("SIZE", sizeWidth) + strings.Repeat(" ", gap) + padRight(m.dateLabel(), dateWidth)
	lines = append(lines, header)

	if m.loading {
		lines = append(lines, "Loading directory...")
	} else if m.err != "" {
		lines = append(lines, "Error: "+fit(m.err, max(1, width-7)))
	} else {
		if m.searchQuery != "" && len(entries) == 0 {
			lines = append(lines, "No matches")
		} else {
			start := min(m.offset, len(entries))
			end := min(len(entries), start+m.listHeight())
			dateFormat := dateFormatForWidth(dateWidth)
			for i := start; i < end; i++ {
				item := entries[i]
				nameCell := renderFilename(item.name, item.isDir, nameWidth)
				if i == m.cursor {
					nameCell = renderFilenameWithMarkerStyle(item.name, item.isDir, nameWidth, false)
				}
				size := formatSize(item.size)
				if item.err != "" {
					size = "ERR"
				}
				date := "—"
				if itemDate, available := entryDate(item, m.useCreationTime); available {
					date = itemDate.Format(dateFormat)
				}
				row := nameCell + strings.Repeat(" ", gap) +
					padLeft(fit(size, sizeWidth), sizeWidth) + strings.Repeat(" ", gap) +
					padRight(fit(date, dateWidth), dateWidth)
				if i == m.cursor {
					row = selectedStyle.Render(row)
				}
				lines = append(lines, row)
			}
		}
	}

	lines = append(lines, "")
	status := m.footer(width)
	if m.searchActive {
		if m.searchQuery == "" {
			status = "Search: type to filter · Backspace or Esc to cancel"
		} else {
			status = "Search: " + m.searchQuery + " · ↑/↓ navigate · Backspace edit · Esc clear"
		}
	}
	if entries := m.visibleEntries(); m.cursor < len(entries) && entries[m.cursor].err != "" {
		status = "Error: " + entries[m.cursor].err
	}
	if m.showHelp {
		lines = append(lines, fit("Help · lx v"+version, width))
		lines = append(lines, fit("Move ↑/↓ or j/k · Select click · Open Enter · Parent Backspace", width))
		lines = append(lines, fit("Search / type · Backspace edit · Esc clear · arrows navigate", width))
		lines = append(lines, fit("Sort n name · d date · t type · s size · c creation · m modified · r reverse", width))
		lines = append(lines, fit("Reload Ctrl+R · Close ?/Esc · Quit q", width))
	}
	if m.openPrompt {
		status = fmt.Sprintf("Open %q with default application?  y yes · n no", m.openPromptName)
	}
	lines = append(lines, fit(status, width))
	return strings.Join(lines, "\n")
}

func (m model) columns(width int) (nameWidth, sizeWidth, dateWidth, gap int) {
	gap = 2
	if width < 5 {
		gap = 0
	}
	sizeWidth = 4
	for _, item := range m.entries {
		if item.err == "" {
			sizeWidth = max(sizeWidth, runewidth.StringWidth(formatSize(item.size)))
		}
	}
	sizeWidth = min(sizeWidth, 10)
	dateWidth = 16
	if width-sizeWidth-dateWidth-2*gap < 8 {
		dateWidth = 11
	}
	if width-sizeWidth-dateWidth-2*gap < 8 {
		dateWidth = 5
	}
	if width-sizeWidth-dateWidth-2*gap < 1 && gap > 0 {
		gap = 1
	}
	if width-sizeWidth-dateWidth-2*gap < 1 {
		dateWidth = max(1, width-sizeWidth-2*gap-1)
	}
	if width-sizeWidth-dateWidth-2*gap < 1 {
		sizeWidth = max(1, width-dateWidth-2*gap-1)
	}
	nameWidth = max(1, width-sizeWidth-dateWidth-2*gap)
	return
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
	if runewidth.StringWidth(name)+runewidth.StringWidth(suffix) <= width {
		return padRight(name+suffix, width)
	}
	available := width - runewidth.StringWidth(suffix)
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

func (m model) dateLabel() string {
	if m.useCreationTime {
		return "CREATION"
	}
	return "MODIFIED"
}

func (m model) sortLabel() string {
	if m.mode == sortByModified {
		return "date"
	}
	return string(m.mode)
}

func (m model) footer(width int) string {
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

func openFileCmd(path string) tea.Cmd {
	return func() tea.Msg {
		var command *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			command = exec.Command("open", path)
		case "windows":
			command = exec.Command("cmd", "/c", "start", "", path)
		default:
			command = exec.Command("xdg-open", path)
		}
		return openResultMsg{err: command.Start()}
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
