package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

var version = "1.0.1"

func main() {
	sortFlag := flag.String("sort", "name", "initial sort: name, modified, type, or size")
	reverseFlag := flag.Bool("reverse", false, "reverse the selected sort's default direction")
	showVersion := false
	flag.BoolVar(&showVersion, "v", false, "")
	flag.BoolVar(&showVersion, "version", false, "")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [flags] [directory]\n\n", os.Args[0])
		fmt.Fprintln(flag.CommandLine.Output(), "Options:")
		fmt.Fprintln(flag.CommandLine.Output(), "  -v, --version      Print version and exit")
		fmt.Fprintln(flag.CommandLine.Output(), "  --sort <mode>      Initial sort: name, modified, type, or size (default: name)")
		fmt.Fprintln(flag.CommandLine.Output(), "  --reverse          Reverse the selected sort's default direction")
		fmt.Fprintln(flag.CommandLine.Output(), "  -h, --help         Show command-line help")
	}
	flag.Parse()

	if showVersion {
		fmt.Printf("lx v%s\n", version)
		return
	}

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
