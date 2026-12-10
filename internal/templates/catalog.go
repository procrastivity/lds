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
// internal/project keeps its own copy of the layer names, and a test there
// keeps the two equal.
var catalog = []layerCatalog{
	{"decisions", []string{"adr-madr-minimal", "adr-y-statement", "adr-madr-full"}, "adr-madr-minimal"},
	{"product", []string{"prd-lean", "prd-epic-based"}, "prd-lean"},
	{"architecture", []string{"architecture-c4-lite", "architecture-arc42"}, "architecture-c4-lite"},
	{"specs", []string{"spec-feature", "spec-rfc"}, "spec-feature"},
	{"reference", []string{"reference-cli", "reference-config", "reference-error-catalog"}, "reference-cli"},
	{"behaviors", []string{"behavior-gherkin"}, ""},
	{"implementation", []string{"implementation-tech-stack"}, "implementation-tech-stack"},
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

// Asset returns the asset name of a page template: templates/<name>.md.
func Asset(name string) string {
	return "templates/" + name + ".md"
}

// Ported reports whether the page template name has a file in the
// embedded asset tree, at Asset(name).
func Ported(name string) bool {
	info, err := fs.Stat(rootassets.FS, Asset(name))
	return err == nil && info.Mode().IsRegular()
}

// Unported returns the catalog's template names that have no template
// file yet, in catalog order. The page templates come with the `new`
// plan; see engineering/implementation/backlog.md, "Port the page
// templates".
func Unported() []string {
	var out []string
	for _, c := range catalog {
		for _, name := range c.options {
			if !Ported(name) {
				out = append(out, name)
			}
		}
	}
	return out
}
