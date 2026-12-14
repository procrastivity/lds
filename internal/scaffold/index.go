package scaffold

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
)

// Status values of an index update (new plan, item F). IndexUpdated and
// IndexCurrent are the manifest status values.
const (
	// IndexCreated is an other/ README that the verb created for its first
	// page.
	IndexCreated = StatusCreated
	// IndexUpdated is a README that the update rewrote.
	IndexUpdated = StatusUpdated
	// IndexCurrent is a README that already held the new index.
	IndexCurrent = StatusCurrent
	// IndexKeptModified is a README that differs from its manifest entry:
	// a person changed it, or it is not a regular file.
	IndexKeptModified = "kept-modified"
	// IndexKeptUnmanaged is a README with no manifest entry.
	IndexKeptUnmanaged = "kept-unmanaged"
	// IndexKeptBaseUnknown is a README whose recorded template version is
	// not available, or whose entry does not fit that template.
	IndexKeptBaseUnknown = "kept-base-unknown"
	// IndexMissing is a README that does not exist.
	IndexMissing = "missing"
)

// MaxReadmeBytes is the largest README that UpdateIndex reads.
const MaxReadmeBytes = MaxStateBytes

// IndexUpdate is the outcome of UpdateIndex.
type IndexUpdate struct {
	// Path is the README, relative to the root.
	Path string
	// Status is one of the Index* values.
	Status string
	// Warning tells why a README was kept, or that it is missing, and
	// what to do. It is "" for IndexUpdated and IndexCurrent.
	Warning string
	// Entry is the README's new manifest entry when Status is
	// IndexUpdated.
	Entry project.Entry
}

// UpdateIndex rebuilds the index of folder f in the README r, after the
// verb wrote the page into f. page is the page, relative to the root; the
// warnings name it.
//
// It changes the README only when the README still matches its manifest
// entry in m, and it renders with the template version that the entry
// records, never the current one (brief, decision 2: an update never
// replaces a file's template). It rebuilds f's variable. In each other
// index variable of r, it keeps the links and gives each one the current
// title of its page as its label. It keeps every other recorded variable
// as it is. A README that it cannot update is kept as is,
// with a warning: that is a status, not an error. It writes the README
// with ReplaceAtomic, and returns the new entry; the caller writes the
// manifest. The error is a read or write failure only.
func UpdateIndex(root *safefs.Root, verb string, m *project.Manifest, r Readme, f Folder, page string) (IndexUpdate, error) {
	return updateIndex(root, verb, m, r, f, page, PagesAdded)
}

