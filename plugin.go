package main

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Supported built-in computations for plug-in columns. The hash types hash
// the file's contents; directories render as "-". The git type reports each
// entry's git status and "-" outside repositories. The command type runs the
// column's command template once per entry during the directory load and
// shows its trimmed stdout.
const (
	pluginValueMD5     = "md5"
	pluginValueSHA1    = "sha1"
	pluginValueSHA256  = "sha256"
	pluginValueGit     = "git"
	pluginValueCommand = "command"
)

var pluginValueTypes = []string{pluginValueMD5, pluginValueSHA1, pluginValueSHA256, pluginValueGit, pluginValueCommand}

// pluginCommandTimeout bounds each command-based column value; a command that
// runs longer is killed and the cell shows "ERR".
const pluginCommandTimeout = 5 * time.Second

var pluginColumnIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type pluginColumn struct {
	id                     columnID
	header                 string
	value                  string
	command                string
	truncate               int
	width                  int
	platformCommands       map[string]string
	variables              map[string]string
	format, prefix, suffix string
	replacePattern         *regexp.Regexp
	replacement            string
}

type pluginHotkey struct {
	key              string
	description      string
	command          string
	commands         []string
	input            string
	confirm          bool
	shell            string
	runOn            string
	reload           bool
	platformCommands map[string]string
	variables        map[string]string
}

type plugin struct {
	name         string
	version      string
	description  string
	dependencies pluginDependencies
	variables    map[string]string
	columns      []pluginColumn
	hotkeys      []pluginHotkey
}

type pluginDependencies struct {
	Mandatory []string `yaml:"mandatory"`
	Optional  []string `yaml:"optional"`
}

type pluginFile struct {
	Name         string             `yaml:"name"`
	Version      string             `yaml:"version"`
	Description  string             `yaml:"description"`
	Dependencies pluginDependencies `yaml:"dependencies"`
	Variables    map[string]any     `yaml:"variables"`
	Columns      []struct {
		ID               string            `yaml:"id"`
		Header           string            `yaml:"header"`
		Value            string            `yaml:"value"`
		Command          string            `yaml:"command"`
		Truncate         *int              `yaml:"truncate"`
		Width            *int              `yaml:"width"`
		PlatformCommands map[string]string `yaml:"command_by_os"`
		Format           string            `yaml:"format"`
		Prefix           string            `yaml:"prefix"`
		Suffix           string            `yaml:"suffix"`
		Replace          *struct {
			Pattern string `yaml:"pattern"`
			With    string `yaml:"with"`
		} `yaml:"replace"`
	} `yaml:"columns"`
	Hotkeys []struct {
		Key              string            `yaml:"key"`
		Description      string            `yaml:"description"`
		Command          string            `yaml:"command"`
		Commands         []string          `yaml:"commands"`
		Input            string            `yaml:"input"`
		Confirm          bool              `yaml:"confirm"`
		Shell            string            `yaml:"shell"`
		If               string            `yaml:"if"`
		Reload           bool              `yaml:"reload"`
		PlatformCommands map[string]string `yaml:"command_by_os"`
	} `yaml:"hotkeys"`
}

// pluginDirectory returns the plug-ins directory inside ~/.config/lx. The
// directory name is matched case-insensitively, so "Plug-Ins" works too.
func pluginDirectory() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	configDir := filepath.Join(home, ".config", "lx")
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return "", false
	}
	for _, item := range entries {
		if item.IsDir() && strings.EqualFold(item.Name(), "plug-ins") {
			return filepath.Join(configDir, item.Name()), true
		}
	}
	return "", false
}

