package check

import (
	"errors"
	"fmt"
	"io"
	"path"
	"slices"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

// codeLayoutEmptyType is the advisory for a user type folder that holds
// only its README.
const codeLayoutEmptyType = "layout.empty-type"

// emptyType is a user type folder that holds a README and nothing else.
type emptyType struct {
	Dir    string
	Readme string
	// Fixable is true when the README is recorded in the manifest, still
	// matches its recorded hash, and holds the empty index.
	Fixable bool
}

// findEmptyTypes lists the empty user type folders of the project, in
// the order of templates.UserFolders. A project without a user track has
// none.
func findEmptyTypes(root *safefs.Root, cfg *project.Config) ([]emptyType, error) {
	if cfg.Tracks.User == "" {
		return nil, nil
	}
	var manifest *project.Manifest
	var found []emptyType
	for _, f := range templates.UserFolders {
		dir := path.Join(cfg.Tracks.User, f.Folder)
		des, err := root.ReadDir(dir)
		switch {
		case isNotExist(err), errors.Is(err, safefs.ErrSymlink):
			continue
		case err != nil:
			return nil, err
		}
		if len(des) != 1 || des[0].Name() != readmeName || !des[0].Type().IsRegular() {
			continue // hidden files, symlinks and subfolders count as content
		}
		if manifest == nil {
			if manifest, err = loadManifestQuiet(root); err != nil {
				return nil, err
			}
		}
		readme := path.Join(dir, readmeName)
		fixable, err := fixableReadme(root, manifest, readme)
		if err != nil {
			return nil, err
		}
		found = append(found, emptyType{Dir: dir, Readme: readme, Fixable: fixable})
	}
	return found, nil
}

// loadManifestQuiet returns the manifest, or an empty one when the file
// is a symlink or does not exist.
func loadManifestQuiet(root *safefs.Root) (*project.Manifest, error) {
	if _, err := root.Stat(project.ManifestFile); errors.Is(err, safefs.ErrSymlink) {
		return &project.Manifest{Version: project.ManifestVersion}, nil
	}
	m, _, err := scaffold.LoadManifest(root, "check")
	return m, err
}

// fixableReadme reports whether the README at rel is recorded, unedited
// and empty.
func fixableReadme(root *safefs.Root, m *project.Manifest, rel string) (bool, error) {
	for _, e := range m.Files {
		if e.Path != rel {
			continue
		}
		data, err := root.ReadFile(rel, scaffold.MaxReadmeBytes)
		switch {
		case errors.Is(err, safefs.ErrSymlink), errors.Is(err, safefs.ErrNotRegular), errors.Is(err, safefs.ErrTooLarge), isNotExist(err):
			return false, nil
		case err != nil:
			return false, err
		}
		return project.HashPrefix+templates.Hash(data) == e.Rendered &&
			e.Vars[templates.VarIndex] == templates.EmptyIndex, nil
	}
	return false, nil
}

// missingTypeReadme reports whether rel is the README of a user type
// folder whose folder has no entry at all, or is gone. The caller knows
// that the README itself is missing.
func missingTypeReadme(root *safefs.Root, cfg *project.Config, rel string) (bool, error) {
	if cfg.Tracks.User == "" || path.Base(rel) != readmeName {
		return false, nil
	}
	dir := path.Dir(rel)
	if path.Dir(dir) != cfg.Tracks.User || !slices.ContainsFunc(templates.UserFolders, func(f struct{ Folder, Var string }) bool {
		return f.Folder == path.Base(dir)
	}) {
		return false, nil
	}
	des, err := root.ReadDir(dir)
	switch {
	case isNotExist(err):
		return true, nil
	case errors.Is(err, safefs.ErrSymlink):
		return false, nil
	case err != nil:
		return false, err
	}
	return len(des) == 0, nil
}

// checkEmptyTypes reports each empty user type folder.
func checkEmptyTypes(r *Report, root *safefs.Root, cfg *project.Config) error {
	empty, err := findEmptyTypes(root, cfg)
	if err != nil {
		return err
	}
	for _, e := range empty {
		msg := "type folder has no page, and its README has edits or no manifest entry; move its text to a page or remove the folder"
		if e.Fixable {
			msg = "type folder has no page; run lds check --fix to remove it"
		}
		r.Add(Finding{Code: codeLayoutEmptyType, Severity: Advisory, Path: e.Dir, Message: msg, fixable: e.Fixable})
	}
	return nil
}

// Fixed is one change that --fix made.
type Fixed struct {
	Code   string `json:"code"`
	Action string `json:"action"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
}

// fixer repairs the fixable findings of one code. A later fix for another
// code adds a row to fixers.
type fixer struct {
	codes []string
	fix   func(w *scaffold.Writer, root *safefs.Root, cfg *project.Config) ([]Fixed, error)
}

var fixers = []fixer{
	{codes: []string{codeLayoutEmptyType, codeIndexReadmeMissing}, fix: fixEmptyTypes},
}

// Fix applies each fixer to proj, for the findings that rep holds. It
// writes the manifest once, and returns the changes in order.
func Fix(proj *project.Project, rep *Report) ([]Fixed, error) {
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	var todo []fixer
	for _, fx := range fixers {
		for _, f := range rep.Findings {
			if f.fixable && slices.Contains(fx.codes, f.Code) {
				todo = append(todo, fx)
				break
			}
		}
	}
	if len(todo) == 0 {
		return nil, nil
	}
	m, present, err := scaffold.LoadManifest(root, "check")
	if err != nil {
		return nil, err
	}
	w := &scaffold.Writer{Root: root, Verb: "check", Manifest: m, ManifestPresent: present}
	var fixed []Fixed
	for _, fx := range todo {
		got, err := fx.fix(w, root, proj.Config)
		fixed = append(fixed, got...)
		if err != nil {
			return fixed, w.Fail(err)
		}
	}
	return fixed, nil
}

// fixEmptyTypes removes each fixable empty type folder: the README, its
// manifest entry, and the folder. It writes the manifest before it
// removes the folders.
func fixEmptyTypes(w *scaffold.Writer, root *safefs.Root, cfg *project.Config) ([]Fixed, error) {
	empty, err := findEmptyTypes(root, cfg)
	if err != nil {
		return nil, err
	}
	var fixed, dirs []Fixed
	for _, e := range empty {
		if !e.Fixable {
			continue
		}
		if err := w.Remove(e.Readme); err != nil {
			return fixed, err
		}
		w.RemoveEntry(e.Readme)
		fixed = append(fixed, Fixed{Code: codeLayoutEmptyType, Action: "removed", Kind: "file", Path: e.Readme})
		dirs = append(dirs, Fixed{Code: codeLayoutEmptyType, Action: "removed", Kind: "folder", Path: e.Dir})
	}
	// A recorded README that is missing from an empty type folder.
	for _, e := range slices.Clone(w.Manifest.Files) {
		if _, err := root.Stat(e.Path); !isNotExist(err) {
			continue
		}
		if ok, err := missingTypeReadme(root, cfg, e.Path); err != nil {
			return fixed, err
		} else if !ok {
			continue
		}
		w.RemoveEntry(e.Path)
		fixed = append(fixed, Fixed{Code: codeIndexReadmeMissing, Action: "removed", Kind: "manifest-entry", Path: e.Path})
		if _, err := root.Stat(path.Dir(e.Path)); err == nil {
			dirs = append(dirs, Fixed{Code: codeIndexReadmeMissing, Action: "removed", Kind: "folder", Path: path.Dir(e.Path)})
		}
	}
	// The manifest no longer lists the READMEs, so write it first.
	w.ManifestStatus = scaffold.StatusCurrent
	if _, err := w.WriteManifest(); err != nil {
		return fixed, err
	}
	for _, d := range dirs {
		switch err := root.RemoveEmptyDir(d.Path); {
		case err == nil:
			fixed = append(fixed, d)
		case errors.Is(err, safefs.ErrNotEmpty), isNotExist(err):
			// A file appeared, or the folder is gone: leave it.
		default:
			return fixed, scaffold.WriteError("check", d.Path, err)
		}
	}
	return fixed, nil
}

// WriteFixed writes one "removed path" line for each change. A folder
// ends in a slash.
func WriteFixed(w io.Writer, fixed []Fixed) error {
	for _, f := range fixed {
		p := f.Path
		switch f.Kind {
		case "folder":
			p += "/"
		case "manifest-entry":
			p = "manifest entry of " + p
		}
		if _, err := fmt.Fprintf(w, "%s %s\n", f.Action, p); err != nil {
			return err
		}
	}
	return nil
}
