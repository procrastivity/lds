package scaffold

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
)

// Stray is a file or a folder directly in the user track root that holds
// Markdown outside the four type folders and other/.
type Stray struct {
	// Path is the file or folder, relative to the project root.
	Path string
	// Files is the number of Markdown files in it: 1 for a file.
	Files int
}

// Message tells the user about the stray and names lds survey as the next
// step (the survey spec, "With lds init and lds check").
func (s Stray) Message() string {
	what := "folder " + s.Path + " holds " + fmt.Sprint(s.Files) + " Markdown file(s)"
	if s.Files == 1 && !strings.HasSuffix(s.Path, "/") && strings.HasSuffix(strings.ToLower(s.Path), ".md") {
		what = "file " + s.Path + " is Markdown"
	}
	return what + " outside the user type folders and other/; run lds survey to choose where each file goes"
}

// Strays lists what the user track root holds outside its README.md, the
// four type folders and other/, and that has Markdown in it, sorted by
// path. A hidden entry and a symlink are left out. A project with no user
// track, or no user folder, has none.
func Strays(root *safefs.Root, cfg *project.Config) ([]Stray, error) {
	user := cfg.Tracks.User
	if user == "" {
		return nil, nil
	}
	known := map[string]bool{ReadmeName: true, project.OtherName: true}
	for _, f := range templates.UserFolders {
		known[f.Folder] = true
	}
	des, err := root.ReadDir(user)
	switch {
	case IsNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return nil, nil
	case err != nil:
		return nil, err
	}
	var out []Stray
	for _, de := range des {
		name := de.Name()
		rel := path.Join(user, name)
		if known[name] || strings.HasPrefix(name, ".") {
			continue
		}
		switch {
		case de.IsDir():
			n, err := countMarkdown(root, rel)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				out = append(out, Stray{Path: rel, Files: n})
			}
		case de.Type().IsRegular() && strings.EqualFold(path.Ext(name), ".md"):
			out = append(out, Stray{Path: rel, Files: 1})
		}
	}
	return out, nil
}

// countMarkdown counts the Markdown files below dir. It skips hidden
// entries and symlinks.
func countMarkdown(root *safefs.Root, dir string) (int, error) {
	des, err := root.ReadDir(dir)
	switch {
	case IsNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return 0, nil
	case err != nil:
		return 0, err
	}
	n := 0
	for _, de := range des {
		name := de.Name()
		switch {
		case strings.HasPrefix(name, "."):
		case de.IsDir():
			c, err := countMarkdown(root, path.Join(dir, name))
			if err != nil {
				return 0, err
			}
			n += c
		case de.Type().IsRegular() && strings.EqualFold(path.Ext(name), ".md"):
			n++
		}
	}
	return n, nil
}
