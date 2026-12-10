//go:build !windows

package main

import "os/exec"

// pluginShellCommand builds the command for a plug-in hotkey on Unix-like
// systems: the command runs through the user's shell.
func pluginShellCommand(command, dir string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = dir
	return cmd
}
