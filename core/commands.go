package main

import (
	"os"

	"labops/internal/cliio"
	"labops/internal/commands"
)

func Printf(format string, a ...any) {
	cliio.Printf(format, a...)
}

func runner() commands.Runner {
	return commands.New(defaultChannel, defaultCDNURL, defaultRegistry)
}

func commandArgs() []string {
	if len(os.Args) > 2 {
		return os.Args[2:]
	}
	return nil
}

func PrintHelp() {
	runner().Help()
}

func RunDoctor() bool {
	return runner().Doctor()
}

func RunSetup() bool {
	return runner().Setup(commandArgs())
}

func RunUpdate() bool {
	return runner().Update(commandArgs())
}

func RunVersion() bool {
	return runner().Version(commandArgs())
}

func RunStart() bool {
	return runner().Start(commandArgs())
}

func RunRestart() bool {
	return runner().Restart(commandArgs())
}

func RunStop() bool {
	return runner().Stop()
}

func RunLogs() bool {
	return runner().Logs()
}

func RunStatus() bool {
	return runner().Status()
}

func RunDaemon() bool {
	return runner().Daemon(commandArgs())
}
