//go:build darwin

package main

import "golang.org/x/sys/unix"

func hasExtendedAttributes(path string) bool {
	count, err := unix.Listxattr(path, nil)
	return err == nil && count > 0
}
