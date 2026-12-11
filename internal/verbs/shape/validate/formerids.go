package validate

import (
	"fmt"
	"path"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
)

// FormerIDsFile is the name of the former-ID page in the reference layer.
const FormerIDsFile = "former-ids.md"

// FormerIDsTitle is the H1 of the former-ID page. lds shape extract
// replaces an existing page only when it starts with this heading.
const FormerIDsTitle = "# Former IDs"

// Codes of the findings about aliases.
const (
	// CodeAliasesSkipped is an entry with aliases in a project that
	// skips the reference layer, where the former-ID page would go.
	CodeAliasesSkipped = "shape.aliases-skipped"
	// CodeAliasDuplicate is a former ID that two entries, or one entry
	// twice, give.
	CodeAliasDuplicate = "shape.alias-duplicate"
)

// FormerIDs is the page that lds shape extract writes from the aliases of
// the entries (shape-route spec, "Former IDs").
type FormerIDs struct {
	// Path is the page, below the root.
	Path string `json:"path"`
	// Rows is the number of former IDs in the table.
	Rows int `json:"rows"`
	// Data is the page.
	Data []byte `json:"-"`
}

// FormerIDsPath returns the path of the former-ID page, in the reference
// layer, and false when the project skips that layer.
func FormerIDsPath(cfg *project.Config) (string, bool) {
	l, ok := cfg.Layer("reference")
	if !ok || l.Skip {
		return "", false
	}
	return path.Join(cfg.LayerDir(l), FormerIDsFile), true
}

// ComposeFormerIDs builds the former-ID page from all the aliases of m. It
// returns nil when no entry has an alias, or when the project skips the
// reference layer. The table has one row for each alias, in the order of
// the entries: the former ID, the source files of the entry, and a link
// to its page. The page has no template and no manifest entry.
func ComposeFormerIDs(cfg *project.Config, m *shape.Manifest) *FormerIDs {
	to, ok := FormerIDsPath(cfg)
	if !ok {
		return nil
	}
	var b strings.Builder
	b.WriteString(FormerIDsTitle + "\n\n")
	b.WriteString("The old documents gave these IDs to decisions and rules. Code, CI files and\n")
	b.WriteString("commit messages can still cite them. Each row names the page that now holds\n")
	b.WriteString("the decision or the rule.\n\n")
	b.WriteString("| Former ID | Source | Page |\n| --- | --- | --- |\n")
	rows := 0
	for _, e := range m.Entries {
		var sources []string
		for _, s := range e.From {
			if f := "`" + s.File + "`"; !containsString(sources, f) {
				sources = append(sources, f)
			}
		}
		page := fmt.Sprintf("[%s](%s)", e.To, relPath(path.Dir(to), path.Clean(e.To)))
		for _, a := range e.Aliases {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", a, strings.Join(sources, ", "), page)
			rows++
		}
	}
	if rows == 0 {
		return nil
	}
	return &FormerIDs{Path: to, Rows: rows, Data: []byte(b.String())}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// relPath is the path of to as read from the folder from. Both are clean
// and relative to the same root.
func relPath(from, to string) string {
	f := strings.Split(from, "/")
	t := strings.Split(to, "/")
	if from == "." {
		f = nil
	}
	i := 0
	for i < len(f) && i < len(t)-1 && f[i] == t[i] {
		i++
	}
	parts := make([]string, 0, len(f)-i+len(t)-i)
	for range f[i:] {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, t[i:]...), "/")
}

// aliases reports the aliases of an entry in a project that skips the
// reference layer, and the former IDs that two entries share.
func (a *analysis) aliases() error {
	_, usable := FormerIDsPath(a.cfg)
	first := map[string]string{}
	for i, e := range a.m.Entries {
		if len(e.Aliases) == 0 {
			continue
		}
		if !usable {
			a.bad[i] = true
			a.add(CodeAliasesSkipped, e.Line, "entry %s: the entry has aliases, but %s sets the reference layer to skip, and the former-ID page goes in that layer; remove the aliases, or give the layer a template in the config", e.ID, project.ConfigFile)
			continue
		}
		for _, alias := range e.Aliases {
			if prev, dup := first[alias]; dup {
				a.bad[i] = true
				a.add(CodeAliasDuplicate, e.Line, "entry %s: the former ID %s is also an alias of entry %s; a former ID names one page", e.ID, alias, prev)
				continue
			}
			first[alias] = e.ID
		}
	}
	return nil
}