// loadPlugins reads every *.yml and *.yaml file from the plug-ins directory.
// Other files are ignored so plug-ins can be disabled by renaming them and
// documentation can live next to the plug-ins. Hotkey conflicts are not
// fatal: the conflicting hotkey is skipped and reported as a warning, while
// the rest of the plug-in still loads.
func loadPlugins() ([]plugin, []string, error) {
	dir, ok := pluginDirectory()
	if !ok {
		return nil, nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read plug-ins directory %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, item := range entries {
		if item.IsDir() {
			continue
		}
		// catalog.yml is the remote plug-in catalog for --install-plug-ins,
		// not a plug-in itself.
		if strings.EqualFold(item.Name(), "catalog.yml") {
			continue
		}
		extension := filepath.Ext(item.Name())
		if strings.EqualFold(extension, ".yml") || strings.EqualFold(extension, ".yaml") {
			names = append(names, item.Name())
		}
	}
	sort.Strings(names)

	var plugins []plugin
	var warnings []string
	seenColumns := make(map[string]string)
	seenKeys := make(map[string]string)
	for _, name := range names {
		path := filepath.Join(dir, name)
		current, fileWarnings, err := loadPluginFile(path)
		if err != nil {
			return nil, nil, err
		}
		warnings = append(warnings, fileWarnings...)
		for _, column := range current.columns {
			if previous, exists := seenColumns[string(column.id)]; exists {
				return nil, nil, fmt.Errorf("plug-in %s: column %q is already defined by plug-in %s", name, column.id, previous)
			}
			seenColumns[string(column.id)] = name
		}
		kept := current.hotkeys[:0]
		for _, hotkey := range current.hotkeys {
			if previous, exists := seenKeys[hotkey.key]; exists {
				warnings = append(warnings, fmt.Sprintf("plug-in %s: hotkey %q is already used by plug-in %s and is ignored", pluginLabel(current, name), hotkey.key, previous))
				continue
			}
			seenKeys[hotkey.key] = pluginLabel(current, name)
			kept = append(kept, hotkey)
		}
		current.hotkeys = kept
		plugins = append(plugins, current)
	}
	return plugins, warnings, nil
}

func loadPluginFile(path string) (plugin, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return plugin{}, nil, fmt.Errorf("read plug-in %s: %w", path, err)
	}
	raw, err := parsePlugInMeta(data)
	if err != nil {
		return plugin{}, nil, fmt.Errorf("parse plug-in %s: %w", path, err)
	}
	name := raw.Name
	if name == "" {
		base := filepath.Base(path)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	result := plugin{name: name, version: strings.TrimSpace(raw.Version), description: raw.Description, dependencies: raw.Dependencies}
	var warnings []string
	if err := validatePluginDependencies(raw.Dependencies); err != nil {
		return plugin{}, nil, fmt.Errorf("plug-in %s: %w", pluginLabel(result, path), err)
	}

	variables, err := buildPlugInVariables(raw.Variables)
	if err != nil {
		return plugin{}, nil, fmt.Errorf("plug-in %s: %w", pluginLabel(result, path), err)
	}
	result.variables = variables

	seenColumns := make(map[columnID]bool)
	for _, rawColumn := range raw.Columns {
		command := rawColumn.Command
		if command == "" && len(rawColumn.PlatformCommands) > 0 {
			command = "platform command"
		}
		column, err := buildPluginColumn(rawColumn.ID, rawColumn.Header, rawColumn.Value, command, rawColumn.Truncate, rawColumn.Width)
		if err != nil {
			return plugin{}, nil, fmt.Errorf("plug-in %s: %w", pluginLabel(result, path), err)
		}
		if err := validatePlatformCommands(rawColumn.PlatformCommands); err != nil {
			return plugin{}, nil, fmt.Errorf("plug-in %s: %w", path, err)
		}
		if len(rawColumn.PlatformCommands) > 0 && rawColumn.Value != pluginValueCommand {
			return plugin{}, nil, fmt.Errorf("column %s: command_by_os requires value: command", rawColumn.ID)
		}
		column.command = rawColumn.Command
		column.platformCommands = rawColumn.PlatformCommands
		column.format, column.prefix, column.suffix = rawColumn.Format, rawColumn.Prefix, rawColumn.Suffix
		if rawColumn.Replace != nil {
			column.replacePattern, err = regexp.Compile(rawColumn.Replace.Pattern)
			if err != nil {
				return plugin{}, nil, fmt.Errorf("column %s: invalid replace pattern: %w", rawColumn.ID, err)
			}
			column.replacement = rawColumn.Replace.With
		}
		if seenColumns[column.id] {
			return plugin{}, nil, fmt.Errorf("plug-in %s: duplicate column %q", pluginLabel(result, path), column.id)
		}
		seenColumns[column.id] = true
		result.columns = append(result.columns, column)
	}

	seenKeys := make(map[string]bool)
	for _, rawHotkey := range raw.Hotkeys {
		key := strings.TrimSpace(rawHotkey.Key)
		if builtinHotkeyKeys[key] {
			warnings = append(warnings, fmt.Sprintf("plug-in %s: hotkey %q is already used by a built-in key and is ignored", pluginLabel(result, path), key))
			continue
		}
		command := rawHotkey.Command
		if command == "" && len(rawHotkey.Commands) == 0 && len(rawHotkey.PlatformCommands) > 0 {
			command = "platform command"
		}
		hotkey, err := buildPluginHotkey(rawHotkey.Key, rawHotkey.Description, command, rawHotkey.Commands, rawHotkey.Input, rawHotkey.Confirm, rawHotkey.Shell, rawHotkey.If, rawHotkey.Reload)
		if err != nil {
			return plugin{}, nil, fmt.Errorf("plug-in %s: %w", pluginLabel(result, path), err)
		}
		if err := validatePlatformCommands(rawHotkey.PlatformCommands); err != nil {
			return plugin{}, nil, fmt.Errorf("plug-in %s: %w", path, err)
		}
		if len(rawHotkey.PlatformCommands) > 0 && len(rawHotkey.Commands) > 0 {
			return plugin{}, nil, fmt.Errorf("hotkey %s: command_by_os cannot be combined with commands", key)
		}
		hotkey.command = rawHotkey.Command
		hotkey.platformCommands = rawHotkey.PlatformCommands
		if seenKeys[hotkey.key] {
			warnings = append(warnings, fmt.Sprintf("plug-in %s: duplicate hotkey %q is ignored", pluginLabel(result, path), hotkey.key))
			continue
		}
		seenKeys[hotkey.key] = true
		result.hotkeys = append(result.hotkeys, hotkey)
	}
	return result, warnings, nil
}

func validatePluginDependencies(dependencies pluginDependencies) error {
	seen := make(map[string]string)
	for category, names := range map[string][]string{
		"mandatory": dependencies.Mandatory,
		"optional":  dependencies.Optional,
	} {
		for _, name := range names {
			if name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "/\\") {
				return fmt.Errorf("dependency %q in %s must be a command name", name, category)
			}
			if previous, exists := seen[name]; exists {
				return fmt.Errorf("dependency %q is listed as both or repeated in %s and %s", name, previous, category)
			}
			seen[name] = category
		}
	}
	return nil
}

