package initverb

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
)

// CodeUnsafePath is the refusal for a symlink, or a file that is not what
// init expects, on a path that init writes.
const CodeUnsafePath = "refusal.unsafe-path"

// CodeTemplateInvalid is the failure for a README template, such as a
// project override, with a placeholder that init has no value for.
const CodeTemplateInvalid = "validation.template"

// Status values of a Result.
const (
	StatusCreated = "created"
	StatusCurrent = "current"
	StatusUpdated = "updated"
)

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// maxStateBytes is the largest config or manifest init reads.
const maxStateBytes = 4 << 20

// Created is one file that init created, with the sha256 of its bytes in
// lowercase hex.
type Created struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Result is the outcome of one init run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Status is StatusCreated when the run wrote anything, else
	// StatusCurrent.
	Status string `json:"status"`
	// Config is StatusCreated or StatusCurrent.
	Config string `json:"config"`
	// Created lists the files the run created, in the order it wrote
	// them: the config, the READMEs sorted by path, then the manifest.
	Created []Created `json:"created"`
	// Kept lists the README paths that existed already, sorted. init
	// never changes them.
	Kept []string `json:"kept"`
	// Manifest is StatusCreated, StatusUpdated or StatusCurrent.
	Manifest string `json:"manifest"`
}

// readme is one README that init scaffolds.
type readme struct {
	path     string // the README, relative to the root
	template templates.Readme
	// values returns the value of each variable that init can fill for
	// this README.
	values func() (map[string]string, error)
}

// pending is a README to create: its bytes and its manifest entry.
type pending struct {
	data  []byte
	entry Entry
}

