package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/procrastivity/lds/internal/safefs"
)

func TestPageTitle(t *testing.T) {
	tests := []struct {
		name, file, body, want string
	}{
		{"h1", "a.md", "# Title\n", "Title"},
		{"closing hashes", "a.md", "# Title ##\n", "Title"},
		{"first h1 only", "a.md", "## Sub\n\n# One\n\n# Two\n", "One"},
		{"inline markup kept", "a.md", "# The `x` *flag*\n", "The `x` *flag*"},
		{"no h1", "a.md", "text\n", "a.md"},
		{"empty h1", "a.md", "#\n", "a.md"},
		{"setext", "a.md", "Title\n=====\n", "a.md"},
		{"in code", "a.md", "```\n# no\n```\n", "a.md"},
		{"bracket", "b.md", "# A ] b\n", "b.md"},
		{"open bracket", "b.md", "# A [b\n", "b.md"},
		{"backslash", "b.md", "# A \\* b\n", "b.md"},
		{"placeholder", "b.md", "# {{name}}\n", "b.md"},
		{"guidance", "b.md", "# x <!-- lds: y -->\n", "b.md"},
		{"name with brackets", "[draft].md", "text\n", "(draft).md"},
		{"name with placeholder", "{{x}}.md", "text\n", "{ {x}}.md"},
		{"invalid utf-8", "c.md", "# \xff\n", "c.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, tt.file), []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			r, err := safefs.New(root)
			if err != nil {
				t.Fatal(err)
			}
			got, err := PageTitle(r, tt.file, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("title = %q, want %q", got, tt.want)
			}
		})
	}
}
