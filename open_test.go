package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOpenFileExecPreservesPathsForPlatformLauncher(t *testing.T) {
	tests := []struct {
		name string
		goos string
		path string
		want []string
	}{
		{
			name: "windows path with spaces",
			goos: "windows",
			path: `C:\Users\A Person\Documents\my file.txt`,
			want: []string{"cmd", "/c", "start", "", `C:\Users\A Person\Documents\my file.txt`},
		},
		{
			name: "macOS path with spaces",
			goos: "darwin",
			path: "/Users/a person/my file.txt",
			want: []string{"open", "/Users/a person/my file.txt"},
		},
		{
			name: "Linux path with spaces",
			goos: "linux",
			path: "/home/a person/my file.txt",
			want: []string{"xdg-open", "/home/a person/my file.txt"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := openFileExec(test.path, test.goos)
			if !reflect.DeepEqual(command.Args, test.want) {
				t.Fatalf("command args = %q, want %q", command.Args, test.want)
			}
		})
	}
}

func TestOpenFileExecStartsExecutableFiles(t *testing.T) {
	t.Run("Windows exe extension", func(t *testing.T) {
		path := `C:\Program Files\Example\APP.EXE`
		command := openFileExec(path, "windows")
		if want := []string{path}; !reflect.DeepEqual(command.Args, want) {
			t.Fatalf("command args = %q, want %q", command.Args, want)
		}
	})

	t.Run("Linux executable permissions", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tool")
		if err := os.WriteFile(path, []byte("binary"), 0755); err != nil {
			t.Fatal(err)
		}
		command := openFileExec(path, "linux")
		if want := []string{path}; !reflect.DeepEqual(command.Args, want) {
			t.Fatalf("command args = %q, want %q", command.Args, want)
		}
	})

	t.Run("Linux without executable permissions", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "document")
		if err := os.WriteFile(path, []byte("text"), 0644); err != nil {
			t.Fatal(err)
		}
		command := openFileExec(path, "linux")
		if want := []string{"xdg-open", path}; !reflect.DeepEqual(command.Args, want) {
			t.Fatalf("command args = %q, want %q", command.Args, want)
		}
	})
}
