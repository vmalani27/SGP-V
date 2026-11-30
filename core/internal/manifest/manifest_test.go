package manifest

import (
	"encoding/json"
	"testing"
)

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

	all := ManagedImagesFromManifest(&manifest)
	stack, lab := CategorizeManagedImages(all)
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

func TestManagedImagesFiltersRetiredContentSync(t *testing.T) {
	manifest := &ReleaseManifest{
		Version: "v1",
		Channel: "dev",
		Images: map[string]ReleaseImageMeta{
			"frontend":     {Remote: "reg/labops-frontend:dev", Digest: "sha256:aaa"},
			"content-sync": {Remote: "reg/labops-content-sync:dev", Digest: "sha256:bbb"},
		},
	}
	imgs := ManagedImagesFromManifest(manifest)
	if len(imgs) != 1 || imgs[0].Key != "frontend" {
		t.Fatalf("expected content-sync to be filtered out, got: %+v", imgs)
	}
}