// Run initializes the project at root, an absolute, symlink-free folder
// (see FindRoot). It plans every write first: an invalid selection,
// config or manifest, a config that disagrees with a flag, a template
// problem, or an unsafe path stops the run before it writes anything.
// Then it writes the config, each missing README and the manifest, in
// that order.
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
	res := &Result{SchemaVersion: SchemaVersion, Root: rootPath, Created: []Created{}, Kept: []string{}}

	// The config: load and compare it, or render a new one.
	configFile := filepath.Join(rootPath, filepath.FromSlash(project.ConfigFile))
	var (
		cfg        *project.Config
		configData []byte
	)
	present, err := probe(root, project.ConfigFile)
	if err != nil {
		return nil, err
	}
	if present {
		data, err := root.ReadFile(project.ConfigFile, maxStateBytes)
		if err != nil {
			return nil, ldserr.New(project.CodeConfigInvalid, fmt.Sprintf("%s: %v", configFile, unwrapPath(err)))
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

	// The manifest: load it when it exists.
	manifestFile := filepath.Join(rootPath, filepath.FromSlash(ManifestFile))
	manifestPresent, err := probe(root, ManifestFile)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{Version: ManifestVersion}
	if manifestPresent {
		data, err := root.ReadFile(ManifestFile, maxStateBytes)
		if err != nil {
			return nil, ldserr.New(CodeManifestInvalid, fmt.Sprintf("%s: %v", manifestFile, unwrapPath(err)))
		}
		if manifest, err = ParseManifest(manifestFile, data); err != nil {
			return nil, err
		}
	}

	// The READMEs: keep each one that exists, render each one that does
	// not.
	var todo []pending
	for _, r := range readmes(root, cfg) {
		present, err := probe(root, r.path)
		if err != nil {
			return nil, err
		}
		if present {
			res.Kept = append(res.Kept, r.path)
			continue
		}
		p, err := renderReadme(rootPath, r)
		if err != nil {
			return nil, err
		}
		todo = append(todo, p)
	}

	// The writes.
	w := &writer{root: root, res: res, manifest: manifest, manifestPresent: manifestPresent}
	if configData != nil {
		if err := w.create(project.ConfigFile, configData); err != nil {
			return w.fail(err)
		}
	}
	for _, p := range todo {
		if err := w.createReadme(p); err != nil {
			return w.fail(err)
		}
	}
	res.Manifest = StatusCurrent
	if len(w.entries) > 0 {
		status, err := w.writeManifest()
		if err != nil {
			return w.fail(err)
		}
		res.Manifest = status
	}
	slices.Sort(res.Kept)
	res.Status = StatusCurrent
	if len(res.Created) > 0 || res.Manifest != StatusCurrent {
		res.Status = StatusCreated
	}
	return res, nil
}

// readmes lists the READMEs of the config's tracks and used layers, sorted
// by path: the engineering README, one for each used layer, and the user
// README when the project has a user track.
func readmes(root *safefs.Root, cfg *project.Config) []readme {
	eng := cfg.Tracks.Engineering
	out := []readme{{
		path:     path.Join(eng, readmeName),
		template: templates.EngineeringReadme(),
		values: func() (map[string]string, error) {
			return map[string]string{templates.VarLayers: layerList(cfg)}, nil
		},
	}}
	for _, l := range cfg.Layers {
		if l.Skip {
			continue
		}
		t, _ := templates.LayerReadme(l.Name)
		dir := cfg.LayerDir(l)
		out = append(out, readme{
			path:     path.Join(dir, readmeName),
			template: t,
			values: func() (map[string]string, error) {
				entries, err := pages(root, dir, "")
				if err != nil {
					return nil, err
				}
				return map[string]string{templates.VarIndex: templates.Index(entries)}, nil
			},
		})
	}
	if user := cfg.Tracks.User; user != "" {
		out = append(out, readme{
			path:     path.Join(user, readmeName),
			template: templates.UserReadme(),
			values: func() (map[string]string, error) {
				vals := map[string]string{templates.VarEngineering: templates.Dest(relDir(user, eng) + "/")}
				for _, f := range templates.UserFolders {
					entries, err := pages(root, path.Join(user, f.Folder), f.Folder)
					if err != nil {
						return nil, err
					}
					vals[f.Var] = templates.Index(entries)
				}
				return vals, nil
			},
		})
	}
	slices.SortFunc(out, func(a, b readme) int { return strings.Compare(a.path, b.path) })
	return out
}

// renderReadme resolves r's template through the asset chain, so a
// project or user override applies, and renders it with exactly the
// template's variables.
func renderReadme(rootPath string, r readme) (pending, error) {
	resolved, err := assetverb.Resolve(rootPath, r.template.Asset)
	if err != nil {
		return pending{}, err
	}
	tmpl := resolved.Bytes()
	where := r.template.Asset
	if resolved.Path != "" {
		where += " (" + resolved.Path + ")"
	}
	names, err := templates.Placeholders(tmpl)
	if err != nil {
		return pending{}, ldserr.New(CodeTemplateInvalid, fmt.Sprintf("%s: %s", where, strings.TrimPrefix(err.Error(), "template: ")))
	}
	values, err := r.values()
	if err != nil {
		return pending{}, err
	}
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
	if len(unknown) > 0 {
		known := slices.Sorted(func(yield func(string) bool) {
			for k := range values {
				if !yield("{{" + k + "}}") {
					return
				}
			}
		})
		return pending{}, ldserr.New(CodeTemplateInvalid, fmt.Sprintf("%s: lds init has no value for %s; this README takes %s",
			where, strings.Join(unknown, ", "), strings.Join(known, ", ")))
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		return pending{}, fmt.Errorf("init: rendering %s: %w", where, err)
	}
	return pending{data: out, entry: Entry{
		Path:     r.path,
		Asset:    r.template.Asset,
		Source:   resolved.Source.String(),
		Template: HashPrefix + templates.Hash(tmpl),
		Vars:     vars,
		Rendered: HashPrefix + templates.Hash(out),
	}}, nil
}

// probe reports whether the file rel exists, checking each component on
// its way without following symlinks. A symlink on the way, a component
// that is not a folder, or a file at rel that is not a regular file is a
// CodeUnsafePath refusal that names that path.
func probe(root *safefs.Root, rel string) (bool, error) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		cur := strings.Join(parts[:i+1], "/")
		info, err := root.Stat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case errors.Is(err, safefs.ErrSymlink):
			return false, unsafePath(cur, "is a symlink; lds init does not follow a symlink on a path that it writes")
		case err != nil:
			return false, err
		}
		last := i == len(parts)-1
		if !last && !info.IsDir() {
			return false, unsafePath(cur, "is not a folder; lds init needs a folder there")
		}
		if last && !info.Mode().IsRegular() {
			return false, unsafePath(cur, "is not a regular file; lds init needs a file there")
		}
	}
	return true, nil
}

