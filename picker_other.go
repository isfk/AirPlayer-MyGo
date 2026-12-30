//go:build !darwin

package main

// pickOpenPanel is only used on macOS; elsewhere pickFilesDialog opens the
// system picker for files or folders directly.
func pickOpenPanel() []string { return nil }
