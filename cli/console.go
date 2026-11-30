package main

import (
	"fmt"
	"runtime"
	"strings"

	"labops/internal/platform"
)

// Println prints to stdout ensuring CRLF on Windows to prevent terminal staircasing.
func Println(a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprintln(a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}

// Printf formats and prints to stdout ensuring CRLF on Windows to prevent terminal staircasing.
func Printf(format string, a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprintf(format, a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}

// Print prints to stdout ensuring CRLF on Windows.
func Print(a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprint(a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}
