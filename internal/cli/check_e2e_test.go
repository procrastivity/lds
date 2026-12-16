package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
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
	for _, tc := range []struct{ folder, kind string }{
		{"getting-started", "getting-started"},
		{"guides", "guide"},
		{"reference", "user-reference"},
		{"explanation", "explanation"},
	} {
		folder := tc.folder
		t.Run(folder, func(t *testing.T) {
			env := initEnv(t)
			root := newProject(t, env)
			dir := "docs/" + folder
			// init creates no README in an empty type folder, so lds new
			// creates and records it. Then the test removes it.
			if r := runFrom(t, root, env, "new", tc.kind, "Usage", "--slug", "usage"); r.exitCode != 0 {
				t.Fatalf("new: %s", r.stderr)
			}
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

// emptyTypeProject returns a project whose docs/guides/ folder holds only
// a recorded, unedited README with the empty index. It is the state that
// an older lds init made for each type folder. The setup adds a guide with
// lds new, deletes the page, and refreshes both indexes with
// lds template update.
func emptyTypeProject(t *testing.T, env []string) string {
	t.Helper()
	root := newProject(t, env)
	if r := runFrom(t, root, env, "new", "guide", "Save logs", "--slug", "save-logs"); r.exitCode != 0 {
		t.Fatalf("new: %s", r.stderr)
	}
	if err := os.Remove(filepath.Join(root, "docs", "guides", "save-logs.md")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"docs/guides/README.md", "docs/README.md"} {
		if r := runFrom(t, root, env, "template", "update", rel); r.exitCode != 0 {
			t.Fatalf("template update %s: exit=%d %s", rel, r.exitCode, r.stderr)
		}
	}
	return root
}

func TestCheck_EmptyTypeAdvisory(t *testing.T) {
	env := initEnv(t)
	root := emptyTypeProject(t, env)
	r := runFrom(t, root, env, "check")
	want := "docs/guides: advisory: layout.empty-type: type folder has no page; run lds check --fix to remove it\n"
	if r.exitCode != 0 || r.stdout != want {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	// Without --fix, check writes nothing.
	if _, err := os.Stat(filepath.Join(root, "docs", "guides", "README.md")); err != nil {
		t.Fatal(err)
	}
}

func TestCheck_FixEmptyType(t *testing.T) {
	env := initEnv(t)
	root := emptyTypeProject(t, env)
	// An edited README of another type folder stays, with a finding that
	// is not fixable.
	initWrite(t, root, "docs/reference/README.md", "# Reference\n\nMy notes.\n")

	r := runFrom(t, root, env, "check", "--fix")
	want := "removed docs/guides/README.md\nremoved docs/guides/\n" +
		"docs/reference: advisory: layout.empty-type: type folder has no page, and its README has no manifest entry; move its text to a page or remove the folder\n"
	if r.exitCode != 0 || r.stdout != want {
		t.Fatalf("check --fix: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "guides")); !os.IsNotExist(err) {
		t.Fatalf("docs/guides remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "reference", "README.md")); err != nil {
		t.Fatalf("edited README: %v", err)
	}
	m, err := os.ReadFile(filepath.Join(root, ".lds", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m), "docs/guides/README.md") {
		t.Fatalf("manifest still records the README:\n%s", m)
	}

	// A fixed project has nothing more to fix.
	if r := runFrom(t, root, env, "check", "--fix"); r.exitCode != 0 || strings.Contains(r.stdout, "removed") || strings.Contains(r.stdout, "docs/guides") {
		t.Fatalf("second check --fix: exit=%d stdout=%q", r.exitCode, r.stdout)
	}
}

func TestCheck_FixEmptyTypeClean(t *testing.T) {
	env := initEnv(t)
	root := emptyTypeProject(t, env)
	if r := runFrom(t, root, env, "check", "--fix"); r.exitCode != 0 || r.stdout != "removed docs/guides/README.md\nremoved docs/guides/\n" {
		t.Fatalf("check --fix: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if r := runFrom(t, root, env, "check"); r.exitCode != 0 || r.stdout != "" {
		t.Fatalf("check: exit=%d stdout=%q", r.exitCode, r.stdout)
	}
	// The README is optional, so init does not make it again.
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 || !strings.Contains(r.stdout, "already current") {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "guides")); !os.IsNotExist(err) {
		t.Fatalf("init made docs/guides again: %v", err)
	}
}

func TestCheck_FixJSON(t *testing.T) {
	env := initEnv(t)
	root := emptyTypeProject(t, env)

	// Without --fix, the report has no fixed list.
	r := runFrom(t, root, env, "check", "--json")
	if r.exitCode != 0 || strings.Contains(r.stdout, `"fixed"`) {
		t.Fatalf("check --json: exit=%d stdout=%q", r.exitCode, r.stdout)
	}

	r = runFrom(t, root, env, "check", "--fix", "--json")
	if r.exitCode != 0 || strings.Count(strings.TrimSpace(r.stdout), "\n") != 0 {
		t.Fatalf("check --fix --json: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	var p struct {
		Findings []json.RawMessage
		Fixed    []struct{ Code, Action, Kind, Path string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatal(err)
	}
	type fx = struct{ Code, Action, Kind, Path string }
	want := []fx{
		{"layout.empty-type", "removed", "file", "docs/guides/README.md"},
		{"layout.empty-type", "removed", "folder", "docs/guides"},
	}
	if !reflect.DeepEqual(p.Fixed, want) || len(p.Findings) != 0 {
		t.Fatalf("fixed = %+v, findings = %s", p.Fixed, p.Findings)
	}
}

func TestCheck_FixMissingTypeReadme(t *testing.T) {
	env := initEnv(t)
	root := emptyTypeProject(t, env)
	// The user deletes the recorded README by hand. The folder is empty.
	if err := os.Remove(filepath.Join(root, "docs", "guides", "README.md")); err != nil {
		t.Fatal(err)
	}
	r := runFrom(t, root, env, "check")
	want := "docs/guides/README.md: advisory: index.readme-missing: recorded README is missing and its type folder has no page; run lds check --fix to drop its entry in .lds/manifest.yaml\n"
	if r.exitCode != 0 || r.stdout != want {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	r = runFrom(t, root, env, "check", "--fix")
	if r.exitCode != 0 || r.stdout != "removed manifest entry of docs/guides/README.md\nremoved docs/guides/\n" {
		t.Fatalf("check --fix: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if r := runFrom(t, root, env, "check"); r.exitCode != 0 || r.stdout != "" {
		t.Fatalf("second check: exit=%d stdout=%q", r.exitCode, r.stdout)
	}
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 || !strings.Contains(r.stdout, "already current") {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
}

func TestCheck_MissingReadmeWithPageStaysPlain(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	if r := runFrom(t, root, env, "new", "guide", "Save logs", "--slug", "save-logs"); r.exitCode != 0 {
		t.Fatal(r.stderr)
	}
	if err := os.Remove(filepath.Join(root, "docs", "guides", "README.md")); err != nil {
		t.Fatal(err)
	}
	r := runFrom(t, root, env, "check")
	if !strings.Contains(r.stdout, "index.readme-missing: folder has no README.md to index its pages") || strings.Contains(r.stdout, "--fix") {
		t.Fatalf("check: stdout=%q", r.stdout)
	}
}

func TestCheck_FixJSONError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file mode does not stop this user from writing")
	}
	env := initEnv(t)
	root := emptyTypeProject(t, env)
	lds := filepath.Join(root, ".lds")
	if err := os.Chmod(lds, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lds, 0o755) })

	r := runFrom(t, root, env, "check", "--fix", "--json")
	if r.exitCode != 4 {
		t.Fatalf("check --fix --json: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout, "removed") {
		t.Fatalf("stdout holds text: %q", r.stdout)
	}
	if r.stdout != "" && !json.Valid([]byte(r.stdout)) {
		t.Fatalf("stdout is not JSON: %q", r.stdout)
	}
}

func TestCheck_FixStaleIndexAfterTemplateUpdate(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	if r := runFrom(t, root, env, "new", "guide", "Save logs", "--slug", "save-logs"); r.exitCode != 0 {
		t.Fatalf("new: %s", r.stderr)
	}
	if err := os.Remove(filepath.Join(root, "docs", "guides", "save-logs.md")); err != nil {
		t.Fatal(err)
	}
	r := runFrom(t, root, env, "check")
	wantMsg := "docs/guides: advisory: layout.empty-type: type folder has no page, but its README index still lists a page; run lds template update docs/guides/README.md docs/README.md, then lds check --fix\n"
	if !strings.Contains(r.stdout, wantMsg) {
		t.Fatalf("check: stdout=%q", r.stdout)
	}
	if r := runFrom(t, root, env, "template", "update", "docs/guides/README.md", "docs/README.md"); r.exitCode != 0 {
		t.Fatalf("template update: %s", r.stderr)
	}
	r = runFrom(t, root, env, "check", "--fix")
	if !strings.Contains(r.stdout, "removed docs/guides/README.md\nremoved docs/guides/\n") {
		t.Fatalf("check --fix: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout, ": error: ") || r.exitCode != 0 {
		t.Fatalf("check --fix leaves an error: exit=%d stdout=%q", r.exitCode, r.stdout)
	}
	if c := runFrom(t, root, env, "check"); c.exitCode != 0 || strings.Contains(c.stdout, ": error: ") ||
		strings.Contains(c.stdout, "link.broken") || strings.Contains(c.stdout, "index.") {
		t.Fatalf("final check: exit=%d stdout=%q", c.exitCode, c.stdout)
	}
	if i := runFrom(t, root, env, "init"); i.exitCode != 0 || i.stdout != "lds init: already current\n" {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q", i.exitCode, i.stdout, i.stderr)
	}
}
