package surveyverb

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/shape"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
	"github.com/procrastivity/lds/internal/verbs/shape/extract"
)

// writeAt writes each file below dir, with its folders. Unlike put, it does
// not stage the files.
func writeAt(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// shapeProject runs lds init in a new folder, writes the sources, and
// records them in a shape manifest with body after the sources.
func shapeProject(t *testing.T, sources map[string]string, body string) *project.Project {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initverb.Run(root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("version: 1\nsources:\n")
	names := make([]string, 0, len(sources))
	for p := range sources {
		names = append(names, p)
	}
	slices.Sort(names)
	for _, p := range names {
		writeAt(t, root, map[string]string{p: sources[p]})
		data := []byte(sources[p])
		fmt.Fprintf(&b, "  %s: {sha256: %q, lines: %d}\n", p, shape.Hash(data), shape.CountLines(data))
	}
	b.WriteString(body)
	writeAt(t, root, map[string]string{shape.File: b.String()})
	proj, err := project.Open(root, root)
	if err != nil {
		t.Fatal(err)
	}
	return proj
}

const (
	oneEntry   = "entries:\n  - id: one\n    from: [{file: a.md, lines: 1-2}]\n    to: engineering/specs/one.md\n    confidence: high\n    reason: r\nexcluded: []\n"
	aliasEntry = "entries:\n  - id: one\n    from: [{file: a.md, lines: 1-2}]\n    to: engineering/specs/one.md\n    confidence: high\n    reason: r\n    aliases: [D1]\nexcluded: []\n"
)

func TestShapeNext(t *testing.T) {
	const a = "# One\nText.\n"
	extractFirst := func(t *testing.T, p *project.Project) {
		t.Helper()
		if _, _, err := extract.Run(p); err != nil {
			t.Fatal(err)
		}
	}
	setManifest := func(t *testing.T, p *project.Project, from, to string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(p.Root, shape.File))
		if err != nil {
			t.Fatal(err)
		}
		writeAt(t, p.Root, map[string]string{shape.File: strings.Replace(string(data), from, to, 1)})
	}
	tests := []struct {
		name  string
		body  string
		setup func(*testing.T, *project.Project)
		step  string
		verb  string
	}{
		{"a changed source", oneEntry, func(t *testing.T, p *project.Project) {
			writeAt(t, p.Root, map[string]string{"a.md": a + "More.\n"})
		}, StepShapeScan, "lds shape scan"},
		{"a missing source", oneEntry, func(t *testing.T, p *project.Project) {
			if err := os.Remove(filepath.Join(p.Root, "a.md")); err != nil {
				t.Fatal(err)
			}
		}, StepShapeNext, "lds shape validate"},
		{"a finding: lines that no entry covers", "entries: []\nexcluded: []\n", nil, StepShapeNext, "lds shape validate"},
		{"no entry and no finding", "entries: []\nexcluded: []\n", func(t *testing.T, p *project.Project) {
			writeAt(t, p.Root, map[string]string{shape.File: "version: 1\nsources: {}\nentries: []\nexcluded: []\n"})
		}, StepShapeNext, "lds shape validate"},
		{"a page not written", oneEntry, nil, StepShapeNext, "lds shape extract"},
		{"unverified change", oneEntry, func(t *testing.T, p *project.Project) {
			writeAt(t, p.Root, map[string]string{"engineering/specs/one.md": "Unrelated\n"})
		}, StepShapeNext, "no matching extraction baseline for engineering/specs/one.md"},
		{"each page written", oneEntry, extractFirst, StepShapeNext, "lds shape close"},
		{"pages reshaped", oneEntry, func(t *testing.T, p *project.Project) {
			extractFirst(t, p)
			writeAt(t, p.Root, map[string]string{"engineering/specs/one.md": "# One, reshaped\n"})
		}, StepShapeNext, "lds shape close"},
		{"the former-ID page is current", aliasEntry, extractFirst, StepShapeNext, "lds shape close"},
		{"the former-ID page is foreign", aliasEntry, func(t *testing.T, p *project.Project) {
			writeAt(t, p.Root, map[string]string{"engineering/reference/former-ids.md": "# Mine\n"})
		}, StepShapeNext, "move it, or remove the aliases"},
		{"the former-ID page is stale", aliasEntry, func(t *testing.T, p *project.Project) {
			extractFirst(t, p)
			setManifest(t, p, "[D1]", "[D1, D2]")
		}, StepShapeNext, "lds shape extract"},
		{"the former-ID page is stale after a reshape", aliasEntry, func(t *testing.T, p *project.Project) {
			extractFirst(t, p)
			writeAt(t, p.Root, map[string]string{"engineering/specs/one.md": "# One, reshaped\n"})
			setManifest(t, p, "[D1]", "[D1, D2]")
		}, StepShapeNext, "lds shape extract"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := shapeProject(t, map[string]string{"a.md": a}, tt.body)
			if tt.setup != nil {
				tt.setup(t, p)
			}
			sroot, err := safefs.New(p.Root)
			if err != nil {
				t.Fatal(err)
			}
			sm, _, err := shape.Load(sroot, verb)
			if err != nil {
				t.Fatal(err)
			}
			var r Result
			if err := r.shapeNext(p.Root, sroot, p.Config, sm); err != nil {
				t.Fatal(err)
			}
			if r.Next.Step != tt.step || !strings.Contains(r.Next.Message, tt.verb) {
				t.Fatalf("next = %+v, want %s with %q", r.Next, tt.step, tt.verb)
			}
		})
	}
}
