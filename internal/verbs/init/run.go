package initverb

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

// verb is init's name in the messages of package scaffold.
const verb = "init"

// Status values of a Result. They are the scaffold status values.
const (
	StatusCreated = scaffold.StatusCreated
	StatusCurrent = scaffold.StatusCurrent
	StatusUpdated = scaffold.StatusUpdated
)

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// Result is the outcome of one init run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Status is StatusCreated when the run wrote anything, else
	// StatusCurrent.
	Status string `json:"status"`
	// Config is StatusCreated or StatusCurrent.
	Config string `json:"config"`
	// Ignore is the status of .lds/.gitignore: StatusCreated,
	// StatusUpdated when the run appended the updates/ line, or
	// StatusCurrent.
	Ignore string `json:"ignore"`
	// Created lists the files the run created, in the order it wrote
	// them: the config, .lds/.gitignore, the READMEs sorted by path, then
	// the manifest.
	Created []scaffold.Created `json:"created"`
	// Kept lists the README paths that existed already, sorted. init
	// never changes them.
	Kept []string `json:"kept"`
	// Recorded lists the kept READMEs that had no manifest entry and that
	// the run recorded, sorted by path.
	Recorded []Recorded `json:"recorded"`
	// Manifest is StatusCreated, StatusUpdated or StatusCurrent.
	Manifest string `json:"manifest"`
	// Warnings tell about Markdown in the user track outside the type
	// folders and other/, and name lds survey as the next step.
	Warnings []string `json:"warnings"`
}

// Recorded is a README that existed with no manifest entry, and that init
// recorded.
type Recorded struct {
	Path string `json:"path"`
	// Match tells how the README matched its template: scaffold's
	// MatchCurrent, MatchHistory or MatchEdited.
	Match string `json:"match"`
}