// pluginLabel identifies a plug-in in error and warning messages, using its
// version tag when one is declared.
func pluginLabel(p plugin, path string) string {
	label := p.name
	if label == "" {
		label = path
	}
	if p.version != "" {
		label += " " + p.version
	}
	return label
}

func buildPluginColumn(id, header, value, command string, truncate, width *int) (pluginColumn, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return pluginColumn{}, fmt.Errorf("column id is required")
	}
	if !pluginColumnIDPattern.MatchString(id) {
		return pluginColumn{}, fmt.Errorf("column id %q must be lowercase letters, digits, dashes, or underscores", id)
	}
	if isColumn(columnID(id)) {
		return pluginColumn{}, fmt.Errorf("column %q conflicts with a built-in column", id)
	}
	if !slices.Contains(pluginValueTypes, value) {
		return pluginColumn{}, fmt.Errorf("column %q: value must be one of md5, sha1, sha256, git, or command", id)
	}
	column := pluginColumn{id: columnID(id), header: header, value: value}
	if value == pluginValueCommand {
		command = strings.TrimSpace(command)
		if command == "" {
			return pluginColumn{}, fmt.Errorf("column %q: command is required when value is command", id)
		}
		column.command = command
	} else if strings.TrimSpace(command) != "" {
		return pluginColumn{}, fmt.Errorf("column %q: command is only valid when value is command", id)
	}
	if column.header == "" {
		column.header = strings.ToUpper(id)
	}
	if truncate != nil {
		if *truncate < 0 {
			return pluginColumn{}, fmt.Errorf("column %q: truncate must not be negative", id)
		}
		column.truncate = *truncate
	}
	if width != nil {
		if *width < 1 {
			return pluginColumn{}, fmt.Errorf("column %q: width must be at least 1", id)
		}
		column.width = *width
	}
	return column, nil
}

