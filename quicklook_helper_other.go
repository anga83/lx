//go:build !darwin

package main

func maybeRunQuickLookHelper([]string) (bool, error) {
	return false, nil
}
