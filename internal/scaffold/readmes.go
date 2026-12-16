package scaffold

import (
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/survey"
	"github.com/procrastivity/lds/internal/templates"
)

// Folder is a folder whose pages a README indexes in one variable.
type Folder struct {
	// Dir is the folder, relative to the root.
	Dir string
	// Prefix is the path from the README's folder to Dir: "" when the
	// README is in Dir.
	Prefix string
	// Var is the README variable that holds the index.
	Var string
	// Exts lists the file extensions of the pages that the index lists.
	Exts []string
	// Tree makes the index cover the pages in the subfolders of Dir too.
	// Each entry's file is its path below Dir. The other/ folders use it,
	// because a moved file keeps its path.
	Tree bool
	// Include selects direct pages before reading their titles.
	Include func(file string) bool
	// Section, when set, replaces the index with a value that it builds
	// from the selected entries.
	Section func(entries []templates.Entry) string
}

// Holds reports whether a page in the folder dir belongs to f.
func (f Folder) Holds(dir string) bool {
	return dir == f.Dir || (f.Tree && strings.HasPrefix(dir, f.Dir+"/"))
}

// Index builds the folder's index value from the pages in it.
func (f Folder) Index(root *safefs.Root) (string, error) {
	var entries []templates.Entry
	var err error
	if f.Tree {
		entries, err = PagesTree(root, f.Dir, f.Prefix, f.Exts)
	} else {
		entries, err = Pages(root, f.Dir, f.Prefix, f.Exts, f.Include)
	}
	if err != nil {
		return "", err
	}
	if f.Section != nil {
		return f.Section(entries), nil
	}
	if f.Prefix != "" && len(entries) > 0 {
		entries = append(entries, templates.Entry{File: f.Prefix + "/", Title: "All pages"})
	}
	return templates.Index(entries), nil
}