func unsafePath(rel, why string) error {
	return ldserr.New(CodeUnsafePath, rel+" "+why)
}

// unwrapPath drops a PathError's operation and path, which the caller's
// message already names.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// writer creates files below the root and records them in the Result.
type writer struct {
	root            *safefs.Root
	res             *Result
	manifest        *Manifest
	manifestPresent bool
	// entries holds the manifest entries of the READMEs created so far.
	entries []Entry
}

// create makes rel's folder and creates rel with data.
func (w *writer) create(rel string, data []byte) error {
	if err := w.root.MkdirAll(path.Dir(rel)); err != nil {
		return writeError(rel, err)
	}
	if err := w.root.CreateExclusive(rel, data); err != nil {
		return writeError(rel, err)
	}
	w.res.Created = append(w.res.Created, Created{Path: rel, SHA256: templates.Hash(data)})
	return nil
}

// createReadme creates a README and records its manifest entry. A README
// that appeared since the plan was made is kept as is.
func (w *writer) createReadme(p pending) error {
	err := w.create(p.entry.Path, p.data)
	var lerr *ldserr.Error
	switch {
	case err == nil:
		w.entries = append(w.entries, p.entry)
		return nil
	case !errors.As(err, &lerr) && errors.Is(err, fs.ErrExist):
		w.res.Kept = append(w.res.Kept, p.entry.Path)
		return nil
	default:
		return err
	}
}

// writeManifest adds the entries to the manifest and writes it:
// CreateExclusive for a new file, ReplaceAtomic for an existing one, and
// no write when the entries are there already.
func (w *writer) writeManifest() (string, error) {
	if !w.manifest.merge(w.entries) {
		return StatusCurrent, nil
	}
	data, err := w.manifest.Encode()
	if err != nil {
		return "", err
	}
	if !w.manifestPresent {
		if err := w.create(ManifestFile, data); err != nil {
			return "", err
		}
		return StatusCreated, nil
	}
	if err := w.root.ReplaceAtomic(ManifestFile, data); err != nil {
		return "", writeError(ManifestFile, err)
	}
	return StatusUpdated, nil
}

// fail is the error path of a write. It records the READMEs created so
// far in the manifest when it can (once: a failed manifest write is not
// retried), and returns the Result with an error that names every file
// created before the failure.
func (w *writer) fail(cause error) (*Result, error) {
	var notes []string
	if len(w.entries) > 0 && w.res.Manifest == "" {
		w.res.Manifest = StatusCurrent
		if status, err := w.writeManifest(); err != nil {
			notes = append(notes, fmt.Sprintf("%s was not written: %v", ManifestFile, err))
		} else {
			w.res.Manifest = status
		}
	}
	if w.res.Manifest == "" {
		w.res.Manifest = StatusCurrent
	}
	slices.Sort(w.res.Kept)
	w.res.Status = StatusCurrent
	if len(w.res.Created) > 0 {
		w.res.Status = StatusCreated
		paths := make([]string, len(w.res.Created))
		for i, c := range w.res.Created {
			paths[i] = c.Path
		}
		notes = append(notes, "created before the failure: "+strings.Join(paths, ", "))
	}
	if len(notes) == 0 {
		return w.res, cause
	}
	suffix := "; " + strings.Join(notes, "; ")
	var lerr *ldserr.Error
	if errors.As(cause, &lerr) {
		return w.res, ldserr.New(lerr.Code, lerr.Message+suffix)
	}
	return w.res, fmt.Errorf("%w%s", cause, suffix)
}

// writeError gives a write failure its code: a symlink, or a file where a
// folder must be, is a CodeUnsafePath refusal. A file that exists already
// keeps its fs.ErrExist identity, for createReadme.
func writeError(rel string, err error) error {
	var pe *fs.PathError
	at := rel
	if errors.As(err, &pe) && pe.Path != "" {
		at = pe.Path
	}
	switch {
	case errors.Is(err, safefs.ErrSymlink):
		return unsafePath(at, "is a symlink; lds init does not follow a symlink on a path that it writes")
	case errors.Is(err, syscall.ENOTDIR):
		return unsafePath(at, "is not a folder; lds init needs a folder there")
	case errors.Is(err, fs.ErrExist):
		return err
	default:
		return fmt.Errorf("init: writing %s: %w", rel, unwrapPath(err))
	}
}
