//go:build darwin

package main

import (
	"fmt"
	"os/exec"
)

func quickLookPreview(path string) error {
	if err := exec.Command("qlmanage", "-p", path).Run(); err != nil {
		return fmt.Errorf("could not run qlmanage -p: %w", err)
	}
	return nil
}
