package dockerx

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// NormalizeDigest normalizes a container image digest to lowercase with a sha256: prefix when omitted.
func NormalizeDigest(value string) string {
	d := strings.ToLower(strings.TrimSpace(value))
	if d == "" {
		return ""
	}
	if !strings.Contains(d, ":") {
		d = "sha256:" + d
	}
	return d
}

// ShortDigest returns the first 12 hex characters of a sha256 digest.
func ShortDigest(digest string) string {
	d := strings.TrimPrefix(NormalizeDigest(digest), "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

// ExtractDigestsFromRepoDigests parses normalized digests from Docker RepoDigests entries.
func ExtractDigestsFromRepoDigests(repoDigests []string) []string {
	digests := make([]string, 0, len(repoDigests))
	for _, item := range repoDigests {
		if idx := strings.Index(item, "@"); idx != -1 {
			if norm := NormalizeDigest(item[idx+1:]); norm != "" {
				digests = append(digests, norm)
			}
		}
	}
	return digests
}

// ContainsDigest reports whether digests contains the normalized target digest.
func ContainsDigest(digests []string, target string) bool {
	normTarget := NormalizeDigest(target)
	if normTarget == "" {
		return false
	}
	for _, d := range digests {
		if NormalizeDigest(d) == normTarget {
			return true
		}
	}
	return false
}

// ImageRepoWithoutTag strips any @digest or :tag suffix from a container image reference.
func ImageRepoWithoutTag(ref string) string {
	ref = strings.TrimSpace(ref)
	if idx := strings.Index(ref, "@"); idx != -1 {
		ref = ref[:idx]
	}
	lastSlash := strings.LastIndex(ref, "/")
	lastColon := strings.LastIndex(ref, ":")
	if lastColon > lastSlash {
		return ref[:lastColon]
	}
	return ref
}

// LocalImageDigests inspects an image locally and returns its normalized RepoDigests and existence flag.
func LocalImageDigests(wslDistro string, image string) ([]string, bool) {
	out, _, err := RunCmd(wslDistro, "image", "inspect", "--format", "{{json .RepoDigests}}", image)
	if err != nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed == "null" {
		return nil, true
	}
	var repoDigests []string
	if err := json.Unmarshal([]byte(trimmed), &repoDigests); err != nil {
		return nil, true
	}
	return ExtractDigestsFromRepoDigests(repoDigests), true
}

// ImageDigest returns the primary local repo digest for an image, or empty string if unavailable.
func ImageDigest(wslDistro string, image string) string {
	digests, exists := LocalImageDigests(wslDistro, image)
	if !exists || len(digests) == 0 {
		return ""
	}
	return digests[0]
}

// EvalImageDrift determines whether an existing local image has drifted from the expected upstream digest.
func EvalImageDrift(exists bool, localDigests []string, expectedDigest string) (bool, bool) {
	if !exists {
		return false, false
	}
	normExpected := NormalizeDigest(expectedDigest)
	if normExpected == "" || len(localDigests) == 0 {
		return true, false
	}
	if ContainsDigest(localDigests, normExpected) {
		return true, false
	}
	return true, true
}

// HasImageDrift checks local Docker state for imageName against expectedDigest.
func HasImageDrift(wslDistro string, imageName string, expectedDigest string) (bool, bool) {
	localDigests, exists := LocalImageDigests(wslDistro, imageName)
	return EvalImageDrift(exists, localDigests, expectedDigest)
}

func runDockerPullWithRetry(wslDistro string, target string, silent bool, logf func(string, ...any), out io.Writer, errOut io.Writer) bool {
	const maxRetries = 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := ExecPullStream(wslDistro, target, silent, out, errOut); err == nil {
			return true
		}
		if attempt < maxRetries {
			backoff := time.Duration(attempt*4) * time.Second
			if !silent && logf != nil {
				logf("  Warning: pull failed for %s, retrying in %v...\n", target, backoff)
			}
			time.Sleep(backoff)
		}
	}
	return false
}

// PullImageWithDigest pulls by immutable manifest digest when available and binds the mutable remote tag to it.
func PullImageWithDigest(wslDistro string, remote string, expectedDigest string, silent bool, logf func(string, ...any), out io.Writer, errOut io.Writer) bool {
	normDigest := NormalizeDigest(expectedDigest)
	pullTarget := remote
	if normDigest != "" {
		if repo := ImageRepoWithoutTag(remote); repo != "" {
			pullTarget = repo + "@" + normDigest
		}
	}

	if runDockerPullWithRetry(wslDistro, pullTarget, silent, logf, out, errOut) {
		if pullTarget != remote {
			tagSrc := pullTarget
			if imgID, _, idErr := RunCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", pullTarget); idErr == nil && strings.TrimSpace(imgID) != "" {
				tagSrc = strings.TrimSpace(imgID)
			}
			if _, stderr, tagErr := RunCmd(wslDistro, "image", "tag", tagSrc, remote); tagErr != nil {
				if !silent && logf != nil {
					logf("  Error: failed to tag %s as %s: %s (%v)\n", tagSrc, remote, stderr, tagErr)
				}
				return false
			}
		}
		return true
	}

	if pullTarget != remote {
		if !silent && logf != nil {
			logf("  Warning: digest pull failed for %s, falling back to %s...\n", pullTarget, remote)
		}
		return runDockerPullWithRetry(wslDistro, remote, silent, logf, out, errOut)
	}
	return false
}

// SyncImageTags ensures alias tags point to the exact same image ID as sourceImage.
func SyncImageTags(wslDistro string, sourceImage string, tags []string, silent bool, logf func(string, ...any)) (bool, error) {
	if len(tags) == 0 {
		return false, nil
	}
	updated := false
	srcID, _, srcErr := RunCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", sourceImage)
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tagID, _, tagErr := RunCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", tag)
		if tagErr != nil || (srcErr == nil && strings.TrimSpace(tagID) != strings.TrimSpace(srcID)) {
			if !silent && logf != nil {
				logf("  -> Tagging %s as %s...\n", sourceImage, tag)
			}
			if _, stderr, err := RunCmd(wslDistro, "image", "tag", sourceImage, tag); err != nil {
				return updated, fmt.Errorf("failed to tag %s as %s: %s (%v)", sourceImage, tag, stderr, err)
			}
			updated = true
		}
	}
	return updated, nil
}

// PruneDanglingImages removes dangling image layers from the target Docker engine.
func PruneDanglingImages(wslDistro string) {
	_, _, _ = RunCmd(wslDistro, "image", "prune", "-f")
}
