package main

import (
	"fmt"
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
	computeDirectorySizes := !config.disableDirectorySizes && containsColumn(config.columns, columnSize)
	entries, err := loadEntries(dir, computeDirectorySizes, pluginColumnsOf(config.plugins))
	if err != nil {
		return err
	}
	sortEntriesWithDateSource(entries, config.mode, config.reverse, config.useCreationTime)

	model := newModelWithConfig(dir, config)
	model.entries = entries
	layout := model.columnLayout(printTerminalWidth(os.Stdout))

	if _, err := fmt.Fprintln(out, model.renderHeader(layout)); err != nil {
		return err
	}
	for _, item := range entries {
		if item.isParent || item.isReturn || model.ignoredEntries[item.name] {
			continue
		}
		if _, err := fmt.Fprintln(out, model.renderEntry(item, layout, false)); err != nil {
			return err
		}
	}
	return nil
}
