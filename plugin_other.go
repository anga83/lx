//go:build !windows

package main

import (
	"context"
	"os/exec"
	"strings"
)

// pluginShellCommandContext builds the command for a plug-in on Unix-like
// systems. Without a shell override the command runs through sh -c; with one,
// the shell string is split on spaces and the command is passed as its single
// final argument (for example "pwsh -NoProfile -Command").
func pluginShellCommandContext(ctx context.Context, command, dir, shell string) *exec.Cmd {
	fields := []string{"sh", "-c"}
	if shell != "" {
		fields = strings.Fields(shell)
	}
	cmd := exec.CommandContext(ctx, fields[0], append(fields[1:], command)...)
	cmd.Dir = dir
	return cmd
}
