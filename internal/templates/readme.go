package templates

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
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
	VarAuthorityOrder = "authority_order"
	VarGettingStarted = "getting_started"
	VarGuides         = "guides"
	VarReference      = "reference"
	VarExplanation    = "explanation"
	// VarEngineering is the user README's link to the engineering track
	// root: a link destination, relative to the user track root, with a
	// trailing "/". It stands inside a link on a line of prose, not on a
	// line of its own.
	VarEngineering = "engineering"
	// VarOther is the user README's sentence on its other/ folder. The
	// value is "" when the folder has no pages. Otherwise it is one
	// sentence that starts with a space, so the template puts the variable
	// at the end of a line of prose, after a period.
	VarOther = "other"
	// VarStay lists survey stay files directly in the user track root.
	VarStay = "stay"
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
// root. Its variables are VarAuthorityOrder and VarLayers.
func EngineeringReadme() Readme {
	return Readme{Asset: "templates/readme-engineering.md", Vars: []string{VarAuthorityOrder, VarLayers}}
}

// OtherReadme returns the index template of an other/ folder, the same
// for both tracks. Its one variable is VarIndex.
func OtherReadme() Readme {
	return Readme{Asset: "templates/readme-other.md", Vars: []string{VarIndex}}
}

// OtherEntry is the entry that links the other/ folder in the layers list
// of the engineering README, relative to the engineering root.
var OtherEntry = Entry{File: "other/", Title: "Other files"}

// OtherSentence builds the VarOther value of the user README. pages tells
// whether the user track's other/ folder has pages.
func OtherSentence(pages bool) string {
	if !pages {
		return ""
	}
	return " Files that fit no user type are in the [other files](" + Dest("other/") + "). They are history, not documentation."
}

// UserReadme returns the README template of the user track root. It takes
// one index variable for each user-track folder (UserFolders),
// VarEngineering, VarOther and VarStay.
func UserReadme() Readme {
	vars := make([]string, 0, len(UserFolders)+1)
	for _, f := range UserFolders {
		vars = append(vars, f.Var)
	}
	vars = append(vars, VarEngineering, VarOther, VarStay)
	slices.Sort(vars)
	return Readme{Asset: "templates/readme-user.md", Vars: vars}
}

// UserTypeReadme returns the index template shared by the four user types.
func UserTypeReadme() Readme {
	return Readme{Asset: "templates/readme-user-type.md", Vars: []string{VarIndex, VarTitle}}
}

// Readmes returns every README template: the engineering README, one for
// each layer in display order, then the user root, user type and other/
// templates.
func Readmes() []Readme {
	out := []Readme{EngineeringReadme()}
	for _, c := range catalog {
		r, _ := LayerReadme(c.layer)
		out = append(out, r)
	}
	return append(out, UserReadme(), UserTypeReadme(), OtherReadme())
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
// template puts its variable on a line of its own. Titles are inserted as
// is, with no escaping: the caller gives a title with no "[", "]" or "\\".
// Each file is written as Dest(file).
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

// DecisionsAnchor is the anchor of the heading in the decisions README
// that AuthorityOrder links: "Change an accepted ADR".
const DecisionsAnchor = "change-an-accepted-adr"

// The texts of item 1 of the authority order.
const (
	// decisionsRetired is the text of v0.0.7 and earlier.
	decisionsRetired = "Decisions: the accepted ADRs. To change one, write a new ADR that\n   supersedes it."
	decisionsPlain   = "Decisions: the accepted ADRs and their amendments. To change one, add\n   an amendment or write a new ADR that supersedes it."
	// decisionsLinked takes the link destination.
	decisionsLinked = "Decisions: the accepted ADRs and their amendments. To change one,\n   follow [Change an accepted ADR](%s)."
)

// AuthorityOrder builds the engineering README's numbered authority list.
// It omits Behaviors when that layer is skipped. The other ranks stay in
// the same order. decisions is the path of the decisions README relative
// to the engineering root, and item 1 links its DecisionsAnchor heading.
// When decisions is "", no README has that heading, so item 1 states the
// rule with no link.
func AuthorityOrder(decisions string, behaviors bool) string {
	if decisions == "" {
		return authorityList(decisionsPlain, behaviors)
	}
	// The "#" stays unescaped, and inside the angle brackets that Dest
	// puts around a path with a space.
	dest := Dest(decisions)
	if inner, ok := strings.CutSuffix(dest, ">"); ok {
		dest = inner + "#" + DecisionsAnchor + ">"
	} else {
		dest += "#" + DecisionsAnchor
	}
	return authorityList(fmt.Sprintf(decisionsLinked, dest), behaviors)
}

// ShippedAuthorityOrders lists each authority_order value that lds has
// shipped or can produce for one config: the retired text, the text with
// no link and, when decisions is not "", the linked text. init uses it to
// recognize a README that an earlier run rendered. When you change item
// 1, or another item, keep the old text in this list. The arguments are
// those of AuthorityOrder.
func ShippedAuthorityOrders(decisions string, behaviors bool) []string {
	out := []string{authorityList(decisionsRetired, behaviors), AuthorityOrder("", behaviors)}
	if decisions != "" {
		out = append(out, AuthorityOrder(decisions, behaviors))
	}
	return out
}

func authorityList(decisions string, behaviors bool) string {
	items := []string{decisions}
	if behaviors {
		items = append(items, "Behaviors, but only when they run in CI and pass. When they do not\n   run, they rank with Specs.")
	}
	items = append(items, "Product", "Architecture", "Specs", "Reference", "Implementation",
		"The user track, below all of engineering. It is a view of these\n   documents, so in a conflict the user page is wrong.")
	for i, item := range items {
		items[i] = fmt.Sprintf("%d. %s", i+1, item)
	}
	return strings.Join(items, "\n")
}

func list(entries []Entry, empty string) string {
	if len(entries) == 0 {
		return empty
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = "- [" + e.Title + "](" + Dest(e.File) + ")"
	}
	return strings.Join(lines, "\n")
}

// Dest writes a relative path as a Markdown link destination that both
// CommonMark and `lds check` read back as the same path. A path with none
// of the characters below is returned as is. A path with a space, and no
// other such character, is put in angle brackets: <a b.md>. A path with
// "(", ")", "<", ">", "%", "#", "?", ":", "{", "}", a backslash or a
// control character has each of those characters, and each space,
// percent-encoded: check's link scanner does not accept them in angle
// brackets, and it decodes percent escapes.
func Dest(p string) string {
	needsEscape, hasSpace := false, false
	for _, r := range p {
		switch {
		case r == ' ':
			hasSpace = true
		case escapeInDest(r):
			needsEscape = true
		}
	}
	switch {
	case needsEscape:
		var b strings.Builder
		for _, c := range []byte(p) {
			if c == ' ' || (c < utf8.RuneSelf && escapeInDest(rune(c))) {
				fmt.Fprintf(&b, "%%%02X", c)
				continue
			}
			b.WriteByte(c)
		}
		return b.String()
	case hasSpace:
		return "<" + p + ">"
	default:
		return p
	}
}

func escapeInDest(r rune) bool {
	return strings.ContainsRune("()<>%#?:\\{}", r) || r < 0x20 || r == 0x7f
}
