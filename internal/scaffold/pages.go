package scaffold

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
)

// maxPageBytes is the largest page that Pages reads for a title, the
// limit that check also uses. A larger page is indexed by its file name.
const maxPageBytes = 1 << 20

// ReadmeName is the file name of a folder's README.
const ReadmeName = "README.md"

// Pages returns the index entries of the folder dir: one for each regular
// .md file directly in it, except README.md and hidden files, the pages
// that check's index rule asks the folder's README to link. Each File is
// prefix joined with the file name. A folder that does not exist, or that
// is a symlink, has no pages; symlinks in the folder are not listed.
func Pages(root *safefs.Root, dir, prefix string) ([]templates.Entry, error) {
	des, err := root.ReadDir(dir)
	switch {
	case IsNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return nil, nil
	case err != nil:
		return nil, err
	}
	var out []templates.Entry
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") || name == ReadmeName || !de.Type().IsRegular() ||
			!strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		title, err := PageTitle(root, path.Join(dir, name), name)
		if err != nil {
			return nil, err
		}
		out = append(out, templates.Entry{File: path.Join(prefix, name), Title: title})
	}
	return out, nil
}

// PageTitle is the index title of the page rel: the text of its first H1.
// It falls back to the file name when the page has no H1, cannot be read
// as a page, or has an H1 that would not stay one link in the index (a
// "[", "]" or backslash) or that check would report (a placeholder or a
// guidance comment).
func PageTitle(root *safefs.Root, rel, name string) (string, error) {
	data, err := root.ReadFile(rel, maxPageBytes)
	switch {
	case errors.Is(err, safefs.ErrTooLarge), errors.Is(err, safefs.ErrNotRegular), errors.Is(err, safefs.ErrSymlink):
		return fileTitle(name), nil
	case err != nil:
		return "", err
	case !utf8.Valid(data):
		return fileTitle(name), nil
	}
	h1, ok := markdown.Parse(string(data)).FirstH1()
	if !ok || !usableTitle(h1) {
		return fileTitle(name), nil
	}
	return h1, nil
}

func usableTitle(s string) bool {
	return s != "" && !strings.ContainsAny(s, `[]\`) &&
		!strings.Contains(s, "{{") && !strings.Contains(s, "<!--")
}

// fileTitle is a file name as an index title: "[" and "]" become "(" and
// ")", a backslash becomes "/", and "{{" is split, so the title stays the
// text of one link and holds no placeholder.
var fileTitleReplacer = strings.NewReplacer("[", "(", "]", ")", `\`, "/", "{{", "{ {", "<!--", "<! --")

func fileTitle(name string) string {
	return fileTitleReplacer.Replace(name)
}

// layerTitle is a layer's title in the engineering README's list: the
// layer name, capitalized, as the layer README templates name it.
func layerTitle(layer string) string {
	return strings.ToUpper(layer[:1]) + layer[1:]
}

// RelDir returns the path of to relative to from, two clean relative paths
// with forward slashes below the same root.
func RelDir(from, to string) string {
	f, t := strings.Split(from, "/"), strings.Split(to, "/")
	n := 0
	for n < len(f) && n < len(t) && f[n] == t[n] {
		n++
	}
	parts := make([]string, 0, len(f)-n+len(t)-n)
	for range f[n:] {
		parts = append(parts, "..")
	}
	parts = append(parts, t[n:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

// LayerList is the engineering README's VarLayers value: a link to each
// used layer folder, relative to the engineering root, in display order.
func LayerList(cfg *project.Config) string {
	var entries []templates.Entry
	for _, l := range cfg.Layers {
		if l.Skip {
			continue
		}
		entries = append(entries, templates.Entry{
			File:  RelDir(cfg.Tracks.Engineering, cfg.LayerDir(l)) + "/",
			Title: layerTitle(l.Name),
		})
	}
	return templates.LayerList(entries)
}

// IsNotExist reports a missing path, including a path through a file.
func IsNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
