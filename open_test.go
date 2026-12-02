package main

import (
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
