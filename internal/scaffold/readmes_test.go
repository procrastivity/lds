package scaffold

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
)

// TestReadmes_TypeReadmeOptional checks that a user type README is listed
// only when its folder has a page or already has the README, and that it
// is Optional, so that a verb creates it with the first page.
func TestReadmes_TypeReadmeOptional(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"empty folder", nil, false},
		{"empty folder exists", map[string]string{"docs/guides/.keep": ""}, false},
		{"page", map[string]string{"docs/guides/a.md": "# A\n"}, true},
		{"only the README", map[string]string{"docs/guides/README.md": "# Guides\n"}, true},
		{"only a non-page file", map[string]string{"docs/guides/shot.png": "x"}, false},
		{"subfolder with a file", map[string]string{"docs/guides/images/a.png": "x"}, true},
		{"subfolder with a page", map[string]string{"docs/guides/sub/deep.md": "# D\n"}, true},
		{"only appendices", map[string]string{"docs/guides/appendices/a.md": "# A\n"}, false},
		{"only a hidden folder", map[string]string{"docs/guides/.git/x": "x"}, false},
		{"page in another folder", map[string]string{"docs/reference/a.md": "# A\n"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for rel, data := range tt.files {
				p := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			root, err := safefs.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			cfg := &project.Config{Tracks: project.Tracks{Engineering: "engineering", User: "docs"}}
			var got *Readme
			for _, r := range Readmes(root, cfg) {
				if r.Path == "docs/guides/README.md" {
					got = &r
				}
			}
			if (got != nil) != tt.want {
				t.Fatalf("docs/guides/README.md listed = %v, want %v", got != nil, tt.want)
			}
			if got != nil && !got.Optional {
				t.Fatal("type README is not Optional")
			}
			// The user root README indexes all four type folders.
			for _, r := range Readmes(root, cfg) {
				if r.Path != "docs/README.md" {
					continue
				}
				for _, f := range templates.UserFolders {
					dir := "docs/" + f.Folder
					found := false
					for _, rf := range r.Folders {
						found = found || rf.Dir == dir
					}
					if !found {
						t.Fatalf("user root README does not index %s", dir)
					}
				}
			}
		})
	}
}

// TestReadmes_ListingErrorKeepsReadme checks that an unreadable page does
// not drop a type README or an other/ README: it stays listed, so that
// Values reports the error.
func TestReadmes_ListingErrorKeepsReadme(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file mode does not stop this user from reading")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, data := range map[string]string{
		"docs/guides/a.md":     "# A\n",
		"docs/other/b/note.md": "# B\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o000); err != nil {
			t.Fatal(err)
		}
	}
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &project.Config{Tracks: project.Tracks{Engineering: "engineering", User: "docs"}}
	for _, path := range []string{"docs/guides/README.md", "docs/other/README.md"} {
		var got *Readme
		for _, r := range Readmes(root, cfg) {
			if r.Path == path {
				got = &r
			}
		}
		if got == nil {
			t.Fatalf("%s is not listed", path)
		}
		if _, err := got.Values(); err == nil {
			t.Fatalf("%s Values reports no error", path)
		}
	}
}
