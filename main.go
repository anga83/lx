package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	sortFlag := flag.String("sort", "name", "initial sort: name, modified, type, or size")
	reverseFlag := flag.Bool("reverse", false, "reverse the selected sort's default direction")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [flags] [directory]\n\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	mode, ok := parseSortMode(*sortFlag)
	if !ok {
		fmt.Fprintf(os.Stderr, "invalid sort mode %q (choose name, modified, type, or size)\n", *sortFlag)
		os.Exit(2)
	}
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}

	dir := "."
	if flag.NArg() == 1 {
		dir = flag.Arg(0)
	}

	program := tea.NewProgram(newModel(dir, mode, *reverseFlag), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "lx: %v\n", err)
		os.Exit(1)
	}
}
