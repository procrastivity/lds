package scaffold

import (
	"bytes"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/survey"
	"github.com/procrastivity/lds/internal/templates"
)

// Stray is a file or a folder directly in the user track root that holds
// Markdown outside the four type folders and other/.
type Stray struct {
	// Path is the file or folder, relative to the project root.
	Path string
	// Files is the number of Markdown files in it: 1 for a file.
	Files int
	// File is true when Path is a Markdown file, not a folder.
	File bool
}

// Message tells the user about the stray and names lds survey as the next
// step (the survey spec, "With lds init and lds check").
func (s Stray) Message() string {
	what := "folder " + s.Path + " holds " + strconv.Itoa(s.Files) + " Markdown file(s)"
	if s.File {
		what = "file " + s.Path + " is Markdown"
	}
	return what + " outside the user type folders and other/; run lds survey to choose where each file goes"
}

// Strays lists what the user track root holds outside its README.md, the
// four type folders and other/, and that has Markdown in it, sorted by
// path. In a git work tree it counts the files that git tracks, and the
// files that it does not ignore, as lds survey does. Elsewhere it walks
// the folder, and leaves out hidden entries, symlinks and folders that it
// cannot read. A project with no user track has none. A failure to list
// is not an error: no listing means no warning. A valid survey state
// excludes files with dispositions, so a folder counts undecided files only.
func Strays(root *safefs.Root, cfg *project.Config) []Stray {
	user := cfg.Tracks.User
	if user == "" {
		return nil
	}
	files, ok := gitMarkdown(root, user)
	if !ok {
		files = walkMarkdown(root, user)
	}
	known := map[string]bool{ReadmeName: true, project.OtherName: true}
	for _, f := range templates.UserFolders {
		known[f.Folder] = true
	}
	byTop := map[string]*Stray{}
	var out []*Stray
	decisions := survey.Decisions(root, true)
	for _, f := range files {
		if decisions[f].Disposition != "" {
			continue
		}
		rel := strings.TrimPrefix(f, user+"/")
		top, _, nested := strings.Cut(rel, "/")
		if known[top] || strings.HasPrefix(top, ".") {
			continue
		}
		s := byTop[top]
		if s == nil {
			s = &Stray{Path: path.Join(user, top), File: !nested}
			byTop[top] = s
			out = append(out, s)
		}
		s.Files++
	}
	res := make([]Stray, len(out))
	for i, s := range out {
		res[i] = *s
	}
	slices.SortFunc(res, func(a, b Stray) int { return strings.Compare(a.Path, b.Path) })
	return res
}

// gitMarkdown lists the Markdown files below dir that git tracks or does
// not ignore, and that exist. ok is false when git cannot list them: no
// git, or no work tree.
func gitMarkdown(root *safefs.Root, dir string) ([]string, bool) {
	cmd := exec.Command("git", "-C", root.Path(), "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ":(literal)"+dir)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	var files []string
	for _, p := range strings.Split(out.String(), "\x00") {
		if p == "" || !strings.EqualFold(path.Ext(p), ".md") || slices.ContainsFunc(strings.Split(p, "/"), func(c string) bool { return strings.HasPrefix(c, ".") }) {
			continue
		}
		if info, err := root.Stat(p); err == nil && info.Mode().IsRegular() {
			files = append(files, p)
		}
	}
	return files, true
}

// walkMarkdown lists the Markdown files below dir. It skips hidden
// entries, symlinks and folders that it cannot read.
func walkMarkdown(root *safefs.Root, dir string) []string {
	des, err := root.ReadDir(dir)
	if err != nil {
		return nil // not a folder, a symlink, or not readable
	}
	var out []string
	for _, de := range des {
		name := de.Name()
		rel := path.Join(dir, name)
		switch {
		case strings.HasPrefix(name, "."):
		case de.IsDir():
			out = append(out, walkMarkdown(root, rel)...)
		case de.Type().IsRegular() && strings.EqualFold(path.Ext(name), ".md"):
			out = append(out, rel)
		}
	}
	return out
}
