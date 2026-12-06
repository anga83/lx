package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// installScriptURL serves the POSIX install script from the repository's main
// branch; tests override it with a local server.
var installScriptURL = "https://raw.githubusercontent.com/anga83/lx/main/install.sh"

// runSelfUpdate downloads the install script and executes it, so an existing
// installation is updated in place and a missing one is installed fresh. The
// script is fetched to a temporary file first so that a failed download is
// not masked by the shell exiting successfully on empty input.
func runSelfUpdate(goos string) error {
	if goos == "windows" {
		return errors.New("self-update is not supported on Windows; download a release from https://github.com/anga83/lx/releases")
	}
	fmt.Printf("Updating lx (current version %s)...\n", version)

	script, err := os.CreateTemp("", "lx-install-*.sh")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	path := script.Name()
	defer os.Remove(path)
	script.Close()

	download := exec.Command("curl", "-LsSf", installScriptURL, "-o", path)
	if output, err := download.CombinedOutput(); err != nil {
		return fmt.Errorf("download install script: %w\n%s", err, output)
	}

	run := exec.Command("sh", path)
	run.Stdin = os.Stdin
	run.Stdout = os.Stdout
	run.Stderr = os.Stderr
	if err := run.Run(); err != nil {
		return fmt.Errorf("install script failed: %w", err)
	}
	return nil
}