// pluginRunOnValues lists the accepted values for a hotkey's if: condition.
var pluginRunOnValues = []string{"file", "dir"}

func buildPluginHotkey(key, description, command string, commands []string, input string, confirm bool, shell, runOn string, reload bool) (pluginHotkey, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return pluginHotkey{}, fmt.Errorf("hotkey key is required")
	}
	if builtinHotkeyKeys[key] {
		return pluginHotkey{}, fmt.Errorf("hotkey %q conflicts with a built-in key", key)
	}
	command = strings.TrimSpace(command)
	if command != "" && len(commands) > 0 {
		return pluginHotkey{}, fmt.Errorf("hotkey %q: use either command or commands, not both", key)
	}
	if command == "" {
		trimmed := make([]string, 0, len(commands))
		for _, item := range commands {
			item = strings.TrimSpace(item)
			if item == "" {
				return pluginHotkey{}, fmt.Errorf("hotkey %q: commands must not contain empty entries", key)
			}
			trimmed = append(trimmed, item)
		}
		if len(trimmed) == 0 {
			return pluginHotkey{}, fmt.Errorf("hotkey %q: command is required", key)
		}
		commands = trimmed
	}
	runOn = strings.TrimSpace(runOn)
	if runOn != "" && !slices.Contains(pluginRunOnValues, runOn) {
		return pluginHotkey{}, fmt.Errorf("hotkey %q: if must be file or dir", key)
	}
	return pluginHotkey{
		key: key, description: description, command: command, commands: commands,
		input: strings.TrimSpace(input), confirm: confirm,
		shell: strings.TrimSpace(shell), runOn: runOn, reload: reload,
	}, nil
}

// runsOn reports whether a hotkey applies to the entry, per its optional
// if: condition: "file" restricts it to files, "dir" to directories.
func (h pluginHotkey) runsOn(item entry) bool {
	switch h.runOn {
	case "file":
		return !item.isDir
	case "dir":
		return item.isDir
	default:
		return true
	}
}

// label returns the name shown in confirmations and error messages.
func (h pluginHotkey) label() string {
	if h.description != "" {
		return h.description
	}
	return h.key
}

// plugInReservedVariables lists the per-entry placeholders; a plug-in variable
// must not shadow them.
var plugInReservedVariables = map[string]bool{"path": true, "name": true, "dir": true}

// buildPlugInVariables validates a plug-in's declared variables and converts
// their values to strings. Variable names follow the column id rules and must
// not collide with the per-entry placeholders; YAML scalars such as numbers
// or booleans are rendered with their literal text.
func buildPlugInVariables(raw map[string]any) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	variables := make(map[string]string, len(raw))
	for name, value := range raw {
		name = strings.TrimSpace(name)
		if !pluginColumnIDPattern.MatchString(name) {
			return nil, fmt.Errorf("variable name %q must be lowercase letters, digits, dashes, or underscores", name)
		}
		if plugInReservedVariables[name] {
			return nil, fmt.Errorf("variable name %q is reserved for the entry placeholders {path}, {name}, and {dir}", name)
		}
		if text, ok := value.(string); ok {
			variables[name] = text
			continue
		}
		if value == nil {
			return nil, fmt.Errorf("variable %q must have a value", name)
		}
		variables[name] = fmt.Sprintf("%v", value)
	}
	return variables, nil
}

