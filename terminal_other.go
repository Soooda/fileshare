//go:build !linux && !darwin

package main

import "os"

func isTerminalFile(file *os.File) bool {
	return false
}
