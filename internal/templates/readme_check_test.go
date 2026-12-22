package templates_test

import (
	"os"
	"path"
	"path/filepath"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
)

// allLayers uses every layer, behaviors included, and both tracks, so
// every README template is rendered and checked.
const allLayers = `version: 1
tracks:
  engineering: engineering
  user: docs
layers:
  decisions:      {template: adr-madr-minimal}
  product:        {template: prd-lean}
  architecture:   {template: architecture-c4-lite}
  specs:          {template: spec-feature}
  reference:      {template: reference-cli}
  behaviors:      {template: behavior-gherkin}
  implementation: {template: implementation-tech-stack}
`

// samplePages has one page for each layer folder and for two of the four
// user folders, so the tree has full and empty indexes.
var samplePages = map[string]struct{ file, body string }{
	"decisions":      {"0001-use-lds.md", "# Use LDS\n\n**Status**: accepted\n"},
	"product":        {"vision.md", "# Vision\n"},
	"architecture":   {"overview.md", "# Overview\n"},
	"specs":          {"login.md", "# Login\n"},
	"reference":      {"cli.md", "# CLI\n"},
	"behaviors":      {"login.md", "# Login scenarios\n"},
	"implementation": {"tech-stack.md", "# Tech stack\n"},
}

var sampleUserPages = map[string]struct{ file, body string }{
	"getting-started": {"install.md", "# Install\n"},
	"reference":       {"cli.md", "# CLI\n\n**Full detail**: [engineering/reference/cli.md](../../engineering/reference/cli.md)\n"},
}

func write(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func render(t *testing.T, r templates.Readme, vars map[string]string) []byte {
	t.Helper()
	tmpl, err := rootassets.FS.ReadFile(r.Asset)
	if err != nil {
		t.Fatal(err)
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		t.Fatalf("%s: %v", r.Asset, err)
	}
	return out
}

// TestReadmes_PassCheck renders every README template into a project
// tree, as init will, and runs lds check on it: the rendered READMEs must
// give no finding at all.
func TestReadmes_PassCheck(t *testing.T) {
	for _, withPages := range []bool{true, false} {
		name := "empty folders"
		if withPages {
			name = "with pages"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, project.ConfigFile, []byte(allLayers))

			var layers []templates.Entry
			for _, layer := range templates.Layers() {
				dir := path.Join("engineering", layer)
				var index []templates.Entry
				if p, ok := samplePages[layer]; ok && withPages {
					write(t, root, path.Join(dir, p.file), []byte(p.body))
					index = append(index, templates.Entry{File: p.file, Title: p.file})
				}
				r, ok := templates.LayerReadme(layer)
				if !ok {
					t.Fatalf("no README for layer %s", layer)
				}
				write(t, root, path.Join(dir, "README.md"), render(t, r, map[string]string{templates.VarIndex: templates.Index(index)}))
				layers = append(layers, templates.Entry{File: layer + "/", Title: layer})
			}
			write(t, root, "engineering/README.md", render(t, templates.EngineeringReadme(),
				map[string]string{
					templates.VarLayers:         templates.LayerList(layers),
					templates.VarAuthorityOrder: templates.AuthorityOrder("decisions/README.md", true),
				}))

			vars := map[string]string{templates.VarEngineering: "../engineering/", templates.VarOther: "", templates.VarStay: ""}
			for _, f := range templates.UserFolders {
				var index []templates.Entry
				var typeIndex []templates.Entry
				if p, ok := sampleUserPages[f.Folder]; ok && withPages {
					rel := path.Join(f.Folder, p.file)
					write(t, root, path.Join("docs", rel), []byte(p.body))
					index = append(index, templates.Entry{File: rel, Title: p.file})
					index = append(index, templates.Entry{File: f.Folder + "/", Title: "All pages"})
					typeIndex = append(typeIndex, templates.Entry{File: p.file, Title: p.file})
				}
				write(t, root, path.Join("docs", f.Folder, "README.md"), render(t, templates.UserTypeReadme(),
					map[string]string{templates.VarTitle: f.Folder, templates.VarIndex: templates.Index(typeIndex)}))
				vars[f.Var] = templates.Index(index)
			}
			write(t, root, "docs/README.md", render(t, templates.UserReadme(), vars))

			cfg, err := project.LoadConfig(root)
			if err != nil {
				t.Fatal(err)
			}
			report, err := check.Run(&project.Project{Root: root, Config: cfg})
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range report.Findings {
				if f.Code == "layout.empty-type" {
					continue // the test renders the README of an empty type folder on purpose
				}
				t.Errorf("%s:%d: %s: %s: %s", f.Path, f.Line, f.Severity, f.Code, f.Message)
			}
			if len(report.Skipped) != 0 {
				t.Errorf("skipped: %+v", report.Skipped)
			}
		})
	}
}
