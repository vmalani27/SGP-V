//go:build linux

package orchestrator

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	ioctlTIOCSCTTY  = 0x540e
	ioctlTIOCSWINSZ = 0x5414
	ioctlTIOCGPTN   = 0x80045430
	ioctlTIOCSPTLCK = 0x40045431
)

type winsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

func openPTY() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}

	var unlock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), ioctlTIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		_ = master.Close()
		return nil, nil, errno
	}

	var ptyNum uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), ioctlTIOCGPTN, uintptr(unsafe.Pointer(&ptyNum))); errno != 0 {
		_ = master.Close()
		return nil, nil, errno
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", ptyNum), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func setPTYSize(master *os.File, cols, rows int) {
	if master == nil || cols < 1 || rows < 1 {
		return
	}
	ws := winsize{Row: uint16(rows), Col: uint16(cols)}
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), ioctlTIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

func (s *Service) startAttach(container, script string) (*exec.Cmd, io.WriteCloser, io.ReadCloser, func(int, int), func(), error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	setPTYSize(master, 80, 24)

	args := []string{"exec", "-it", "-e", "TERM=xterm-256color", container, "bash", "-c", script}
	var cmd *exec.Cmd
	if s.cfg.WSLDistro != "" && s.cfg.WSLDistro != "native" {
		fullArgs := append([]string{"-d", s.cfg.WSLDistro, "docker"}, args...)
		cmd = exec.Command("wsl.exe", fullArgs...)
	} else {
		cmd = exec.Command("docker", args...)
	}

	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, nil, nil, nil, nil, err
	}
	_ = slave.Close()

	resize := func(cols, rows int) {
		setPTYSize(master, cols, rows)
	}
	cleanup := func() {
		_ = master.Close()
	}
	return cmd, master, master, resize, cleanup, nil
}
