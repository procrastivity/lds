package templates

import (
	"slices"
	"strings"
	"testing"
)

func TestLayers_DisplayOrder(t *testing.T) {
	want := []string{"decisions", "product", "architecture", "specs", "reference", "behaviors", "implementation"}
	if got := Layers(); !slices.Equal(got, want) {
		t.Fatalf("Layers() = %v, want %v", got, want)
	}
}

func TestCatalog(t *testing.T) {
	tests := []struct {
		layer   string
		options []string
		def     string // "" means skip
	}{
		{"decisions", []string{"adr-madr-minimal", "adr-y-statement", "adr-madr-full"}, "adr-madr-minimal"},
		{"product", []string{"prd-lean", "prd-epic-based"}, "prd-lean"},
		{"architecture", []string{"architecture-c4-lite", "architecture-arc42"}, "architecture-c4-lite"},
		{"specs", []string{"spec-feature", "spec-rfc"}, "spec-feature"},
		{"reference", []string{"reference-cli", "reference-config", "reference-error-catalog"}, "reference-cli"},
		{"behaviors", []string{"behavior-gherkin"}, ""},
		{"implementation", []string{"implementation-tech-stack"}, "implementation-tech-stack"},
	}
	for _, tt := range tests {
		t.Run(tt.layer, func(t *testing.T) {
			if got := Options(tt.layer); !slices.Equal(got, tt.options) {
				t.Fatalf("Options = %v, want %v", got, tt.options)
			}
			name, skip := Default(tt.layer)
			if name != tt.def || skip != (tt.def == "") {
				t.Fatalf("Default = %q, %v; want %q", name, skip, tt.def)
			}
			if tt.def != "" && !Known(tt.layer, tt.def) {
				t.Fatalf("the default %q is not Known", tt.def)
			}
			for _, o := range tt.options {
				if !Known(tt.layer, o) {
					t.Fatalf("Known(%q, %q) = false", tt.layer, o)
				}
			}
			if Known(tt.layer, Skip) {
				t.Fatalf("Known(%q, skip) = true; skip is not a template", tt.layer)
			}
		})
	}
}

func TestCatalog_Unknown(t *testing.T) {
	if got := Options("features"); got != nil {
		t.Fatalf("Options(unknown) = %v, want nil", got)
	}
	if name, skip := Default("features"); name != "" || skip {
		t.Fatalf("Default(unknown) = %q, %v", name, skip)
	}
	if Known("features", "behavior-gherkin") {
		t.Fatal("Known accepts an unknown layer")
	}
	if Known("decisions", "prd-lean") {
		t.Fatal("Known accepts another layer's template")
	}
	if Known("decisions", "") {
		t.Fatal("Known accepts an empty name")
	}
}

// Options returns a copy, so a caller cannot change the catalog.
func TestOptions_Copy(t *testing.T) {
	Options("decisions")[0] = "changed"
	if Options("decisions")[0] != "adr-madr-minimal" {
		t.Fatal("Options shares the catalog's slice")
	}
}

// TestUnported pins the page templates that have no file yet: the 14
// layer templates and the 8 fixed templates. Step 4 of the `new` plan
// ports them, so this list shrinks to empty. See
// engineering/implementation/backlog.md, item "Port the page templates".
// When you port one, remove it here.
func TestUnported(t *testing.T) {
	want := []string{
		"adr-madr-minimal", "adr-y-statement", "adr-madr-full",
		"prd-lean", "prd-epic-based",
		"architecture-c4-lite", "architecture-arc42",
		"spec-feature", "spec-rfc",
		"reference-cli", "reference-config", "reference-error-catalog",
		"behavior-gherkin",
		"implementation-tech-stack",
		"product-comparison", "product-roadmap",
		"user-getting-started", "user-guide", "user-explanation", "user-reference",
		"root-readme",
		"appendix",
	}
	if got := Unported(); !slices.Equal(got, want) {
		t.Fatalf("Unported() = %v, want %v", got, want)
	}
	for _, name := range want {
		if Ported(name) {
			t.Fatalf("Ported(%q) = true", name)
		}
	}
}

