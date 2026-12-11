package closeverb

import (
	"bytes"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/pathtext"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// maxMentionBytes is the largest file that the mention search reads.
const maxMentionBytes = 2 << 20

// Mention is a line of text that names the path of a deleted source, in
// plain text or in a code span, in a page or in another file. A Markdown
// link to the source is a Link, not a Mention.
type Mention struct {
	// File is the file that holds the mention.
	File string `json:"file"`
	Line int    `json:"line"`
	// Source is the deleted source that the line names.
	Source string `json:"source"`
}

// mentions finds each line, in the files of the project, that names the
// path of a deleted source. The files are the ones that git lists
// (tracked, and untracked but not ignored), or the files below the root
// when it is not in a git work tree, with no folder that starts with "."
// and no vendor or node_modules folder. It skips .lds/, a file that is not
// regular, a file with a NUL byte and a file over 2 MiB. A file names a
// source by its path from the root, or by its path from the folder of the
// file when the source was below that folder. A line that a Link already
// reports is not repeated.
func mentions(root *safefs.Root, sources []string, links []Link) []Mention {
	if len(sources) == 0 {
		return nil
	}
	reported := map[string]bool{}
	for _, l := range links {
		reported[key(l.Page, l.Line, l.Source)] = true
	}
	var out []Mention
	for _, f := range listFiles(root.Path()) {
		data, err := root.ReadFile(f, maxMentionBytes)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		dir := path.Dir(f)
		// Each source is named by its path from the root, and by its path
		// from the folder of the file, which can start with "../".
		texts := make([]struct{ text, source string }, 0, 2*len(sources))
		for _, s := range sources {
			texts = append(texts, struct{ text, source string }{s, s})
			if dir != "." {
				if rel := relPath(dir, s); rel != s {
					texts = append(texts, struct{ text, source string }{rel, s})
				}
			}
		}
		for n, line := range bytes.Split(data, []byte{'\n'}) {
			for _, t := range texts {
				if bytes.Contains(line, []byte(t.text)) && pathtext.Names(line, t.text) &&
					!reported[key(f, n+1, t.source)] {
					reported[key(f, n+1, t.source)] = true
					out = append(out, Mention{File: f, Line: n + 1, Source: t.source})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Mention) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Source, b.Source)
	})
	return out
}

func key(file string, line int, source string) string {
	return fmt.Sprintf("%s\x00%d\x00%s", file, line, source)
}

// listFiles returns the paths of the files to search, relative to dir.
func listFiles(dir string) []string {
	cmd := exec.Command("git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if out, err := cmd.Output(); err == nil {
		var files []string
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" && p != project.MarkerDir && !strings.HasPrefix(p, project.MarkerDir+"/") {
				files = append(files, p)
			}
		}
		return slices.Compact(slices.Sorted(slices.Values(files)))
	}
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, err := filepath.Rel(dir, p); err == nil && d.Type().IsRegular() {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files
}

// relPath returns the path of target from the folder dir, both relative to
// the root, as slash paths. It starts with "../" for a target outside dir.
func relPath(dir, target string) string {
	d := strings.Split(dir, "/")
	t := strings.Split(target, "/")
	i := 0
	for i < len(d) && i < len(t)-1 && d[i] == t[i] {
		i++
	}
	parts := make([]string, 0, len(d)-i+len(t)-i)
	for range d[i:] {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, t[i:]...), "/")
}
