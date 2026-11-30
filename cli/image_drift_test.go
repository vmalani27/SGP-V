package main

import (
	"encoding/json"
	"testing"
)

func TestNormalizeDigest(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"sha256:ABC123", "sha256:abc123"},
		{"abc123", "sha256:abc123"},
		{"  SHA256:DeadBeef  ", "sha256:deadbeef"},
	}
	for _, tc := range cases {
		if got := normalizeDigest(tc.in); got != tc.want {
			t.Errorf("normalizeDigest(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractDigestsFromRepoDigests(t *testing.T) {
	repoDigests := []string{
		"public.ecr.aws/i9t1l0m7/labops-frontend@sha256:89F78CD591557D3827F7F6A8724626F6666682FF0869956F40EFF39F8C35E076",
		"public.ecr.aws/i9t1l0m7/labops-frontend@sha256:b4d10af579ea5e62b99f0866af7a823ddfd85f9eb750d56242b13b4790195639",
		"invalid-without-at",
	}
	got := extractDigestsFromRepoDigests(repoDigests)
	if len(got) != 2 {
		t.Fatalf("expected 2 digests, got %d: %v", len(got), got)
	}
	if !containsDigest(got, "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076") {
		t.Errorf("expected uppercase digest to normalize and match")
	}
	if containsDigest(got, "sha256:0000") {
		t.Errorf("unexpected match for absent digest")
	}
}

func TestImageRepoWithoutTag(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"public.ecr.aws/i9t1l0m7/labops-frontend:fix-audit-remediation", "public.ecr.aws/i9t1l0m7/labops-frontend"},
		{"localhost:5000/labops-frontend:dev", "localhost:5000/labops-frontend"},
		{"localhost:5000/labops-frontend", "localhost:5000/labops-frontend"},
		{"public.ecr.aws/i9t1l0m7/labops-frontend@sha256:abc", "public.ecr.aws/i9t1l0m7/labops-frontend"},
	}
	for _, tc := range cases {
		if got := imageRepoWithoutTag(tc.in); got != tc.want {
			t.Errorf("imageRepoWithoutTag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEvalImageDrift(t *testing.T) {
	upstream := "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076"
	oldLocal := "sha256:b4d10af579ea5e62b99f0866af7a823ddfd85f9eb750d56242b13b4790195639"

	// Missing locally -> exists=false, drifted=false (caller pulls)
	if exists, drifted := evalImageDrift(false, nil, upstream); exists || drifted {
		t.Errorf("missing image: got (%v, %v), want (false, false)", exists, drifted)
	}

	// Local dev build without RepoDigests -> exists=true, drifted=false (preserved)
	if exists, drifted := evalImageDrift(true, nil, upstream); !exists || drifted {
		t.Errorf("local build: got (%v, %v), want (true, false)", exists, drifted)
	}

	// Cached image matches upstream digest -> exists=true, drifted=false
	if exists, drifted := evalImageDrift(true, []string{upstream}, upstream); !exists || drifted {
		t.Errorf("up-to-date image: got (%v, %v), want (true, false)", exists, drifted)
	}

	// Cached image has old digest while manifest updated -> exists=true, drifted=true
	if exists, drifted := evalImageDrift(true, []string{oldLocal}, upstream); !exists || !drifted {
		t.Errorf("drifted image: got (%v, %v), want (true, true)", exists, drifted)
	}

	// Empty upstream digest -> exists=true, drifted=false
	if exists, drifted := evalImageDrift(true, []string{oldLocal}, ""); !exists || drifted {
		t.Errorf("no upstream digest: got (%v, %v), want (true, false)", exists, drifted)
	}
}

func TestManifestImageDigestAndCategorization(t *testing.T) {
	raw := `{
	  "version": "fix-audit-remediation-5959108",
	  "channel": "preview-fix-audit-remediation",
	  "images": {
	    "frontend": {
	      "remote": "public.ecr.aws/i9t1l0m7/labops-frontend:fix-audit-remediation",
	      "digest": "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076"
	    },
	    "labops-ubuntu": {
	      "remote": "public.ecr.aws/i9t1l0m7/labops-ubuntu:fix-audit-remediation",
	      "digest": "sha256:ce86a7c18c0f59ae725ef88ad776bc063b19168653fa444c4a59e18219359b82",
	      "alias": "labops-ubuntu:latest"
	    }
	  }
	}`
	var manifest ReleaseManifest
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}

	all := managedImagesFromManifest(&manifest)
	stack, lab := categorizeManagedImages(all)
	if len(stack) != 1 || stack[0].Key != "frontend" {
		t.Fatalf("unexpected stack images: %+v", stack)
	}
	if stack[0].Digest != "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076" {
		t.Errorf("frontend digest not preserved: %q", stack[0].Digest)
	}
	if len(lab) != 1 || lab[0].Key != "labops-ubuntu" || len(lab[0].Tags) != 1 || lab[0].Tags[0] != "labops-ubuntu:latest" {
		t.Fatalf("unexpected lab images: %+v", lab)
	}
	if lab[0].Digest != "sha256:ce86a7c18c0f59ae725ef88ad776bc063b19168653fa444c4a59e18219359b82" {
		t.Errorf("labops-ubuntu digest not preserved: %q", lab[0].Digest)
	}
}
