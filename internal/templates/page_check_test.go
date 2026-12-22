package templates_test

import (
	"bytes"
	"path"
	"slices"
	"strings"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
)

// sampleVars holds one sample value for each page-template variable. A
// kind takes only its own vars from it (Render rejects unused vars). The
// ADR number is 0001, so check finds no ADR number gap in the tree. The
// appendix's parent is the sample parent page, and the root README's
// documentation list links both track folders of the test tree.
var sampleVars = map[string]string{
	templates.VarTitle:         "Use SQLite",
	templates.VarDate:          "2026-12-10",
	templates.VarNumber:        "0001",
	templates.VarParent:        "../../" + parentBase + ".md",
	templates.VarParentTitle:   parentTitle,
	templates.VarDocumentation: "- [User documentation](docs/)\n- [Engineering documentation](engineering/)",
}

// sampleSlug is the slug of the sample title.
const sampleSlug = "use-sqlite"

// The sample parent page of an appendix: a page in the parentLayer folder,
// with the file name parentBase.md and the H1 parentTitle.
const (
	parentLayer = "specs"
	parentBase  = "login"
	parentTitle = "Login"
)

// allowedFindings are the finding codes that a freshly rendered page may
// give: the guidance comments and TODO: stubs that a writer replaces. A
// user reference page has no link into the engineering reference until a
// writer adds it.
func allowedFindings(kind string) []string {
	allowed := []string{"content.guidance", "content.todo"}
	if kind == "user-reference" {
		allowed = append(allowed, "user-reference.no-engineering-link")
	}
	return allowed
}

// pageTemplate is one ported page template and the kind that renders it.
type pageTemplate struct {
	kind templates.KindInfo
	name string
}

// pageTemplates lists each page template with its kind, in the kind
// order. A layer template belongs to its layer's kind; a fixed template
// belongs to its one kind. Every page template has a file: step 4 of the
// new plan ported them all, so an unported one fails the test.
func pageTemplates(t *testing.T) []pageTemplate {
	t.Helper()
	var out []pageTemplate
	for _, name := range templates.Kinds() {
		k, ok := templates.Kind(name)
		if !ok {
			t.Fatalf("Kind(%q): not found", name)
		}
		for _, tmpl := range templates.ForKind(name) {
			if !templates.Ported(tmpl) {
				t.Fatalf("page template %s of kind %s has no file at %s", tmpl, name, templates.Asset(tmpl))
			}
			out = append(out, pageTemplate{kind: k, name: tmpl})
		}
	}
	return out
}

// kindVars returns the sample values of the vars that kind gives.
func kindVars(t *testing.T, k templates.KindInfo) map[string]string {
	t.Helper()
	vars := map[string]string{}
	for _, v := range k.Vars {
		value, ok := sampleVars[v]
		if !ok {
			t.Fatalf("no sample value for var %q of kind %s", v, k.Name)
		}
		vars[v] = value
	}
	return vars
}

// TestPageTemplates_PassCheck renders every page template with sample
// vars, as `lds new` will, and runs lds check on a full project tree that
// holds the page where `new` puts it. A folder page has a folder README
// that links it, the root README is the project's README.md, and an
// appendix has a parent page that links it. Only the findings that a
// writer clears are allowed, and each Markdown template must give at
// least one content.guidance finding. The test also pins each template's
// placeholders to its kind's vars (new plan, item E).
func TestPageTemplates_PassCheck(t *testing.T) {
	all := pageTemplates(t)
	if len(all) == 0 {
		t.Fatal("no page template")
	}
	for _, pt := range all {
		t.Run(pt.name, func(t *testing.T) {
			tmpl, err := rootassets.FS.ReadFile(templates.Asset(pt.name))
			if err != nil {
				t.Fatal(err)
			}
			names, err := templates.Placeholders(tmpl)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(names, pt.kind.Vars) {
				t.Fatalf("placeholders %v, want the %s kind's vars %v", names, pt.kind.Name, pt.kind.Vars)
			}
			vars := kindVars(t, pt.kind)
			page, err := templates.Render(tmpl, vars)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range pt.kind.Vars {
				if !bytes.Contains(page, []byte(vars[v])) {
					t.Errorf("the rendered page does not hold the %s value %q", v, vars[v])
				}
			}

			switch pt.kind.Ext {
			case ".md":
				checkRenderedPage(t, pt, page)
			case ".feature":
				// check scans only .md files (backlog: "check scans
				// .feature files"), so only the placeholder and render
				// steps above apply to a Gherkin template.
			default:
				t.Fatalf("kind %s has the unknown extension %q", pt.kind.Name, pt.kind.Ext)
			}
		})
	}
}

