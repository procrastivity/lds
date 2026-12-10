package project

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
)

func abs(t *testing.T, parts ...string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// tempDir returns a symlink-free temporary folder. It has no .lds/
// ancestor, unlike the testdata tree, which sits inside the lds repository.
func tempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFindRoot(t *testing.T) {
	valid := abs(t, "testdata", "root", "valid")

	empty := tempDir(t)
	markerFile := tempDir(t)
	if err := os.WriteFile(filepath.Join(markerFile, MarkerDir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(tempDir(t), "link")
	if err := os.Symlink(valid, linked); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		start    string
		override string
		want     string // root, or "" for a refusal
		msg      string // substring of the refusal message
	}{
		{name: "start at the root", start: valid, want: valid},
		{name: "walk up from a nested folder", start: filepath.Join(valid, "engineering", "decisions", "nested"), want: valid},
		{name: "walk up through a symlink", start: filepath.Join(linked, "engineering"), want: valid},
		{name: "no .lds anywhere", start: empty, msg: "no .lds/ folder in " + empty + " or any parent folder"},
		{name: "a .lds file is not a marker", start: markerFile, msg: "no .lds/ folder in " + markerFile},
		{name: "missing start folder", start: filepath.Join(empty, "gone"), msg: "no such folder"},
		{name: "override names the root", start: empty, override: valid, want: valid},
		{name: "override wins over the walk-up", start: filepath.Join(valid, "engineering"), override: abs(t, "testdata", "root", "no-config"), want: abs(t, "testdata", "root", "no-config")},
		{name: "override without .lds", start: valid, override: empty, msg: "--project-root " + empty + ": no .lds/ folder in " + empty},
		{name: "override is not a nested walk", start: valid, override: filepath.Join(valid, "engineering"), msg: "no .lds/ folder"},
		{name: "override missing", start: valid, override: filepath.Join(empty, "gone"), msg: "no such folder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindRoot(tt.start, tt.override)
			if tt.want != "" {
				if err != nil || got != tt.want {
					t.Fatalf("FindRoot = %q, %v; want %q", got, err, tt.want)
				}
				return
			}
			var lerr *ldserr.Error
			if !errors.As(err, &lerr) || lerr.Code != CodeRootNotFound {
				t.Fatalf("FindRoot = %q, %v; want %s", got, err, CodeRootNotFound)
			}
			if !strings.Contains(lerr.Message, tt.msg) {
				t.Fatalf("message = %q, want it to contain %q", lerr.Message, tt.msg)
			}
		})
	}
}

func TestOpen(t *testing.T) {
	valid := abs(t, "testdata", "root", "valid")
	p, err := Open(filepath.Join(valid, "engineering"), "")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if p.Root != valid || p.Config.Tracks.Engineering != "engineering" {
		t.Fatalf("Open = %+v", p)
	}
	if _, err := Open(abs(t, "testdata", "root", "no-config"), ""); err == nil {
		t.Fatalf("Open on a root without config.yaml succeeded")
	}
}