// TestPages_LayerPartMatchesCatalog keeps the page list's layer part equal
// to the catalog's options, in catalog order.
func TestPages_LayerPartMatchesCatalog(t *testing.T) {
	var options []string
	for _, layer := range Layers() {
		options = append(options, Options(layer)...)
	}
	var names []string
	for _, p := range pages[:len(options)] {
		names = append(names, p.name)
	}
	if !slices.Equal(names, options) {
		t.Fatalf("pages starts with %v, want the catalog options %v", names, options)
	}
	seen := map[string]bool{}
	for _, p := range pages {
		if seen[p.name] {
			t.Fatalf("page template %q is listed twice", p.name)
		}
		seen[p.name] = true
	}
}

// The fixed templates are page templates, but no layer can select them.
func TestKnown_FixedTemplatesNotSelectable(t *testing.T) {
	fixed := []string{
		"product-comparison", "product-roadmap",
		"user-getting-started", "user-guide", "user-explanation", "user-reference",
		"root-readme", "appendix",
	}
	for _, name := range fixed {
		if _, ok := page(name); !ok {
			t.Fatalf("%q is not a page template", name)
		}
		for _, layer := range Layers() {
			if Known(layer, name) {
				t.Fatalf("Known(%q, %q) = true; a fixed template is not selectable", layer, name)
			}
		}
	}
}

