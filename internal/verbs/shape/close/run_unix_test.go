//go:build unix

package closeverb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
)

func TestRun_SymlinkEvidence(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	file := filepath.Join(proj.Root, shape.EvidenceFile)
	if err := os.Rename(file, file+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file+".saved", file); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Run(proj); codeOf(err) != scaffold.CodeUnsafePath || !exists(t, proj.Root, "notes.md") {
		t.Fatalf("close with a symlink: %v", err)
	}
}

// TestRun_DeleteFails checks a source deletion that fails after another
// source was deleted: the error names the deleted source.
func TestRun_DeleteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	proj := newProject(t, map[string]string{"a.md": "# A\n", "b/b.md": "# B\n"}, body(
		entry("a", "engineering/specs/a.md", "a.md:1"),
		entry("b", "engineering/specs/b.md", "b/b.md:1"),
	))
	extractAll(t, proj)
	b := filepath.Join(proj.Root, "b")
	if err := os.Chmod(b, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(b, 0o755) })

	_, _, err := Run(proj)
	if err == nil || !strings.Contains(err.Error(), "deleting b/b.md") ||
		!strings.HasSuffix(err.Error(), "; deleted before the failure: a.md") {
		t.Fatalf("Run = %v", err)
	}
	if exists(t, proj.Root, "a.md") || !exists(t, proj.Root, "b/b.md") {
		t.Fatal("the sources are not as the error says")
	}
}

// TestRun_WorkspaceDeleteFails checks an evidence deletion that
// fails after the sources are deleted: the error names them.
func TestRun_WorkspaceDeleteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	dir := filepath.Join(proj.Root, ".lds", "shape")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	_, _, err := Run(proj)
	if err == nil || !strings.Contains(err.Error(), "deleting .lds/shape/extracted.yaml") ||
		!strings.HasSuffix(err.Error(), "; deleted before the failure: notes.md") {
		t.Fatalf("Run = %v", err)
	}
}
