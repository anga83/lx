package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type columnID string

type quickLookMode string

const (
	columnName     columnID = "name"
	columnSize     columnID = "size"
	columnModified columnID = "modified"
	columnCreation columnID = "creation"
	columnType     columnID = "type"
	columnRights   columnID = "rights"
	columnOwner    columnID = "owner"
)

const (
	quickLookQLManage quickLookMode = "qlmanage"
	quickLookNative   quickLookMode = "native"
	quickLookNone     quickLookMode = "none"
)

var availableColumns = []columnID{
	columnName, columnSize, columnModified, columnCreation, columnType, columnRights, columnOwner,
}

type appConfig struct {
	mode                  sortMode
	useCreationTime       bool
	reverse               bool
	columns               []columnID
	status                []string
	showSummary           bool
	disableDirectorySizes bool
	searchCurrentDirOnly  bool
	quickLook             quickLookMode
	ignoredEntries        []string
	dateFormat            string
	relativeFormat        bool
	plugins               []plugin
	pluginWarnings        []string
}

type configFile struct {
	QuickLook     *string `yaml:"quicklook"`
	DirectorySize *bool   `yaml:"directory-size"`
	Sort          struct {
		By      *string `yaml:"by"`
		Date    *string `yaml:"date"`
		Reverse *bool   `yaml:"reverse"`
	} `yaml:"sort"`
	Columns []string `yaml:"columns"`
	Status  []string `yaml:"status"`
	Summary struct {
		Enabled *bool `yaml:"enabled"`
	} `yaml:"summary"`
	Search struct {
		Recursive *bool `yaml:"recursive"`
	} `yaml:"search"`
	IgnoredEntries []string `yaml:"ignored_entries"`
	DateFormat     *string  `yaml:"date-format"`
	RelativeFormat *bool    `yaml:"relative-format"`
	PlugIns        map[string]struct {
		Variables map[string]any `yaml:"variables"`
	} `yaml:"plugins"`
}

func defaultConfig() appConfig {
	return appConfig{
		mode:      sortByName,
		columns:   []columnID{columnName, columnSize, columnModified},
		quickLook: quickLookQLManage,
		status: []string{
			"search", " · ", "sort", " · ", "date", " · ", "reverse", " | ",
			"open", " · ", "parent", " · ", "help", " · ", "quit",
		},
	}
}

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".config", "lx", "config.yml"), nil
}

func loadConfig() (appConfig, []string, error) {
	plugins, warnings, err := loadPlugins()
	if err != nil {
		return appConfig{}, nil, err
	}
	path, err := configPath()
	if err != nil {
		return appConfig{}, nil, err
	}
	config, err := loadConfigFile(path, plugins...)
	if err != nil {
		return appConfig{}, nil, err
	}
	// loadConfigFile reports plug-in variable override warnings on the config;
	// they join the warnings from loading the plug-in files themselves.
	config.pluginWarnings = append(warnings, config.pluginWarnings...)
	return config, config.pluginWarnings, nil
}

