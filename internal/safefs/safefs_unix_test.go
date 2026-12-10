//go:build unix

package safefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// symlinkTree builds a tree with a symlinked folder, a symlinked file and
// a dangling symlink:
//
//	real/a.md        "alpha\n"
//	real/leaf.md  -> a.md
//	link          -> real
//	dangling      -> nowhere
func symlinkTree(t *testing.T) (*Root, string) {
	t.Helper()
	r, dir := newRoot(t)
	put(t, dir, map[string]string{"real/a.md": "alpha\n"})
	for link, target := range map[string]string{
		"real/leaf.md": "a.md",
		"link":         "real",
		"dangling":     "nowhere",
	} {
		if err := os.Symlink(target, filepath.Join(dir, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}
	return r, dir
}

func TestRead_Symlinks(t *testing.T) {
	r, _ := symlinkTree(t)
	tests := []struct {
		name string
		do   func() error
	}{
		{"stat symlinked folder", func() error { _, err := r.Stat("link"); return err }},
		{"stat through symlinked folder", func() error { _, err := r.Stat("link/a.md"); return err }},
		{"stat symlinked leaf", func() error { _, err := r.Stat("real/leaf.md"); return err }},
		{"stat dangling symlink", func() error { _, err := r.Stat("dangling"); return err }},
		{"read symlinked leaf", func() error { _, err := r.ReadFile("real/leaf.md", 1<<20); return err }},
		{"read through symlinked folder", func() error { _, err := r.ReadFile("link/a.md", 1<<20); return err }},
		{"readdir symlinked folder", func() error { _, err := r.ReadDir("link"); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkErr(t, tt.do(), ErrSymlink)
		})
	}
}

func TestReadDir_ListsSymlinksUnfollowed(t *testing.T) {
	r, _ := symlinkTree(t)
	des, err := r.ReadDir("real")
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]fs.FileMode{}
	for _, de := range des {
		types[de.Name()] = de.Type()
		// Info must describe the entry itself, not the cwd-relative name.
		info, err := de.Info()
		if err != nil {
			t.Fatalf("%s: Info: %v", de.Name(), err)
		}
		if info.Mode().Type() != de.Type() {
			t.Fatalf("%s: Info mode %v, Type %v", de.Name(), info.Mode().Type(), de.Type())
		}
	}
	if types["leaf.md"]&fs.ModeSymlink == 0 || !types["a.md"].IsRegular() {
		t.Fatalf("types = %v, want leaf.md a symlink and a.md regular", types)
	}
}

func TestWrite_Symlinks(t *testing.T) {
	tests := []struct {
		name      string
		do        func(r *Root) error
		wantErr   []error
		wantFiles map[string]string
		wantGone  []string
		// wantLink lists paths that must still be symlinks.
		wantLink []string
	}{
		{
			name:     "mkdir a symlinked folder",
			do:       func(r *Root) error { return r.MkdirAll("link") },
			wantErr:  []error{ErrSymlink},
			wantLink: []string{"link"},
		},
		{
			name:     "mkdir through a symlinked folder",
			do:       func(r *Root) error { return r.MkdirAll("link/sub") },
			wantErr:  []error{ErrSymlink},
			wantGone: []string{"real/sub"},
		},
		{
			name:     "mkdir a dangling symlink",
			do:       func(r *Root) error { return r.MkdirAll("dangling/sub") },
			wantErr:  []error{ErrSymlink},
			wantGone: []string{"nowhere"},
		},
		{
			name:     "create through a symlinked folder",
			do:       func(r *Root) error { return r.CreateExclusive("link/new.md", []byte("x")) },
			wantErr:  []error{ErrSymlink},
			wantGone: []string{"real/new.md"},
		},
		{
			name:      "create over a symlinked leaf",
			do:        func(r *Root) error { return r.CreateExclusive("real/leaf.md", []byte("x")) },
			wantErr:   []error{ErrSymlink, fs.ErrExist},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
			wantLink:  []string{"real/leaf.md"},
		},
		{
			name:     "create over a dangling symlink",
			do:       func(r *Root) error { return r.CreateExclusive("dangling", []byte("x")) },
			wantErr:  []error{ErrSymlink, fs.ErrExist},
			wantGone: []string{"nowhere"},
			wantLink: []string{"dangling"},
		},
		{
			name:      "replace through a symlinked folder",
			do:        func(r *Root) error { return r.ReplaceAtomic("link/a.md", []byte("x")) },
			wantErr:   []error{ErrSymlink},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
		},
		{
			// The rename replaces the link itself; its target is untouched.
			name:      "replace a symlinked leaf",
			do:        func(r *Root) error { return r.ReplaceAtomic("real/leaf.md", []byte("new\n")) },
			wantFiles: map[string]string{"real/leaf.md": "new\n", "real/a.md": "alpha\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, dir := symlinkTree(t)
			// Every call fails or changes only a.md or leaf.md: no stray
			// files in real/.
			checkErr(t, tt.do(r), tt.wantErr...)
			assertTree(t, dir, tt.wantFiles, tt.wantGone, map[string][]string{"real": {"a.md", "leaf.md"}})
			for _, rel := range tt.wantLink {
				info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
				if err != nil || info.Mode()&fs.ModeSymlink == 0 {
					t.Fatalf("%s: Lstat = %v, %v; want a symlink", rel, info, err)
				}
			}
		})
	}
}

func TestReadFile_FIFO(t *testing.T) {
	r, dir := newRoot(t)
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A FIFO with no writer would block a plain open; ReadFile must not.
	if _, err := r.ReadFile("pipe", 1<<20); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("ReadFile(pipe) err = %v, want ErrNotRegular", err)
	}
	info, err := r.Stat("pipe")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&fs.ModeNamedPipe == 0 {
		t.Fatalf("Stat(pipe) mode = %v, want a named pipe", info.Mode())
	}
}