// Run initializes the project at root, an absolute, symlink-free folder
// (see FindRoot). It plans every write first: an invalid selection,
// config or manifest, a config that disagrees with a flag, a template
// problem, or an unsafe path stops the run before it writes anything.
// Then it writes the config, .lds/.gitignore, each missing README and
// the manifest, in that order. It creates .lds/.gitignore, or appends the
// updates/ line to it, and keeps its other lines (scaffold.PlanIgnore). It records each README that exists with no manifest entry
// (scaffold.AdoptReadme), and does not change the file.
//
// When a write fails partway, Run still records the READMEs it created in
// the manifest if it can, and returns the Result so far with an error
// that names the files it created.
func Run(rootPath string, opts Options) (*Result, error) {
	sel, err := parseSelection(opts)
	if err != nil {
		return nil, err
	}
	root, err := safefs.New(rootPath)
	if err != nil {
		return nil, err
	}
	res := &Result{SchemaVersion: SchemaVersion, Root: rootPath, Created: []scaffold.Created{}, Kept: []string{}, Recorded: []Recorded{}, Warnings: []string{}}

	// The config: load and compare it, or render a new one.
	configFile := filepath.Join(rootPath, filepath.FromSlash(project.ConfigFile))
	var (
		cfg        *project.Config
		configData []byte
	)
	present, err := scaffold.Probe(root, verb, project.ConfigFile)
	if err != nil {
		return nil, err
	}
	if present {
		data, err := root.ReadFile(project.ConfigFile, scaffold.MaxStateBytes)
		if err != nil {
			return nil, ldserr.New(project.CodeConfigInvalid, fmt.Sprintf("%s: %v", configFile, scaffold.UnwrapPath(err)))
		}
		if cfg, err = project.ParseConfig(configFile, data); err != nil {
			return nil, err
		}
		if err := compare(cfg, configFile, opts, sel); err != nil {
			return nil, err
		}
		res.Config = StatusCurrent
	} else {
		if configData, cfg, err = newConfig(configFile, sel.cfg); err != nil {
			return nil, err
		}
		res.Config = StatusCreated
	}

	// The ignore file: keep the recovery bundles out of git.
	ignore, err := scaffold.PlanIgnore(root, verb)
	if err != nil {
		return nil, err
	}
	res.Ignore = StatusCurrent

	// The manifest: load it when it exists.
	manifest, manifestPresent, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		return nil, err
	}

	// The READMEs: keep each one that exists, and record it when it has
	// no manifest entry. Render each one that does not exist.
	var todo, adopt []scaffold.Pending
	for _, r := range scaffold.Readmes(root, cfg) {
		present, err := scaffold.Probe(root, verb, r.Path)
		if err != nil {
			return nil, err
		}
		if present {
			res.Kept = append(res.Kept, r.Path)
			p, match, warning, err := planAdopt(root, manifest, r)
			if err != nil {
				return nil, err
			}
			if warning != "" {
				res.Warnings = append(res.Warnings, warning)
			}
			switch match {
			case "":
			case scaffold.MatchEdited:
				res.Warnings = append(res.Warnings, fmt.Sprintf(
					"%s matches no render of %s, so init recorded it as hand-edited; lds new does not change its index, and lds template update --force %s replaces it with the render after it saves your edits",
					r.Path, r.Template.Asset, r.Path))
				fallthrough
			default:
				adopt = append(adopt, p)
				res.Recorded = append(res.Recorded, Recorded{Path: r.Path, Match: match})
			}
			continue
		}
		p, err := scaffold.RenderReadme(rootPath, verb, r)
		if err != nil {
			return nil, err
		}
		todo = append(todo, p)
	}

	// The writes.
	w := &scaffold.Writer{
		Root: root, Verb: verb, Manifest: manifest, ManifestPresent: manifestPresent,
		Created: res.Created, Kept: res.Kept,
	}
	if configData != nil {
		if err := w.Create(project.ConfigFile, configData); err != nil {
			return fail(w, res, err)
		}
	}
	if err := ignore.Apply(root, verb); err != nil {
		return fail(w, res, err)
	}
	res.Ignore = ignore.Status
	if ignore.Status == StatusCreated {
		w.Created = append(w.Created, scaffold.Created{Path: project.IgnoreFile, SHA256: templates.Hash(ignore.Data)})
	}
	for _, p := range todo {
		if err := w.CreateFile(p); err != nil {
			return fail(w, res, err)
		}
	}
	for _, p := range adopt {
		if err := w.Record(p); err != nil {
			return fail(w, res, err)
		}
	}
	w.ManifestStatus = StatusCurrent
	if len(w.Entries) > 0 {
		status, err := w.WriteManifest()
		if err != nil {
			return fail(w, res, err)
		}
		w.ManifestStatus = status
	}
	res.Created, res.Kept, res.Manifest = w.Created, w.Kept, w.ManifestStatus
	slices.Sort(res.Kept)
	res.Status = StatusCurrent
	if len(res.Created) > 0 || res.Manifest != StatusCurrent || res.Ignore != StatusCurrent {
		res.Status = StatusCreated
	}
	slices.SortFunc(res.Recorded, func(a, b Recorded) int { return strings.Compare(a.Path, b.Path) })
	for _, s := range scaffold.Strays(root, cfg) {
		res.Warnings = append(res.Warnings, s.Message())
	}
	return res, nil
}

// fail is the error path of a write. It lets the Writer record the
// READMEs created so far, and returns the Result with the Writer's error.
func fail(w *scaffold.Writer, res *Result, cause error) (*Result, error) {
	err := w.Fail(cause)
	res.Created, res.Kept, res.Manifest = w.Created, w.Kept, w.ManifestStatus
	res.Status = StatusCurrent
	if len(res.Created) > 0 || res.Ignore != StatusCurrent {
		res.Status = StatusCreated
	}
	return res, err
}

// planAdopt returns the manifest entry for the existing README r when
// manifest has no entry for it, and how it matched. match is "" when r
// has an entry already, or when init cannot read it. A README over the
// size limit stays unrecorded, with a warning.
func planAdopt(root *safefs.Root, manifest *project.Manifest, r scaffold.Readme) (p scaffold.Pending, match, warning string, err error) {
	if slices.ContainsFunc(manifest.Files, func(e project.Entry) bool { return e.Path == r.Path }) {
		return p, "", "", nil
	}
	data, err := root.ReadFile(r.Path, scaffold.MaxReadmeBytes)
	switch {
	case errors.Is(err, safefs.ErrTooLarge):
		return p, "", fmt.Sprintf("%s is over the size limit of %d bytes, so init did not record it", r.Path, scaffold.MaxReadmeBytes), nil
	case err != nil:
		return p, "", "", fmt.Errorf("%s: reading %s: %w", verb, r.Path, scaffold.UnwrapPath(err))
	}
	p, match, err = scaffold.AdoptReadme(root.Path(), verb, r, data)
	return p, match, "", err
}
