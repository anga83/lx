//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
)

// pluginShellCommandContext builds the command for a plug-in on Windows. The
// raw command line is passed via SysProcAttr so the plug-in's own quoting
// (for example around "{name}" placeholders) reaches cmd.exe unchanged; the
// default argument escaping would rewrite embedded quotes to \" and corrupt
// the command. Without a shell override the command runs through cmd /c;
// with one, the override leads the command line (for example
// "powershell -NoProfile -Command").
func pluginShellCommandContext(ctx context.Context, command, dir, shell string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmdLine := "cmd /c " + command
	if shell != "" {
		cmdLine = shell + " " + command
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdLine}
	cmd.Dir = dir
	return cmd
}
