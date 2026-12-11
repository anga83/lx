package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

var version = "1.5.4"

const quickLookHelperFlag = "--internal-quicklook-helper"

func main() {
	if handled, err := maybeRunQuickLookHelper(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintf(os.Stderr, "lx Quick Look helper: %v\n", err)
			os.Exit(1)
		}
		return
	}

	sortFlag := flag.String("sort", "", "initial sort: name, modified, type, or size (overrides config)")
	reverseFlag := flag.Bool("reverse", false, "reverse the selected sort's default direction (overrides config)")
	columnsFlag := flag.String("columns", "", "comma-separated columns to show: name, size, modified, creation, type, rights, or owner (overrides config)")
	printFlag := false
	flag.BoolVar(&printFlag, "p", false, "")
	flag.BoolVar(&printFlag, "print", false, "")
	updateFlag := false
	flag.BoolVar(&updateFlag, "u", false, "")
	flag.BoolVar(&updateFlag, "update", false, "")
	installPlugInsFlag := false
	flag.BoolVar(&installPlugInsFlag, "install-plug-ins", false, "")
	updatePlugInsFlag := false
	flag.BoolVar(&updatePlugInsFlag, "update-plug-ins", false, "")
	showVersion := false
	flag.BoolVar(&showVersion, "v", false, "")
	flag.BoolVar(&showVersion, "version", false, "")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [flags] [directory]\n\n", os.Args[0])
		fmt.Fprintln(flag.CommandLine.Output(), "Options:")
		fmt.Fprintln(flag.CommandLine.Output(), "  -v, --version      Print version and exit")
		fmt.Fprintln(flag.CommandLine.Output(), "  -p, --print        Print the directory listing non-interactively and exit")
		fmt.Fprintln(flag.CommandLine.Output(), "  -u, --update       Run the install script to update lx to the latest release")
		fmt.Fprintln(flag.CommandLine.Output(), "  --install-plug-ins  Download plug-ins from the remote catalog with a checkbox dialog")
		fmt.Fprintln(flag.CommandLine.Output(), "  --update-plug-ins   Update installed plug-ins that have a newer remote version")
		fmt.Fprintln(flag.CommandLine.Output(), "  --sort <mode>      Initial sort: name, modified, type, or size (overrides config)")
		fmt.Fprintln(flag.CommandLine.Output(), "  --reverse          Reverse the selected sort's default direction (overrides config)")
		fmt.Fprintln(flag.CommandLine.Output(), "  --columns <list>   Comma-separated columns: name, size, modified, creation, type, rights, or owner, plus plug-in columns (overrides config)")
		fmt.Fprintln(flag.CommandLine.Output(), "  -h, --help         Show command-line help")
	}
	flag.Parse()

	if showVersion {
		fmt.Printf("lx v%s\n", version)
		return
	}

	if updateFlag {
		if err := runSelfUpdate(runtime.GOOS); err != nil {
			fmt.Fprintf(os.Stderr, "lx: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if installPlugInsFlag {
		if err := runInstallPlugIns(); err != nil {
			fmt.Fprintf(os.Stderr, "lx: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if updatePlugInsFlag {
		if err := runUpdatePlugIns(); err != nil {
			fmt.Fprintf(os.Stderr, "lx: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}

	dir := "."
	if flag.NArg() == 1 {
		dir = flag.Arg(0)
	}

	config, _, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lx: %v\n", err)
		os.Exit(1)
	}
	sortSet, reverseSet, columnsSet := false, false, false
	flag.Visit(func(visited *flag.Flag) {
		switch visited.Name {
		case "sort":
			sortSet = true
		case "reverse":
			reverseSet = true
		case "columns":
			columnsSet = true
		}
	})
	config, err = applyCLIOverrides(config, *sortFlag, sortSet, *reverseFlag, reverseSet, *columnsFlag, columnsSet)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lx: %v\n", err)
		os.Exit(2)
	}

	if printFlag {
		if err := runPrintMode(dir, config, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "lx: %v\n", err)
			os.Exit(1)
		}
		return
	}

	program := tea.NewProgram(newModelWithConfig(dir, config), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "lx: %v\n", err)
		os.Exit(1)
	}
}

func applyCLIOverrides(config appConfig, sortValue string, sortSet, reverseValue, reverseSet bool, columnsValue string, columnsSet bool) (appConfig, error) {
	if sortSet {
		mode, ok := parseSortMode(sortValue)
		if !ok {
			return appConfig{}, fmt.Errorf("invalid sort mode %q (choose name, modified, type, or size)", sortValue)
		}
		config.mode = mode
	}
	if reverseSet {
		config.reverse = reverseValue
	}
	if columnsSet {
		columns, err := parseColumnList(columnsValue, pluginColumnIDs(config.plugins))
		if err != nil {
			return appConfig{}, err
		}
		config.columns = columns
	}
	return config, nil
}

// parseColumnList validates a comma-separated --columns value against the
// available columns. Like the config file's columns list it is
// case-insensitive, rejects duplicates, and requires the Name column. Extra
// columns (plug-in columns) are accepted in addition to the built-ins.
func parseColumnList(value string, extraColumns []columnID) ([]columnID, error) {
	columns := make([]columnID, 0, strings.Count(value, ",")+1)
	for _, field := range strings.Split(value, ",") {
		field = strings.ToLower(strings.TrimSpace(field))
		if field == "" {
			return nil, fmt.Errorf("invalid column list %q: empty column name", value)
		}
		id := columnID(field)
		if !slices.Contains(availableColumns, id) && !slices.Contains(extraColumns, id) {
			return nil, fmt.Errorf("unknown column %q (choose name, size, modified, creation, type, rights, or owner, or a plug-in column)", field)
		}
		if slices.Contains(columns, id) {
			return nil, fmt.Errorf("duplicate column %q", field)
		}
		columns = append(columns, id)
	}
	if !slices.Contains(columns, columnName) {
		return nil, fmt.Errorf("the name column is required")
	}
	return columns, nil
}