// substitutePlugInVariables replaces {name} references to declared variables
// with their resolved values. Anything else — including the per-entry
// placeholders {path}, {name}, and {dir} and shell brace expressions — is left
// untouched, so a typo in a variable name degrades to a literal placeholder
// instead of breaking the command.
func substitutePlugInVariables(text string, variables map[string]string) string {
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		text = strings.ReplaceAll(text, "{"+name+"}", variables[name])
	}
	return text
}

// applyPluginVariables resolves each plug-in's variables (defaults from the
// plug-in YAML, overridden by the config's plugins: key) and substitutes them
// into the column headers, column commands, and hotkey commands. Overrides
// for unknown plug-ins or variables are not fatal: they are reported as
// warnings and ignored, so disabling a plug-in never breaks the start.
// The plug-in slices are copied, so the caller's plug-ins stay untouched.
func applyPluginVariables(plugins []plugin, overrides map[string]map[string]string, source string) []string {
	var warnings []string
	for i := range plugins {
		p := &plugins[i]
		variables := make(map[string]string, len(p.variables))
		for name, value := range p.variables {
			variables[name] = value
		}
		for name, value := range overrides[p.name] {
			if _, declared := p.variables[name]; !declared {
				warnings = append(warnings, fmt.Sprintf("config %s: plug-in %s: unknown variable %q is ignored", source, p.name, name))
				continue
			}
			variables[name] = value
		}
		columns := make([]pluginColumn, len(p.columns))
		copy(columns, p.columns)
		for j := range columns {
			columns[j].variables = variables
			columns[j].platformCommands = substitutePlatformCommands(columns[j].platformCommands, variables)
			columns[j].command = substitutePlugInVariables(columns[j].command, variables)
			columns[j].header = substitutePlugInVariables(columns[j].header, variables)
		}
		hotkeys := make([]pluginHotkey, len(p.hotkeys))
		copy(hotkeys, p.hotkeys)
		for j := range hotkeys {
			// Commands are substituted in place below, so copy the backing
			// array too. A shallow copy here makes one config resolution mutate
			// the raw plug-in and leak its overrides into later resolutions.
			hotkeys[j].commands = append([]string(nil), p.hotkeys[j].commands...)
			hotkeys[j].variables = variables
			hotkeys[j].platformCommands = substitutePlatformCommands(hotkeys[j].platformCommands, variables)
			hotkeys[j].command = substitutePlugInVariables(hotkeys[j].command, variables)
			for k, item := range hotkeys[j].commands {
				hotkeys[j].commands[k] = substitutePlugInVariables(item, variables)
			}
			hotkeys[j].input = substitutePlugInVariables(hotkeys[j].input, variables)
		}
		p.columns = columns
		p.hotkeys = hotkeys
	}
	for name := range overrides {
		loaded := false
		for i := range plugins {
			if plugins[i].name == name {
				loaded = true
				break
			}
		}
		if !loaded {
			warnings = append(warnings, fmt.Sprintf("config %s: variables for unknown plug-in %q are ignored", source, name))
		}
	}
	return warnings
}

// builtinHotkeyKeys lists the keys the standard tool already handles. Plug-in
// hotkeys must not shadow them.
var builtinHotkeyKeys = map[string]bool{
	"ctrl+c": true, "q": true, "up": true, "k": true, "down": true, "j": true,
	"enter": true, "backspace": true, "tab": true, " ": true, "/": true,
	"n": true, "d": true, "t": true, "s": true, "c": true, "m": true, "r": true,
	"ctrl+r": true, "R": true, ".": true, "?": true, "v": true, "u": true, "y": true, "Y": true,
	"esc": true, "escape": true,
}

