package safefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"syscall"
	"testing"
)

// newRoot returns a Root on a fresh, symlink-free temporary folder.
func newRoot(t *testing.T) (*Root, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

// put writes the files in files (path to content) below dir. A path that
// ends in "/" is a folder.
func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if rel[len(rel)-1] == '/' {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// names lists the entry names of the folder rel below dir, sorted.
func names(t *testing.T, dir, rel string) []string {
	t.Helper()
	des, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	sort.Strings(out)
	return out
}

// checkErr fails unless err matches want: nil wants no error, and every
// other sentinel must satisfy errors.Is.
func checkErr(t *testing.T, err error, want ...error) {
	t.Helper()
	if len(want) == 0 {
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		return
	}
	for _, w := range want {
		if !errors.Is(err, w) {
			t.Fatalf("err = %v, want errors.Is(err, %v)", err, w)
		}
	}
}

func TestNew_RequiresAbsolutePath(t *testing.T) {
	if _, err := New("relative/dir"); err == nil {
		t.Fatal("New(relative) = nil error, want an error")
	}
}

func TestRead(t *testing.T) {
	r, dir := newRoot(t)
	put(t, dir, map[string]string{
		"README.md":         "root\n",
		"docs/a.md":         "abc\n",
		"docs/b.md":         "beta\n",
		"docs/sub/":         "",
		"docs/big.md":       "0123456789",
		"docs/exact.md":     "01234",
		"engineering/x.txt": "x",
	})

	const limit = 5
	tests := []struct {
		name    string
		op      string // stat, read, readdir
		rel     string
		want    string // file content (read), or "dir" / "file" (stat)
		wantDir []string
		wantErr []error
	}{
		{name: "stat root", op: "stat", rel: "", want: "dir"},
		{name: "stat dot is root", op: "stat", rel: ".", want: "dir"},
		{name: "stat file", op: "stat", rel: "docs/a.md", want: "file"},
		{name: "stat folder", op: "stat", rel: "docs/sub", want: "dir"},
		{name: "stat missing", op: "stat", rel: "docs/nope.md", wantErr: []error{fs.ErrNotExist}},
		{name: "read file", op: "read", rel: "docs/a.md", want: "abc\n"},
		{name: "read at the limit", op: "read", rel: "docs/exact.md", want: "01234"},
		{name: "read over the limit", op: "read", rel: "docs/big.md", wantErr: []error{ErrTooLarge}},
		{name: "read folder", op: "read", rel: "docs/sub", wantErr: []error{ErrNotRegular}},
		{name: "read missing", op: "read", rel: "nope.md", wantErr: []error{fs.ErrNotExist}},
		{name: "readdir", op: "readdir", rel: "docs", wantDir: []string{"a.md", "b.md", "big.md", "exact.md", "sub"}},
		{name: "readdir root", op: "readdir", rel: "", wantDir: []string{"README.md", "docs", "engineering"}},
		{name: "dot-dot", op: "stat", rel: "../x", wantErr: []error{ErrInvalidPath}},
		{name: "inner dot-dot", op: "read", rel: "docs/../README.md", wantErr: []error{ErrInvalidPath}},
		{name: "absolute", op: "stat", rel: "/etc", wantErr: []error{ErrInvalidPath}},
		{name: "empty component", op: "stat", rel: "docs//a.md", wantErr: []error{ErrInvalidPath}},
		{name: "trailing slash", op: "readdir", rel: "docs/", wantErr: []error{ErrInvalidPath}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			switch tt.op {
			case "stat":
				info, err := r.Stat(tt.rel)
				checkErr(t, err, tt.wantErr...)
				if err == nil && (info.IsDir() != (tt.want == "dir")) {
					t.Fatalf("IsDir = %v, want %s", info.IsDir(), tt.want)
				}
			case "read":
				data, err := r.ReadFile(tt.rel, limit)
				checkErr(t, err, tt.wantErr...)
				if err == nil && string(data) != tt.want {
					t.Fatalf("data = %q, want %q", data, tt.want)
				}
			case "readdir":
				des, err := r.ReadDir(tt.rel)
				checkErr(t, err, tt.wantErr...)
				if err != nil {
					return
				}
				var got []string
				for _, de := range des {
					got = append(got, de.Name())
				}
				sort.Strings(got)
				if !slices.Equal(got, tt.wantDir) {
					t.Fatalf("entries = %v, want %v", got, tt.wantDir)
				}
			}
		})
	}
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		do      func(r *Root) error
		wantErr []error
		// wantFiles is the content of files after the call; "" means the
		// path must be a folder.
		wantFiles map[string]string
		// wantGone lists paths that must not exist after the call.
		wantGone []string
		// wantEntries is the exact listing of a folder after the call.
		wantEntries map[string][]string
	}{
		{
			name:      "create a new file",
			files:     map[string]string{"docs/": ""},
			do:        func(r *Root) error { return r.CreateExclusive("docs/new.md", []byte("new\n")) },
			wantFiles: map[string]string{"docs/new.md": "new\n"},
		},
		{
			name:      "create at the root",
			do:        func(r *Root) error { return r.CreateExclusive("top.md", []byte("top\n")) },
			wantFiles: map[string]string{"top.md": "top\n"},
		},
		{
			name:      "create over an existing file",
			files:     map[string]string{"docs/a.md": "old\n"},
			do:        func(r *Root) error { return r.CreateExclusive("docs/a.md", []byte("new\n")) },
			wantErr:   []error{fs.ErrExist},
			wantFiles: map[string]string{"docs/a.md": "old\n"},
		},
		{
			name:      "create over an existing folder",
			files:     map[string]string{"docs/a/": ""},
			do:        func(r *Root) error { return r.CreateExclusive("docs/a", []byte("new\n")) },
			wantErr:   []error{fs.ErrExist},
			wantFiles: map[string]string{"docs/a": ""},
		},
		{
			name:     "create with a missing parent",
			do:       func(r *Root) error { return r.CreateExclusive("docs/sub/new.md", []byte("new\n")) },
			wantErr:  []error{fs.ErrNotExist},
			wantGone: []string{"docs"},
		},
		{
			name:    "create the root",
			do:      func(r *Root) error { return r.CreateExclusive("", []byte("x")) },
			wantErr: []error{ErrInvalidPath},
		},
		{
			name:     "create outside the root",
			do:       func(r *Root) error { return r.CreateExclusive("../escape.md", []byte("x")) },
			wantErr:  []error{ErrInvalidPath},
			wantGone: []string{"../escape.md"},
		},
		{
			name:      "mkdir a nested folder",
			do:        func(r *Root) error { return r.MkdirAll("a/b/c") },
			wantFiles: map[string]string{"a": "", "a/b": "", "a/b/c": ""},
		},
		{
			name:        "mkdir over an existing folder",
			files:       map[string]string{"a/b/keep.md": "keep\n"},
			do:          func(r *Root) error { return r.MkdirAll("a/b") },
			wantFiles:   map[string]string{"a/b/keep.md": "keep\n"},
			wantEntries: map[string][]string{"a/b": {"keep.md"}},
		},
		{
			name:      "mkdir the root",
			do:        func(r *Root) error { return r.MkdirAll("") },
			wantFiles: map[string]string{"": ""},
		},
		{
			name:      "mkdir through a file",
			files:     map[string]string{"a/file": "f"},
			do:        func(r *Root) error { return r.MkdirAll("a/file/sub") },
			wantErr:   []error{syscall.ENOTDIR},
			wantFiles: map[string]string{"a/file": "f"},
		},
		{
			name:      "mkdir over a file",
			files:     map[string]string{"a/file": "f"},
			do:        func(r *Root) error { return r.MkdirAll("a/file") },
			wantErr:   []error{syscall.ENOTDIR},
			wantFiles: map[string]string{"a/file": "f"},
		},
		{
			name:        "replace an existing file",
			files:       map[string]string{".lds/manifest.yaml": "old\n"},
			do:          func(r *Root) error { return r.ReplaceAtomic(".lds/manifest.yaml", []byte("new\n")) },
			wantFiles:   map[string]string{".lds/manifest.yaml": "new\n"},
			wantEntries: map[string][]string{".lds": {"manifest.yaml"}},
		},
		{
			name:        "replace a missing file",
			files:       map[string]string{".lds/": ""},
			do:          func(r *Root) error { return r.ReplaceAtomic(".lds/manifest.yaml", []byte("new\n")) },
			wantFiles:   map[string]string{".lds/manifest.yaml": "new\n"},
			wantEntries: map[string][]string{".lds": {"manifest.yaml"}},
		},
		{
			name:     "replace with a missing parent",
			do:       func(r *Root) error { return r.ReplaceAtomic(".lds/manifest.yaml", []byte("new\n")) },
			wantErr:  []error{fs.ErrNotExist},
			wantGone: []string{".lds"},
		},
		{
			name:        "replace a folder",
			files:       map[string]string{".lds/manifest.yaml/": ""},
			do:          func(r *Root) error { return r.ReplaceAtomic(".lds/manifest.yaml", []byte("new\n")) },
			wantErr:     []error{errAny},
			wantFiles:   map[string]string{".lds/manifest.yaml": ""},
			wantEntries: map[string][]string{".lds": {"manifest.yaml"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, dir := newRoot(t)
			put(t, dir, tt.files)
			err := tt.do(r)
			if len(tt.wantErr) == 1 && tt.wantErr[0] == errAny {
				if err == nil {
					t.Fatal("err = nil, want an error")
				}
			} else {
				checkErr(t, err, tt.wantErr...)
			}
			assertTree(t, dir, tt.wantFiles, tt.wantGone, tt.wantEntries)
		})
	}
}

// errAny stands for "any error" in a test table.
var errAny = errors.New("any error")

// assertTree checks the files, missing paths and folder listings below dir.
func assertTree(t *testing.T, dir string, files map[string]string, gone []string, entries map[string][]string) {
	t.Helper()
	for rel, want := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Lstat(full)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if want == "" {
			if !info.IsDir() {
				t.Fatalf("%s: mode %v, want a folder", rel, info.Mode())
			}
			continue
		}
		if !info.Mode().IsRegular() {
			t.Fatalf("%s: mode %v, want a regular file", rel, info.Mode())
		}
		data, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("%s = %q, want %q", rel, data, want)
		}
	}
	for _, rel := range gone {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel))); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: Lstat err = %v, want it gone", rel, err)
		}
	}
	for rel, want := range entries {
		if got := names(t, dir, rel); !slices.Equal(got, want) {
			t.Fatalf("%s lists %v, want %v", rel, got, want)
		}
	}
}
