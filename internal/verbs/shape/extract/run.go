package extract

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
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
	// StateChanged is a page that holds other bytes than the entry gives,
	// such as a reshaped page. The run kept it as it is. The Target's
	// SHA256 and Lines are those of the bytes on disk.
	StateChanged = "changed"
	// StateUpdated is the former-ID page that the run wrote again, because
	// the aliases changed.
	StateUpdated = "updated"
)

// README status values. ReadmeNone is a folder that no README indexes,
// such as an appendices folder. The others are the scaffold.Index*
// values.
const (
	ReadmeNone            = scaffold.IndexNone
	ReadmeCreated         = scaffold.IndexCreated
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
// Its Status is one of the Readme* values, and its Pages are in manifest
// order.
type Readme = scaffold.IndexResult

// Result is the outcome of one run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Targets are in the order of the shape manifest's entries.
	Targets []Target `json:"targets"`
	// Readmes are in the order of their first new page.
	Readmes []Readme `json:"readmes"`
	// Manifest is ManifestUpdated or ManifestUnchanged.
	Manifest        string `json:"manifest"`
	EvidenceUpdated bool   `json:"evidenceUpdated"`
	// FormerIDs is the former-ID page, or nil when no entry has an alias.
	FormerIDs *FormerIDsPage `json:"formerIds,omitempty"`
}

// FormerIDsPage is the former-ID page that the run wrote or checked.
type FormerIDsPage struct {
	Path string `json:"path"`
	// State is StateCreated, StateUpdated or StateCurrent.
	State string `json:"state"`
	// Rows is the number of former IDs in the table.
	Rows int `json:"rows"`
}

// Created reports whether the run created a page.
func (r *Result) Created() bool {
	return slices.ContainsFunc(r.Targets, func(t Target) bool { return t.State == StateCreated })
}

