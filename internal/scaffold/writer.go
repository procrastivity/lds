package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
)

// Status values of a manifest write. A verb's result can use them too.
const (
	StatusCreated = "created"
	StatusCurrent = "current"
	StatusUpdated = "updated"
)

// Created is one file that a verb created, with the sha256 of its bytes in
// lowercase hex.
type Created struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Readme is one README that a verb renders.
type Readme struct {
	// Path is the README, relative to the root.
	Path     string
	Template templates.Readme
	// Folders lists the folders whose page index the README holds, one
	// for each index variable. Readmes fills it.
	Folders []Folder
	// Values returns the value of each variable that the verb can fill
	// for this README.
	Values func() (map[string]string, error)
	// Shipped lists, for a variable, each value that an earlier run of lds
	// can have rendered. AdoptReadme tries them. It is nil for a variable
	// that only one value can fill.
	Shipped map[string][]string
	// Optional marks a README that exists only when its folder has pages.
	// UpdateIndexes creates it when it adds the first page.
	Optional bool
}

// Pending is a file to create, with its raw template and manifest entry.
type Pending struct {
	Data     []byte
	Template []byte
	Entry    project.Entry
}

// RenderReadme resolves r's template through the asset chain, so a
// project or user override applies. Then it renders the template with
// exactly the template's variables. A placeholder that r has no value for
// is a CodeTemplateInvalid failure. verb is the verb's name, such as
// "init".
func RenderReadme(rootPath, verb string, r Readme) (Pending, error) {
	values, err := r.Values()
	if err != nil {
		return Pending{}, err
	}
	return renderReadme(rootPath, verb, r, values)
}

// renderReadme is RenderReadme with r's values.
func renderReadme(rootPath, verb string, r Readme, values map[string]string) (Pending, error) {
	resolved, err := assetverb.Resolve(rootPath, r.Template.Asset)
	if err != nil {
		return Pending{}, err
	}
	tmpl := resolved.Bytes()
	where := r.Template.Asset
	if resolved.Path != "" {
		where += " (" + resolved.Path + ")"
	}
	names, err := templates.Placeholders(tmpl)
	if err != nil {
		return Pending{}, ldserr.New(CodeTemplateInvalid, fmt.Sprintf("%s: %s", where, strings.TrimPrefix(err.Error(), "template: ")))
	}
	vars, unknown := pick(names, values)
	if len(unknown) > 0 {
		known := slices.Sorted(func(yield func(string) bool) {
			for k := range values {
				if !yield("{{" + k + "}}") {
					return
				}
			}
		})
		return Pending{}, ldserr.New(CodeTemplateInvalid, fmt.Sprintf("%s: lds %s has no value for %s; this README takes %s",
			where, verb, strings.Join(unknown, ", "), strings.Join(known, ", ")))
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		return Pending{}, fmt.Errorf("%s: rendering %s: %w", verb, where, err)
	}
	return pending(r.Path, r.Template.Asset, resolved.Source.String(), tmpl, vars, out), nil
}

// pick returns the value of each of names, and each name with no value
// in braces.
func pick(names []string, values map[string]string) (map[string]string, []string) {
	vars := map[string]string{}
	var unknown []string
	for _, name := range names {
		v, ok := values[name]
		if !ok {
			unknown = append(unknown, fmt.Sprintf("{{%s}}", name))
			continue
		}
		vars[name] = v
	}
	return vars, unknown
}

// pending is the file rel that tmpl rendered as out, with its manifest
// entry.
func pending(rel, asset, source string, tmpl []byte, vars map[string]string, out []byte) Pending {
	return Pending{Data: out, Template: tmpl, Entry: project.Entry{
		Path:     rel,
		Asset:    asset,
		Source:   source,
		Template: project.HashPrefix + templates.Hash(tmpl),
		Vars:     vars,
		Rendered: project.HashPrefix + templates.Hash(out),
	}}
}

// Match values of an adopted README.
const (
	// MatchCurrent is a README that equals its render with the template
	// that the asset chain gives now.
	MatchCurrent = "current"
	// MatchHistory is a README that equals its render with an earlier
	// shipped version of its template, or with an earlier shipped value.
	MatchHistory = "history"
	// MatchEdited is a README that equals no render. Its entry records
	// the render with the current template, so the file differs from it.
	MatchEdited = "edited"
)

// valueSets returns values, then a copy of values for each other value
// that shipped lists for a variable.
func valueSets(values map[string]string, shipped map[string][]string) []map[string]string {
	sets := []map[string]string{values}
	for _, name := range slices.Sorted(maps.Keys(shipped)) {
		for _, v := range shipped[name] {
			if v == values[name] {
				continue
			}
			set := maps.Clone(values)
			set[name] = v
			sets = append(sets, set)
		}
	}
	return sets
}

