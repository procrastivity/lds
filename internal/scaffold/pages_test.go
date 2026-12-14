package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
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

func TestFeatureTitle(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"feature line", "Feature: Log in\n", "Log in"},
		{"after comments and tags", "# lds: x\n@wip\nFeature: Log in\n", "Log in"},
		{"indented and padded", "  \tFeature:   Log in  \r\n", "Log in"},
		{"first only", "Feature: One\nFeature: Two\n", "One"},
		{"no feature line", "Scenario: x\n", "a.feature"},
		{"not at line start", "# Feature: x\n", "a.feature"},
		{"empty title", "Feature:\n", "a.feature"},
		{"bracket", "Feature: A [b]\n", "a.feature"},
		{"placeholder", "Feature: {{title}}\n", "a.feature"},
		{"guidance", "Feature: x <!-- y -->\n", "a.feature"},
		{"invalid utf-8", "Feature: \xff\n", "a.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "a.feature"), []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			r, err := safefs.New(root)
			if err != nil {
				t.Fatal(err)
			}
			got, err := FeatureTitle(r, "a.feature", "a.feature")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("title = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPages_Exts(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"a.md": "# A\n", "b.feature": "Feature: B\n", "c.txt": "C\n", "README.md": "# R\n", ".d.feature": "Feature: D\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := safefs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		exts []string
		want string
	}{
		{[]string{".md"}, "- [A](p/a.md)"},
		{[]string{".feature", ".md"}, "- [A](p/a.md)\n- [B](p/b.feature)"},
	} {
		entries, err := Pages(r, "", "p", tt.exts, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := templates.Index(entries); got != tt.want {
			t.Errorf("exts %v: index = %q, want %q", tt.exts, got, tt.want)
		}
	}
}

func TestNearer(t *testing.T) {
	vars := func(names ...string) map[string]string {
		out := map[string]string{}
		for _, n := range names {
			out[n] = ""
		}
		return out
	}
	cur := vars("a", "b", "c")
	tests := []struct {
		name string
		a, b map[string]string
		want bool
	}{
		{"more shared", vars("a", "b"), vars("a"), true},
		{"fewer shared", vars("a"), vars("a", "b"), false},
		{"same shared, fewer extra", vars("a", "b"), vars("a", "b", "x"), true},
		{"same shared, more extra", vars("a", "b", "x"), vars("a", "b"), false},
		{"tie", vars("a", "x"), vars("b", "y"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nearer(tt.a, tt.b, cur); got != tt.want {
				t.Fatalf("nearer = %v, want %v", got, tt.want)
			}
		})
	}
}
