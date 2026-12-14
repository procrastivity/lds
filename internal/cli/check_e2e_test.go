package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// checkFixture returns the absolute, symlink-free path of a check fixture.
func checkFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "verbs", "check", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheck_IndexGaps(t *testing.T) {
	type finding struct{ Path, Code, Severity string }
	check := func(t *testing.T, root string, env []string, exit int, want []finding) {
		t.Helper()
		r := runFrom(t, root, env, "check", "--json")
		if r.exitCode != exit {
			t.Fatalf("check: exit=%d stdout=%s stderr=%s", r.exitCode, r.stdout, r.stderr)
		}
		var p struct{ Findings []finding }
		if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(p.Findings, want) {
			t.Fatalf("findings = %+v, want %+v", p.Findings, want)
		}
	}
	for _, kind := range []string{"getting-started", "guide", "user-reference", "explanation"} {
		t.Run("new "+kind, func(t *testing.T) {
			env := initEnv(t)
			root := newProject(t, env)
			asset := "user-" + kind
			if kind == "user-reference" {
				asset = kind
			}
			initWrite(t, root, ".lds/assets/templates/"+asset+".md", "# {{title}}\n\nDate: {{date}}\n\n[Full detail](../../engineering/reference/)\n")
			if r := runFrom(t, root, env, "new", kind, "Save logs"); r.exitCode != 0 {
				t.Fatalf("new: %s", r.stderr)
			}
			check(t, root, env, 0, []finding{})
		})
	}
	t.Run("kept engineering index", func(t *testing.T) {
		env := initEnv(t)
		root := initRoot(t)
		initWrite(t, root, "engineering/README.md", "# Eng\n")
		if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
			t.Fatalf("init: %s", r.stderr)
		}
		check(t, root, env, 1, []finding{
			{"engineering/README.md", "index.readme-drift", "advisory"},
			{"engineering/architecture", "index.folder-unlinked", "error"},
			{"engineering/decisions", "index.folder-unlinked", "error"},
			{"engineering/implementation", "index.folder-unlinked", "error"},
			{"engineering/product", "index.folder-unlinked", "error"},
			{"engineering/reference", "index.folder-unlinked", "error"},
			{"engineering/specs", "index.folder-unlinked", "error"},
		})
	})
	for _, folder := range []string{"getting-started", "guides", "reference", "explanation"} {
		t.Run(folder, func(t *testing.T) {
			env := initEnv(t)
			root := newProject(t, env)
			dir := "docs/" + folder
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(dir), "README.md")); err != nil {
				t.Fatal(err)
			}
			// A page link in the root does not replace a type-folder index.
			initWrite(t, root, dir+"/usage.md", "# Usage\n\n[Full detail](../../engineering/reference/)\n")
			initWrite(t, root, "docs/README.md", "# Docs\n\n[Usage]("+folder+"/usage.md)\n")
			check(t, root, env, 1, []finding{
				{"docs/README.md", "index.readme-drift", "advisory"},
				{dir, "index.folder-unlinked", "error"},
				{dir, "index.readme-missing", "advisory"},
			})
			initWrite(t, root, dir+"/README.md", "# Index\n")
			initWrite(t, root, "docs/README.md", "# Docs\n\n[Type]("+folder+"/README.md)\n")
			check(t, root, env, 1, []finding{
				{"docs/README.md", "index.readme-drift", "advisory"},
				{dir + "/README.md", "index.readme-drift", "advisory"},
				{dir + "/usage.md", "index.page-unlinked", "error"},
			})
			initWrite(t, root, dir+"/README.md", "# Index\n\n[Usage](usage.md)\n")
			// Both directory and explicit README destinations count.
			initWrite(t, root, "docs/README.md", "# Docs\n\n[Type]("+folder+"/)\n")
			check(t, root, env, 0, []finding{
				{"docs/README.md", "index.readme-drift", "advisory"},
				{dir + "/README.md", "index.readme-drift", "advisory"},
			})
		})
	}
	for _, track := range []string{"engineering", "docs"} {
		t.Run(track+" other advisories", func(t *testing.T) {
			env := initEnv(t)
			root := newProject(t, env)
			dir := track + "/other"
			initWrite(t, root, dir+"/handoffs/note.md", "# Note\n")
			check(t, root, env, 0, []finding{
				{dir, "index.folder-unlinked", "advisory"},
				{dir, "index.readme-missing", "advisory"},
			})
			// Init creates the missing index but keeps the track README.
			if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
				t.Fatalf("init: %s", r.stderr)
			}
			check(t, root, env, 0, []finding{{dir, "index.folder-unlinked", "advisory"}})
			// A fresh scaffold renders both indexes with their links.
			root = initRoot(t)
			initWrite(t, root, dir+"/handoffs/note.md", "# Note\n")
			if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
				t.Fatalf("fresh init: %s", r.stderr)
			}
			check(t, root, env, 0, []finding{})
		})
	}
	t.Run("recorded README bytes and missing empty layer", func(t *testing.T) {
		env := initEnv(t)
		root := newProject(t, env)
		rel := "engineering/product/README.md"
		file := filepath.Join(root, filepath.FromSlash(rel))
		original, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		initWrite(t, root, rel, string(original)+"\nA local note.\n")
		check(t, root, env, 0, []finding{{rel, "index.readme-drift", "advisory"}})
		initWrite(t, root, rel, string(original))
		check(t, root, env, 0, []finding{})
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		// Use a folder link so the link checker does not mask the missing index.
		check(t, root, env, 0, []finding{{rel, "index.readme-missing", "advisory"}})
	})
}

