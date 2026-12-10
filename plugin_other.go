//go:build !windows

package main

import (
	"context"
	"os/exec"
)

// pluginShellCommand builds the command for a plug-in hotkey on Unix-like
// systems: the command runs through the user's shell.
func pluginShellCommand(command, dir string) *exec.Cmd {
	return pluginShellCommandContext(context.Background(), command, dir)
}

// pluginShellCommandContext is pluginShellCommand with a context, so
// command-based column values can enforce their per-entry timeout.
func pluginShellCommandContext(ctx context.Context, command, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	return cmd
}
