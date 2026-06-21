//go:build !windows

package main

// enableVirtualTerminal is a no-op on non-Windows platforms, where ANSI escape
// sequences are interpreted by the terminal directly.
func enableVirtualTerminal() {}
