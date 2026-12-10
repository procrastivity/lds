package extract

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

// verb is the leaf's name in messages.
const verb = "shape extract"

// AlreadyCurrent is the human output of a run that created no page.
const AlreadyCurrent = "lds shape extract: already current"

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// CodeTargetExists is the refusal for a target that exists with other
// bytes than the page that lds shape extract writes. Package validate
// gives validate.CodeFindingsPresent and validate.CodeParity.
const CodeTargetExists = "refusal.target-exists"

// State values of a Target.
const (
	// StateCreated is a page that the run wrote.
	StateCreated = "created"
	// StateCurrent is a page that held the composed bytes already.
	StateCurrent = "current"
)

// README status values. ReadmeNone is a folder that no README indexes,
// such as an appendices folder. The others are the scaffold.Index*
// values.
const (
	ReadmeNone            = "none"
	ReadmeUpdated         = scaffold.IndexUpdated
	ReadmeCurrent         = scaffold.IndexCurrent
	ReadmeKeptModified    = scaffold.IndexKeptModified
	ReadmeKeptUnmanaged   = scaffold.IndexKeptUnmanaged
	ReadmeKeptBaseUnknown = scaffold.IndexKeptBaseUnknown
	ReadmeMissing         = scaffold.IndexMissing
)

// Status values of .lds/manifest.yaml in a Result.
const (
	ManifestUpdated   = "updated"
	ManifestUnchanged = "unchanged"
)

// Target is one entry's page.
type Target struct {
	ID string `json:"id"`
	To string `json:"to"`
	// State is StateCreated or StateCurrent.
	State string `json:"state"`
	// SHA256 is the sha256 of the page's bytes, in lowercase hex.
	SHA256 string `json:"sha256"`
	Lines  int    `json:"lines"`
}

// Readme is the README index of the new pages in one or more folders.
type Readme struct {
	// Path is the README, or "" when Status is ReadmeNone.
	Path string `json:"path"`
	// Status is one of the Readme* values.
	Status string `json:"status"`
	// Warning tells why the README was kept, or that it is missing, and
	// how to link the pages. It is "" for the other statuses.
	Warning string `json:"warning,omitempty"`
	// Pages are the new pages that the index covers, in manifest order.
	Pages []string `json:"pages"`
}

// Result is the outcome of one run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Targets are in the order of the shape manifest's entries.
	Targets []Target `json:"targets"`
	// Readmes are in the order of their first new page.
	Readmes []Readme `json:"readmes"`
	// Manifest is ManifestUpdated or ManifestUnchanged.
	Manifest string `json:"manifest"`
}

// Created reports whether the run created a page.
func (r *Result) Created() bool {
	return slices.ContainsFunc(r.Targets, func(t Target) bool { return t.State == StateCreated })
}

// Run reads the shape manifest of proj, analyzes it as lds shape validate
// does, and then extracts. It returns the analysis when it ran. When the
// analysis has an error finding, Run writes nothing and returns
// validate.FindingsError.
func Run(proj *project.Project) (*validate.Report, *Result, error) {
	report, err := validate.Run(proj)
	if err != nil {
		return nil, nil, err
	}
	if err := validate.FindingsError(report); err != nil {
		return report, nil, err
	}
	res, err := Extract(proj, report)
	return report, res, err
}

