package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// obeyCodes has the console act on the codes that place and style text
// rather than print them, which the old Windows console does only when
// asked. It returns a function that puts the console back as it was.
func obeyCodes(f *os.File) (restore func()) {
	console := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(console, &mode); err != nil {
		return func() {}
	}
	if err := windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return func() {}
	}
	return func() { windows.SetConsoleMode(console, mode) }
}
