//go:build !windows

package main

import "os"

// obeyCodes is for the Windows console. Other terminals act on the codes
// that place and style text without being asked.
func obeyCodes(*os.File) (restore func()) { return func() {} }