// Wrote reports whether the run wrote pages or evidence.
func (r *Result) Wrote() bool {
	return r.EvidenceUpdated || r.Created() || (r.FormerIDs != nil && r.FormerIDs.State != StateCurrent)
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
// of proj with no finding (shape plan, item E). Only former-ID repairs
// may proceed with differing targets. It creates each pending page with
// the composed bytes, then records the created and verified baselines.
// Then it rebuilds the README index of each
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
	fidState, err := formerIDsState(report.FormerIDs)
	if err != nil {
		return nil, err
	}
	// A changed page is never written again. That refusal protects the
	// pages, not the former-ID page: when only that page needs work, the
	// run writes it and leaves each changed page as it is.
	if len(changed) > 0 && (len(pending) > 0 || (fidState != StateCreated && fidState != StateUpdated)) {
		return nil, targetExists(changed)
	}
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}

	res := &Result{
		SchemaVersion: SchemaVersion,
		Root:          proj.Root,
		Targets:       make([]Target, 0, len(report.Targets)),
		Readmes:       []Readme{},
		Manifest:      ManifestUnchanged,
	}
	if fid := report.FormerIDs; fid != nil {
		res.FormerIDs = &FormerIDsPage{Path: fid.Path, State: fidState, Rows: fid.Rows}
	}
	w := &scaffold.Writer{Root: root, Verb: verb}
	pages := len(pending) > 0 || fidState == StateCreated || fidState == StateUpdated
	if pages {
		w.Manifest, w.ManifestPresent, err = scaffold.LoadManifest(root, verb)
		if err != nil {
			return nil, err
		}
	}
	evidence, err := planEvidence(root, report)
	if err != nil {
		return nil, err
	}
	for _, t := range report.Targets {
		if t.State == validate.StateChanged {
			kept, err := keptTarget(root, t)
			if err != nil {
				return nil, w.Fail(err)
			}
			res.Targets = append(res.Targets, kept)
			continue
		}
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
	// Publish only after every planned creation succeeded. An interrupted
	// run can verify the exact pages on the next run.
	if evidence != nil {
		if err := root.ReplaceAtomic(shape.EvidenceFile, evidence); err != nil {
			return nil, w.Fail(scaffold.WriteError(verb, shape.EvidenceFile, err))
		}
		res.EvidenceUpdated = true
	}
	if !pages {
		return res, nil
	}

	// The former-ID page is a plain page: it is created once and written
	// again from the aliases each run. It has no manifest entry. Only a
	// new page goes into the README index.
	indexed := slices.Clone(pending)
	switch fidState {
	case StateCreated:
		if err := w.Create(report.FormerIDs.Path, report.FormerIDs.Data); err != nil {
			return nil, w.Fail(err)
		}
		indexed = append(indexed, report.FormerIDs.Path)
	case StateUpdated:
		if err := root.ReplaceAtomic(report.FormerIDs.Path, report.FormerIDs.Data); err != nil {
			return nil, w.Fail(scaffold.WriteError(verb, report.FormerIDs.Path, err))
		}
	}
	if len(indexed) > 0 {
		if res.Readmes, err = scaffold.UpdateIndexes(w, proj.Config, indexed, scaffold.PagesAdded); err != nil {
			return nil, w.Fail(err)
		}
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

// planEvidence upgrades legacy state and prepares the records to publish
// after creation. Kept pages can only retain an existing matching baseline.
func planEvidence(root *safefs.Root, report *validate.Report) ([]byte, error) {
	ev := report.Evidence
	ev.Targets = make(map[string]shape.Baseline)
	for _, t := range report.Targets {
		switch {
		case t.State == validate.StatePending:
			ev.Targets[t.To] = shape.Baseline{Mapping: t.Mapping, SHA256: shape.Hash(t.Data), Origin: "created"}
		case t.Baseline != "":
			ev.Targets[t.To] = report.Evidence.Targets[t.To]
		case t.State == validate.StateExtracted:
			ev.Targets[t.To] = shape.Baseline{Mapping: t.Mapping, SHA256: shape.Hash(t.Data), Origin: "verified"}
		}
	}
	if maps.Equal(ev.Targets, report.Evidence.Targets) {
		return nil, nil
	}
	if ev.Route == "" {
		route, err := shape.Upgrade(root, verb)
		if err != nil {
			return nil, err
		}
		ev.Route = route
	}
	data, err := yaml.Marshal(ev)
	if err != nil {
		return nil, err
	}
	if len(data) > scaffold.MaxStateBytes {
		return nil, fmt.Errorf("%s: %s exceeds the state size limit", verb, shape.EvidenceFile)
	}
	return data, nil
}

func target(t validate.Target, state string) Target {
	return Target{ID: t.ID, To: t.To, State: state, SHA256: templates.Hash(t.Data), Lines: t.Lines}
}

// keptTarget is the Target of a changed page that the run kept: its state
// is StateChanged, and its hash and line count come from the disk.
func keptTarget(root *safefs.Root, t validate.Target) (Target, error) {
	out := Target{ID: t.ID, To: t.To, State: StateChanged}
	data, err := root.ReadFile(t.To, 8<<20)
	switch {
	case errors.Is(err, safefs.ErrTooLarge):
		return out, nil
	case err != nil:
		return out, fmt.Errorf("%s: reading %s: %w", verb, t.To, scaffold.UnwrapPath(err))
	}
	out.SHA256, out.Lines = templates.Hash(data), shape.CountLines(data)
	return out, nil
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

// formerIDsState tells what the run does with the former-ID page fid: ""
// when there is none, StateCreated when the page does not exist,
// StateCurrent when it holds the merged bytes, and StateUpdated when it
// starts with the former-ID title and holds other bytes. A page that
// starts with another heading is not the page that lds writes, so the run
// refuses (CodeTargetExists).
func formerIDsState(fid *validate.FormerIDs) (string, error) {
	if fid == nil {
		return "", nil
	}
	switch fid.State {
	case validate.FormerIDsMissing:
		return StateCreated, nil
	case validate.FormerIDsCurrent:
		return StateCurrent, nil
	case validate.FormerIDsStale:
		return StateUpdated, nil
	}
	return "", ldserr.New(CodeTargetExists, fmt.Sprintf(
		"%s exists, and it does not start with the heading %q of the page that lds shape extract writes from the aliases; move it, or remove the aliases from the shape manifest",
		fid.Path, validate.FormerIDsTitle))
}
