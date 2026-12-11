package scaffold

import (
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
)

// IndexNone is the status of pages in a folder that no README indexes,
// such as an appendices folder.
const IndexNone = "none"

// PageChange tells UpdateIndexes what happened to the pages. It picks the
// advice of the warnings.
type PageChange int

const (
	// PagesAdded is pages that the verb created.
	PagesAdded PageChange = iota
	// PagesRemoved is pages that the verb deleted.
	PagesRemoved
)

// IndexResult is the README index of some pages in one or more folders.
type IndexResult struct {
	// Path is the README, or "" when Status is IndexNone.
	Path string `json:"path"`
	// Status is IndexNone or one of the IndexUpdate statuses.
	Status string `json:"status"`
	// Warning tells why the README was kept, or that it is missing, and
	// what to do. It is "" for the other statuses.
	Warning string `json:"warning,omitempty"`
	// Pages are the pages that the index covers, in the order given.
	Pages []string `json:"pages"`
}

// indexGroup is the pages of one README index, or of one folder that no
// README indexes.
type indexGroup struct {
	readme  Readme
	folders []Folder
	indexed bool
	pages   []string
}

// UpdateIndexes rebuilds the README index of each folder of the pages,
// once for each folder, and adds each README's new entry to w.Entries.
// It runs after the verb created or deleted the pages: each index comes
// from the folder's current pages. A README that indexes several
// folders, such as the user README, gets one update for each of them.
// A user folder updates both its type index and the track root index.
// Pages in a folder that no README indexes give an IndexNone result for
// that folder. The results are in the order of their first page.
func UpdateIndexes(w *Writer, cfg *project.Config, pages []string, change PageChange) ([]IndexResult, error) {
	readmes := Readmes(w.Root, cfg)
	var groups []*indexGroup
	byKey := map[string]*indexGroup{}
	for _, p := range pages {
		dir := path.Dir(p)
		indexed := false
		for _, r := range readmes {
			for _, f := range r.Folders {
				if !f.Holds(dir) {
					continue
				}
				indexed = true
				key := "readme:" + r.Path
				g := byKey[key]
				if g == nil {
					g = &indexGroup{readme: r, indexed: true}
					byKey[key] = g
					groups = append(groups, g)
				}
				if !slices.ContainsFunc(g.folders, func(x Folder) bool { return x.Dir == f.Dir }) {
					g.folders = append(g.folders, f)
				}
				g.pages = append(g.pages, p)
			}
		}
		if !indexed {
			key := "dir:" + dir
			g := byKey[key]
			if g == nil {
				g = &indexGroup{}
				byKey[key] = g
				groups = append(groups, g)
			}
			g.pages = append(g.pages, p)
		}
	}

	// cur is the manifest with each README update so far, so that a
	// second update of one README finds its new entry. w.Manifest stays
	// as it is, for WriteManifest.
	cur := &project.Manifest{Version: w.Manifest.Version, Files: slices.Clone(w.Manifest.Files)}
	out := make([]IndexResult, 0, len(groups))
	for _, g := range groups {
		if !g.indexed {
			out = append(out, IndexResult{Status: IndexNone, Pages: g.pages})
			continue
		}
		pageList := strings.Join(g.pages, ", ")
		res := IndexResult{Path: g.readme.Path, Pages: g.pages}
		if g.readme.Optional && change == PagesAdded {
			created, err := createOptional(w, g.readme, cur)
			if err != nil {
				return out, err
			}
			if created {
				res.Status = IndexCreated
				out = append(out, res)
				continue
			}
		}
		for _, f := range g.folders {
			u, err := updateIndex(w.Root, w.Verb, cur, g.readme, f, pageList, change)
			if err != nil {
				return out, err
			}
			if res.Status != IndexUpdated {
				res.Status, res.Warning = u.Status, u.Warning
			}
			if u.Status == IndexUpdated {
				cur.Merge([]project.Entry{u.Entry})
				w.Entries = append(w.Entries, u.Entry)
			}
		}
		out = append(out, res)
	}
	return out, nil
}

// createOptional creates the README r when it is Optional and does not
// exist. It renders r from the pages that are there now, and records the
// manifest entry in w and in cur. It reports whether it created the file.
func createOptional(w *Writer, r Readme, cur *project.Manifest) (bool, error) {
	present, err := Probe(w.Root, w.Verb, r.Path)
	if err != nil || present {
		return false, err
	}
	p, err := RenderReadme(w.Root.Path(), w.Verb, r)
	if err != nil {
		return false, err
	}
	if err := w.CreateFile(p); err != nil {
		return false, err
	}
	cur.Merge([]project.Entry{p.Entry})
	return true, nil
}