// Extract writes the page of each pending target in report, an analysis
// of proj with no finding (shape plan, item E). It refuses, before it
// writes anything, when a target exists with other bytes. It creates each
// pending page with the composed bytes, in manifest order, and leaves
// each extracted page as it is. Then it rebuilds the README index of each
// folder that got a page (scaffold.UpdateIndex), and writes
// .lds/manifest.yaml once with the READMEs' new entries. The pages get no
// manifest entry: no template renders them. A README that it cannot
// update is kept, with a warning in the Result. When a write fails, the
// error names the pages that Extract created.
func Extract(proj *project.Project, report *validate.Report) (*Result, error) {
	if report.Errors() > 0 {
		return nil, validate.FindingsError(report)
	}
	var changed, pending []string
	for _, t := range report.Targets {
		switch t.State {
		case validate.StateChanged:
			changed = append(changed, t.To)
		case validate.StatePending:
			pending = append(pending, t.To)
		case validate.StateExtracted:
		default:
			return nil, fmt.Errorf("%s: target %s has the state %s with no finding; this is a bug in lds", verb, t.To, t.State)
		}
	}
	if len(changed) > 0 {
		return nil, targetExists(changed)
	}

	res := &Result{
		SchemaVersion: SchemaVersion,
		Root:          proj.Root,
		Targets:       make([]Target, 0, len(report.Targets)),
		Readmes:       []Readme{},
		Manifest:      ManifestUnchanged,
	}
	if len(pending) == 0 {
		for _, t := range report.Targets {
			res.Targets = append(res.Targets, target(t, StateCurrent))
		}
		return res, nil
	}

	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	manifest, present, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		return nil, err
	}
	w := &scaffold.Writer{Root: root, Verb: verb, Manifest: manifest, ManifestPresent: present}
	for _, t := range report.Targets {
		if t.State != validate.StatePending {
			res.Targets = append(res.Targets, target(t, StateCurrent))
			continue
		}
		if err := w.Create(t.To, t.Data); err != nil {
			var lerr *ldserr.Error
			if !errors.As(err, &lerr) && errors.Is(err, fs.ErrExist) {
				// The page appeared after the analysis.
				err = targetExists([]string{t.To})
			}
			return nil, w.Fail(err)
		}
		res.Targets = append(res.Targets, target(t, StateCreated))
	}

	if res.Readmes, err = updateIndexes(w, proj.Config, pending); err != nil {
		return nil, w.Fail(err)
	}

	// Fail must not write the manifest again after WriteManifest failed.
	w.ManifestStatus = scaffold.StatusCurrent
	status, err := w.WriteManifest()
	if err != nil {
		return nil, w.Fail(err)
	}
	if status != scaffold.StatusCurrent {
		res.Manifest = ManifestUpdated
	}
	return res, nil
}

// target is the Result's Target for t, in state.
func target(t validate.Target, state string) Target {
	return Target{ID: t.ID, To: t.To, State: state, SHA256: templates.Hash(t.Data), Lines: t.Lines}
}

// targetExists is the CodeTargetExists refusal for the targets paths.
func targetExists(paths []string) error {
	be := "exists"
	if len(paths) > 1 {
		be = "exist"
	}
	return ldserr.New(CodeTargetExists, fmt.Sprintf(
		"%s %s with other bytes than lds shape extract writes, and lds shape extract never replaces a page; move or delete each one, or change its entry's to",
		strings.Join(paths, ", "), be))
}

// group is the new pages of one README index, or of one folder that no
// README indexes.
type group struct {
	readme  scaffold.Readme
	folders []scaffold.Folder
	indexed bool
	pages   []string
}

// updateIndexes rebuilds the README index of each folder of the pages,
// once for each folder, and adds each README's new entry to w.Entries.
// A README that indexes several folders, such as the user README, gets
// one update for each of them. Pages in a folder that no README indexes
// give a ReadmeNone Readme for that folder.
func updateIndexes(w *scaffold.Writer, cfg *project.Config, pages []string) ([]Readme, error) {
	readmes := scaffold.Readmes(w.Root, cfg)
	var groups []*group
	byKey := map[string]*group{}
	for _, p := range pages {
		dir := path.Dir(p)
		r, f, ok := scaffold.IndexOf(readmes, dir)
		key := "dir:" + dir
		if ok {
			key = "readme:" + r.Path
		}
		g := byKey[key]
		if g == nil {
			g = &group{readme: r, indexed: ok}
			byKey[key] = g
			groups = append(groups, g)
		}
		if ok && !slices.ContainsFunc(g.folders, func(x scaffold.Folder) bool { return x.Dir == f.Dir }) {
			g.folders = append(g.folders, f)
		}
		g.pages = append(g.pages, p)
	}

	// cur is the manifest with each README update so far, so that a
	// second update of one README finds its new entry. w.Manifest stays
	// as it was read, for WriteManifest.
	cur := &project.Manifest{Version: w.Manifest.Version, Files: slices.Clone(w.Manifest.Files)}
	out := make([]Readme, 0, len(groups))
	for _, g := range groups {
		if !g.indexed {
			out = append(out, Readme{Status: ReadmeNone, Pages: g.pages})
			continue
		}
		pageList := strings.Join(g.pages, ", ")
		readme := Readme{Path: g.readme.Path, Pages: g.pages}
		for _, f := range g.folders {
			u, err := scaffold.UpdateIndex(w.Root, verb, cur, g.readme, f, pageList)
			if err != nil {
				return out, err
			}
			if readme.Status != ReadmeUpdated {
				readme.Status, readme.Warning = u.Status, u.Warning
			}
			if u.Status == ReadmeUpdated {
				cur.Merge([]project.Entry{u.Entry})
				w.Entries = append(w.Entries, u.Entry)
			}
		}
		out = append(out, readme)
	}
	return out, nil
}
