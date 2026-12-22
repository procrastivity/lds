// Package templates holds lds's template catalog, the README templates'
// names and variables, the {{name}} renderer, and the embedded history of
// every template version lds has shipped.
//
// The template bytes live under assets/templates/, so the asset chain can
// override them. This package does not resolve assets: it only names them,
// and it reads the embedded copy for the history (ByHash).
package templates

import (
	"io/fs"
	"slices"

	rootassets "github.com/procrastivity/lds/assets"
)

// Skip is the selection value for a layer that the project does not use.
// It is not a template name.
const Skip = "skip"

// layerCatalog is one layer's selectable page templates.
type layerCatalog struct {
	layer   string
	options []string // the selectable template names
	def     string   // the default template, or "" when the default is skip
}

// catalog lists the layers in display order (brief, decision 3), with the
// page template names from lds-old and the defaults from init plan item K.
// Only these templates are selectable in the config.
// internal/project keeps its own copy of the layer names, and a test there
// keeps the two equal.
var catalog = []layerCatalog{
	{"decisions", []string{"adr-madr-minimal", "adr-y-statement", "adr-madr-full"}, "adr-madr-minimal"},
	{"product", []string{"prd-lean", "prd-epic-based"}, "prd-lean"},
	{"architecture", []string{"architecture-c4-lite", "architecture-arc42"}, "architecture-c4-lite"},
	{"specs", []string{"spec-feature", "spec-rfc"}, "spec-feature"},
	{"reference", []string{"reference-cli", "reference-config", "reference-error-catalog"}, "reference-cli"},
	{"behaviors", []string{"behavior-gherkin"}, ""},
	{"implementation", []string{"implementation-tech-stack", "implementation-plan"}, "implementation-tech-stack"},
}

// pageTemplate is one page template and its file name under templates/.
type pageTemplate struct {
	name string
	file string
}

// md gives a page template whose file is <name>.md.
func md(name string) pageTemplate {
	return pageTemplate{name, name + ".md"}
}

// pages lists every page template: the layer templates in catalog order,
// then the templates of the kinds with one fixed template (new plan,
// item A). The fixed templates are not selectable in the config. A test
// keeps the layer part equal to the catalog.
var pages = []pageTemplate{
	md("adr-madr-minimal"), md("adr-y-statement"), md("adr-madr-full"),
	md("prd-lean"), md("prd-epic-based"),
	md("architecture-c4-lite"), md("architecture-arc42"),
	md("spec-feature"), md("spec-rfc"),
	md("reference-cli"), md("reference-config"), md("reference-error-catalog"),
	{"behavior-gherkin", "behavior-gherkin.feature"},
	md("implementation-tech-stack"), md("implementation-plan"),
	md("product-comparison"), md("product-roadmap"),
	md("user-getting-started"), md("user-guide"), md("user-explanation"), md("user-reference"),
	md("root-readme"),
	md("appendix"),
}

func page(name string) (pageTemplate, bool) {
	for _, p := range pages {
		if p.name == name {
			return p, true
		}
	}
	return pageTemplate{}, false
}

func lookup(layer string) (layerCatalog, bool) {
	for _, c := range catalog {
		if c.layer == layer {
			return c, true
		}
	}
	return layerCatalog{}, false
}

// Layers returns the seven layer names in display order.
func Layers() []string {
	out := make([]string, len(catalog))
	for i, c := range catalog {
		out[i] = c.layer
	}
	return out
}

// Options returns the selectable template names for layer, in catalog
// order, or nil for an unknown layer. Skip is not in the list.
func Options(layer string) []string {
	c, ok := lookup(layer)
	if !ok {
		return nil
	}
	return slices.Clone(c.options)
}

// Default returns layer's default selection: a template name with skip
// false, or "" with skip true. An unknown layer returns "" and false.
func Default(layer string) (name string, skip bool) {
	c, ok := lookup(layer)
	if !ok {
		return "", false
	}
	return c.def, c.def == ""
}

// Known reports whether name is a selectable template for layer. Skip is
// not a template, so Known(layer, Skip) is false.
func Known(layer, name string) bool {
	c, ok := lookup(layer)
	return ok && slices.Contains(c.options, name)
}

// Asset returns the asset name of a page template: templates/ and the
// template's file name. behavior-gherkin is a .feature file. Every other
// page template is a .md file. A name that is not a page template, such as
// a README template, also gets templates/<name>.md.
func Asset(name string) string {
	if p, ok := page(name); ok {
		return "templates/" + p.file
	}
	return "templates/" + name + ".md"
}

// Ported reports whether the page template name has a file in the
// embedded asset tree, at Asset(name).
func Ported(name string) bool {
	info, err := fs.Stat(rootassets.FS, Asset(name))
	return err == nil && info.Mode().IsRegular()
}

// Unported returns the page template names that have no template file
// yet. The order is the layer templates in catalog order, then the fixed
// templates. Step 4 of the `new` plan ported them all, so the list is
// empty.
func Unported() []string {
	var out []string
	for _, p := range pages {
		if !Ported(p.name) {
			out = append(out, p.name)
		}
	}
	return out
}

// Variable names of the page templates (new plan, items E and G).
const (
	VarTitle = "title"
	VarDate  = "date"
	// VarNumber is the four-digit ADR number of a decision.
	VarNumber = "number"
	// VarParent is the link from an appendix to its parent page.
	VarParent = "parent"
	// VarParentTitle is the title of an appendix's parent page.
	VarParentTitle = "parent_title"
	// VarDocumentation is the root README's list of links, one for each
	// track that exists.
	VarDocumentation = "documentation"
)