// AdoptReadme returns the manifest entry for the README r, which exists
// with the bytes data and has no entry. It renders r with the values
// that the folders give now: first with the template that the asset chain
// gives, then with each version of the asset that lds has shipped
// (templates.Versions). It skips a version that has a variable with no
// value. A variable that r.Shipped lists also takes each of those values,
// with the current template and with each version. The entry records the
// values that rebuild data. When the current render equals data, it gives
// the entry. Else, when the current template renders data with another
// value, the entry takes that one, as MatchHistory. Else, when several
// shipped versions render data, the entry takes the one nearest to the
// current template (nearer). When no render equals data,
// the entry is the current render, and the match is MatchEdited: the
// file differs from its entry, as a README that a person changed does.
// AdoptReadme writes nothing. A template problem of the current render
// is an error, as for RenderReadme.
func AdoptReadme(rootPath, verb string, r Readme, data []byte) (Pending, string, error) {
	values, err := r.Values()
	if err != nil {
		return Pending{}, "", err
	}
	cur, err := renderReadme(rootPath, verb, r, values)
	if err != nil {
		return Pending{}, "", err
	}
	if bytes.Equal(cur.Data, data) {
		return cur, MatchCurrent, nil
	}
	sets := valueSets(values, r.Shipped)
	for _, set := range sets[1:] {
		p, err := renderReadme(rootPath, verb, r, set)
		if err != nil {
			return Pending{}, "", err
		}
		if bytes.Equal(p.Data, data) {
			return p, MatchHistory, nil
		}
	}
	var best *Pending
	for _, tmpl := range templates.Versions(r.Template.Asset) {
		if project.HashPrefix+templates.Hash(tmpl) == cur.Entry.Template {
			continue
		}
		names, err := templates.Placeholders(tmpl)
		if err != nil {
			continue
		}
		for _, set := range sets {
			vars, unknown := pick(names, set)
			if len(unknown) > 0 {
				continue
			}
			out, err := templates.Render(tmpl, vars)
			if err != nil || !bytes.Equal(out, data) {
				continue
			}
			p := pending(r.Path, r.Template.Asset, asset.SourceEmbedded.String(), tmpl, vars, out)
			if best == nil || nearer(p.Entry.Vars, best.Entry.Vars, cur.Entry.Vars) {
				best = &p
			}
		}
	}
	if best != nil {
		return *best, MatchHistory, nil
	}
	return cur, MatchEdited, nil
}

// nearer reports whether a template version with the variables a is
// nearer to the current template, with the variables cur, than one with
// the variables b. The nearer version shares more variables with cur.
// When both share as many, it is the one with fewer variables that cur
// does not have. A tie is not nearer, so the earlier version in
// history.lock stays. A newer version mostly adds variables, so the
// nearest match is mostly the newest one, and a later template update
// changes the least.
func nearer(a, b, cur map[string]string) bool {
	score := func(vars map[string]string) (shared, extra int) {
		for name := range vars {
			if _, ok := cur[name]; ok {
				shared++
			} else {
				extra++
			}
		}
		return shared, extra
	}
	as, ae := score(a)
	bs, be := score(b)
	return as > bs || (as == bs && ae < be)
}

// Writer creates files below the root, and records each one that it
// creates. It adds the manifest entries of the files that it creates to
// the manifest.
type Writer struct {
	Root *safefs.Root
	// Verb is the verb's name, such as "init", for the messages.
	Verb string
	// Manifest is the project manifest, as LoadManifest returns it.
	Manifest *project.Manifest
	// ManifestPresent tells whether .lds/manifest.yaml exists.
	ManifestPresent bool
	// ManifestStatus is the manifest's status: StatusCreated,
	// StatusUpdated or StatusCurrent. It is empty until the caller or Fail
	// sets it. Fail writes the manifest only while it is empty.
	ManifestStatus string
	// Created lists the files created, in the order the Writer wrote them.
	Created []Created
	// Kept lists the files that CreateFile found there already.
	Kept []string
	// Entries holds the manifest entries of the files created so far.
	Entries []project.Entry
	// Deleted lists the files that Remove deleted, in order.
	Deleted []string
	// Removed lists the paths whose manifest entries RemoveEntry took out
	// of Manifest.
	Removed []string
}

