package initverb

import (
	"fmt"
	"path"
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
	// Created lists the files the run created, in the order it wrote
	// them: the config, the READMEs sorted by path, then the manifest.
	Created []scaffold.Created `json:"created"`
	// Kept lists the README paths that existed already, sorted. init
	// never changes them.
	Kept []string `json:"kept"`
	// Manifest is StatusCreated, StatusUpdated or StatusCurrent.
	Manifest string `json:"manifest"`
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
	res := &Result{SchemaVersion: SchemaVersion, Root: rootPath, Created: []scaffold.Created{}, Kept: []string{}}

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

	// The manifest: load it when it exists.
	manifest, manifestPresent, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		return nil, err
	}

	// The READMEs: keep each one that exists, render each one that does
	// not.
	var todo []scaffold.Pending
	for _, r := range readmes(root, cfg) {
		present, err := scaffold.Probe(root, verb, r.Path)
		if err != nil {
			return nil, err
		}
		if present {
			res.Kept = append(res.Kept, r.Path)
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
	for _, p := range todo {
		if err := w.CreateFile(p); err != nil {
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
	if len(res.Created) > 0 || res.Manifest != StatusCurrent {
		res.Status = StatusCreated
	}
	return res, nil
}

// readmes lists the READMEs of the config's tracks and used layers, sorted
// by path: the engineering README, one for each used layer, and the user
// README when the project has a user track.
func readmes(root *safefs.Root, cfg *project.Config) []scaffold.Readme {
	eng := cfg.Tracks.Engineering
	out := []scaffold.Readme{{
		Path:     path.Join(eng, scaffold.ReadmeName),
		Template: templates.EngineeringReadme(),
		Values: func() (map[string]string, error) {
			return map[string]string{templates.VarLayers: scaffold.LayerList(cfg)}, nil
		},
	}}
	for _, l := range cfg.Layers {
		if l.Skip {
			continue
		}
		t, _ := templates.LayerReadme(l.Name)
		dir := cfg.LayerDir(l)
		out = append(out, scaffold.Readme{
			Path:     path.Join(dir, scaffold.ReadmeName),
			Template: t,
			Values: func() (map[string]string, error) {
				entries, err := scaffold.Pages(root, dir, "")
				if err != nil {
					return nil, err
				}
				return map[string]string{templates.VarIndex: templates.Index(entries)}, nil
			},
		})
	}
	if user := cfg.Tracks.User; user != "" {
		out = append(out, scaffold.Readme{
			Path:     path.Join(user, scaffold.ReadmeName),
			Template: templates.UserReadme(),
			Values: func() (map[string]string, error) {
				vals := map[string]string{templates.VarEngineering: templates.Dest(scaffold.RelDir(user, eng) + "/")}
				for _, f := range templates.UserFolders {
					entries, err := scaffold.Pages(root, path.Join(user, f.Folder), f.Folder)
					if err != nil {
						return nil, err
					}
					vals[f.Var] = templates.Index(entries)
				}
				return vals, nil
			},
		})
	}
	slices.SortFunc(out, func(a, b scaffold.Readme) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// fail is the error path of a write. It lets the Writer record the
// READMEs created so far, and returns the Result with the Writer's error.
func fail(w *scaffold.Writer, res *Result, cause error) (*Result, error) {
	err := w.Fail(cause)
	res.Created, res.Kept, res.Manifest = w.Created, w.Kept, w.ManifestStatus
	res.Status = StatusCurrent
	if len(res.Created) > 0 {
		res.Status = StatusCreated
	}
	return res, err
}
