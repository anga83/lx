//go:build darwin && !cgo

package main

import "errors"

func lockQuickLookThread() {}

func quickLookPreview(string) error {
	return errors.New("native Quick Look requires cgo")
}
