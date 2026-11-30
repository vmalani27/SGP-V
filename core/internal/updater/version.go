package updater

import (
	"os"
	"sort"

	"labops/internal/cliio"
	"labops/internal/config"
	"labops/internal/content"
)

func Version(cfg config.Config) bool {
	state, err := config.ReadInstallState()
	if err != nil {
		if os.IsNotExist(err) {
			cliio.Println("LabOps is not installed. Run 'labops update' first.")
			return true
		}
		cliio.Printf("Unable to read LabOps state: %v\n", err)
		return false
	}

	contentDir := config.ContentDir()

	if state.ReleaseVersion != "" {
		cliio.Printf("LabOps release:  %s\n", state.ReleaseVersion)
	} else {
		cliio.Println("LabOps release:  (custom / dev build)")
	}
	cliio.Printf("LabOps channel:  %s\n", state.Channel)
	cliio.Printf("Content CDN:     %s\n", cfg.CDNURL)
	cliio.Printf("Content version: %s\n", content.ReadLocalVersionFrom(contentDir))
	cliio.Printf("Content cache:   %s\n", contentDir)
	cliio.Printf("Last update:     %s\n", state.UpdatedAt)
	cliio.Printf("Managed images:  %d\n", len(state.Images))
	if len(state.ImageDigests) > 0 {
		cliio.Println("\nInstalled Images & Digests:")
		keys := make([]string, 0, len(state.ImageDigests))
		for k := range state.ImageDigests {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, img := range keys {
			digest := state.ImageDigests[img]
			if digest != "" {
				cliio.Printf("  - %-28s %s\n", img, digest)
			} else {
				cliio.Printf("  - %-28s %s\n", img, state.Images[img])
			}
		}
	}
	return true
}
