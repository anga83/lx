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
	dir             string
	entries         []entry
	cursor          int
	offset          int
	width           int
	height          int
	mode            sortMode
	reverse         bool
	loading         bool
	showHelp        bool
	useCreationTime bool
	err             string
}

type loadedMsg struct {
	dir     string
	entries []entry
	err     error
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
			m.cursor, m.offset = 0, 0
			return m, nil
		}
		m.entries = msg.entries
		m.cursor, m.offset = 0, 0
		sortEntriesWithDateSource(m.entries, m.mode, m.reverse, m.useCreationTime)
		return m, nil
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && !m.loading && m.err == "" {
			row := msg.Y - 3
			if row >= 0 && row < m.listHeight() {
				index := m.offset + row
				if index < len(m.entries) {
					m.cursor = index
				}
			}
		}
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
		case "d":
			m.setSort(sortByModified)
		case "t":
			m.setSort(sortByType)
		case "s":
			m.setSort(sortBySize)
		case "c":
			m.useCreationTime = !m.useCreationTime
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
		}
	}
	return m, nil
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
	title := fmt.Sprintf("lx  %s  [%s%s]", m.dir, m.sortLabel(), reverseLabel(m.reverse))
	lines := []string{fit(title, width), ""}
	nameWidth, sizeWidth, dateWidth, gap := m.columns(width)
	header := padRight("NAME", nameWidth) + strings.Repeat(" ", gap) +
		padLeft("SIZE", sizeWidth) + strings.Repeat(" ", gap) + padRight(m.dateLabel(), dateWidth)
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
			nameCell := renderFilename(item.name, item.isDir, nameWidth)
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

	lines = append(lines, "")
	status := fmt.Sprintf("Sort: %s%s | d date | c toggle date (%s) | n/t/s name/type/size | r reverse | q quit",
		m.sortLabel(), reverseLabel(m.reverse), m.dateLabel())
	if m.cursor < len(m.entries) && m.entries[m.cursor].err != "" {
		status = "Error: " + m.entries[m.cursor].err
	}
	if m.showHelp {
		lines = append(lines, fit("↑/↓ or j/k move · click selects · d sorts by shown date · c toggles date source", width))
		lines = append(lines, fit("n name · t type · s size · r reverse · Ctrl+R reload · Enter opens · Backspace up · q quits", width))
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
	marker := " "
	suffix := ""
	if isDir {
		marker = directoryStyle.Render("›")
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