// computePluginValues calculates every plug-in column value for one entry.
// Values are precomputed at directory-load time (inside the asynchronous load
// command) and cached on the entry, so rendering never hashes files, runs
// git, or spawns commands. Command-based columns run concurrently within the
// entry. The gitInfo is shared for the whole directory and may be nil.
func computePluginValues(item entry, columns []pluginColumn, git *gitInfo, dir string) map[columnID]string {
	if len(columns) == 0 {
		return nil
	}
	values := make(map[columnID]string, len(columns))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, column := range columns {
		if column.value != pluginValueCommand {
			value := computePluginColumnValue(item, column, git, dir)
			mu.Lock()
			values[column.id] = value
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(column pluginColumn) {
			defer wg.Done()
			value := computePluginColumnValue(item, column, git, dir)
			mu.Lock()
			values[column.id] = value
			mu.Unlock()
		}(column)
	}
	wg.Wait()
	return values
}

func computePluginColumnValue(item entry, column pluginColumn, git *gitInfo, dir string) string {
	if column.value == pluginValueGit {
		return git.valueFor(item)
	}
	if column.value == pluginValueCommand {
		return computePluginCommandValue(column, item, dir)
	}
	if item.isDir || item.isParent || item.isReturn {
		return "-"
	}
	file, err := os.Open(item.path)
	if err != nil {
		return "ERR"
	}
	defer file.Close()
	var digest hash.Hash
	switch column.value {
	case pluginValueMD5:
		digest = md5.New()
	case pluginValueSHA1:
		digest = sha1.New()
	case pluginValueSHA256:
		digest = sha256.New()
	default:
		return "ERR"
	}
	if _, err := io.Copy(digest, file); err != nil {
		return "ERR"
	}
	value := hex.EncodeToString(digest.Sum(nil))
	if column.truncate > 0 && column.truncate < len(value) {
		value = truncatePluginValue(value, column.truncate)
	}
	return value
}

// computePluginCommandValue runs a command-based column once for one entry in
// dir, with the same placeholders as hotkeys ({path}, {name}, {dir}) and a
// per-entry timeout. The trimmed stdout becomes the value; empty output
// renders as "—". A failed or killed command shows "ERR" unless it still
// printed a value (commands like `grep -c` exit non-zero for zero matches).
func computePluginCommandValue(column pluginColumn, item entry, dir string) string {
	if item.isParent || item.isReturn {
		return ""
	}
	command := expandHotkeyCommand(selectPlatformCommand(column.command, column.platformCommands), item, dir)
	if strings.TrimSpace(command) == "" {
		return "ERR"
	}
	pluginCommandSlots <- struct{}{}
	defer func() { <-pluginCommandSlots }()
	ctx, cancel := context.WithTimeout(context.Background(), pluginCommandTimeout)
	defer cancel()
	cmd := pluginShellCommandContext(ctx, command, dir, "")
	cmd.Env = pluginEnvironment(item, dir, "", column.variables)
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	value := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		return "ERR"
	}
	if err != nil && value == "" {
		return "ERR"
	}
	if value == "" {
		return "—"
	}
	if column.replacePattern != nil {
		value = column.replacePattern.ReplaceAllString(value, column.replacement)
	}
	if column.format != "" {
		value = strings.ReplaceAll(column.format, "{value}", value)
	}
	value = column.prefix + value + column.suffix
	value = truncatePluginValue(value, column.truncate)
	return value
}

// gitInfo holds the git status of one browsed directory, gathered once per
// directory load. Status labels are keyed by paths relative to that
// directory, using git's forward-slash notation.
type gitInfo struct {
	ok     bool
	status map[string]string
}

// newGitInfo collects the git status for dir. ok is false when dir is not
// inside a git repository or git is unavailable; callers then show "-".
func newGitInfo(dir string) *gitInfo {
	info := &gitInfo{}
	if _, err := exec.LookPath("git"); err != nil {
		return info
	}
	if err := runGit(dir, "rev-parse", "--show-toplevel"); err != nil {
		return info
	}
	output, err := gitOutput(dir, "-c", "status.relativePaths=false", "status",
		"--porcelain=v1", "-z", "--ignored", "--untracked-files=all", "--no-renames")
	if err != nil {
		return info
	}
	info.ok = true
	info.status = parseGitStatus(string(output))
	return info
}