// Create makes rel's folder and creates rel with data.
func (w *Writer) Create(rel string, data []byte) error {
	if err := w.Root.MkdirAll(path.Dir(rel)); err != nil {
		return WriteError(w.Verb, rel, err)
	}
	if err := w.Root.CreateExclusive(rel, data); err != nil {
		return WriteError(w.Verb, rel, err)
	}
	w.Created = append(w.Created, Created{Path: rel, SHA256: templates.Hash(data)})
	return nil
}

// Remove deletes the regular file rel, and records it in Deleted.
func (w *Writer) Remove(rel string) error {
	if err := w.Root.Remove(rel); err != nil {
		return fmt.Errorf("%s: deleting %s: %w", w.Verb, rel, UnwrapPath(err))
	}
	w.Deleted = append(w.Deleted, rel)
	return nil
}

// RemoveEntry takes the manifest entry of rel out of Manifest, and
// records rel in Removed. It reports whether rel had an entry.
func (w *Writer) RemoveEntry(rel string) bool {
	if !w.Manifest.Remove(rel) {
		return false
	}
	w.Removed = append(w.Removed, rel)
	return true
}

// CreateFile creates a pending file and records its manifest entry. A
// file that appeared since the plan was made is kept as is.
func (w *Writer) CreateFile(p Pending) error {
	if err := templates.SaveBase(w.Root, project.BasesDir, p.Template); err != nil {
		return WriteError(w.Verb, project.BasesDir, err)
	}
	err := w.Create(p.Entry.Path, p.Data)
	var lerr *ldserr.Error
	switch {
	case err == nil:
		w.Entries = append(w.Entries, p.Entry)
		return nil
	case !errors.As(err, &lerr) && errors.Is(err, fs.ErrExist):
		w.Kept = append(w.Kept, p.Entry.Path)
		return nil
	default:
		return err
	}
}

// Record adds the manifest entry of a file that exists already, such as
// a README that AdoptReadme matched. It writes the raw template to the
// retained bases, so an update can rebuild the file, but not the file.
func (w *Writer) Record(p Pending) error {
	if err := templates.SaveBase(w.Root, project.BasesDir, p.Template); err != nil {
		return WriteError(w.Verb, project.BasesDir, err)
	}
	w.Entries = append(w.Entries, p.Entry)
	return nil
}

// WriteManifest adds the entries to the manifest and writes it. It uses
// CreateExclusive for a new file and ReplaceAtomic for an existing one.
// It does not write when the entries are there already and RemoveEntry
// removed none. It returns the manifest's status.
func (w *Writer) WriteManifest() (string, error) {
	if !w.Manifest.Merge(w.Entries) && len(w.Removed) == 0 {
		return StatusCurrent, nil
	}
	data, err := w.Manifest.Encode()
	if err != nil {
		return "", fmt.Errorf("%s: %w", w.Verb, err)
	}
	if !w.ManifestPresent {
		if err := w.Create(project.ManifestFile, data); err != nil {
			return "", err
		}
		return StatusCreated, nil
	}
	if err := w.Root.ReplaceAtomic(project.ManifestFile, data); err != nil {
		return "", WriteError(w.Verb, project.ManifestFile, err)
	}
	return StatusUpdated, nil
}

// Fail is the error path of a write. It records the files created so far
// in the manifest when it can. It does this once: it does not retry a
// failed manifest write. It sets ManifestStatus, sorts Kept, and returns
// an error that names every file created or deleted before the failure.
func (w *Writer) Fail(cause error) error {
	var notes []string
	if (len(w.Entries) > 0 || len(w.Removed) > 0) && w.ManifestStatus == "" {
		w.ManifestStatus = StatusCurrent
		if status, err := w.WriteManifest(); err != nil {
			notes = append(notes, fmt.Sprintf("%s was not written: %v", project.ManifestFile, err))
		} else {
			w.ManifestStatus = status
		}
	}
	if w.ManifestStatus == "" {
		w.ManifestStatus = StatusCurrent
	}
	slices.Sort(w.Kept)
	if len(w.Created) > 0 {
		paths := make([]string, len(w.Created))
		for i, c := range w.Created {
			paths[i] = c.Path
		}
		notes = append(notes, "created before the failure: "+strings.Join(paths, ", "))
	}
	if len(w.Deleted) > 0 {
		notes = append(notes, "deleted before the failure: "+strings.Join(w.Deleted, ", "))
	}
	if len(notes) == 0 {
		return cause
	}
	suffix := "; " + strings.Join(notes, "; ")
	var lerr *ldserr.Error
	if errors.As(cause, &lerr) {
		return ldserr.New(lerr.Code, lerr.Message+suffix)
	}
	return fmt.Errorf("%w%s", cause, suffix)
}