// Place tells where a kind's page goes.
type Place string

// The places of a page.
const (
	// PlaceLayer is an engineering layer folder. KindInfo.Folder names the
	// layer. The verb finds the folder with Config.LayerDir.
	PlaceLayer Place = "layer"
	// PlaceUser is a folder of the user track. KindInfo.Folder names it,
	// as UserFolders does.
	PlaceUser Place = "user"
	// PlaceRoot is the project root.
	PlaceRoot Place = "root"
	// PlaceAppendix is the appendices folder of a layer page:
	// <layer>/appendices/<page-base>/. The parent page gives the layer.
	PlaceAppendix Place = "appendix"
)

// Naming tells how a kind's file name is made.
type Naming string

// The naming rules of a page file (new plan, items A to C).
const (
	// NamingSlug is <slug><ext>.
	NamingSlug Naming = "slug"
	// NamingNumber is NNNN-<slug><ext>: the next ADR number, then the slug.
	NamingNumber Naming = "number"
	// NamingReadme is the fixed name README.md.
	NamingReadme Naming = "readme"
)

// KindInfo describes one kind of `lds new` (new plan, item A).
type KindInfo struct {
	// Name is the kind's name, a singular noun.
	Name string
	// Place tells where the page goes.
	Place Place
	// Folder is the layer name for PlaceLayer, the user-track folder for
	// PlaceUser, and "" for the other places.
	Folder string
	// Ext is the page file's extension: ".feature" or ".md".
	Ext string
	// Naming tells how the file name is made.
	Naming Naming
	// Template is the kind's one fixed template. It is "" for a layer
	// kind: such a kind takes the templates of its layer's catalog, and
	// the config's template is the default.
	Template string
	// Vars lists the variables that the kind gives its template, sorted.
	Vars []string
}

// kinds lists the kinds in the order of the new plan's item A.
var kinds = []KindInfo{
	{"decision", PlaceLayer, "decisions", ".md", NamingNumber, "", []string{VarDate, VarNumber, VarTitle}},
	{"product", PlaceLayer, "product", ".md", NamingSlug, "", []string{VarDate, VarTitle}},
	{"comparison", PlaceLayer, "product", ".md", NamingSlug, "product-comparison", []string{VarDate, VarTitle}},
	{"roadmap", PlaceLayer, "product", ".md", NamingSlug, "product-roadmap", []string{VarDate, VarTitle}},
	{"architecture", PlaceLayer, "architecture", ".md", NamingSlug, "", []string{VarDate, VarTitle}},
	{"spec", PlaceLayer, "specs", ".md", NamingSlug, "", []string{VarDate, VarTitle}},
	{"reference", PlaceLayer, "reference", ".md", NamingSlug, "", []string{VarDate, VarTitle}},
	{"behavior", PlaceLayer, "behaviors", ".feature", NamingSlug, "", []string{VarDate, VarTitle}},
	{"implementation", PlaceLayer, "implementation", ".md", NamingSlug, "", []string{VarDate, VarTitle}},
	{"getting-started", PlaceUser, "getting-started", ".md", NamingSlug, "user-getting-started", []string{VarDate, VarTitle}},
	{"guide", PlaceUser, "guides", ".md", NamingSlug, "user-guide", []string{VarDate, VarTitle}},
	{"explanation", PlaceUser, "explanation", ".md", NamingSlug, "user-explanation", []string{VarDate, VarTitle}},
	{"user-reference", PlaceUser, "reference", ".md", NamingSlug, "user-reference", []string{VarDate, VarTitle}},
	{"readme", PlaceRoot, "", ".md", NamingReadme, "root-readme", []string{VarDocumentation, VarTitle}},
	{"appendix", PlaceAppendix, "", ".md", NamingSlug, "appendix", []string{VarDate, VarParent, VarParentTitle, VarTitle}},
}

// Kinds returns the kind names in the order of the new plan's item A.
func Kinds() []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.Name
	}
	return out
}

// Kind returns the kind called name. ok is false for an unknown kind. The
// result is a copy.
func Kind(name string) (info KindInfo, ok bool) {
	for _, k := range kinds {
		if k.Name == name {
			k.Vars = slices.Clone(k.Vars)
			return k, true
		}
	}
	return KindInfo{}, false
}

// ForKind returns the templates that a kind can use. A layer kind
// gets its layer's catalog options, in catalog order. Every other kind
// gets its one fixed template. An unknown kind returns nil.
func ForKind(kind string) []string {
	k, ok := Kind(kind)
	switch {
	case !ok:
		return nil
	case k.Template != "":
		return []string{k.Template}
	default:
		return Options(k.Folder)
	}
}

// PageExts returns the file extensions of the pages that a folder's index
// lists: ".md", and the extension of each kind that writes into the folder
// (".feature" for the behaviors layer). place and folder are as in
// KindInfo. The result is sorted.
func PageExts(place Place, folder string) []string {
	out := []string{".md"}
	for _, k := range kinds {
		if k.Place == place && k.Folder == folder && !slices.Contains(out, k.Ext) {
			out = append(out, k.Ext)
		}
	}
	slices.Sort(out)
	return out
}
