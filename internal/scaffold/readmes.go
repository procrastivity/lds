package scaffold

import (
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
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
}

// Index builds the folder's index value from the pages in it.
func (f Folder) Index(root *safefs.Root) (string, error) {
	entries, err := Pages(root, f.Dir, f.Prefix, f.Exts)
	if err != nil {
		return "", err
	}
	if f.Prefix != "" && len(entries) > 0 {
		entries = append(entries, templates.Entry{File: f.Prefix + "/", Title: "All pages"})
	}
	return templates.Index(entries), nil
}

// Readmes lists the READMEs of the config's tracks and used layers, sorted
// by path: the engineering README, one for each used layer, and the user
// root and type READMEs when it has a user track. Each one's Values builds its
// variables from the files below root: init renders a README with them,
// and new rebuilds one index variable with Folders.
func Readmes(root *safefs.Root, cfg *project.Config) []Readme {
	eng := cfg.Tracks.Engineering
	out := []Readme{{
		Path:     path.Join(eng, ReadmeName),
		Template: templates.EngineeringReadme(),
		Values: func() (map[string]string, error) {
			behaviors, _ := cfg.Layer("behaviors")
			return map[string]string{
				templates.VarLayers:         LayerList(cfg),
				templates.VarAuthorityOrder: templates.AuthorityOrder(!behaviors.Skip),
			}, nil
		},
	}}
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
			out = append(out, Readme{
				Path: path.Join(user, f.Folder, ReadmeName), Template: templates.UserTypeReadme(),
				Folders: typeFolders,
				Values: indexValues(root, typeFolders, map[string]string{
					templates.VarTitle: layerTitle(strings.ReplaceAll(f.Folder, "-", " ")),
				}),
			})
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
