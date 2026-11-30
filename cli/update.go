package main

import (
	"os"
	"sort"
	"time"

	"labops/internal/config"
	"labops/internal/content"
	"labops/internal/dockerx"
	"labops/internal/manifest"
)

// RunUpdate installs or updates the student-facing application and lab images.
func RunUpdate() bool {
	wslReady, wslDistro := dockerx.CheckWSLDockerReady()
	useWSL := false

	if !dockerx.IsDaemonRunning() {
		if wslReady {
			useWSL = true
		} else {
			Println("LabOps cannot update because the Docker daemon is not running on host or inside WSL2.")
			return false
		}
	}

	targetDistro := ""
	if useWSL {
		targetDistro = wslDistro
	}
	if !dockerx.EnsureReady(targetDistro, os.Stdout, os.Stderr, Printf) {
		Println("LabOps cannot update because the Docker daemon did not respond in time.")
		return false
	}

	cfg := runtimeConfig()
	relManifest, _ := manifest.FetchReleaseManifest(cfg.CDNURL, cfg.Channel)

	state := config.InstallState{
		Channel:      cfg.Channel,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		Images:       make(map[string]string),
		ImageDigests: make(map[string]string),
	}

	if useWSL {
		Printf("Updating LabOps (%s channel) via WSL2 (%s)\n", cfg.Channel, wslDistro)
	} else {
		Printf("Updating LabOps (%s channel)\n", cfg.Channel)
	}
	if relManifest != nil {
		Printf("Release version: %s\n", relManifest.Version)
		state.ReleaseVersion = relManifest.Version
		state.ContentVersion = relManifest.Content.Version
	} else {
		Printf("Notice: No release manifest for channel '%s' (falling back to direct channel tags)\n", cfg.Channel)
	}

	Println("==================================================")
	Println("[1/2] Updating course curriculum content...")
	if err := content.Sync(cfg.CDNURL, cfg.Channel, config.ContentDir(), true); err != nil {
		Printf("Warning: Could not sync latest content from %s: %v\n", cfg.CDNURL, err)
		Println("Continuing with cached course content...")
	}

	Println("\n[2/2] Updating managed container images...")

	if relManifest != nil && len(relManifest.Images) > 0 {
		images := manifest.ManagedImagesFromManifest(relManifest)
		for index, img := range images {
			exists, drifted := dockerx.HasImageDrift(targetDistro, img.Remote, img.Digest)
			if exists && !drifted && img.Digest != "" {
				Printf("  - [%d/%d] %s is already up to date (%s).\n", index+1, len(images), img.Name, dockerx.ShortDigest(img.Digest))
			} else {
				Printf("  - [%d/%d] Updating %s (%s)...\n", index+1, len(images), img.Name, img.Remote)
				if !dockerx.PullImageWithDigest(targetDistro, img.Remote, img.Digest, false, Printf, os.Stdout, os.Stderr) {
					Printf("Update failed for %s\n", img.Name)
					return false
				}
			}

			if _, tagErr := dockerx.SyncImageTags(targetDistro, img.Remote, img.Tags, false, Printf); tagErr != nil {
				Printf("Update failed while tagging %s: %v\n", img.Name, tagErr)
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
			Printf("  - [%d/%d] Updating %s...\n", index+1, len(images), image.Name)
			if !dockerx.PullImageWithDigest(targetDistro, image.Remote, "", false, Printf, os.Stdout, os.Stderr) {
				Printf("Update failed for %s\n", image.Name)
				return false
			}
			if _, tagErr := dockerx.SyncImageTags(targetDistro, image.Remote, image.Tags, false, Printf); tagErr != nil {
				Printf("Update failed while preparing %s: %v\n", image.Name, tagErr)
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
		Printf("Images updated, but LabOps state could not be saved: %v\n", err)
		return false
	}

	Println("\nCleaning up unused dangling image layers...")
	dockerx.PruneDanglingImages(targetDistro)

	Println("==================================================")
	Println("LabOps is up to date. Run 'labops start' to launch it.")
	return true
}

// RunVersion displays the locally recorded application update state.
func RunVersion() bool {
	state, err := config.ReadInstallState()
	if err != nil {
		if os.IsNotExist(err) {
			Println("LabOps is not installed. Run 'labops update' first.")
			return true
		}
		Printf("Unable to read LabOps state: %v\n", err)
		return false
	}

	cfg := runtimeConfig()
	contentDir := config.ContentDir()

	if state.ReleaseVersion != "" {
		Printf("LabOps release:  %s\n", state.ReleaseVersion)
	} else {
		Println("LabOps release:  (custom / dev build)")
	}
	Printf("LabOps channel:  %s\n", state.Channel)
	Printf("Content CDN:     %s\n", cfg.CDNURL)
	Printf("Content version: %s\n", content.ReadLocalVersionFrom(contentDir))
	Printf("Content cache:   %s\n", contentDir)
	Printf("Last update:     %s\n", state.UpdatedAt)
	Printf("Managed images:  %d\n", len(state.Images))
	if len(state.ImageDigests) > 0 {
		Println("\nInstalled Images & Digests:")
		keys := make([]string, 0, len(state.ImageDigests))
		for k := range state.ImageDigests {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, img := range keys {
			digest := state.ImageDigests[img]
			if digest != "" {
				Printf("  - %-28s %s\n", img, digest)
			} else {
				Printf("  - %-28s %s\n", img, state.Images[img])
			}
		}
	}
	return true
}
