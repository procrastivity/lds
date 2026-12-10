package templates

import (
	"slices"
	"strings"
)

// Readme names a README template and the variables it takes (init plan
// items G and J).
type Readme struct {
	// Asset is the template's asset name, such as
	// "templates/readme-decisions.md".
	Asset string
	// Vars lists the template's variable names, sorted. Render needs a
	// value for each one, and no other.
	Vars []string
}

// Variable names of the README templates.
const (
	VarIndex          = "index"
	VarLayers         = "layers"
	VarGettingStarted = "getting_started"
	VarGuides         = "guides"
	VarReference      = "reference"
	VarExplanation    = "explanation"
)

// UserFolders maps each user-track folder to its index variable in the
// user README, in the README's section order (brief, decision 3).
var UserFolders = []struct{ Folder, Var string }{
	{"getting-started", VarGettingStarted},
	{"guides", VarGuides},
	{"reference", VarReference},
	{"explanation", VarExplanation},
}

// EmptyIndex is the index value of a folder with no pages.
const EmptyIndex = "No pages yet."

// EmptyLayers is the layers value when the project uses no layer.
const EmptyLayers = "No layers in use."

// LayerReadme returns the README template of an engineering layer folder.
// Its one variable is VarIndex. ok is false for an unknown layer.
func LayerReadme(layer string) (r Readme, ok bool) {
	if _, ok := lookup(layer); !ok {
		return Readme{}, false
	}
	return Readme{Asset: "templates/readme-" + layer + ".md", Vars: []string{VarIndex}}, true
}

// EngineeringReadme returns the README template of the engineering track
// root. Its one variable is VarLayers.
func EngineeringReadme() Readme {
	return Readme{Asset: "templates/readme-engineering.md", Vars: []string{VarLayers}}
}

// UserReadme returns the README template of the user track root. It takes
// one index variable for each user-track folder (UserFolders).
func UserReadme() Readme {
	vars := make([]string, 0, len(UserFolders))
	for _, f := range UserFolders {
		vars = append(vars, f.Var)
	}
	slices.Sort(vars)
	return Readme{Asset: "templates/readme-user.md", Vars: vars}
}

// Readmes returns every README template: the engineering README, one for
// each layer in display order, then the user README.
func Readmes() []Readme {
	out := []Readme{EngineeringReadme()}
	for _, c := range catalog {
		r, _ := LayerReadme(c.layer)
		out = append(out, r)
	}
	return append(out, UserReadme())
}

// Entry is one line of an index: a link with the given title to file, a
// path relative to the README's folder.
type Entry struct {
	File  string
	Title string
}

// Index builds an index value (init plan item J): one "- [title](file)"
// line for each entry, sorted by file, joined with "\n", or EmptyIndex
// when there are no entries. The value has no trailing newline; each
// template puts its variable on a line of its own. Titles and files are
// inserted as is, with no escaping.
func Index(entries []Entry) string {
	sorted := slices.Clone(entries)
	slices.SortStableFunc(sorted, func(a, b Entry) int { return strings.Compare(a.File, b.File) })
	return list(sorted, EmptyIndex)
}

// LayerList builds the engineering README's VarLayers value: one
// "- [title](file)" line for each entry, in the given order (the display
// order of the used layers), or EmptyLayers when there are none. Like
// Index, it has no trailing newline.
func LayerList(entries []Entry) string {
	return list(entries, EmptyLayers)
}

func list(entries []Entry, empty string) string {
	if len(entries) == 0 {
		return empty
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = "- [" + e.Title + "](" + e.File + ")"
	}
	return strings.Join(lines, "\n")
}
