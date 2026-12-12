package closeverb

import (
	"errors"
	"fmt"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/verbs/check"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

// verb is the leaf's name in messages.
const verb = "shape close"

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// CodeShapeOpen is the refusal for a shape manifest that is not ready to
// close: it has a finding, a target is pending, or the former-ID page is
// missing or out of date.
const CodeShapeOpen = "refusal.shape-open"

// Workspace values of a Result.
const (
	// WorkspaceRemoved is a .lds/shape/ folder that close removed.
	WorkspaceRemoved = "removed"
	// WorkspaceKept is a .lds/shape/ folder that holds other files, so
	// close kept it.
	WorkspaceKept = "kept"
)

// KeptWarning is the warning for a kept .lds/shape/ folder.
const KeptWarning = "kept " + shape.Dir + "/: it holds other files"

// Link is a link to a deleted source.
type Link struct {
	// Page is the page that holds the link.
	Page string `json:"page"`
	Line int    `json:"line"`
	// Source is the deleted source that the link names.
	Source string `json:"source"`
}

// Result is the outcome of one run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Deleted lists the deleted sources, sorted.
	Deleted []string `json:"deleted"`
	// ManifestEntries lists the deleted sources whose .lds/manifest.yaml
	// entries close removed.
	ManifestEntries []string `json:"manifestEntries"`
	// Readmes are the README indexes of the folders of the deleted
	// sources, in the order of their first source.
	Readmes []scaffold.IndexResult `json:"readmes"`
	// Workspace is WorkspaceRemoved or WorkspaceKept.
	Workspace string `json:"workspace"`
	// Links are the links to a deleted source, in page and line order.
	Links []Link `json:"links"`
	// Mentions are the lines that name a deleted source in plain text or
	// in a code span, in the pages, the other/ pages and the code, in
	// file and line order.
	Mentions []Mention `json:"mentions"`
}

// Run reads the shape manifest of proj, analyzes it as lds shape validate
// does, and then closes the shape workspace. It returns the analysis when
// it ran. When the analysis has an error finding, Run deletes nothing and
// returns a CodeShapeOpen refusal.
func Run(proj *project.Project) (*validate.Report, *Result, error) {
	report, err := validate.Run(proj)
	if err != nil {
		return nil, nil, err
	}
	res, err := Close(proj, report)
	return report, res, err
}

