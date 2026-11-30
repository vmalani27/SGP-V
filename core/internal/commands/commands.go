package commands

import (
	"labops/internal/cliio"
	"labops/internal/config"
	"labops/internal/daemon"
	"labops/internal/diagnostics"
	"labops/internal/lifecycle"
	"labops/internal/setup"
	"labops/internal/updater"
)

type Defaults struct {
	Channel  string
	CDNURL   string
	Registry string
}

type Runner struct {
	defaults Defaults
}

func New(defaultChannel, defaultCDNURL, defaultRegistry string) Runner {
	return Runner{defaults: Defaults{
		Channel:  defaultChannel,
		CDNURL:   defaultCDNURL,
		Registry: defaultRegistry,
	}}
}

func (r Runner) config(args []string) config.Config {
	return config.Resolve(r.defaults.Channel, r.defaults.CDNURL, r.defaults.Registry, args)
}

func (r Runner) Doctor() bool {
	return diagnostics.Run()
}

func (r Runner) Setup(args []string) bool {
	return setup.Run(r.config(args))
}

func (r Runner) Update(args []string) bool {
	return updater.Run(r.config(args))
}

func (r Runner) Version(args []string) bool {
	return updater.Version(r.config(args))
}

func (r Runner) Start(args []string) bool {
	return lifecycle.Start(r.config(args), args)
}

func (r Runner) Restart(args []string) bool {
	return lifecycle.Restart(r.config(args), args)
}

func (r Runner) Stop() bool {
	return lifecycle.Stop()
}

func (r Runner) Logs() bool {
	return lifecycle.Logs()
}

func (r Runner) Status() bool {
	return lifecycle.Status()
}

func (r Runner) Daemon(args []string) bool {
	return daemon.Run(r.config(args))
}

func (r Runner) Help() {
	cliio.Println("LabOps — Interactive DevOps Learning Environment")
	cliio.Println("Usage: labops <command>")
	cliio.Println("\nCommands:")
	cliio.Println("  start     Start your learning workspace (opens in browser)")
	cliio.Println("  stop      Stop your learning workspace")
	cliio.Println("  restart   Restart your learning workspace")
	cliio.Println("  status    Check if your workspace is running")
	cliio.Println("  update    Download latest courses and lab materials")
	cliio.Println("  doctor    Check if your computer is ready to run LabOps")
	cliio.Println("  logs      Show troubleshooting logs")
	cliio.Println("  version   Show installed version of LabOps")
	cliio.Println("  help      Show this help menu")
	cliio.Println("\nQuick Start:")
	cliio.Println("  1. Check system:   labops doctor")
	cliio.Println("  2. Start learning: labops start")
	cliio.Println("  3. Stop when done: labops stop")
	cliio.Println("==================================================")
}
