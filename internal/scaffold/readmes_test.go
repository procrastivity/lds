package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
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
				if r.Path == "docs/README.md" && len(r.Folders) < 4 {
					t.Fatalf("user root README has %d folders", len(r.Folders))
				}
			}
		})
	}
}
