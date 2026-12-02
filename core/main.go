package main

import (
	"os"
	"strings"
)

var (
	defaultChannel  = "dev"
	defaultCDNURL   = ""
	defaultRegistry = ""
)

func main() {
	if len(os.Args) < 2 {
		PrintHelp()
		os.Exit(1)
	}

	command := strings.ToLower(os.Args[1])
	var success bool

	switch command {
	case "doctor":
		success = RunDoctor()
	case "setup":
		success = RunSetup()
	case "update":
		success = RunUpdate()
	case "version":
		success = RunVersion()
	case "start":
		success = RunStart()
	case "restart":
		success = RunRestart()
	case "stop":
		success = RunStop()
	case "logs":
		success = RunLogs()
	case "status":
		success = RunStatus()
	case "_daemon":
		success = RunDaemon()
	case "help", "-h", "--help":
		PrintHelp()
		os.Exit(0)
	default:
		Printf("Error: Unknown command: '%s'\n", command)
		PrintHelp()
		os.Exit(1)
	}

	if !success {
		os.Exit(1)
	}
	os.Exit(0)
}
