//go:build darwin

package main

import "testing"

func TestQuickLookHelperModeRequiresOnePath(t *testing.T) {
	handled, err := maybeRunQuickLookHelper([]string{quickLookHelperFlag})
	if !handled || err == nil {
		t.Fatal("Quick Look helper mode without a path should return a usage error")
	}
}

func TestQuickLookHelperRejectsEmptyPathBeforeStartingAppKit(t *testing.T) {
	handled, err := maybeRunQuickLookHelper([]string{quickLookHelperFlag, ""})
	if !handled || err == nil {
		t.Fatal("Quick Look helper mode with an empty path should return an error")
	}
}

func TestQuickLookHelperDoesNotInterceptNormalArguments(t *testing.T) {
	handled, err := maybeRunQuickLookHelper([]string{"--version"})
	if handled || err != nil {
		t.Fatal("normal CLI arguments should not be handled by the Quick Look helper")
	}
}