// loadConfigFile parses the configuration file. Plug-in columns passed as
// extra arguments are accepted wherever a column list is validated.
func loadConfigFile(path string, plugins ...plugin) (appConfig, error) {
	config := defaultConfig()
	// Attach the plug-ins up front: the early returns below (missing or empty
	// config file) must not discard them. The slice is cloned so the variable
	// substitution below cannot rewrite the caller's plug-in templates.
	config.plugins = append([]plugin(nil), plugins...)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		applyPluginVariables(config.plugins, nil, path)
		return config, nil
	}
	if err != nil {
		return appConfig{}, fmt.Errorf("read config %s: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		applyPluginVariables(config.plugins, nil, path)
		return config, nil
	}
	var raw configFile
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil {
		return appConfig{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	// Resolve the plug-in variables (defaults from the plug-in YAML,
	// overridden per plug-in by the plugins: key) before anything else uses
	// the plug-ins. Unknown overrides come back as warnings, not errors.
	config.pluginWarnings = applyPluginVariables(config.plugins, plugInOverrides(raw.PlugIns), path)

	if raw.QuickLook != nil {
		switch quickLookMode(*raw.QuickLook) {
		case quickLookQLManage, quickLookNative, quickLookNone:
			config.quickLook = quickLookMode(*raw.QuickLook)
		default:
			return appConfig{}, fmt.Errorf("config %s: quicklook must be qlmanage, native, or none", path)
		}
	}
	if raw.Sort.By != nil {
		mode, ok := parseSortMode(*raw.Sort.By)
		if !ok {
			return appConfig{}, fmt.Errorf("config %s: sort.by must be name, modified, type, or size", path)
		}
		config.mode = mode
	}
	if raw.Sort.Date != nil {
		switch strings.ToLower(*raw.Sort.Date) {
		case "modified":
			config.useCreationTime = false
		case "creation":
			config.useCreationTime = true
		default:
			return appConfig{}, fmt.Errorf("config %s: sort.date must be modified or creation", path)
		}
	}
	if raw.Sort.Reverse != nil {
		config.reverse = *raw.Sort.Reverse
	}
	if raw.Columns != nil {
		if len(raw.Columns) == 0 {
			return appConfig{}, fmt.Errorf("config %s: columns must include name", path)
		}
		config.columns = make([]columnID, 0, len(raw.Columns))
		seen := make(map[columnID]bool, len(raw.Columns))
		for _, value := range raw.Columns {
			id := columnID(strings.ToLower(value))
			if !isColumn(id) && pluginColumnByID(plugins, id) == nil {
				return appConfig{}, fmt.Errorf("config %s: unknown column %q", path, value)
			}
			if seen[id] {
				return appConfig{}, fmt.Errorf("config %s: duplicate column %q", path, value)
			}
			seen[id] = true
			config.columns = append(config.columns, id)
		}
		if !seen[columnName] {
			return appConfig{}, fmt.Errorf("config %s: columns must include name", path)
		}
	}
	if raw.Status != nil {
		config.status = make([]string, len(raw.Status))
		copy(config.status, raw.Status)
	}
	if raw.Summary.Enabled != nil {
		config.showSummary = *raw.Summary.Enabled
	}
	if raw.DirectorySize != nil {
		config.disableDirectorySizes = !*raw.DirectorySize
	}
	if raw.Search.Recursive != nil {
		config.searchCurrentDirOnly = !*raw.Search.Recursive
	}
	// An empty ignored_entries list is ignored, so only non-empty lists are stored.
	for _, value := range raw.IgnoredEntries {
		name := strings.TrimSpace(value)
		if name == "" {
			return appConfig{}, fmt.Errorf("config %s: ignored_entries must not contain empty names", path)
		}
		if strings.ContainsAny(name, `*?[]/\`) {
			return appConfig{}, fmt.Errorf("config %s: ignored_entries only supports plain file or directory names, without wildcards or paths: %q", path, value)
		}
		config.ignoredEntries = append(config.ignoredEntries, name)
	}
	if raw.DateFormat != nil {
		config.dateFormat = strings.TrimSpace(*raw.DateFormat)
	}
	if raw.RelativeFormat != nil {
		config.relativeFormat = *raw.RelativeFormat
	}
	return config, nil
}

// plugInOverrides flattens the config's plugins: key into per-plug-in
// variable overrides. Values may be quoted strings or plain YAML scalars;
// numbers and booleans are rendered with their literal text so both
// `threshold: 20` and `threshold: "20"` work.
func plugInOverrides(raw map[string]struct {
	Variables map[string]any `yaml:"variables"`
}) map[string]map[string]string {
	if len(raw) == 0 {
		return nil
	}
	overrides := make(map[string]map[string]string, len(raw))
	for name, settings := range raw {
		if len(settings.Variables) == 0 {
			continue
		}
		variables := make(map[string]string, len(settings.Variables))
		for key, value := range settings.Variables {
			if text, ok := value.(string); ok {
				variables[key] = text
				continue
			}
			if value == nil {
				variables[key] = ""
				continue
			}
			variables[key] = fmt.Sprintf("%v", value)
		}
		overrides[name] = variables
	}
	return overrides
}

func isColumn(id columnID) bool {
	for _, available := range availableColumns {
		if id == available {
			return true
		}
	}
	return false
}

func ignoredEntrySet(names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}