// checkRenderedPage writes page into a project tree with every layer and
// both tracks, where `lds new` puts it, links it from its folder README or
// its parent page, and runs check on the tree.
func checkRenderedPage(t *testing.T, pt pageTemplate, page []byte) {
	t.Helper()
	root := t.TempDir()
	write(t, root, project.ConfigFile, []byte(allLayers))

	file := sampleSlug + pt.kind.Ext
	if pt.kind.Naming == templates.NamingNumber {
		file = sampleVars[templates.VarNumber] + "-" + file
	}

	var pagePath string
	var layers []templates.Entry
	for _, layer := range templates.Layers() {
		dir := path.Join("engineering", layer)
		var index []templates.Entry
		if pt.kind.Place == templates.PlaceLayer && pt.kind.Folder == layer {
			pagePath = path.Join(dir, file)
			index = append(index, templates.Entry{File: file, Title: sampleVars[templates.VarTitle]})
		}
		if pt.kind.Place == templates.PlaceAppendix && layer == parentLayer {
			pagePath = writeAppendixParent(t, root, dir, file)
			index = append(index, templates.Entry{File: parentBase + ".md", Title: parentTitle})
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

	userVars := map[string]string{templates.VarEngineering: "../engineering/", templates.VarOther: "", templates.VarStay: ""}
	for _, f := range templates.UserFolders {
		var index []templates.Entry
		var typeIndex []templates.Entry
		if pt.kind.Place == templates.PlaceUser && pt.kind.Folder == f.Folder {
			rel := path.Join(f.Folder, file)
			pagePath = path.Join("docs", rel)
			index = append(index, templates.Entry{File: rel, Title: sampleVars[templates.VarTitle]})
			index = append(index, templates.Entry{File: f.Folder + "/", Title: "All pages"})
			typeIndex = append(typeIndex, templates.Entry{File: file, Title: sampleVars[templates.VarTitle]})
		}
		// A type folder gets its README with its first page.
		if len(typeIndex) > 0 {
			write(t, root, path.Join("docs", f.Folder, "README.md"), render(t, templates.UserTypeReadme(),
				map[string]string{templates.VarTitle: f.Folder, templates.VarIndex: templates.Index(typeIndex)}))
		}
		userVars[f.Var] = templates.Index(index)
	}
	write(t, root, "docs/README.md", render(t, templates.UserReadme(), userVars))

	if pt.kind.Place == templates.PlaceRoot {
		// check scans the project's README.md, and the documentation
		// list links both track folders.
		pagePath = "README.md"
	}
	if pagePath == "" {
		t.Fatalf("the test cannot place a page of kind %s (place %s)", pt.kind.Name, pt.kind.Place)
	}
	write(t, root, pagePath, page)

	cfg, err := project.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := check.Run(&project.Project{Root: root, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	allowed := allowedFindings(pt.kind.Name)
	guidance := 0
	for _, f := range report.Findings {
		if f.Path == pagePath && f.Code == "content.guidance" {
			guidance++
		}
		if f.Path != pagePath || !slices.Contains(allowed, f.Code) {
			t.Errorf("%s:%d: %s: %s: %s", f.Path, f.Line, f.Severity, f.Code, f.Message)
		}
	}
	if guidance == 0 {
		t.Errorf("%s gives no content.guidance finding; a page template needs guidance", pagePath)
	}
	// A template may keep a fixed external link from its source (arc42's
	// "Based on" line). check does not fetch it, so it is a skip, not a
	// finding. Every other skip fails the test.
	for _, s := range report.Skipped {
		if s.Path != pagePath || s.Code != "link.external" {
			t.Errorf("skipped: %s:%d: %s: %s", s.Path, s.Line, s.Code, s.Reason)
		}
	}
	if !strings.HasPrefix(string(page), "# ") {
		t.Errorf("the rendered page does not start with an H1")
	}
}

// writeAppendixParent writes the sample parent page in the layer folder
// dir, with a link to the appendix file, and returns the appendix's path:
// dir/appendices/<parent base>/file (brief, decision 7). The parent var
// must be the link from the appendix back to the parent page.
func writeAppendixParent(t *testing.T, root, dir, file string) string {
	t.Helper()
	parent := path.Join(dir, parentBase+".md")
	appendix := path.Join(dir, "appendices", parentBase, file)
	if got := path.Join(path.Dir(appendix), sampleVars[templates.VarParent]); got != parent {
		t.Fatalf("the parent var %q leads to %s, want %s", sampleVars[templates.VarParent], got, parent)
	}
	link := path.Join("appendices", parentBase, file)
	write(t, root, parent, []byte("# "+parentTitle+"\n\nThe full detail is in the appendix ["+
		sampleVars[templates.VarTitle]+"]("+link+").\n"))
	return appendix
}
