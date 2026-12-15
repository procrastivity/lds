package newverb

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
)

// retiredUserReadme is the sha256 of a retired readme-user.md version in
// the history: it links the engineering track with a fixed
// ../engineering/ and has no {{engineering}} variable.
const retiredUserReadme = "e2e533181a38a13f206f0a18477cef1bf9d2a2cb45c06a8ce5e7ea5db8ca2aa6"

// nearestUserReadme is the sha256 of the newest retired readme-user.md
// version: it has every variable of the current one but {{stay}}.
const nearestUserReadme = "e6fbe7cd109fe4d11d6dda8c31532798da834732cb9a02e5258d80e6ec9aa225"

// writeManifest replaces the project's manifest with m.
func writeManifest(t *testing.T, root string, m *project.Manifest) {
	t.Helper()
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, project.ManifestFile, string(data))
}

// setEntry replaces the manifest entry of e.Path with e.
func setEntry(t *testing.T, root string, e project.Entry) {
	t.Helper()
	m := loadManifest(t, root)
	m.Merge([]project.Entry{e})
	writeManifest(t, root, m)
}

func TestRun_IndexUpdated(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	const readme = "engineering/decisions/README.md"
	before := entry(t, loadManifest(t, proj.Root), readme)

	res, err := Run(proj, opts("decision", "Use SQLite"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme != (Readme{Path: readme, Status: ReadmeUpdated}) {
		t.Fatalf("readme = %+v", res.Readme)
	}
	res, err = Run(proj, opts("decision", "Use Go"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme.Status != ReadmeUpdated {
		t.Fatalf("readme = %+v", res.Readme)
	}

	got := read(t, proj.Root, readme)
	wantIndex := "\n- [ADR-0001: Use SQLite](0001-use-sqlite.md)\n- [ADR-0002: Use Go](0002-use-go.md)\n"
	if !strings.HasSuffix(got, wantIndex) {
		t.Fatalf("README:\n%s\nwant it to end with:\n%s", got, wantIndex)
	}
	after := checkRebuild(t, proj.Root, readme)
	if after.Path != before.Path || after.Asset != before.Asset || after.Source != before.Source || after.Template != before.Template {
		t.Fatalf("entry = %+v, want the template of %+v", after, before)
	}
	if want := map[string]string{templates.VarIndex: strings.TrimSpace(wantIndex)}; !maps.Equal(after.Vars, want) {
		t.Fatalf("vars = %q, want %q", after.Vars, want)
	}
	noIndexFindings(t, proj)
}

// noIndexFindings runs check on proj and fails on any index.* finding.
func noIndexFindings(t *testing.T, proj *project.Project) {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if strings.HasPrefix(f.Code, "index.") {
			t.Errorf("%s:%d: %s: %s", f.Path, f.Line, f.Code, f.Message)
		}
	}
}

// TestRun_IndexUserVar checks that a user-track page rebuilds only its
// folder's variable of the user README.
func TestRun_IndexUserVar(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	write(t, proj.Root, "docs/reference/cli.md", "# CLI\n")
	before := entry(t, loadManifest(t, proj.Root), "docs/README.md")

	res, err := Run(proj, opts("guide", "Send logs to a file"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme != (Readme{Path: "docs/README.md", Status: ReadmeUpdated}) {
		t.Fatalf("readme = %+v", res.Readme)
	}
	after := checkRebuild(t, proj.Root, "docs/README.md")
	want := maps.Clone(before.Vars)
	want[templates.VarGuides] = "- [All pages](guides/)\n- [Send logs to a file](guides/send-logs-to-a-file.md)"
	if !maps.Equal(after.Vars, want) {
		t.Fatalf("vars = %q, want %q", after.Vars, want)
	}
	if after.Vars[templates.VarReference] != templates.EmptyIndex {
		t.Fatal("the reference var changed, but its page came after init and the guide is not in it")
	}
}

// staleLabels runs check on proj and returns the index.label-stale
// findings as "path:line: message".
func staleLabels(t *testing.T, proj *project.Project) []string {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range report.Findings {
		if f.Code == "index.label-stale" {
			out = append(out, fmt.Sprintf("%s:%d: %s", f.Path, f.Line, f.Message))
		}
	}
	return out
}

// TestRun_IndexRelabels checks that an index update gives the links in
// the README's other index variables the current page titles as labels,
// and that check reports a label that no write refreshed.
func TestRun_IndexRelabels(t *testing.T) {
	isolate(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "docs/getting-started/first-steps.md", "No heading yet.\n")
	proj := initProject(t, root, initverb.Options{})
	if got := staleLabels(t, proj); len(got) != 0 {
		t.Fatalf("stale labels after init: %q", got)
	}

	write(t, root, "docs/getting-started/first-steps.md", "# First steps\n")
	want := []string{
		`docs/README.md:15: index label "first-steps.md" of getting-started/first-steps.md differs from the page title "First steps"; run lds template update docs/README.md`,
		`docs/getting-started/README.md:3: index label "first-steps.md" of first-steps.md differs from the page title "First steps"; run lds template update docs/getting-started/README.md`,
	}
	if got := staleLabels(t, proj); !slices.Equal(got, want) {
		t.Fatalf("stale labels:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	before := entry(t, loadManifest(t, root), "docs/README.md")
	if _, err := Run(proj, opts("guide", "Send logs to a file")); err != nil {
		t.Fatal(err)
	}
	after := checkRebuild(t, root, "docs/README.md")
	wantVars := maps.Clone(before.Vars)
	wantVars[templates.VarGuides] = "- [All pages](guides/)\n- [Send logs to a file](guides/send-logs-to-a-file.md)"
	wantVars[templates.VarGettingStarted] = "- [All pages](getting-started/)\n- [First steps](getting-started/first-steps.md)"
	if !maps.Equal(after.Vars, wantVars) {
		t.Fatalf("vars = %q, want %q", after.Vars, wantVars)
	}
	if got := staleLabels(t, proj); !slices.Equal(got, want[1:]) {
		t.Fatalf("stale labels after new:\n%s\nwant:\n%s", strings.Join(got, "\n"), want[1])
	}
}

func TestRun_IndexKept(t *testing.T) {
	isolate(t)
	const (
		readme = "engineering/decisions/README.md"
		page   = "engineering/decisions/0001-use-sqlite.md"
	)
	tests := []struct {
		name    string
		setup   func(t *testing.T, root string)
		status  string
		warning string
	}{
		{
			name: "hand-edited", status: ReadmeKeptModified,
			setup: func(t *testing.T, root string) {
				write(t, root, readme, read(t, root, readme)+"\nA person's note.\n")
			},
			warning: "kept " + readme + ": it differs from its manifest entry; link " + page + " by hand",
		},
		{
			name: "no entry", status: ReadmeKeptUnmanaged,
			setup: func(t *testing.T, root string) {
				m := loadManifest(t, root)
				m.Files = slices.DeleteFunc(m.Files, func(e project.Entry) bool { return e.Path == readme })
				writeManifest(t, root, m)
			},
			warning: "kept " + readme + ": it has no manifest entry, so lds new does not change it; link " + page + " by hand",
		},
		{
			name: "missing", status: ReadmeMissing,
			setup: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(readme))); err != nil {
					t.Fatal(err)
				}
			},
			warning: readme + " does not exist; run lds init to create it with an index that links " + page,
		},
		{
			name: "vars do not fit the template", status: ReadmeKeptBaseUnknown,
			setup: func(t *testing.T, root string) {
				e := entry(t, loadManifest(t, root), readme)
				e.Vars["extra"] = "x"
				setEntry(t, root, e)
			},
			warning: "kept " + readme + ": its manifest entry's vars and {{index}} do not fit the placeholders of its template (templates/readme-decisions.md, sha256:",
		},
		{
			name: "unknown template version", status: ReadmeKeptBaseUnknown,
			setup: func(t *testing.T, root string) {
				e := entry(t, loadManifest(t, root), readme)
				e.Template = project.HashPrefix + strings.Repeat("0", 64)
				setEntry(t, root, e)
			},
			warning: "kept " + readme + ": the template version that rendered it (templates/readme-decisions.md, sha256:000000000000) is not available from history or retained bases, " +
				"and templates/readme-decisions.md cannot supply that version; link " + page + " by hand",
		},
		{
			name: "symlink", status: ReadmeKeptModified,
			setup: func(t *testing.T, root string) {
				file := filepath.Join(root, filepath.FromSlash(readme))
				target := filepath.Join(t.TempDir(), "README.md")
				if err := os.WriteFile(target, []byte(read(t, root, readme)), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, file); err != nil {
					t.Skip("symlinks unavailable")
				}
			},
			warning: "kept " + readme + ": it is a symlink, and lds new does not follow a symlink on a path that it writes; link " + page + " by hand",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t, initverb.Options{})
			tt.setup(t, proj.Root)
			before := tree(t, proj.Root)
			manifestBefore := loadManifest(t, proj.Root)

			res, err := Run(proj, opts("decision", "Use SQLite"))
			if err != nil {
				t.Fatal(err)
			}
			if res.Readme.Path != readme || res.Readme.Status != tt.status || !strings.HasPrefix(res.Readme.Warning, tt.warning) {
				t.Fatalf("readme = %+v, want %s with %q", res.Readme, tt.status, tt.warning)
			}
			after := tree(t, proj.Root)
			if after[readme] != before[readme] {
				t.Fatal("the README changed")
			}
			if after[page] == "" {
				t.Fatal("no page")
			}
			checkRebuild(t, proj.Root, page)
			m := loadManifest(t, proj.Root)
			if len(m.Files) != len(manifestBefore.Files)+1 {
				t.Fatalf("%d entries, want %d", len(m.Files), len(manifestBefore.Files)+1)
			}
			for _, e := range manifestBefore.Files {
				if !project.EqualEntry(entry(t, m, e.Path), e) {
					t.Errorf("entry %s changed", e.Path)
				}
			}
		})
	}
}

// TestRun_IndexRetiredTemplate checks a README rendered from a retired
// template version: new renders it with that version, not the current
// one, and the entry keeps the old hash.
func TestRun_IndexRetiredTemplate(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	old, ok := templates.ByHash(retiredUserReadme)
	if !ok {
		t.Fatal("the history has no retired readme-user.md")
	}
	e := entry(t, loadManifest(t, proj.Root), "docs/README.md")
	delete(e.Vars, templates.VarEngineering)
	delete(e.Vars, templates.VarOther)
	delete(e.Vars, templates.VarStay)
	out, err := templates.Render(old, e.Vars)
	if err != nil {
		t.Fatal(err)
	}
	write(t, proj.Root, "docs/README.md", string(out))
	e.Template = project.HashPrefix + retiredUserReadme
	e.Rendered = project.HashPrefix + templates.Hash(out)
	setEntry(t, proj.Root, e)

	res, err := Run(proj, opts("guide", "Send logs to a file"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme.Status != ReadmeUpdated {
		t.Fatalf("readme = %+v", res.Readme)
	}
	after := checkRebuild(t, proj.Root, "docs/README.md")
	if after.Template != project.HashPrefix+retiredUserReadme {
		t.Fatalf("template = %s, want the retired version", after.Template)
	}
	if _, ok := after.Vars[templates.VarEngineering]; ok {
		t.Fatal("the vars hold {{engineering}}, which only the current template takes")
	}
	want := maps.Clone(e.Vars)
	want[templates.VarGuides] = "- [All pages](guides/)\n- [Send logs to a file](guides/send-logs-to-a-file.md)"
	wantOut, err := templates.Render(old, want)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, proj.Root, "docs/README.md"); got != string(wantOut) {
		t.Fatalf("README:\n%s\nwant:\n%s", got, wantOut)
	}
}

// TestRun_IndexOverride checks a README rendered from a project override:
// new keeps using the retained template after the override changes, but
// keeps the README unchanged when that retained base is corrupt.
func TestRun_IndexOverride(t *testing.T) {
	isolate(t)
	const (
		readme   = "engineering/decisions/README.md"
		override = ".lds/assets/templates/readme-decisions.md"
	)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, override, "# Our decisions\n\n{{index}}\n")
	proj := initProject(t, root, initverb.Options{})
	if e := entry(t, loadManifest(t, root), readme); e.Source != "project" {
		t.Fatalf("source = %s", e.Source)
	}
	// Simulate an entry from before retention existed. A matching live
	// override still works and is retained before the index changes.
	sha := templates.Hash([]byte("# Our decisions\n\n{{index}}\n"))
	if err := os.Remove(filepath.Join(root, project.BasesDir, sha)); err != nil {
		t.Fatal(err)
	}

	res, err := Run(proj, opts("decision", "Use SQLite"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme.Status != ReadmeUpdated {
		t.Fatalf("readme = %+v", res.Readme)
	}
	if got := read(t, root, readme); got != "# Our decisions\n\n- [ADR-0001: Use SQLite](0001-use-sqlite.md)\n" {
		t.Fatalf("README = %q", got)
	}
	e := entry(t, loadManifest(t, root), readme)
	if e.Source != "project" || e.Template != project.HashPrefix+templates.Hash([]byte("# Our decisions\n\n{{index}}\n")) {
		t.Fatalf("entry = %+v", e)
	}

	write(t, root, override, "# Our ADRs\n\n{{index}}\n")
	res, err = Run(proj, opts("decision", "Use Go"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme.Status != ReadmeUpdated || res.Readme.Warning != "" {
		t.Fatalf("readme = %+v", res.Readme)
	}
	if got := read(t, root, readme); got != "# Our decisions\n\n- [ADR-0001: Use SQLite](0001-use-sqlite.md)\n- [ADR-0002: Use Go](0002-use-go.md)\n" {
		t.Fatalf("recorded override not preserved: %q", got)
	}
	if got := entry(t, loadManifest(t, root), readme); got.Template != e.Template {
		t.Fatalf("recorded template changed: %s", got.Template)
	}

	// A live matching override must not conceal corruption of a retained base.
	write(t, root, override, "# Our decisions\n\n{{index}}\n")
	write(t, root, project.BasesDir+"/"+strings.TrimPrefix(e.Template, project.HashPrefix), "corrupt base")
	before := read(t, root, readme)
	res, err = Run(proj, opts("decision", "Keep bases"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Readme.Status != ReadmeKeptBaseUnknown || !strings.Contains(res.Readme.Warning, "is not available") {
		t.Fatalf("readme = %+v", res.Readme)
	}
	if read(t, root, readme) != before {
		t.Fatal("the README changed")
	}
}

// TestRun_IndexCurrent checks the current status: a second update of the
// same folder, with no new page, does not write the README.
func TestRun_IndexCurrent(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	if _, err := Run(proj, opts("spec", "Login")); err != nil {
		t.Fatal(err)
	}
	root, err := safefs.New(proj.Root)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		t.Fatal(err)
	}
	r, f, ok := scaffold.IndexOf(scaffold.Readmes(root, proj.Config), "engineering/specs")
	if !ok {
		t.Fatal("no README indexes engineering/specs")
	}
	u, err := scaffold.UpdateIndex(root, verb, m, r, f, "engineering/specs/login.md")
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != ReadmeCurrent || u.Warning != "" {
		t.Fatalf("update = %+v", u)
	}
}

// TestRun_InitStaysCurrent checks that init finds nothing to do after new
// updated the READMEs.
func TestRun_InitStaysCurrent(t *testing.T) {
	isolate(t)
	proj := newProject(t, withGherkin)
	for _, o := range []Options{
		opts("decision", "Use SQLite"), opts("decision", "Use Go"), opts("guide", "Send logs to a file"),
		opts("spec", "Login"), opts("behavior", "Log in"), opts("user-reference", "CLI"),
	} {
		res, err := Run(proj, o)
		if err != nil {
			t.Fatal(err)
		}
		if res.Readme.Status != ReadmeUpdated {
			t.Fatalf("%s: readme = %+v", o.Kind, res.Readme)
		}
	}
	res, err := initverb.Run(proj.Root, withGherkin)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != initverb.StatusCurrent || res.Manifest != initverb.StatusCurrent || len(res.Created) != 0 {
		t.Fatalf("init = %+v", res)
	}
	noIndexFindings(t, proj)
	if got := read(t, proj.Root, "engineering/behaviors/README.md"); !strings.HasSuffix(got, "\n- [Log in](log-in.feature)\n") {
		t.Fatalf("behaviors README:\n%s", got)
	}
}

// TestRun_ReadmeWriteFails checks a README write that fails after the
// page exists: the error names the page, and the manifest records the
// page but keeps the README's old entry, which still matches the file.
func TestRun_ReadmeWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	isolate(t)
	proj := newProject(t, initverb.Options{})
	before := entry(t, loadManifest(t, proj.Root), "docs/README.md")
	readmeBefore := read(t, proj.Root, "docs/README.md")
	docs := filepath.Join(proj.Root, "docs")
	if err := os.MkdirAll(filepath.Join(docs, "guides"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(docs, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(docs, 0o755) })
	_, err := Run(proj, opts("guide", "Send logs to a file"))
	if err == nil || !strings.Contains(err.Error(), "writing docs/README.md") ||
		!strings.Contains(err.Error(), "created before the failure: docs/guides/send-logs-to-a-file.md") {
		t.Fatalf("Run = %v", err)
	}
	if read(t, proj.Root, "docs/README.md") != readmeBefore {
		t.Fatal("the README changed")
	}
	m := loadManifest(t, proj.Root)
	if !project.EqualEntry(entry(t, m, "docs/README.md"), before) {
		t.Fatal("the README entry changed")
	}
	checkRebuild(t, proj.Root, "docs/guides/send-logs-to-a-file.md")
}

// dropLDS removes the project's .lds/ folder, as an adoption starts.
func dropLDS(t *testing.T, root string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, project.MarkerDir)); err != nil {
		t.Fatal(err)
	}
}

// TestRun_IndexAdopted checks that init records the READMEs of a tree
// that lost its .lds/ with the entries that they had, leaves the pages
// unrecorded, and that new then updates an index.
func TestRun_IndexAdopted(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	if _, err := Run(proj, opts("decision", "Use SQLite")); err != nil {
		t.Fatal(err)
	}
	before := loadManifest(t, proj.Root)
	dropLDS(t, proj.Root)

	res, err := initverb.Run(proj.Root, initverb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 3 || len(res.Warnings) != 0 {
		t.Fatalf("init = %+v", res)
	}
	m := loadManifest(t, proj.Root)
	var readmes []string
	for _, e := range before.Files {
		if path.Base(e.Path) == scaffold.ReadmeName {
			readmes = append(readmes, e.Path)
			if !project.EqualEntry(entry(t, m, e.Path), e) {
				t.Errorf("entry %s = %+v, want %+v", e.Path, entry(t, m, e.Path), e)
			}
		}
	}
	if len(m.Files) != len(readmes) {
		t.Fatalf("%d entries, want the %d READMEs only", len(m.Files), len(readmes))
	}
	var recorded []string
	for _, r := range res.Recorded {
		if r.Match != scaffold.MatchCurrent {
			t.Errorf("%s: match %s", r.Path, r.Match)
		}
		recorded = append(recorded, r.Path)
	}
	if !slices.Equal(recorded, readmes) {
		t.Fatalf("recorded %q, want %q", recorded, readmes)
	}

	proj = open(t, proj.Root)
	got, err := Run(proj, opts("decision", "Use Go"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Readme.Status != ReadmeUpdated {
		t.Fatalf("readme = %+v", got.Readme)
	}
	noIndexFindings(t, proj)
	again, err := initverb.Run(proj.Root, initverb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != initverb.StatusCurrent || len(again.Recorded) != 0 {
		t.Fatalf("second init = %+v", again)
	}
}

// TestRun_IndexAdoptedHistory checks that init records a README that an
// earlier template version rendered with that version, so new updates its
// index with it.
func TestRun_IndexAdoptedHistory(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	const readme = "docs/README.md"
	cur := entry(t, loadManifest(t, proj.Root), readme)
	tmpl, ok := templates.ByHash(retiredUserReadme)
	if !ok {
		t.Fatal("no retired user README")
	}
	names, err := templates.Placeholders(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{}
	for _, n := range names {
		vars[n] = cur.Vars[n]
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		t.Fatal(err)
	}
	write(t, proj.Root, readme, string(out))
	dropLDS(t, proj.Root)

	res, err := initverb.Run(proj.Root, initverb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Recorded, initverb.Recorded{Path: readme, Match: scaffold.MatchHistory}) {
		t.Fatalf("recorded = %+v", res.Recorded)
	}
	// Three retired versions render these bytes. Init records the one
	// nearest to the current template: it lacks only {{stay}}.
	adopted := checkRebuild(t, proj.Root, readme)
	if adopted.Template != project.HashPrefix+nearestUserReadme {
		t.Fatalf("entry template %s, want the nearest retired one %s", adopted.Template, nearestUserReadme)
	}

	proj = open(t, proj.Root)
	got, err := Run(proj, opts("guide", "Send logs to a file"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Readme != (Readme{Path: readme, Status: ReadmeUpdated}) {
		t.Fatalf("readme = %+v", got.Readme)
	}
	if e := checkRebuild(t, proj.Root, readme); e.Template != adopted.Template {
		t.Fatalf("new changed the template to %s", e.Template)
	}
}
