package check

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/procrastivity/lds/internal/shape"
)

func TestShape_Open(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		full := filepath.Join(root, filepath.FromSlash(shape.File))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	want := []Finding{{
		Code: codeShapeOpen, Severity: Advisory, Path: shape.File,
		Message: "a shape route is open; finish it with lds shape extract and lds shape close",
	}}
	if !reflect.DeepEqual(r.Findings, want) {
		t.Fatalf("findings = %+v, want %+v", r.Findings, want)
	}
	if err := findingsError(r); err != nil {
		t.Fatalf("findingsError = %v, want nil for an advisory", err)
	}
}

func TestShape_Closed(t *testing.T) {
	r := runFixture(t, "clean", nil)
	if len(r.Findings) != 0 {
		t.Fatalf("findings = %+v, want none", r.Findings)
	}
}

// TestShape_Symlink checks that a symlinked manifest is not followed: the
// run records a skip and reports no finding.
func TestShape_Symlink(t *testing.T) {
	r := runFixture(t, "clean", func(root string) {
		full := filepath.Join(root, filepath.FromSlash(shape.File))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, ".lds", "config.yaml"), full); err != nil {
			t.Fatal(err)
		}
	})
	if len(r.Findings) != 0 {
		t.Fatalf("findings = %+v, want none", r.Findings)
	}
	want := Skipped{Path: shape.File, Code: skipScanSymlink, Reason: "symlink not followed"}
	for _, s := range r.Skipped {
		if s == want {
			return
		}
	}
	t.Fatalf("skips = %+v, want %+v", r.Skipped, want)
}
