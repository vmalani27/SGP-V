//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// GetWindowsVirtualization checks whether hardware virtualization or WSL/Docker is available on Windows.
func GetWindowsVirtualization() (bool, error) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	isProcessorFeaturePresent := kernel32.NewProc("IsProcessorFeaturePresent")
	ret, _, _ := isProcessorFeaturePresent.Call(21)
	if ret != 0 {
		return true, nil
	}

	if CheckDependency("wsl.exe") || CheckDependency("docker") {
		return true, nil
	}

	return false, nil
}

// GetWindowsRAM returns total physical system memory in gigabytes (GB) on Windows.
func GetWindowsRAM() (float64, error) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	globalMemoryStatusEx := kernel32.NewProc("GlobalMemoryStatusEx")
	var memStatus memoryStatusEx
	memStatus.Length = uint32(unsafe.Sizeof(memStatus))
	ret, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memStatus)))
	if ret == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx failed")
	}
	return float64(memStatus.TotalPhys) / (1024 * 1024 * 1024), nil
}

// GetWindowsDisk returns free disk space in gigabytes (GB) on C:\ on Windows.
func GetWindowsDisk() (float64, error) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceExW := kernel32.NewProc("GetDiskFreeSpaceExW")
	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64
	cPath, err := syscall.UTF16PtrFromString("C:\\")
	if err != nil {
		return 0, err
	}
	ret, _, _ := getDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(cPath)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalNumberOfBytes)),
		uintptr(unsafe.Pointer(&totalNumberOfFreeBytes)),
	)
	if ret == 0 {
		return 0, fmt.Errorf("GetDiskFreeSpaceExW failed")
	}
	return float64(freeBytesAvailable) / (1024 * 1024 * 1024), nil
}

// InitWindowsConsole configures the Windows stdout console mode to avoid staircasing.
func InitWindowsConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode := kernel32.NewProc("GetConsoleMode")
	setConsoleMode := kernel32.NewProc("SetConsoleMode")
	handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if err == nil && handle != syscall.InvalidHandle {
		var mode uint32
		r, _, _ := getConsoleMode.Call(uintptr(handle), uintptr(unsafe.Pointer(&mode)))
		if r != 0 {
			// Clear DISABLE_NEWLINE_AUTO_RETURN (0x0008), enable ENABLE_PROCESSED_OUTPUT (0x0001) and ENABLE_WRAP_AT_EOL_OUTPUT (0x0002)
			mode &^= 0x0008
			mode |= 0x0001 | 0x0002
			setConsoleMode.Call(uintptr(handle), uintptr(mode))
		}
	}
}
