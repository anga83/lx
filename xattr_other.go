//go:build !darwin

package main

func hasExtendedAttributes(string) bool {
	return false
}