// Close deletes the sources of the shape manifest and the shape workspace
// (shape plan, item F). report is the analysis of proj. Close refuses,
// before it deletes anything, on findings, missing pages, unverified
// changes or stale former IDs. Then it deletes each source and its
// .lds/manifest.yaml entry when it has one. It rebuilds the README index
// of each folder that lost a page (scaffold.UpdateIndexes), and writes
// .lds/manifest.yaml once when it changed. Then it deletes the evidence
// and shape manifest and removes .lds/shape/ when empty. Last, it lists the
// links of the tracks' pages to a deleted source. When a step fails, the
// error names the files that Close deleted.
func Close(proj *project.Project, report *validate.Report) (*Result, error) {
	if err := refusal(report); err != nil {
		return nil, err
	}
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	manifest, manifestPresent, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		return nil, err
	}

	res := &Result{
		SchemaVersion:   SchemaVersion,
		Root:            proj.Root,
		Deleted:         []string{},
		ManifestEntries: []string{},
		Readmes:         []scaffold.IndexResult{},
		Links:           []Link{},
		Mentions:        []Mention{},
	}
	w := &scaffold.Writer{Root: root, Verb: verb, Manifest: manifest, ManifestPresent: manifestPresent}
	deleted := map[string]bool{}
	// report.Sources is every recorded source, sorted by path.
	for _, src := range report.Sources {
		s := src.Path
		if err := w.Remove(s); err != nil {
			return nil, w.Fail(err)
		}
		res.Deleted = append(res.Deleted, s)
		deleted[s] = true
		// The entry goes now, so that a later failure writes the manifest
		// without it.
		if w.RemoveEntry(s) {
			res.ManifestEntries = append(res.ManifestEntries, s)
		}
	}

	// UpdateIndexes reads each folder's pages, so it runs after the
	// deletions.
	if res.Readmes, err = scaffold.UpdateIndexes(w, proj.Config, res.Deleted, scaffold.PagesRemoved); err != nil {
		return nil, w.Fail(err)
	}
	// Fail must not write the manifest again after WriteManifest failed.
	w.ManifestStatus = scaffold.StatusCurrent
	if _, err := w.WriteManifest(); err != nil {
		return nil, w.Fail(err)
	}

	if report.Evidence.Targets != nil {
		if err := w.Remove(shape.EvidenceFile); err != nil {
			return nil, w.Fail(err)
		}
	}
	if err := w.Remove(shape.File); err != nil {
		return nil, w.Fail(err)
	}
	res.Workspace = WorkspaceRemoved
	if err := root.RemoveEmptyDir(shape.Dir); err != nil {
		if !errors.Is(err, safefs.ErrNotEmpty) {
			return nil, w.Fail(fmt.Errorf("%s: removing %s: %w", verb, shape.Dir, scaffold.UnwrapPath(err)))
		}
		res.Workspace = WorkspaceKept
	}

	links, err := check.LocalLinks(root, proj.Config)
	if err != nil {
		return nil, w.Fail(fmt.Errorf("%s: reading the links of the pages: %w", verb, err))
	}
	for _, l := range links {
		if deleted[l.Target] {
			res.Links = append(res.Links, Link{Page: l.Page, Line: l.Line, Source: l.Target})
		}
	}
	res.Mentions = append(res.Mentions, mentions(root, res.Deleted, res.Links)...)
	return res, nil
}

// refusal checks all sources, targets and former IDs before any deletion.
func refusal(report *validate.Report) error {
	if n := report.Errors(); n > 0 {
		msg := fmt.Sprintf("%d error finding(s) reported; see above; lds shape close deletes nothing while the shape manifest has a finding", n)
		var stale []string
		for _, s := range report.Sources {
			if s.Status == validate.StatusStale {
				stale = append(stale, s.Path)
			}
		}
		if len(stale) > 0 {
			msg += fmt.Sprintf("; %s changed after lds shape scan, and deleting it would lose its changes: save any page edits, then run lds shape scan and lds shape validate. Verify the new extraction before reshaping",
				strings.Join(stale, ", "))
		}
		return ldserr.New(CodeShapeOpen, msg)
	}
	if problem := report.BaselineProblem(); problem != "" {
		return ldserr.New(CodeShapeOpen, problem)
	}
	var pending []string
	for _, t := range report.Targets {
		switch t.State {
		case validate.StatePending:
			pending = append(pending, t.To)
		case validate.StateExtracted, validate.StateChanged:
		default:
			return fmt.Errorf("%s: target %s has the state %s with no finding; this is a bug in lds", verb, t.To, t.State)
		}
	}
	if len(pending) > 0 {
		be := "is"
		if len(pending) > 1 {
			be = "are"
		}
		return ldserr.New(CodeShapeOpen, fmt.Sprintf(
			"%s %s pending, and lds shape close deletes the sources only after each page exists; run lds shape extract first",
			strings.Join(pending, ", "), be))
	}
	if f := report.FormerIDs; f != nil && f.State != validate.FormerIDsCurrent {
		if f.State == validate.FormerIDsForeign {
			return ldserr.New(CodeShapeOpen, fmt.Sprintf(
				"%s exists, and it is not the page that lds shape extract writes from the aliases; move it, or remove the aliases from the shape manifest",
				f.Path))
		}
		why := "does not hold the former IDs of the shape manifest"
		if f.State == validate.FormerIDsMissing {
			why = "does not exist, and the shape manifest has aliases"
		}
		return ldserr.New(CodeShapeOpen, fmt.Sprintf(
			"%s %s, and lds shape close deletes the shape manifest, the only record of the aliases; run lds shape extract first",
			f.Path, why))
	}
	return nil
}
