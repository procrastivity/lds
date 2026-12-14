package validate

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/templates"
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
	// CodeAliasPartial is an advisory finding: some entries of a source
	// have aliases, and other entries of it, whose heading has the same ID
	// pattern, have none.
	CodeAliasPartial = "shape.alias-partial"
)

// States of the former-ID page, compared with the disk.
const (
	// FormerIDsMissing is a page that does not exist yet.
	FormerIDsMissing = "missing"
	// FormerIDsCurrent is a page that holds the merged bytes.
	FormerIDsCurrent = "current"
	// FormerIDsStale is a page that starts with the former-ID title and
	// holds other bytes than the merged page.
	FormerIDsStale = "stale"
	// FormerIDsForeign is a page that does not start with the former-ID
	// title. lds never changes it.
	FormerIDsForeign = "foreign"
)

// FormerIDs is the page that lds shape extract writes from the aliases of
// the entries (shape-route spec, "Former IDs").
type FormerIDs struct {
	// Path is the page, below the root.
	Path string `json:"path"`
	// Rows is the number of rows in Data.
	Rows int `json:"rows"`
	// State is one of the FormerIDs* values.
	State string `json:"state"`
	// Data is the merged page. It is nil when State is FormerIDsForeign.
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

// row is one row of the table.
type row struct {
	text    string
	sources []string
}

var codeSpan = regexp.MustCompile("`([^`]+)`")

// ownRows builds the rows that the aliases of m give, in the order of the
// entries: the former ID, the source files of the entry, and a link to its
// page.
func ownRows(to string, m *shape.Manifest) []row {
	var out []row
	for _, e := range m.Entries {
		var sources, cells []string
		for _, s := range e.From {
			if !slices.Contains(sources, s.File) {
				sources = append(sources, s.File)
				cells = append(cells, "`"+s.File+"`")
			}
		}
		page := fmt.Sprintf("[%s](%s)", e.To, templates.Dest(relPath(path.Dir(to), path.Clean(e.To))))
		for _, a := range e.Aliases {
			out = append(out, row{
				text:    fmt.Sprintf("| `%s` | %s | %s |", a, strings.Join(cells, ", "), page),
				sources: sources,
			})
		}
	}
	return out
}

// existingRows reads the table rows of a former-ID page. A line that is
// not a row, the header and the rule are left out. A row that does not
// have three cells, or whose Source cell has no code span, has no
// sources, so it is never replaced.
func existingRows(data []byte) []row {
	var out []row
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") || !strings.HasSuffix(line, " |") ||
			strings.HasPrefix(line, "| Former ID |") || strings.HasPrefix(line, "| --- |") {
			continue
		}
		r := row{text: line}
		if cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "| "), " |"), " | "); len(cells) == 3 {
			for _, m := range codeSpan.FindAllStringSubmatch(cells[1], -1) {
				r.sources = append(r.sources, m[1])
			}
		}
		out = append(out, r)
	}
	return out
}

// ComposeFormerIDs builds the former-ID page from the aliases of m, merged
// with the page on disk (shape-route spec, "Former IDs"). present tells
// whether the page exists, and existing is its bytes. The merge replaces
// each row whose Source is a source of m, and keeps every other row as it
// is, in the same order. The rows of m come last, in the order of the
// entries. It returns nil when the project skips the reference layer, or
// when there is nothing to write: no entry has an alias, and the page has
// no row of m's sources.
func ComposeFormerIDs(cfg *project.Config, m *shape.Manifest, existing []byte, present bool) *FormerIDs {
	to, ok := FormerIDsPath(cfg)
	if !ok {
		return nil
	}
	own := ownRows(to, m)
	if !present {
		if len(own) == 0 {
			return nil
		}
		return merged(to, own, FormerIDsMissing, nil)
	}
	if !bytes.HasPrefix(existing, []byte(FormerIDsTitle+"\n")) {
		if len(own) == 0 {
			return nil
		}
		return &FormerIDs{Path: to, State: FormerIDsForeign}
	}
	var kept []row
	dropped := 0
	for _, r := range existingRows(existing) {
		if slices.ContainsFunc(r.sources, func(src string) bool { _, ok := m.Sources[src]; return ok }) {
			dropped++
			continue
		}
		kept = append(kept, r)
	}
	if len(own) == 0 && dropped == 0 {
		return nil
	}
	return merged(to, append(kept, own...), FormerIDsStale, existing)
}

