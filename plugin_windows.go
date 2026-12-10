//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
)

// pluginShellCommand builds the command for a plug-in hotkey on Windows. The
// raw command line is passed via SysProcAttr so the plug-in's own quoting
// (for example around "{name}" placeholders) reaches cmd.exe unchanged; the
// default argument escaping would rewrite embedded quotes to \" and corrupt
// the command.
func pluginShellCommand(command, dir string) *exec.Cmd {
	return pluginShellCommandContext(context.Background(), command, dir)
}

// pluginShellCommandContext is pluginShellCommand with a context, so
// command-based column values can enforce their per-entry timeout.
func pluginShellCommandContext(ctx context.Context, command, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd /c " + command}
	cmd.Dir = dir
	return cmd
}