func TestAsset_FileNames(t *testing.T) {
	tests := []struct{ name, want string }{
		{"behavior-gherkin", "templates/behavior-gherkin.feature"},
		{"spec-rfc", "templates/spec-rfc.md"},
		{"root-readme", "templates/root-readme.md"},
		{"appendix", "templates/appendix.md"},
		{"readme-decisions", "templates/readme-decisions.md"},
	}
	for _, tt := range tests {
		if got := Asset(tt.name); got != tt.want {
			t.Errorf("Asset(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestKinds_Order(t *testing.T) {
	want := []string{
		"decision", "product", "comparison", "roadmap", "architecture", "spec",
		"reference", "behavior", "implementation", "getting-started", "guide",
		"explanation", "user-reference", "readme", "appendix",
	}
	if got := Kinds(); !slices.Equal(got, want) {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}
}

// TestKind_Table pins each kind's place, file rule and templates (new
// plan, item A) and its vars (items E and G).
func TestKind_Table(t *testing.T) {
	titleDate := []string{"date", "title"}
	tests := []struct {
		kind      string
		place     Place
		folder    string
		ext       string
		naming    Naming
		templates []string
		vars      []string
	}{
		{"decision", PlaceLayer, "decisions", ".md", NamingNumber, []string{"adr-madr-minimal", "adr-y-statement", "adr-madr-full"}, []string{"date", "number", "title"}},
		{"product", PlaceLayer, "product", ".md", NamingSlug, []string{"prd-lean", "prd-epic-based"}, titleDate},
		{"comparison", PlaceLayer, "product", ".md", NamingSlug, []string{"product-comparison"}, titleDate},
		{"roadmap", PlaceLayer, "product", ".md", NamingSlug, []string{"product-roadmap"}, titleDate},
		{"architecture", PlaceLayer, "architecture", ".md", NamingSlug, []string{"architecture-c4-lite", "architecture-arc42"}, titleDate},
		{"spec", PlaceLayer, "specs", ".md", NamingSlug, []string{"spec-feature", "spec-rfc"}, titleDate},
		{"reference", PlaceLayer, "reference", ".md", NamingSlug, []string{"reference-cli", "reference-config", "reference-error-catalog"}, titleDate},
		{"behavior", PlaceLayer, "behaviors", ".feature", NamingSlug, []string{"behavior-gherkin"}, titleDate},
		{"implementation", PlaceLayer, "implementation", ".md", NamingSlug, []string{"implementation-tech-stack"}, titleDate},
		{"getting-started", PlaceUser, "getting-started", ".md", NamingSlug, []string{"user-getting-started"}, titleDate},
		{"guide", PlaceUser, "guides", ".md", NamingSlug, []string{"user-guide"}, titleDate},
		{"explanation", PlaceUser, "explanation", ".md", NamingSlug, []string{"user-explanation"}, titleDate},
		{"user-reference", PlaceUser, "reference", ".md", NamingSlug, []string{"user-reference"}, titleDate},
		{"readme", PlaceRoot, "", ".md", NamingReadme, []string{"root-readme"}, []string{"documentation", "title"}},
		{"appendix", PlaceAppendix, "", ".md", NamingSlug, []string{"appendix"}, []string{"date", "parent", "parent_title", "title"}},
	}
	if len(tests) != len(Kinds()) {
		t.Fatalf("the test has %d kinds, Kinds() has %d", len(tests), len(Kinds()))
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			k, ok := Kind(tt.kind)
			if !ok {
				t.Fatal("Kind: not found")
			}
			if k.Name != tt.kind || k.Place != tt.place || k.Folder != tt.folder || k.Ext != tt.ext || k.Naming != tt.naming {
				t.Fatalf("Kind = %+v", k)
			}
			if got := ForKind(tt.kind); !slices.Equal(got, tt.templates) {
				t.Fatalf("ForKind = %v, want %v", got, tt.templates)
			}
			if !slices.Equal(k.Vars, tt.vars) {
				t.Fatalf("Vars = %v, want %v", k.Vars, tt.vars)
			}
		})
	}
}

// TestKind_Consistent checks the kind table against the catalog, the
// layers and UserFolders.
func TestKind_Consistent(t *testing.T) {
	for _, name := range Kinds() {
		k, _ := Kind(name)
		if !slices.Contains(k.Vars, VarTitle) {
			t.Errorf("%s: no %s var", name, VarTitle)
		}
		if !slices.IsSorted(k.Vars) {
			t.Errorf("%s: Vars %v are not sorted", name, k.Vars)
		}
		switch k.Place {
		case PlaceLayer:
			if !slices.Contains(Layers(), k.Folder) {
				t.Errorf("%s: layer %q is not in Layers()", name, k.Folder)
			}
		case PlaceUser:
			if !slices.ContainsFunc(UserFolders, func(f struct{ Folder, Var string }) bool { return f.Folder == k.Folder }) {
				t.Errorf("%s: folder %q is not in UserFolders", name, k.Folder)
			}
			if k.Template == "" {
				t.Errorf("%s: a user kind needs a fixed template", name)
			}
		default:
			if k.Folder != "" || k.Template == "" {
				t.Errorf("%s: Folder %q, Template %q", name, k.Folder, k.Template)
			}
		}
		templates := ForKind(name)
		if len(templates) == 0 {
			t.Errorf("%s: no templates", name)
		}
		for _, tmpl := range templates {
			if _, ok := page(tmpl); !ok {
				t.Errorf("%s: template %q is not in the catalog", name, tmpl)
			}
			if !strings.HasSuffix(Asset(tmpl), k.Ext) {
				t.Errorf("%s: template %q has asset %q, want the extension %s", name, tmpl, Asset(tmpl), k.Ext)
			}
		}
	}
}

// Every page template belongs to at least one kind.
func TestKind_CoversEveryPageTemplate(t *testing.T) {
	used := map[string]bool{}
	for _, name := range Kinds() {
		for _, tmpl := range ForKind(name) {
			used[tmpl] = true
		}
	}
	for _, p := range pages {
		if !used[p.name] {
			t.Errorf("page template %q has no kind", p.name)
		}
	}
}

func TestKind_Unknown(t *testing.T) {
	for _, name := range []string{"", "decisions", "adr", "page"} {
		if _, ok := Kind(name); ok {
			t.Errorf("Kind(%q) found a kind", name)
		}
		if got := ForKind(name); got != nil {
			t.Errorf("ForKind(%q) = %v, want nil", name, got)
		}
	}
}

// Kind and Kinds return copies, so a caller cannot change the table.
func TestKind_Copy(t *testing.T) {
	k, _ := Kind("decision")
	k.Vars[0] = "changed"
	Kinds()[0] = "changed"
	ForKind("comparison")[0] = "changed"
	k, _ = Kind("decision")
	if k.Vars[0] != VarDate || Kinds()[0] != "decision" || ForKind("comparison")[0] != "product-comparison" {
		t.Fatal("the kind table is shared with a caller")
	}
}

func TestPorted_ChecksTheAssetFile(t *testing.T) {
	// A README template is not a page template, but it shows that Ported
	// finds an embedded templates/<name>.md file.
	if !Ported("readme-decisions") {
		t.Fatal("Ported(readme-decisions) = false")
	}
}