func TestCreateExclusive_Mode(t *testing.T) {
	r, dir := newRoot(t)
	old := unix.Umask(0)
	defer unix.Umask(old)
	if err := r.CreateExclusive("a.md", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := r.MkdirAll("d"); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]fs.FileMode{"a.md": 0o644, "d": 0o755} {
		info, err := os.Stat(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s mode = %v, want %v", rel, info.Mode().Perm(), want)
		}
	}
}

func TestReplaceAtomicKeepMode(t *testing.T) {
	r, dir := newRoot(t)
	old := unix.Umask(0o022)
	defer unix.Umask(old)
	for _, tt := range []struct {
		name   string
		exists bool
		mode   fs.FileMode
		keep   bool
		want   fs.FileMode
	}{
		{"keeps 0600", true, 0o600, true, 0o600},
		{"keeps 0664 past the umask", true, 0o664, true, 0o664},
		{"keeps 0755", true, 0o755, true, 0o755},
		{"keeps 0400", true, 0o400, true, 0o400},
		{"new file", false, 0, true, 0o644},
		{"ReplaceAtomic does not keep", true, 0o600, false, 0o644},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rel := strings.ReplaceAll(tt.name, " ", "-") + ".md"
			file := filepath.Join(dir, rel)
			if tt.exists {
				if err := os.WriteFile(file, []byte("old\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(file, tt.mode); err != nil {
					t.Fatal(err)
				}
			}
			replace := r.ReplaceAtomic
			if tt.keep {
				replace = r.ReplaceAtomicKeepMode
			}
			if err := replace(rel, []byte("new\n")); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != tt.want {
				t.Fatalf("mode = %v, want %v", info.Mode().Perm(), tt.want)
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "new\n" {
				t.Fatalf("content = %q, %v", data, err)
			}
			for _, n := range names(t, dir, "") {
				if strings.HasPrefix(n, ".") {
					t.Fatalf("scratch file %s is left", n)
				}
			}
		})
	}
}

func TestRemove(t *testing.T) {
	tests := []struct {
		name      string
		do        func(r *Root) error
		wantErr   []error
		wantFiles map[string]string
		wantGone  []string
		wantLink  []string
	}{
		{
			name:     "regular file",
			do:       func(r *Root) error { return r.Remove("real/a.md") },
			wantGone: []string{"real/a.md"},
		},
		{
			name:      "symlinked leaf",
			do:        func(r *Root) error { return r.Remove("real/leaf.md") },
			wantErr:   []error{ErrSymlink},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
			wantLink:  []string{"real/leaf.md"},
		},
		{
			name:     "dangling symlink",
			do:       func(r *Root) error { return r.Remove("dangling") },
			wantErr:  []error{ErrSymlink},
			wantLink: []string{"dangling"},
		},
		{
			name:      "folder",
			do:        func(r *Root) error { return r.Remove("real") },
			wantErr:   []error{ErrNotRegular},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
		},
		{
			name:    "missing file",
			do:      func(r *Root) error { return r.Remove("real/nope.md") },
			wantErr: []error{fs.ErrNotExist},
		},
		{
			name:      "through a symlinked folder",
			do:        func(r *Root) error { return r.Remove("link/a.md") },
			wantErr:   []error{ErrSymlink},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
		},
		{
			name:    "the root",
			do:      func(r *Root) error { return r.Remove("") },
			wantErr: []error{ErrInvalidPath},
		},
		{
			name:    "dot-dot",
			do:      func(r *Root) error { return r.Remove("../x") },
			wantErr: []error{ErrInvalidPath},
		},
		{
			name:      "empty folder",
			do:        func(r *Root) error { return r.RemoveEmptyDir("empty") },
			wantGone:  []string{"empty"},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
		},
		{
			name:      "non-empty folder",
			do:        func(r *Root) error { return r.RemoveEmptyDir("real") },
			wantErr:   []error{ErrNotEmpty},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
		},
		{
			name:      "symlinked folder",
			do:        func(r *Root) error { return r.RemoveEmptyDir("link") },
			wantErr:   []error{ErrSymlink},
			wantFiles: map[string]string{"real/a.md": "alpha\n"},
			wantLink:  []string{"link"},
		},
		{
			name:    "a file as a folder",
			do:      func(r *Root) error { return r.RemoveEmptyDir("real/a.md") },
			wantErr: []error{unix.ENOTDIR},
		},
		{
			name:    "missing folder",
			do:      func(r *Root) error { return r.RemoveEmptyDir("nope") },
			wantErr: []error{fs.ErrNotExist},
		},
		{
			name:      "folder through a symlinked folder",
			do:        func(r *Root) error { return r.RemoveEmptyDir("link/sub") },
			wantErr:   []error{ErrSymlink},
			wantFiles: map[string]string{"real/sub": ""},
		},
		{
			name:    "the root folder",
			do:      func(r *Root) error { return r.RemoveEmptyDir(".") },
			wantErr: []error{ErrInvalidPath},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, dir := symlinkTree(t)
			put(t, dir, map[string]string{"empty/": "", "real/sub/": ""})
			checkErr(t, tt.do(r), tt.wantErr...)
			assertTree(t, dir, tt.wantFiles, tt.wantGone, nil)
			for _, rel := range tt.wantLink {
				info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
				if err != nil || info.Mode()&fs.ModeSymlink == 0 {
					t.Fatalf("%s: Lstat = %v, %v; want a symlink", rel, info, err)
				}
			}
		})
	}
}
