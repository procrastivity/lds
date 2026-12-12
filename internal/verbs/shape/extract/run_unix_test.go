//go:build unix

package extract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRun_WriteFails checks a page write that fails after another page
// was written: the error names the page that exists.
func TestRun_WriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	dec := filepath.Join(proj.Root, "engineering", "decisions")
	if err := os.Chmod(dec, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dec, 0o755) })

	_, _, err := Run(proj)
	if err == nil || !strings.Contains(err.Error(), "writing engineering/decisions/0001-use-go.md") ||
		!strings.HasSuffix(err.Error(), "; created before the failure: engineering/specs/spec.md") {
		t.Fatalf("Run = %v", err)
	}
	if read(t, proj.Root, "engineering/specs/spec.md") != "# Spec\nText.\n" {
		t.Fatal("the first page is not as composed")
	}
	if _, err := os.Stat(filepath.Join(proj.Root, ".lds/shape/extracted.yaml")); !os.IsNotExist(err) {
		t.Fatalf("partial run published evidence: %v", err)
	}
	if err := os.Chmod(dec, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, proj)
	report, _, err := Run(proj)
	if err != nil || report.Targets[0].Baseline != "verified" || report.Targets[1].Baseline != "created" {
		t.Fatalf("recovery: %+v, %v", report, err)
	}
}

// TestRun_ManifestWriteFails checks a manifest write that fails after the
// pages and the README exist: the error names the pages.
func TestRun_ManifestWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	lds := filepath.Join(proj.Root, ".lds")
	if err := os.Chmod(lds, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lds, 0o755) })

	_, _, err := Run(proj)
	if err == nil || !strings.Contains(err.Error(), "created before the failure: engineering/specs/spec.md, engineering/decisions/0001-use-go.md") {
		t.Fatalf("Run = %v", err)
	}
}
