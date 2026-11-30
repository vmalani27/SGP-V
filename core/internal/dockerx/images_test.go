package dockerx

import "testing"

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
		if got := NormalizeDigest(tc.in); got != tc.want {
			t.Errorf("NormalizeDigest(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractDigestsFromRepoDigests(t *testing.T) {
	repoDigests := []string{
		"public.ecr.aws/i9t1l0m7/labops-frontend@sha256:89F78CD591557D3827F7F6A8724626F6666682FF0869956F40EFF39F8C35E076",
		"public.ecr.aws/i9t1l0m7/labops-frontend@sha256:b4d10af579ea5e62b99f0866af7a823ddfd85f9eb750d56242b13b4790195639",
		"invalid-without-at",
	}
	got := ExtractDigestsFromRepoDigests(repoDigests)
	if len(got) != 2 {
		t.Fatalf("expected 2 digests, got %d: %v", len(got), got)
	}
	if !ContainsDigest(got, "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076") {
		t.Errorf("expected uppercase digest to normalize and match")
	}
	if ContainsDigest(got, "sha256:0000") {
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
		if got := ImageRepoWithoutTag(tc.in); got != tc.want {
			t.Errorf("ImageRepoWithoutTag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEvalImageDrift(t *testing.T) {
	upstream := "sha256:89f78cd591557d3827f7f6a8724626f6666682ff0869956f40eff39f8c35e076"
	oldLocal := "sha256:b4d10af579ea5e62b99f0866af7a823ddfd85f9eb750d56242b13b4790195639"

	// Missing locally -> exists=false, drifted=false (caller pulls)
	if exists, drifted := EvalImageDrift(false, nil, upstream); exists || drifted {
		t.Errorf("missing image: got (%v, %v), want (false, false)", exists, drifted)
	}

	// Local dev build without RepoDigests -> exists=true, drifted=false (preserved)
	if exists, drifted := EvalImageDrift(true, nil, upstream); !exists || drifted {
		t.Errorf("local build: got (%v, %v), want (true, false)", exists, drifted)
	}

	// Cached image matches upstream digest -> exists=true, drifted=false
	if exists, drifted := EvalImageDrift(true, []string{upstream}, upstream); !exists || drifted {
		t.Errorf("up-to-date image: got (%v, %v), want (true, false)", exists, drifted)
	}

	// Cached image has old digest while manifest updated -> exists=true, drifted=true
	if exists, drifted := EvalImageDrift(true, []string{oldLocal}, upstream); !exists || !drifted {
		t.Errorf("drifted image: got (%v, %v), want (true, true)", exists, drifted)
	}

	// Empty upstream digest -> exists=true, drifted=false
	if exists, drifted := EvalImageDrift(true, []string{oldLocal}, ""); !exists || drifted {
		t.Errorf("no upstream digest: got (%v, %v), want (true, false)", exists, drifted)
	}
}
