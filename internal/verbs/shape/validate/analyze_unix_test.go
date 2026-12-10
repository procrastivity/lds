//go:build unix

package validate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAnalyze_Symlinks checks that a symlink source is missing, and that
// a symlink target, or a target with a symlink on its path, is invalid.
func TestAnalyze_Symlinks(t *testing.T) {
	tests := []struct {
		name  string
		link  string // made a symlink to real.md
		to    string
		want  []string
		about string // a part of the first finding's message
	}{
		{name: "source", link: "notes.md", to: "docs/e.md", want: []string{CodeSourceMissing}, about: "is a symlink"},
		{name: "target", link: "docs/e.md", to: "docs/e.md", want: []string{CodeTargetInvalid}, about: "docs/e.md is a symlink"},
		{name: "folder on the target's path", link: "docs/sub", to: "docs/sub/e.md", want: []string{CodeTargetInvalid}, about: "docs/sub is a symlink"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := fixture{
				recorded: map[string]string{"notes.md": notes},
				body:     entries(entry("e", tt.to, "", "notes.md:1-7")) + excluded(),
			}
			proj, root, m := f.setup(t)
			write(t, proj.Root, "real.md", notes)
			link := filepath.Join(proj.Root, filepath.FromSlash(tt.link))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(link)
			if err := os.Symlink(filepath.Join(proj.Root, "real.md"), link); err != nil {
				t.Fatal(err)
			}
			r, err := Analyze(proj, root, m)
			if err != nil {
				t.Fatal(err)
			}
			if got := codes(r); !slices.Equal(got, tt.want) || !strings.Contains(r.Findings[0].Message, tt.about) {
				t.Fatalf("findings = %+v, want %v about %q", r.Findings, tt.want, tt.about)
			}
			if r.Targets[0].State != StateUnknown {
				t.Fatalf("state = %s, want unknown", r.Targets[0].State)
			}
		})
	}
}