type checkPayload struct {
	SchemaVersion int               `json:"schemaVersion"`
	Root          string            `json:"root"`
	Findings      []json.RawMessage `json:"findings"`
	Skipped       []json.RawMessage `json:"skipped"`
	Summary       struct {
		Errors     int `json:"errors"`
		Advisories int `json:"advisories"`
	} `json:"summary"`
}

func TestCheck_CleanProject(t *testing.T) {
	root := checkFixture(t, "clean")

	text := runFrom(t, filepath.Join(root, "engineering", "decisions"), nil, "check")
	if text.exitCode != 0 || text.stdout != "" || text.stderr != "" {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q; want 0 and no output", text.exitCode, text.stdout, text.stderr)
	}

	r := runFrom(t, filepath.Join(root, "engineering"), nil, "check", "--json")
	if r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("check --json: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var p checkPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, r.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Findings == nil || p.Skipped == nil || len(p.Findings) != 0 {
		t.Fatalf("payload = %+v; want schema 1, root %q, empty findings and skipped arrays", p, root)
	}

	verbose := runFrom(t, root, nil, "check", "-v")
	if verbose.exitCode != 0 || !strings.Contains(verbose.stderr, "check: project root "+root) {
		t.Fatalf("check -v: exit=%d stderr=%q", verbose.exitCode, verbose.stderr)
	}
}

func TestCheck_ProjectRootOverride(t *testing.T) {
	root := checkFixture(t, "clean")
	r := runFrom(t, t.TempDir(), nil, "--project-root", root, "check", "--json")
	if r.exitCode != 0 {
		t.Fatalf("exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var p checkPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil || p.Root != root {
		t.Fatalf("payload root = %q (%v), want %q", p.Root, err, root)
	}
}

func TestCheck_Refusals(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		args []string
		code string
		msg  string
	}{
		{name: "no project", dir: t.TempDir(), args: []string{"check"}, code: "not-found.project-root", msg: "no .lds/ folder in "},
		{name: "override without .lds", dir: checkFixture(t, "clean"), args: []string{"--project-root", t.TempDir(), "check"}, code: "not-found.project-root", msg: "--project-root "},
		{name: "bad config", dir: checkFixture(t, "bad-config"), args: []string{"check"}, code: "validation.config", msg: filepath.Join(checkFixture(t, "bad-config"), ".lds", "config.yaml") + ":5: layers.decisions must be skip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := runFrom(t, tt.dir, nil, tt.args...)
			if text.exitCode != 1 || text.stdout != "" || !strings.HasPrefix(text.stderr, "lds: check: ") || !strings.Contains(text.stderr, tt.msg) {
				t.Fatalf("text: exit=%d stdout=%q stderr=%q; want 1, empty stdout, a message with %q", text.exitCode, text.stdout, text.stderr, tt.msg)
			}
			j := runFrom(t, tt.dir, nil, append(tt.args, "--json")...)
			if j.exitCode != 1 || j.stdout != "" {
				t.Fatalf("json: exit=%d stdout=%q", j.exitCode, j.stdout)
			}
			if env := parseErrorEnvelope(t, j.stderr); env.Error.Code != tt.code {
				t.Fatalf("json code = %q, want %q", env.Error.Code, tt.code)
			}
		})
	}
}

