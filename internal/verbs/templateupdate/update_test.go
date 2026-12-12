package templateupdate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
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
