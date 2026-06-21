//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// enableVirtualTerminal turns on ENABLE_VIRTUAL_TERMINAL_PROCESSING for the
// standard output/error handles so that ANSI escape sequences (e.g. the
// cursor-up code used to redraw the progress in place) are interpreted by the
// Windows console host. Without this, conhost - which backs Git Bash running
// inside Windows Terminal - prints the escapes as no-ops and the progress
// spills onto new lines. ConEmu/Cmder works without it because it parses ANSI
// itself.
func enableVirtualTerminal() {
	const enableVirtualTerminalProcessing = 0x0004

	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode := kernel32.NewProc("GetConsoleMode")
	setConsoleMode := kernel32.NewProc("SetConsoleMode")

	for _, handle := range []syscall.Handle{syscall.Stdout, syscall.Stderr} {
		var mode uint32
		if ret, _, _ := getConsoleMode.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&mode)),
		); ret == 0 {
			continue // not a console (e.g. redirected to a file/pipe)
		}
		setConsoleMode.Call(uintptr(handle), uintptr(mode|enableVirtualTerminalProcessing))
	}
}