// TestCheck_FindingsPresent runs check on a project with broken links: the
// findings stay on stdout, and the run exits 1 with check.findings-present
// (C2.5).
func TestCheck_FindingsPresent(t *testing.T) {
	root := checkFixture(t, "links")

	text := runFrom(t, root, nil, "check")
	if text.exitCode != 1 {
		t.Fatalf("exit=%d stderr=%q; want 1", text.exitCode, text.stderr)
	}
	want := "engineering/product/vision.md:5: error: link.broken: link target not found: nope.md\n"
	if !strings.Contains(text.stdout, want) {
		t.Fatalf("stdout = %q; want a line %q", text.stdout, want)
	}
	if text.stderr != "lds: check: 4 error finding(s) reported; see above\n" {
		t.Fatalf("stderr = %q", text.stderr)
	}

	j := runFrom(t, root, nil, "check", "--json")
	if j.exitCode != 1 {
		t.Fatalf("json exit=%d", j.exitCode)
	}
	var p checkPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	if p.Summary.Errors != 4 || len(p.Findings) != 4 || len(p.Skipped) == 0 {
		t.Fatalf("payload = %+v", p)
	}
	if env := parseErrorEnvelope(t, j.stderr); env.Error.Code != "check.findings-present" {
		t.Fatalf("json code = %q, want check.findings-present", env.Error.Code)
	}
}

// TestCheck_FeaturePage runs check after `lds new behavior`: each # lds:
// guidance line in the .feature page is a content.guidance finding, and
// the behaviors README indexes the page, so no index finding.
func TestCheck_FeaturePage(t *testing.T) {
	env := initEnv(t)
	root := initRoot(t)
	if r := runFrom(t, root, env, "init", "--layer", "behaviors=behavior-gherkin"); r.exitCode != 0 {
		t.Fatalf("init: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	if r := runFrom(t, root, env, "new", "behavior", "Log in", "--date", "2026-12-10"); r.exitCode != 0 {
		t.Fatalf("new: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	page := "engineering/behaviors/log-in.feature"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(page)))
	if err != nil {
		t.Fatal(err)
	}
	guidance := regexp.MustCompile(`^\s*#\s*lds:`)
	var want []int
	for i, line := range strings.Split(string(data), "\n") {
		if guidance.MatchString(line) {
			want = append(want, i+1)
		}
	}
	if len(want) == 0 {
		t.Fatalf("page has no guidance line:\n%s", data)
	}

	r := runFrom(t, root, env, "check", "--json")
	if r.exitCode != 1 {
		t.Fatalf("check: exit=%d stderr=%q; want 1", r.exitCode, r.stderr)
	}
	var p struct {
		Findings []struct {
			Code string `json:"code"`
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, r.stdout)
	}
	var got []int
	for _, f := range p.Findings {
		if f.Code != "content.guidance" || f.Path != page {
			t.Fatalf("finding %+v; want only content.guidance in %s", f, page)
		}
		got = append(got, f.Line)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("guidance lines = %v, want %v", got, want)
	}
}
