package scaffold

import (
	"maps"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// StaleLabel is an index link in a recorded README variable whose label
// differs from the current title of the page that it links.
type StaleLabel struct {
	// Var is the README variable that holds the link.
	Var string
	// Dest is the link destination, as the index writes it.
	Dest string
	// Label is the recorded label.
	Label string
	// Title is the label that the index gets now.
	Title string
}

// Line is the index line of the recorded link, as it is in the README.
func (s StaleLabel) Line() string {
	return indexLine(s.Label, s.Dest)
}

// StaleLabels returns the index links of the manifest entry e whose
// recorded labels differ from the current page titles, sorted by
// variable and destination. It compares each index variable that e
// records with the value that the README's folder gives now. It looks
// only at the links that both values hold: a page that was added or
// removed is not a stale label. A README that lds does not manage has
// none.
func StaleLabels(root *safefs.Root, cfg *project.Config, e project.Entry) ([]StaleLabel, error) {
	var out []StaleLabel
	for _, r := range Readmes(root, cfg) {
		if r.Path != e.Path {
			continue
		}
		for _, f := range r.Folders {
			recorded, ok := e.Vars[f.Var]
			if !ok {
				continue
			}
			fresh, err := f.Index(root)
			if err != nil {
				return nil, err
			}
			titles := indexLinks(fresh)
			old := indexLinks(recorded)
			for _, dest := range slices.Sorted(maps.Keys(old)) {
				if t, ok := titles[dest]; ok && t != old[dest] {
					out = append(out, StaleLabel{Var: f.Var, Dest: dest, Label: old[dest], Title: t})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b StaleLabel) int { return strings.Compare(a.Var, b.Var) })
	return out, nil
}

// relabel returns the index value with the label of each link whose
// destination is in titles replaced by that title. It adds and removes no
// line.
func relabel(value string, titles map[string]string) string {
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		label, dest, ok := parseIndexLine(line)
		if !ok {
			continue
		}
		if t, ok := titles[dest]; ok && t != label {
			lines[i] = indexLine(t, dest)
		}
	}
	return strings.Join(lines, "\n")
}

// indexLinks maps the destination of each index line in value to its
// label.
func indexLinks(value string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(value, "\n") {
		if label, dest, ok := parseIndexLine(line); ok {
			out[dest] = label
		}
	}
	return out
}

// parseIndexLine reads one "- [label](dest)" line, as templates.Index
// writes it. A label holds no "]", so the first "](" ends it.
func parseIndexLine(line string) (label, dest string, ok bool) {
	rest, found := strings.CutPrefix(line, "- [")
	if !found || !strings.HasSuffix(rest, ")") {
		return "", "", false
	}
	label, dest, found = strings.Cut(strings.TrimSuffix(rest, ")"), "](")
	if !found || strings.Contains(label, "]") {
		return "", "", false
	}
	return label, dest, true
}

// indexLine is one index line, as templates.Index writes it.
func indexLine(label, dest string) string {
	return "- [" + label + "](" + dest + ")"
}