func parseGitStatus(output string) map[string]string {
	status := make(map[string]string)
	for _, record := range strings.Split(output, "\x00") {
		if len(record) < 4 {
			continue
		}
		label := gitStatusLabel(record[:2])
		if label == "" {
			continue
		}
		status[record[3:]] = label
	}
	return status
}

// gitStatusLabel maps a porcelain XY status code to a short column label:
// modified, staged, new (untracked), or ignored.
func gitStatusLabel(xy string) string {
	x, y := xy[0], xy[1]
	switch {
	case x == '!' && y == '!':
		return "ign"
	case x == '?' && y == '?':
		return "new"
	case y == 'M' || y == 'T' || y == 'D':
		return "mod"
	case x != ' ':
		return "stg"
	case y != ' ':
		return "mod"
	default:
		return ""
	}
}

// valueFor returns the git status label for one entry: "-" outside a
// repository, "ok" for unchanged (committed) entries, and the most significant
// label for directories (which aggregates the status of their contents).
func (g *gitInfo) valueFor(item entry) string {
	if g == nil || !g.ok {
		return "-"
	}
	if item.isParent || item.isReturn {
		return ""
	}
	if item.isDir {
		return g.directoryLabel(item.name)
	}
	if label := g.status[item.name]; label != "" {
		return label
	}
	return "ok"
}

// directoryLabel aggregates the status of a directory's contents, preferring
// modified over staged over untracked over ignored.
func (g *gitInfo) directoryLabel(name string) string {
	prefix := name + "/"
	var hasMod, hasStg, hasNew, hasIgn bool
	for path, label := range g.status {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		switch label {
		case "mod":
			hasMod = true
		case "stg":
			hasStg = true
		case "new":
			hasNew = true
		case "ign":
			hasIgn = true
		}
	}
	switch {
	case hasMod:
		return "mod"
	case hasStg:
		return "stg"
	case hasNew:
		return "new"
	case hasIgn:
		return "ign"
	}
	return "ok"
}

// pluginNeedsGitStatus reports whether any column computes git status, so the
// directory load gathers the git status exactly once.
func pluginNeedsGitStatus(columns []pluginColumn) bool {
	for _, column := range columns {
		if column.value == pluginValueGit {
			return true
		}
	}
	return false
}

// pluginHasCommandColumns reports whether any column runs a command, so the
// directory load can parallelize the per-entry subprocesses.
func pluginHasCommandColumns(columns []pluginColumn) bool {
	for _, column := range columns {
		if column.value == pluginValueCommand {
			return true
		}
	}
	return false
}

// applyPluginValues computes the plug-in column values for every entry of a
// directory load. Command-based columns spawn one subprocess per entry, so
// those loads run through a small worker pool instead of sequentially.
func applyPluginValues(entries []entry, columns []pluginColumn, git *gitInfo, dir string) {
	if len(entries) == 0 {
		return
	}
	if !pluginHasCommandColumns(columns) {
		for i := range entries {
			entries[i].pluginValues = computePluginValues(entries[i], columns, git, dir)
		}
		return
	}
	workers := min(8, len(entries))
	index := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range index {
				entries[i].pluginValues = computePluginValues(entries[i], columns, git, dir)
			}
		}()
	}
	for i := range entries {
		index <- i
	}
	close(index)
	wg.Wait()
}

func runGit(dir string, args ...string) error {
	_, err := gitOutput(dir, args...)
	return err
}

func gitOutput(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), detail)
	}
	return output, nil
}

// expandHotkeyCommand substitutes the supported placeholders in a hotkey
// command: {path}, {name}, and {dir}.
func expandHotkeyCommand(command string, item entry, dir string) string {
	command = strings.ReplaceAll(command, "{path}", item.path)
	command = strings.ReplaceAll(command, "{name}", item.name)
	return strings.ReplaceAll(command, "{dir}", dir)
}

