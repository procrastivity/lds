package validate

import (
	"maps"
	"path"
	"slices"

	"github.com/procrastivity/lds/internal/shape"
)

// CodeADREveryRow is an advisory finding: every entry of a source whose
// aliases have one ID pattern goes to the decisions folder, and there are
// at least adrEveryRowMin of them.
const CodeADREveryRow = "shape.adr-every-row"

// adrEveryRowMin is the least number of entries with one ID pattern that
// gives CodeADREveryRow. A short table can hold only ADRs. A long
// decision log almost never does.
const adrEveryRowMin = 5

// everyRowADR warns, for each source, about each ID pattern whose entries
// all go to the decisions folder, when there are at least adrEveryRowMin
// of them. The aliases mark the rows of a numbered table, so the finding
// shows a decision log whose rows all became ADRs. The finding is
// advisory.
func (a *analysis) everyRowADR() error {
	dec, ok := a.cfg.Layer("decisions")
	if !ok || dec.Skip {
		return nil
	}
	decDir := a.cfg.LayerDir(dec)
	type group struct {
		first   string
		entries int
		adrs    int
	}
	for _, src := range slices.Sorted(maps.Keys(a.m.Sources)) {
		groups := map[string]*group{}
		var order []string
		for _, e := range a.m.Entries {
			if !slices.ContainsFunc(e.From, func(s shape.Span) bool { return s.File == src }) {
				continue
			}
			adr := path.Dir(path.Clean(e.To)) == decDir
			seen := map[string]bool{}
			for _, alias := range e.Aliases {
				p := idPattern(alias)
				if p == "" || seen[p] {
					continue
				}
				seen[p] = true
				g := groups[p]
				if g == nil {
					g = &group{first: alias}
					groups[p] = g
					order = append(order, p)
				}
				g.entries++
				if adr {
					g.adrs++
				}
			}
		}
		for _, p := range order {
			g := groups[p]
			if g.entries < adrEveryRowMin || g.adrs < g.entries {
				continue
			}
			a.addSeverity(SeverityAdvisory, shape.File, CodeADREveryRow, a.m.Sources[src].Line,
				"source %s: all %d entries with former IDs like %s go to the decisions folder. Most rows of a decision log are not ADRs. Give each row the ADR test in lds asset guide/create.md again, and send each row that fails to the page of its subject with its alias.",
				src, g.entries, g.first)
		}
	}
	return nil
}