// Readmes lists the READMEs of the config's tracks and used layers, sorted
// by path: the engineering README, one for each used layer, and the user
// root README when it has a user track, and a type README for each type
// folder that has pages or a README. Each one's Values builds its
// variables from the files below root: init renders a README with them,
// and new rebuilds one index variable with Folders.
func Readmes(root *safefs.Root, cfg *project.Config) []Readme {
	eng := cfg.Tracks.Engineering
	// The layers list also links the other/ folder when it has pages, so
	// an engineering README from an older template links it too.
	engOther := otherFolder(eng, templates.VarLayers, func(pages bool) string {
		return layerList(cfg, pages)
	})
	out := []Readme{{
		Path:     path.Join(eng, ReadmeName),
		Template: templates.EngineeringReadme(),
		Folders:  []Folder{engOther},
		Values: func() (map[string]string, error) {
			behaviors, _ := cfg.Layer("behaviors")
			layers, err := engOther.Index(root)
			if err != nil {
				return nil, err
			}
			return map[string]string{
				templates.VarLayers:         layers,
				templates.VarAuthorityOrder: templates.AuthorityOrder(!behaviors.Skip),
			}, nil
		},
	}}
	if r, ok := otherReadme(root, engOther); ok {
		out = append(out, r)
	}
	for _, l := range cfg.Layers {
		if l.Skip {
			continue
		}
		t, _ := templates.LayerReadme(l.Name)
		dir := cfg.LayerDir(l)
		folders := []Folder{{Dir: dir, Var: templates.VarIndex, Exts: templates.PageExts(templates.PlaceLayer, l.Name)}}
		out = append(out, Readme{
			Path:     path.Join(dir, ReadmeName),
			Template: t,
			Folders:  folders,
			Values:   indexValues(root, folders, nil),
		})
	}
	if user := cfg.Tracks.User; user != "" {
		folders := make([]Folder, 0, len(templates.UserFolders))
		for _, f := range templates.UserFolders {
			folders = append(folders, Folder{
				Dir: path.Join(user, f.Folder), Prefix: f.Folder, Var: f.Var,
				Exts: templates.PageExts(templates.PlaceUser, f.Folder),
			})
			typeFolders := []Folder{{
				Dir: path.Join(user, f.Folder), Var: templates.VarIndex,
				Exts: templates.PageExts(templates.PlaceUser, f.Folder),
			}}
			if r, ok := typeReadme(root, user, f.Folder, typeFolders); ok {
				out = append(out, r)
			}
		}
		userOther := otherFolder(user, templates.VarOther, templates.OtherSentence)
		folders = append(folders, userOther)
		decisions := survey.Decisions(root, true)
		folders = append(folders, Folder{
			Dir: user, Var: templates.VarStay, Exts: []string{".md"},
			Include: func(file string) bool {
				return decisions[path.Join(user, file)].Disposition == survey.DispStay
			},
			Section: func(entries []templates.Entry) string {
				if len(entries) == 0 {
					return ""
				}
				return "## Files kept in place\n\n" + templates.Index(entries)
			},
		})
		if r, ok := otherReadme(root, userOther); ok {
			out = append(out, r)
		}
		out = append(out, Readme{
			Path:     path.Join(user, ReadmeName),
			Template: templates.UserReadme(),
			Folders:  folders,
			Values: indexValues(root, folders, map[string]string{
				templates.VarEngineering: templates.Dest(RelDir(user, eng) + "/"),
			}),
		})
	}
	slices.SortFunc(out, func(a, b Readme) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// otherFolder is the other/ folder of the track root, as the track
// README's folder: its variable holds a value that section builds from
// whether the folder has pages.
func otherFolder(trackRoot, variable string, section func(pages bool) string) Folder {
	return Folder{
		Dir: path.Join(trackRoot, project.OtherName), Prefix: project.OtherName, Var: variable,
		Exts: []string{".md"}, Tree: true,
		Section: func(entries []templates.Entry) string { return section(len(entries) > 0) },
	}
}

// otherReadme is the README of the other/ folder that track names. It
// exists when the folder has pages, or when its README is there already,
// so an index that lost its last page renders the empty index. ok is
// false for a folder with no pages and no README. A verb that adds the
// first page creates the README (Optional).
func otherReadme(root *safefs.Root, track Folder) (Readme, bool) {
	entries, err := PagesTree(root, track.Dir, "", track.Exts)
	if err != nil {
		return Readme{}, false
	}
	readme := path.Join(track.Dir, ReadmeName)
	if len(entries) == 0 {
		if info, err := root.Stat(readme); err != nil || !info.Mode().IsRegular() {
			return Readme{}, false
		}
	}
	folders := []Folder{{Dir: track.Dir, Var: templates.VarIndex, Exts: track.Exts, Tree: true}}
	return Readme{
		Path:     readme,
		Template: templates.OtherReadme(),
		Folders:  folders,
		Values:   indexValues(root, folders, nil),
		Optional: true,
	}, true
}

// typeReadme is the README of the user type folder name. It exists when
// the folder has pages, or when its README is there already, so an index
// that lost its last page renders the empty index. ok is false for a
// folder with no pages and no README. A verb that adds the first page
// creates the README (Optional).
func typeReadme(root *safefs.Root, user, name string, folders []Folder) (Readme, bool) {
	dir := path.Join(user, name)
	exts := templates.PageExts(templates.PlaceUser, name)
	entries, err := Pages(root, dir, "", exts, nil)
	if err != nil {
		return Readme{}, false
	}
	readme := path.Join(dir, ReadmeName)
	if len(entries) == 0 {
		if info, err := root.Stat(readme); err != nil || !info.Mode().IsRegular() {
			return Readme{}, false
		}
	}
	return Readme{
		Path: readme, Template: templates.UserTypeReadme(),
		Folders: folders,
		Values: indexValues(root, folders, map[string]string{
			templates.VarTitle: layerTitle(strings.ReplaceAll(name, "-", " ")),
		}),
		Optional: true,
	}, true
}

// indexValues returns a Readme's Values: the index of each folder, and
// the fixed values.
func indexValues(root *safefs.Root, folders []Folder, fixed map[string]string) func() (map[string]string, error) {
	return func() (map[string]string, error) {
		vals := map[string]string{}
		for k, v := range fixed {
			vals[k] = v
		}
		for _, f := range folders {
			idx, err := f.Index(root)
			if err != nil {
				return nil, err
			}
			vals[f.Var] = idx
		}
		return vals, nil
	}
}

// IndexOf returns the README of readmes that indexes the pages of the
// folder dir, and that folder. ok is false when no README indexes dir.
func IndexOf(readmes []Readme, dir string) (r Readme, f Folder, ok bool) {
	for _, r := range readmes {
		for _, f := range r.Folders {
			if f.Dir == dir {
				return r, f, true
			}
		}
	}
	return Readme{}, Folder{}, false
}

// IndexVars returns the values that lds computes for the README rel from
// the pages in its folders, for each of the names: the README index
// variables. A name that is not an index variable of rel is left out, and
// so is a README that lds does not manage. lds template update uses this
// to fill an index variable that the recorded entry does not have.
func IndexVars(root *safefs.Root, cfg *project.Config, rel string, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, r := range Readmes(root, cfg) {
		if r.Path != rel {
			continue
		}
		for _, f := range r.Folders {
			if !slices.Contains(names, f.Var) {
				continue
			}
			idx, err := f.Index(root)
			if err != nil {
				return nil, err
			}
			out[f.Var] = idx
		}
	}
	return out, nil
}
