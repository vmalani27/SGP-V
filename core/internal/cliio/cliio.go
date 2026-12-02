package cliio

import (
	"fmt"
	"runtime"
	"strings"

	"labops/internal/platform"
)

func Println(a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprintln(a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}

func Printf(format string, a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprintf(format, a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}

func Print(a ...any) {
	platform.InitWindowsConsole()
	msg := fmt.Sprint(a...)
	if runtime.GOOS == "windows" {
		msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r\n", "\n"), "\n", "\r\n")
	}
	fmt.Print(msg)
}
