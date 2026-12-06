package main

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// clipboardTimeout bounds external clipboard tools; xclip in particular can
// block indefinitely when no clipboard daemon is running.
const clipboardTimeout = 5 * time.Second

type clipboardResultMsg struct {
	label string
	err   error
}

// copyEntryCmd copies text to the system clipboard in the background and
// reports the outcome with a label such as "path" or "name" for the status
// line. Terminals without a clipboard tool fall back to the OSC 52 escape
// sequence, which also works in SSH sessions.
func copyEntryCmd(text, label string) tea.Cmd {
	return func() tea.Msg {
		return clipboardResultMsg{label: label, err: copyToClipboard(text)}
	}
}

func copyToClipboard(text string) error {
	if name, args, ok := clipboardCommandForOS(runtime.GOOS); ok {
		return runClipboardCommand(name, args, text, clipboardTimeout)
	}
	return writeOSC52(text)
}

// clipboardCommandForOS resolves the platform clipboard tool: pbcopy on macOS,
// wl-copy under Wayland, xclip and xsel under X11, clip on Windows.
func clipboardCommandForOS(goos string) (string, []string, bool) {
	return clipboardCommand(goos, exec.LookPath)
}

func clipboardCommand(goos string, lookPath func(string) (string, error)) (string, []string, bool) {
	candidates := []struct {
		name string
		args []string
	}{
		{"pbcopy", nil},
		{"wl-copy", nil},
		{"xclip", []string{"-selection", "clipboard"}},
		{"xsel", []string{"--clipboard", "--input"}},
	}
	if goos == "windows" {
		candidates = append(candidates, struct {
			name string
			args []string
		}{"clip", nil})
	}
	for _, candidate := range candidates {
		if path, err := lookPath(candidate.name); err == nil {
			return path, candidate.args, true
		}
	}
	return "", nil, false
}

func runClipboardCommand(name string, args []string, text string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, name, args...)
	command.Stdin = strings.NewReader(text)
	return command.Run()
}

// osc52Sequence encodes text as an OSC 52 "set clipboard" escape sequence,
// understood by modern terminal emulators including remote SSH sessions.
func osc52Sequence(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

func writeOSC52(text string) error {
	_, err := os.Stdout.WriteString(osc52Sequence(text))
	return err
}
