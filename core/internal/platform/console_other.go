//go:build !windows

package platform

import "fmt"

// GetWindowsVirtualization returns an error on non-Windows platforms.
func GetWindowsVirtualization() (bool, error) {
	return false, fmt.Errorf("windows only")
}

// GetWindowsRAM returns an error on non-Windows platforms.
func GetWindowsRAM() (float64, error) {
	return 0, fmt.Errorf("windows only")
}

// GetWindowsDisk returns an error on non-Windows platforms.
func GetWindowsDisk() (float64, error) {
	return 0, fmt.Errorf("windows only")
}

// InitWindowsConsole is a no-op on non-Windows platforms.
func InitWindowsConsole() {}