// merged renders the page of rows. state is the state when the bytes differ
// from existing.
func merged(to string, rows []row, state string, existing []byte) *FormerIDs {
	var b strings.Builder
	b.WriteString(FormerIDsTitle + "\n\n")
	b.WriteString("The old documents gave these IDs to decisions and rules. Code, CI files and\n")
	b.WriteString("commit messages can still cite them. Each row names the page that now holds\n")
	b.WriteString("the decision or the rule.\n\n")
	b.WriteString("| Former ID | Source | Page |\n| --- | --- | --- |\n")
	for _, r := range rows {
		b.WriteString(r.text + "\n")
	}
	data := []byte(b.String())
	if existing != nil && bytes.Equal(data, existing) {
		state = FormerIDsCurrent
	}
	return &FormerIDs{Path: to, Rows: len(rows), State: state, Data: data}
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

// formerIDs reads the former-ID page and merges it with the aliases.
func (a *analysis) formerIDs() error {
	to, ok := FormerIDsPath(a.cfg)
	if !ok {
		return nil
	}
	present, err := scaffold.Probe(a.root, verb, to)
	if err != nil {
		return err
	}
	var data []byte
	if present {
		switch data, err = a.root.ReadFile(to, scaffold.MaxStateBytes); {
		case errors.Is(err, safefs.ErrTooLarge), errors.Is(err, safefs.ErrNotRegular):
			data, err = []byte("# not a former-ID page\n"), nil
		case err != nil:
			return fmt.Errorf("%s: reading %s: %w", verb, to, scaffold.UnwrapPath(err))
		}
	}
	a.report.FormerIDs = ComposeFormerIDs(a.cfg, a.m, data, present)
	return nil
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

// idPattern returns the ID pattern of text, or "" when it has none. It
// trims the Markdown markup at the start: "#", "|", "-", "*", ">", "[",
// "_", a backtick, "(", spaces and tabs. Then it takes a leading ID: optional letters, one optional
// space or hyphen, a number, and more numbers after "." or "-". The
// pattern is the letters, in lower case, and the number with each run of
// digits as "#". The alias D12 and the line "## D-13: Use Go" both give
// "d#".
func idPattern(text string) string {
	m := idStart.FindStringSubmatch(strings.TrimLeft(text, "#|-*>[_`( \t"))
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1]) + digitRun.ReplaceAllString(m[2], "#")
}

var (
	digitRun = regexp.MustCompile(`[0-9]+`)
	idStart  = regexp.MustCompile(`(?i)^([a-z]*)[ -]?([0-9]+(?:[.-][0-9]+)*)`)
)

// partialAliases warns, for each fresh source, about the entries that
// have no alias when other entries of the source have aliases, and the
// first non-blank line of the entry's first range in the source has the ID
// pattern of one of those aliases. The finding is advisory.
func (a *analysis) partialAliases() error {
	for _, src := range slices.Sorted(maps.Keys(a.m.Sources)) {
		text := a.texts[src]
		if text == nil {
			continue
		}
		patterns := map[string]bool{}
		var bare []shape.Entry
		for _, e := range a.m.Entries {
			if !slices.ContainsFunc(e.From, func(s shape.Span) bool { return s.File == src }) {
				continue
			}
			if len(e.Aliases) == 0 {
				bare = append(bare, e)
				continue
			}
			for _, alias := range e.Aliases {
				if p := idPattern(alias); p != "" {
					patterns[p] = true
				}
			}
		}
		var missing []string
		for _, e := range bare {
			if p := firstLinePattern(e, src, text); p != "" && patterns[p] {
				missing = append(missing, e.ID)
			}
		}
		if len(missing) > 0 {
			a.addSeverity(SeverityAdvisory, shape.File, CodeAliasPartial, a.m.Sources[src].Line,
				"source %s: %d entries have no alias, but other entries with the same ID pattern have one: %s. Give each entry that code or commits cite by this ID its former ID in aliases.",
				src, len(missing), strings.Join(missing, ", "))
		}
	}
	return nil
}

// firstLinePattern returns the ID pattern of the first non-blank line in the
// first range of e that is in src, or "".
func firstLinePattern(e shape.Entry, src string, text *Text) string {
	for _, s := range e.From {
		if s.File != src {
			continue
		}
		for n := s.Lines.Start; n <= s.Lines.End && n <= len(text.Lines); n++ {
			if line := strings.TrimSpace(string(text.Lines[n-1])); line != "" {
				return idPattern(line)
			}
		}
		return ""
	}
	return ""
}