// updateIndex is UpdateIndex after change. change picks the advice of the
// warnings.
func updateIndex(root *safefs.Root, verb string, m *project.Manifest, r Readme, f Folder, page string, change PageChange) (IndexUpdate, error) {
	u := IndexUpdate{Path: r.Path}
	keep := func(status, why string) (IndexUpdate, error) {
		u.Status = status
		if change == PagesRemoved {
			u.Warning = fmt.Sprintf("kept %s: %s; remove its link to %s by hand", r.Path, why, page)
		} else {
			u.Warning = fmt.Sprintf("kept %s: %s; link %s by hand", r.Path, why, page)
		}
		return u, nil
	}
	i := slices.IndexFunc(m.Files, func(e project.Entry) bool { return e.Path == r.Path })

	data, err := root.ReadFile(r.Path, MaxReadmeBytes)
	var odd string
	switch {
	case IsNotExist(err):
		u.Status = IndexMissing
		if change == PagesRemoved {
			u.Warning = fmt.Sprintf("%s does not exist, so no index links %s; run lds init to create it", r.Path, page)
		} else {
			u.Warning = fmt.Sprintf("%s does not exist; run lds init to create it with an index that links %s", r.Path, page)
		}
		return u, nil
	case errors.Is(err, safefs.ErrSymlink):
		odd = "it is a symlink, and lds " + verb + " does not follow a symlink on a path that it writes"
	case errors.Is(err, safefs.ErrNotRegular):
		odd = "it is not a regular file"
	case errors.Is(err, safefs.ErrTooLarge):
		odd = fmt.Sprintf("it is over the size limit of %d bytes", MaxReadmeBytes)
	case err != nil:
		return u, fmt.Errorf("%s: reading %s: %w", verb, r.Path, UnwrapPath(err))
	}
	switch {
	case i < 0 && odd != "":
		return keep(IndexKeptUnmanaged, odd+", and it has no manifest entry")
	case i < 0:
		return keep(IndexKeptUnmanaged, "it has no manifest entry, so lds "+verb+" does not change it")
	case odd != "":
		return keep(IndexKeptModified, odd)
	}
	entry := m.Files[i]
	if project.HashPrefix+templates.Hash(data) != entry.Rendered {
		return keep(IndexKeptModified, "it differs from its manifest entry")
	}

	tmpl, ok := recordedTemplate(root, entry)
	if !ok {
		return keep(IndexKeptBaseUnknown, fmt.Sprintf(
			"the template version that rendered it (%s, %s) is not available from history or retained bases, and %s cannot supply that version",
			entry.Asset, shortHash(entry.Template), entry.Asset))
	}

	idx, err := f.Index(root)
	if err != nil {
		return u, fmt.Errorf("%s: listing the pages of %s: %w", verb, f.Dir, UnwrapPath(err))
	}
	vars := maps.Clone(entry.Vars)
	if vars == nil {
		vars = map[string]string{}
	}
	vars[f.Var] = idx
	names, err := templates.Placeholders(tmpl)
	if err == nil && !slices.Contains(names, f.Var) && change == PagesRemoved {
		// The README never had this index, so no link to a deleted page.
		u.Status = IndexCurrent
		return u, nil
	}
	if err == nil && !slices.Contains(names, f.Var) {
		return keep(IndexKeptBaseUnknown, fmt.Sprintf(
			"its template (%s, %s) has no {{%s}} variable, so it has no place for this index; run lds template update %s to give it one",
			entry.Asset, shortHash(entry.Template), f.Var, r.Path))
	}
	if err != nil || !slices.Equal(names, slices.Sorted(maps.Keys(vars))) {
		return keep(IndexKeptBaseUnknown, fmt.Sprintf(
			"its manifest entry's vars and %s do not fit the placeholders of its template (%s, %s)",
			"{{"+f.Var+"}}", entry.Asset, shortHash(entry.Template)))
	}
	// The other index variables keep their links, with the current page
	// titles as labels.
	for _, g := range r.Folders {
		if g.Var == f.Var || vars[g.Var] == "" {
			continue
		}
		fresh, err := g.Index(root)
		if err != nil {
			return u, fmt.Errorf("%s: listing the pages of %s: %w", verb, g.Dir, UnwrapPath(err))
		}
		vars[g.Var] = relabel(vars[g.Var], indexLinks(fresh))
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		return keep(IndexKeptBaseUnknown, fmt.Sprintf("its template (%s, %s) does not render: %v",
			entry.Asset, shortHash(entry.Template), strings.TrimPrefix(err.Error(), "template: ")))
	}
	if string(out) == string(data) {
		u.Status = IndexCurrent
		return u, nil
	}
	if err := templates.SaveBase(root, project.BasesDir, tmpl); err != nil {
		return u, WriteError(verb, project.BasesDir, err)
	}
	if err := root.ReplaceAtomic(r.Path, out); err != nil {
		return u, WriteError(verb, r.Path, err)
	}
	entry.Vars = vars
	entry.Rendered = project.HashPrefix + templates.Hash(out)
	u.Status, u.Entry = IndexUpdated, entry
	return u, nil
}

// recordedTemplate returns the template bytes with the hash that entry
// records: embedded history, a retained base, or a matching live asset
// for legacy entries. A corrupt retained base never falls through.
func recordedTemplate(root *safefs.Root, entry project.Entry) ([]byte, bool) {
	sha := strings.TrimPrefix(entry.Template, project.HashPrefix)
	data, ok, err := templates.LoadBase(root, project.BasesDir, sha)
	if err != nil || ok {
		return data, ok && err == nil
	}
	resolved, err := assetverb.Resolve(root.Path(), entry.Asset)
	if err != nil {
		return nil, false
	}
	if data := resolved.Bytes(); templates.Hash(data) == sha {
		return data, true
	}
	return nil, false
}

// shortHash is a manifest hash cut to 12 hex digits, for a message.
func shortHash(h string) string {
	if len(h) > len(project.HashPrefix)+12 {
		return h[:len(project.HashPrefix)+12]
	}
	return h
}
