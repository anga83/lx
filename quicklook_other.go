//go:build !darwin

package main

import "errors"

func quickLookPreview(string) error {
	return errors.New("Quick Look is only supported on macOS")
}
