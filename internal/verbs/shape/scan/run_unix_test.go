//go:build unix

package scan

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
)

// symlink makes the symlink link, below root, to target.
func symlink(t *testing.T, root, target, link string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
		t.Fatal(err)
	}
}

func TestRun_UnixRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
		paths []string
		msg   string
	}{
		{
			name:  "a symlink",
			setup: func(t *testing.T, root string) { symlink(t, root, "real/a.md", "link.md") },
			paths: []string{"link.md"},
			msg:   "link.md is a symlink",
		},
		{
			name:  "a symlink on the path",
			setup: func(t *testing.T, root string) { symlink(t, root, "real", "linked") },
			paths: []string{"linked/a.md"},
			msg:   "linked/a.md has a symlink on its path (linked)",
		},
		{
			name:  "a symlinked folder",
			setup: func(t *testing.T, root string) { symlink(t, root, "real", "linked") },
			paths: []string{"linked"},
			msg:   "linked is a symlink",
		},
		{
			name: "a FIFO",
			setup: func(t *testing.T, root string) {
				if err := unix.Mkfifo(filepath.Join(root, "pipe.md"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			paths: []string{"pipe.md"},
			msg:   "pipe.md is not a regular file",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t)
			put(t, proj.Root, map[string]string{"real/a.md": "a\n"})
			tt.setup(t, proj.Root)
			_, err := Run(proj, Options{Paths: append([]string{"real/a.md"}, tt.paths...), Cwd: proj.Root})
			if codeOf(err) != CodeSource || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), CodeSource, tt.msg)
			}
			if readManifest(t, proj) != nil {
				t.Fatal("a refused run created the manifest")
			}
		})
	}
}

// TestRun_WalkSkipsSymlinks checks that a folder walk skips and reports a
// symlink, to a file or to a folder, and a .md entry that is not a
// regular file.
func TestRun_WalkSkipsSymlinks(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes/a.md": "a\n", "other/b.md": "b\n"})
	symlink(t, proj.Root, "a.md", "notes/link.md")
	symlink(t, proj.Root, "../other", "notes/other")
	if err := unix.Mkfifo(filepath.Join(proj.Root, "notes", "pipe.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := scan(t, proj, []string{"notes"})
	if !reflect.DeepEqual(statuses(res), map[string]string{"notes/a.md": StatusAdded}) {
		t.Fatalf("sources = %+v", res.Sources)
	}
	want := []Skipped{
		{Path: "notes/link.md", Reason: SkipSymlink},
		{Path: "notes/other", Reason: SkipSymlink},
		{Path: "notes/pipe.md", Reason: SkipNotRegular},
	}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Fatalf("skipped = %+v, want %+v", res.Skipped, want)
	}
}

// TestRun_RecordedSourceBecomesSymlink checks a refresh of a recorded
// source that is now a symlink: a refusal, not missing.
func TestRun_RecordedSourceBecomesSymlink(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"a.md": "a\n", "b.md": "b\n"})
	scan(t, proj, []string{"a.md"})
	before := readManifest(t, proj)
	if err := os.Remove(filepath.Join(proj.Root, "a.md")); err != nil {
		t.Fatal(err)
	}
	symlink(t, proj.Root, "b.md", "a.md")
	_, err := Run(proj, Options{Cwd: proj.Root})
	if codeOf(err) != CodeSource || !strings.Contains(err.Error(), "a.md is a symlink") {
		t.Fatalf("err = %v (%s)", err, codeOf(err))
	}
	if string(readManifest(t, proj)) != string(before) {
		t.Fatal("a refused run changed the manifest")
	}
}

// TestRun_SymlinkedWorkspace checks a symlink at .lds/shape: the manifest
// read refuses it.
func TestRun_SymlinkedWorkspace(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"a.md": "a\n", "elsewhere/keep.txt": ""})
	symlink(t, proj.Root, "../elsewhere", shape.Dir)
	_, err := Run(proj, Options{Paths: []string{"a.md"}, Cwd: proj.Root})
	if codeOf(err) != scaffold.CodeUnsafePath || !strings.Contains(err.Error(), shape.Dir+" is a symlink") {
		t.Fatalf("err = %v (%s)", err, codeOf(err))
	}
	if _, err := os.Stat(filepath.Join(proj.Root, "elsewhere", "manifest.yaml")); !os.IsNotExist(err) {
		t.Fatalf("the run wrote through the symlink: %v", err)
	}
}
