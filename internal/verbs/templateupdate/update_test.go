package templateupdate

import (
	"os"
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

// oldUserReadme is the sha256 of the readme-user.md version that has no
// {{other}} variable.
const oldUserReadme = "616a10c402aae45fe35ecb3b9b6e3dcd7be3f61838cc8000a736523969ec4e12"

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// oldProject runs lds init, then puts the user README back to what the
// version with the old template wrote.
func oldProject(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initverb.Run(root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
	sr, err := safefs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := scaffold.LoadManifest(sr, "test")
	if err != nil {
		t.Fatal(err)
	}
	var e project.Entry
	for _, f := range m.Files {
		if f.Path == "docs/README.md" {
			e = f
		}
	}
	old, ok := templates.ByHash(oldUserReadme)
	if !ok {
		t.Fatal("the history has no old readme-user.md")
	}
	delete(e.Vars, templates.VarOther)
	delete(e.Vars, templates.VarStay)
	out, err := templates.Render(old, e.Vars)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "docs/README.md", string(out))
	e.Template = project.HashPrefix + oldUserReadme
	e.Rendered = project.HashPrefix + templates.Hash(out)
	m.Merge([]project.Entry{e})
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, project.ManifestFile, string(data))
	return root
}

func TestRun_UserReadmeWithoutOther(t *testing.T) {
	root := oldProject(t)
	write(t, root, "docs/other/handoffs/x.md", "# X\n")
	res, err := Run(root, "", []string{"docs/README.md"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages[0].Status != "updated" {
		t.Fatalf("status = %q, want updated", res.Pages[0].Status)
	}
	data, err := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[other files](other/)") {
		t.Fatalf("the README does not link other/:\n%s", data)
	}
	// A second run finds the page current.
	res, err = Run(root, "", []string{"docs/README.md"}, Options{})
	if err != nil || res.Pages[0].Status != "current" {
		t.Fatalf("second run = %+v, %v; want current", res, err)
	}
}

func TestRun_UserReadmeWithoutOtherNoPages(t *testing.T) {
	root := oldProject(t)
	if _, err := Run(root, "", []string{"docs/README.md"}, Options{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if strings.Contains(string(data), "other") {
		t.Fatalf("the README mentions other/ with no pages there:\n%s", data)
	}
}

func TestRun_UserReadmeExplicitVariables(t *testing.T) {
	root := oldProject(t)
	if _, err := Run(root, "", []string{"docs/README.md"}, Options{}); err != nil {
		t.Fatal(err)
	}
	write(t, root, "docs/other/handoffs/x.md", "# X\n")
	// An explicit destination keeps the recorded empty other variable,
	// even though a plain update would now compute a link to other/.
	res, err := Run(root, "", []string{"docs/README.md"}, Options{Template: "templates/readme-user.md"})
	if err != nil || res.Pages[0].Status != "current" {
		t.Fatalf("explicit destination = %+v, %v; want current", res, err)
	}
	write(t, root, "migration.yaml", "version: 1\npages:\n  docs/README.md:\n    set: {other: 'Explicit index text'}\n")
	if _, err := Run(root, "", []string{"docs/README.md"}, Options{MigrationFile: "migration.yaml"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Explicit index text") || strings.Contains(string(data), "[other files](other/)") {
		t.Fatalf("migration did not preserve the explicit index value:\n%s", data)
	}
}

// oldDecisionsReadme is the sha256 of the readme-decisions.md version that
// has no amendment rules.
const oldDecisionsReadme = "873d4c54ac67f07317a6e2e94e9de5fcda54c4b2f4e204a09eddeb09dfd071d3"

// TestRun_DecisionsReadmeFromHistory updates a decisions README that the
// old template rendered, and sets the new authority order by migration.
func TestRun_DecisionsReadmeFromHistory(t *testing.T) {
	root := oldProject(t)
	const decisions, engineering = "engineering/decisions/README.md", "engineering/README.md"
	sr, err := safefs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := scaffold.LoadManifest(sr, "test")
	if err != nil {
		t.Fatal(err)
	}
	old, ok := templates.ByHash(oldDecisionsReadme)
	if !ok {
		t.Fatal("the history has no old readme-decisions.md")
	}
	var e project.Entry
	for _, f := range m.Files {
		if f.Path == decisions {
			e = f
		}
	}
	out, err := templates.Render(old, e.Vars)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, decisions, string(out))
	e.Template = project.HashPrefix + oldDecisionsReadme
	e.Rendered = project.HashPrefix + templates.Hash(out)
	m.Merge([]project.Entry{e})
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, project.ManifestFile, string(data))

	res, err := Run(root, "", []string{decisions}, Options{})
	if err != nil || res.Pages[0].Status != "updated" {
		t.Fatalf("update = %+v, %v; want updated", res, err)
	}
	write(t, root, "migration.yaml", "version: 1\npages:\n  engineering/README.md:\n    set:\n      authority_order: |-\n        1. New order.\n")
	res, err = Run(root, "", []string{engineering}, Options{MigrationFile: "migration.yaml"})
	if err != nil || res.Pages[0].Status != "updated" {
		t.Fatalf("migration = %+v, %v; want updated", res, err)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(decisions)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\n## Change an accepted ADR\n") {
		t.Fatalf("decisions README:\n%s", got)
	}
}

// TestRun_AdoptOldEngineeringReadme puts back an engineering README with
// an earlier text of the authority order and no manifest entry. init must
// record it as it is, with the value that matches, so that check is clean
// and a plain update finds it current. An edited README stays edited.
func TestRun_AdoptOldEngineeringReadme(t *testing.T) {
	const readme = "engineering/README.md"
	tests := []struct {
		name string
		opts initverb.Options
		// value builds the authority order that the README on disk holds.
		value func() string
		// edit is text that a person added to the README.
		edit  string
		match string
	}{
		{name: "retired text", value: func() string { return retiredOrder(false) }, match: scaffold.MatchHistory},
		{name: "retired text with behaviors", opts: initverb.Options{Layers: []string{"behaviors=behavior-gherkin"}}, value: func() string { return retiredOrder(true) }, match: scaffold.MatchHistory},
		{name: "retired text with decisions skipped", opts: initverb.Options{Layers: []string{"decisions=skip"}}, value: func() string { return retiredOrder(false) }, match: scaffold.MatchHistory},
		{name: "text with no link", value: func() string { return templates.AuthorityOrder("", false) }, match: scaffold.MatchHistory},
		{name: "current text", value: func() string { return templates.AuthorityOrder("decisions/README.md", false) }, match: scaffold.MatchCurrent},
		{name: "edited", value: func() string { return retiredOrder(false) }, edit: "\nA note.\n", match: scaffold.MatchEdited},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := initverb.Run(root, tt.opts); err != nil {
				t.Fatal(err)
			}
			sr, err := safefs.New(root)
			if err != nil {
				t.Fatal(err)
			}
			m, _, err := scaffold.LoadManifest(sr, "test")
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(m.Files, func(e project.Entry) bool { return e.Path == readme })
			vars := m.Files[i].Vars
			vars[templates.VarAuthorityOrder] = tt.value()
			tmpl, ok := templates.ByHash(strings.TrimPrefix(m.Files[i].Template, project.HashPrefix))
			if !ok {
				t.Fatal("no engineering template")
			}
			out, err := templates.Render(tmpl, vars)
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, readme, string(out)+tt.edit)
			m.Files = slices.Delete(m.Files, i, i+1)
			data, err := m.Encode()
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, project.ManifestFile, string(data))

			res, err := initverb.Run(root, initverb.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if want := []initverb.Recorded{{Path: readme, Match: tt.match}}; !slices.Equal(res.Recorded, want) {
				t.Fatalf("recorded %+v, want %+v; warnings %q", res.Recorded, want, res.Warnings)
			}
			if tt.match == scaffold.MatchEdited {
				return
			}
			cfg, err := project.LoadConfig(root)
			if err != nil {
				t.Fatal(err)
			}
			report, err := check.Run(&project.Project{Root: root, Config: cfg})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Findings) != 0 {
				t.Errorf("findings: %+v", report.Findings)
			}
			up, err := Run(root, "", []string{readme}, Options{})
			if err != nil || up.Pages[0].Status != "current" {
				t.Fatalf("update = %+v, %v; want current", up, err)
			}
		})
	}
}

// retiredOrder is the authority order as v0.0.7 rendered it.
func retiredOrder(behaviors bool) string {
	return templates.ShippedAuthorityOrders("", behaviors)[0]
}
