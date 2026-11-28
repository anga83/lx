package main

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

type model struct {
	dir      string
	entries  []entry
	cursor   int
	offset   int
	width    int
	height   int
	mode     sortMode
	reverse  bool
	loading  bool
	showHelp bool
	err      string
}

type loadedMsg struct {
	dir     string
	entries []entry
	err     error
}

var (
	mutedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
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
	return func() tea.Msg {
		entries, err := loadEntries(dir)
		if err == nil {
			sortEntries(entries, m.mode, m.reverse)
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
			m.cursor, m.offset = 0, 0
			return m, nil
		}
		m.entries = msg.entries
		m.cursor, m.offset = 0, 0
		sortEntries(m.entries, m.mode, m.reverse)
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepCursorVisible()
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			m.keepCursorVisible()
		case "down", "j":
			if m.cursor < len(m.entries)-1 {
				m.cursor++
			}
			m.keepCursorVisible()
		case "enter":
			if m.cursor < len(m.entries) && m.entries[m.cursor].isDir {
				m.dir = m.entries[m.cursor].path
				m.loading = true
				m.err = ""
				return m, m.load()
			}
		case "backspace":
			parent := filepath.Dir(m.dir)
			if parent != m.dir {
				m.dir = parent
				m.loading = true
				m.err = ""
				return m, m.load()
			}
		case "n":
			m.setSort(sortByName)
		case "m":
			m.setSort(sortByModified)
		case "t":
			m.setSort(sortByType)
		case "s":
			m.setSort(sortBySize)
		case "r":
			m.reverse = !m.reverse
			sortEntries(m.entries, m.mode, m.reverse)
			m.cursor = 0
			m.offset = 0
		case "ctrl+r":
			m.loading = true
			m.err = ""
			return m, m.load()
		case "?":
			m.showHelp = !m.showHelp
		}
	}
	return m, nil
}

func (m *model) setSort(mode sortMode) {
	m.mode = mode
	m.reverse = false
	sortEntries(m.entries, m.mode, m.reverse)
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
		height -= 2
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
	title := fmt.Sprintf("lx  %s  [%s%s]", m.dir, m.mode, reverseLabel(m.reverse))
	lines := []string{fit(title, width), ""}
	nameWidth, sizeWidth, dateWidth, gap := m.columns(width)
	header := padRight("NAME", nameWidth) + strings.Repeat(" ", gap) +
		padLeft("SIZE", sizeWidth) + strings.Repeat(" ", gap) + padRight("MODIFIED", dateWidth)
	lines = append(lines, header)

	if m.loading {
		lines = append(lines, "Loading directory...")
	} else if m.err != "" {
		lines = append(lines, "Error: "+fit(m.err, max(1, width-7)))
	} else {
		start := min(m.offset, len(m.entries))
		end := min(len(m.entries), start+m.listHeight())
		dateFormat := dateFormatForWidth(dateWidth)
		for i := start; i < end; i++ {
			item := m.entries[i]
			name := item.name
			if item.isDir {
				name += "/"
			}
			nameCell := renderFilename(name, item.name, item.isDir, nameWidth)
			size := formatSize(item.size)
			if item.err != "" {
				size = "ERR"
			}
			date := ""
			if !item.modTime.IsZero() {
				date = item.modTime.Format(dateFormat)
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

	lines = append(lines, "")
	status := fmt.Sprintf("Sort: %s%s | n/m/t/s sort | r reverse | Enter open | Backspace up | ? help | q quit",
		m.mode, reverseLabel(m.reverse))
	if m.cursor < len(m.entries) && m.entries[m.cursor].err != "" {
		status = "Error: " + m.entries[m.cursor].err
	}
	if m.showHelp {
		lines = append(lines, fit("↑/↓ or j/k move · n name · m modified · t type · s size · r reverse · Ctrl+R reload", width))
		lines = append(lines, fit("Enter opens a directory · Backspace goes to parent · ? hides help · q quits", width))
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

func renderFilename(displayName, original string, isDir bool, width int) string {
	suffix := ""
	name := original
	if isDir {
		suffix = "/"
	}
	if runewidth.StringWidth(name)+runewidth.StringWidth(suffix) <= width {
		return padRight(name+suffix, width)
	}
	available := width - runewidth.StringWidth(suffix)
	if available < 1 {
		return fit(displayName, width)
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
