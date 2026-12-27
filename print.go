package main

import (
	"bufio"
	"io"
	"os"

	"github.com/charmbracelet/x/term"
)

// printTerminalWidth returns the width of the terminal attached to f, or 80
// when the output is not a terminal (for example when piped).
func printTerminalWidth(f *os.File) int {
	if term.IsTerminal(f.Fd()) {
		if width, _, err := term.GetSize(f.Fd()); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

// runPrintMode writes a single non-interactive directory listing to out,
// reusing the interactive view's column rendering. Unlike the TUI it omits
// the parent row, the title, the summary, and the command footer.
func runPrintMode(dir string, config appConfig, out io.Writer) error {
	model := newModelWithConfig(dir, config)
	width := printTerminalWidth(os.Stdout)
	layout := model.columnLayout(width)
	options := entryLoadOptions{
		ignored:  model.ignoredEntries,
		stat:     config.mode == sortBySize || config.mode == sortByModified,
		creation: config.mode == sortByModified && config.useCreationTime,
	}
	for _, column := range layout {
		switch column.id {
		case columnSize:
			options.directorySizes = true
			options.stat = true
		case columnModified:
			options.stat = true
		case columnCreation:
			options.creation, options.stat = true, true
		case columnRights:
			options.rights, options.stat = true, true
		case columnOwner:
			options.owner, options.stat = true, true
		default:
			if plugin := model.pluginColumnByID(column.id); plugin != nil {
				options.pluginColumns = append(options.pluginColumns, *plugin)
				options.stat = true
			}
		}
	}
	options.directorySizes = !config.disableDirectorySizes && containsColumn(config.columns, columnSize) &&
		(config.mode == sortBySize || options.directorySizes)
	entries, err := readEntries(model.dir, options)
	if err != nil {
		return err
	}
	sortEntriesWithDateSource(entries, config.mode, config.reverse, config.useCreationTime)

	model.entries = entries
	layout = model.columnLayout(width)
	output := bufio.NewWriter(out)

	if _, err := output.WriteString(model.renderHeader(layout) + "\n"); err != nil {
		return err
	}
	for _, item := range entries {
		if _, err := output.WriteString(model.renderEntry(item, layout, false) + "\n"); err != nil {
			return err
		}
	}
	return output.Flush()
}
