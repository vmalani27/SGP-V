//go:build !linux

package orchestrator

import (
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func (s *Service) startAttach(container, script string) (*exec.Cmd, io.WriteCloser, io.ReadCloser, func(int, int), func(), error) {
	dockerCmd := fmt.Sprintf(
		"TERM=xterm-256color docker exec -it -e TERM=xterm-256color %s bash -c %s",
		shellQuote(container),
		shellQuote(script),
	)

	var cmd *exec.Cmd
	if s.cfg.WSLDistro != "" && s.cfg.WSLDistro != "native" {
		cmd = exec.Command("wsl.exe", "-d", s.cfg.WSLDistro, "--", "script", "-qec", dockerCmd, "/dev/null")
	} else if runtime.GOOS == "darwin" {
		cmd = exec.Command("script", "-q", "/dev/null", "docker", "exec", "-it", "-e", "TERM=xterm-256color", container, "bash", "-c", script)
	} else {
		cmd = exec.Command("docker", "exec", "-it", "-e", "TERM=xterm-256color", container, "bash", "-c", script)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, nil, nil, nil, nil, err
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, nil, nil, nil, nil, err
	}

	cleanup := func() {
		_ = stdin.Close()
		_ = stdout.Close()
	}
	return cmd, stdin, stdout, nil, cleanup, nil
}
