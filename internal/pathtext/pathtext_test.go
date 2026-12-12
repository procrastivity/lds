package pathtext

import "testing"

func TestNames(t *testing.T) {
	cases := []struct {
		line, p string
		want    bool
	}{
		{"see docs/a.md here", "docs/a.md", true},
		{"see docs/a.md.", "docs/a.md", true},
		{"(docs/a.md)", "docs/a.md", true},
		{"./docs/a.md", "docs/a.md", true},
		{"x/docs/a.md", "docs/a.md", false},
		{"../docs/a.md", "docs/a.md", false},
		{"docs/a.mdx", "docs/a.md", false},
		{"docs/a.md.bak", "docs/a.md", false},
		{"mydocs/a.md", "docs/a.md", false},
		{"docs/a.md and docs/a.md", "docs/a.md", true},
		{"nothing", "docs/a.md", false},
		{"", "docs/a.md", false},
	}
	for _, c := range cases {
		if got := Names([]byte(c.line), c.p); got != c.want {
			t.Errorf("Names(%q, %q) = %v, want %v", c.line, c.p, got, c.want)
		}
	}
}

func TestBoundaries(t *testing.T) {
	if !StartBoundary([]byte("a b"), 2) || StartBoundary([]byte("ab"), 1) {
		t.Error("StartBoundary")
	}
	if !EndBoundary([]byte("a."), 1) || EndBoundary([]byte("a.b"), 1) || !EndBoundary([]byte("a"), 1) {
		t.Error("EndBoundary")
	}
	if !Alnum('x') || Alnum('-') || !PathChar('-') || !PathChar('/') || PathChar(' ') {
		t.Error("character classes")
	}
}
