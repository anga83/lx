package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func withInstallScriptServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	old := installScriptURL
	installScriptURL = server.URL
	t.Cleanup(func() { installScriptURL = old })
}

func TestRunSelfUpdateExecutesScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	marker := filepath.Join(t.TempDir(), "updated")
	withInstallScriptServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "#!/bin/sh\ntouch %s\n", marker)
	})

	if err := runSelfUpdate("darwin"); err != nil {
		t.Fatalf("runSelfUpdate: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("install script did not run: %v", err)
	}
}

func TestRunSelfUpdateDownloadFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	withInstallScriptServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})

	err := runSelfUpdate("darwin")
	if err == nil {
		t.Fatal("runSelfUpdate should fail when the script cannot be downloaded")
	}
	if !strings.Contains(err.Error(), "download install script") {
		t.Errorf("error = %v, want download failure", err)
	}
}

func TestRunSelfUpdateScriptFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	withInstallScriptServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#!/bin/sh\nexit 3\n")
	})

	err := runSelfUpdate("linux")
	if err == nil {
		t.Fatal("runSelfUpdate should propagate the script's exit code as an error")
	}
	if !strings.Contains(err.Error(), "install script failed") {
		t.Errorf("error = %v, want install script failure", err)
	}
}

func TestSelfUpdateUnsupportedOnWindows(t *testing.T) {
	err := runSelfUpdate("windows")
	if err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Errorf("runSelfUpdate on windows = %v, want a Windows hint", err)
	}
}
