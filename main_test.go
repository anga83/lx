package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseColumnList(t *testing.T) {
	tests := []struct {
		value   string
		want    []columnID
		wantErr string
	}{
		{value: "name,size", want: []columnID{columnName, columnSize}},
		{value: " name , Modified ", want: []columnID{columnName, columnModified}},
		{value: "NAME,TYPE,RIGHTS,OWNER", want: []columnID{columnName, columnType, columnRights, columnOwner}},
		{value: "name", want: []columnID{columnName}},
		{value: "size,type", wantErr: "name column is required"},
		{value: "", wantErr: "empty column name"},
		{value: "name,,size", wantErr: "empty column name"},
		{value: "name,color", wantErr: "unknown column"},
		{value: "name,name", wantErr: "duplicate column"},
	}
	for _, test := range tests {
		got, err := parseColumnList(test.value, nil)
		if test.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("parseColumnList(%q) error = %v, want %q", test.value, err, test.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseColumnList(%q): %v", test.value, err)
			continue
		}
		if len(got) != len(test.want) {
			t.Errorf("parseColumnList(%q) = %v, want %v", test.value, got, test.want)
			continue
		}
		for i, id := range test.want {
			if got[i] != id {
				t.Errorf("parseColumnList(%q) = %v, want %v", test.value, got, test.want)
				break
			}
		}
	}
}

func TestApplyCLIOverridesColumns(t *testing.T) {
	config, err := applyCLIOverrides(defaultConfig(), "", false, false, false, "size,name", true)
	if err != nil {
		t.Fatalf("applyCLIOverrides: %v", err)
	}
	if len(config.columns) != 2 || config.columns[0] != columnSize || config.columns[1] != columnName {
		t.Errorf("columns = %v, want [size name]", config.columns)
	}

	if _, err := applyCLIOverrides(defaultConfig(), "", false, false, false, "nope", true); err == nil {
		t.Error("applyCLIOverrides should reject an unknown column")
	}

	// Without the flag the config columns remain untouched.
	config, err = applyCLIOverrides(defaultConfig(), "", false, false, false, "size,name", false)
	if err != nil {
		t.Fatalf("applyCLIOverrides: %v", err)
	}
	if len(config.columns) != len(defaultConfig().columns) {
		t.Errorf("columns = %v, want the default columns", config.columns)
	}
}

func TestRunPrintModeWithColumnOverride(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("1234"), 0o600); err != nil {
		t.Fatal(err)
	}

	config, err := applyCLIOverrides(defaultConfig(), "name", false, false, false, "name,type", true)
	if err != nil {
		t.Fatalf("applyCLIOverrides: %v", err)
	}
	var out bytes.Buffer
	if err := runPrintMode(root, config, &out); err != nil {
		t.Fatal(err)
	}
	printed := out.String()
	if !strings.Contains(printed, "NAME") || !strings.Contains(printed, "TYPE") {
		t.Errorf("print output should show the overridden columns:\\n%s", printed)
	}
	if strings.Contains(printed, "SIZE") || strings.Contains(printed, "MODIFIED") {
		t.Errorf("print output should not show default columns:\\n%s", printed)
	}
}
