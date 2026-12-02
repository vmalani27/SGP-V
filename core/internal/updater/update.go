package updater

import (
	"os"
	"time"

	"labops/internal/cliio"
	"labops/internal/config"
	"labops/internal/content"
	"labops/internal/dockerx"
	"labops/internal/manifest"
)

func Run(cfg config.Config) bool {
	wslReady, wslDistro := dockerx.CheckWSLDockerReady()
	useWSL := false

	if !dockerx.IsDaemonRunning() {
		if wslReady {
			useWSL = true
		} else {
			cliio.Println("LabOps cannot update because the Docker daemon is not running on host or inside WSL2.")
			return false
		}
	}

	targetDistro := ""
	if useWSL {
		targetDistro = wslDistro
	}
	if !dockerx.EnsureReady(targetDistro, os.Stdout, os.Stderr, cliio.Printf) {
		cliio.Println("LabOps cannot update because the Docker daemon did not respond in time.")
		return false
	}

	relManifest, _ := manifest.FetchReleaseManifest(cfg.CDNURL, cfg.Channel)

	state := config.InstallState{
		Channel:      cfg.Channel,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		Images:       make(map[string]string),
		ImageDigests: make(map[string]string),
	}

	if useWSL {
		cliio.Printf("Updating LabOps (%s channel) via WSL2 (%s)\n", cfg.Channel, wslDistro)
	} else {
		cliio.Printf("Updating LabOps (%s channel)\n", cfg.Channel)
	}
	if relManifest != nil {
		cliio.Printf("Release version: %s\n", relManifest.Version)
		state.ReleaseVersion = relManifest.Version
		state.ContentVersion = relManifest.Content.Version
	} else {
		cliio.Printf("Notice: No release manifest for channel '%s' (falling back to direct channel tags)\n", cfg.Channel)
	}

	cliio.Println("==================================================")
	cliio.Println("[1/2] Updating course curriculum content...")
	if err := content.Sync(cfg.CDNURL, cfg.Channel, config.ContentDir(), true); err != nil {
		cliio.Printf("Warning: Could not sync latest content from %s: %v\n", cfg.CDNURL, err)
		cliio.Println("Continuing with cached course content...")
	}

	cliio.Println("\n[2/2] Updating managed container images...")

	if relManifest != nil && len(relManifest.Images) > 0 {
		images := manifest.ManagedImagesFromManifest(relManifest)
		for index, img := range images {
			exists, drifted := dockerx.HasImageDrift(targetDistro, img.Remote, img.Digest)
			if exists && !drifted && img.Digest != "" {
				cliio.Printf("  - [%d/%d] %s is already up to date (%s).\n", index+1, len(images), img.Name, dockerx.ShortDigest(img.Digest))
			} else {
				cliio.Printf("  - [%d/%d] Updating %s (%s)...\n", index+1, len(images), img.Name, img.Remote)
				if !dockerx.PullImageWithDigest(targetDistro, img.Remote, img.Digest, false, cliio.Printf, os.Stdout, os.Stderr) {
					cliio.Printf("Update failed for %s\n", img.Name)
					return false
				}
			}

			if _, tagErr := dockerx.SyncImageTags(targetDistro, img.Remote, img.Tags, false, cliio.Printf); tagErr != nil {
				cliio.Printf("Update failed while tagging %s: %v\n", img.Name, tagErr)
				return false
			}

			state.Images[img.Key] = img.Remote
			digest := img.Digest
			if digest == "" {
				digest = dockerx.ImageDigest(targetDistro, img.Remote)
			}
			state.ImageDigests[img.Key] = digest
		}
	} else {
		images := manifest.DefaultImages(cfg.Registry, cfg.Channel)
		for index, image := range images {
			cliio.Printf("  - [%d/%d] Updating %s...\n", index+1, len(images), image.Name)
			if !dockerx.PullImageWithDigest(targetDistro, image.Remote, "", false, cliio.Printf, os.Stdout, os.Stderr) {
				cliio.Printf("Update failed for %s\n", image.Name)
				return false
			}
			if _, tagErr := dockerx.SyncImageTags(targetDistro, image.Remote, image.Tags, false, cliio.Printf); tagErr != nil {
				cliio.Printf("Update failed while preparing %s: %v\n", image.Name, tagErr)
				return false
			}
			key := image.Key
			if key == "" {
				key = image.Name
			}
			state.Images[key] = image.Remote
			state.ImageDigests[key] = dockerx.ImageDigest(targetDistro, image.Remote)
		}
	}

	if state.ContentVersion == "" {
		state.ContentVersion = content.ReadLocalVersionFrom(config.ContentDir())
	}

	if err := config.SaveInstallState(state); err != nil {
		cliio.Printf("Images updated, but LabOps state could not be saved: %v\n", err)
		return false
	}

	cliio.Println("\nCleaning up unused dangling image layers...")
	dockerx.PruneDanglingImages(targetDistro)

	cliio.Println("==================================================")
	cliio.Println("LabOps is up to date. Run 'labops start' to launch it.")
	return true
}