// runPluginCommand executes a hotkey in dir with the selected entry, through
// the hotkey's shell (sh -c on Unix-like systems, cmd /c on Windows, or the
// shell: override). With commands:, the steps run sequentially and the first
// failure aborts the list. input is the value the user typed for an input:
// prompt; it expands as {input} after the entry placeholders.
func runPluginCommand(hotkey pluginHotkey, item entry, dir, input string) error {
	steps := []string{selectPlatformCommand(hotkey.command, hotkey.platformCommands)}
	if strings.TrimSpace(steps[0]) == "" && len(hotkey.commands) == 0 {
		return fmt.Errorf("no command for %s", runtime.GOOS)
	}
	if len(hotkey.commands) > 0 {
		steps = hotkey.commands
	}
	for i, step := range steps {
		command := expandHotkeyCommand(step, item, dir)
		if hotkey.input != "" {
			command = strings.ReplaceAll(command, "{input}", input)
		}
		cmd := pluginShellCommandContext(context.Background(), command, dir, hotkey.shell)
		cmd.Env = pluginEnvironment(item, dir, input, hotkey.variables)
		output, err := cmd.CombinedOutput()
		if err != nil {
			detail := strings.TrimSpace(string(output))
			if detail == "" {
				detail = err.Error()
			}
			if len(detail) > 200 {
				detail = detail[:200] + "…"
			}
			if len(steps) > 1 {
				return fmt.Errorf("step %d: %s", i+1, detail)
			}
			return fmt.Errorf("%s", detail)
		}
	}
	return nil
}

// pluginColumnsOf flattens the columns of all plug-ins in load order.
func pluginColumnsOf(plugins []plugin) []pluginColumn {
	var columns []pluginColumn
	for _, item := range plugins {
		columns = append(columns, item.columns...)
	}
	return columns
}

// pluginHotkeysOf flattens the hotkeys of all plug-ins in load order.
func pluginHotkeysOf(plugins []plugin) []pluginHotkey {
	var hotkeys []pluginHotkey
	for _, item := range plugins {
		hotkeys = append(hotkeys, item.hotkeys...)
	}
	return hotkeys
}

// pluginColumnIDs lists the column ids contributed by plug-ins.
func pluginColumnIDs(plugins []plugin) []columnID {
	var ids []columnID
	for _, column := range pluginColumnsOf(plugins) {
		ids = append(ids, column.id)
	}
	return ids
}

func pluginColumnByID(plugins []plugin, id columnID) *pluginColumn {
	for i := range plugins {
		for j := range plugins[i].columns {
			if plugins[i].columns[j].id == id {
				return &plugins[i].columns[j]
			}
		}
	}
	return nil
}

// pluginCommandSlots limits command subprocesses across concurrent directory loads.
var pluginCommandSlots = make(chan struct{}, 8)

func validatePlatformCommands(commands map[string]string) error {
	for key, command := range commands {
		if key != "darwin" && key != "linux" && key != "windows" {
			return fmt.Errorf("unknown command_by_os platform %q", key)
		}
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("empty command_by_os command for %s", key)
		}
	}
	return nil
}
func selectPlatformCommand(fallback string, commands map[string]string) string {
	if command, ok := commands[runtime.GOOS]; ok {
		return command
	}
	return fallback
}
func pluginEnvironment(item entry, dir, input string, variables map[string]string) []string {
	env := os.Environ()
	if absolute, err := filepath.Abs(item.path); err == nil {
		item.path = absolute
	}
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	// Append overrides last; os/exec resolves duplicate keys to their last value.
	env = append(env, "LX_PATH="+item.path, "LX_NAME="+item.name, "LX_DIR="+dir, "LX_INPUT="+input)
	for name, value := range variables {
		env = append(env, "LX_VAR_"+strings.ToUpper(hex.EncodeToString([]byte(name)))+"="+value)
	}
	return env
}
func truncatePluginValue(value string, length int) string {
	chars := []rune(value)
	if length > 0 && len(chars) > length {
		return string(chars[:length])
	}
	return value
}

func substitutePlatformCommands(commands map[string]string, variables map[string]string) map[string]string {
	result := make(map[string]string, len(commands))
	for osName, command := range commands {
		result[osName] = substitutePlugInVariables(command, variables)
	}
	return result
}
