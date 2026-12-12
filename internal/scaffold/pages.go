package scaffold

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
)

// MaxPageBytes is the largest page that Pages reads for a title, the
// limit that check also uses. A larger page is indexed by its file name.
const MaxPageBytes = 1 << 20

// ReadmeName is the file name of a folder's README.
const ReadmeName = "README.md"

// Pages returns the index entries of the folder dir: one for each regular
// file directly in it whose extension is in exts, except README.md and
// hidden files, the pages that check's index rule asks the folder's
// README to link. The extension match ignores case. Each File is prefix
// joined with the file name. A folder that does not exist, or that is a
// symlink, has no pages; symlinks in the folder are not listed. A .feature
// file is titled by FeatureTitle, any other page by PageTitle. When
// include is set, it selects paths from the README before titles are read.
func Pages(root *safefs.Root, dir, prefix string, exts []string, include func(string) bool) ([]templates.Entry, error) {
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
		ext := strings.ToLower(path.Ext(name))
		if strings.HasPrefix(name, ".") || name == ReadmeName || !de.Type().IsRegular() || !slices.Contains(exts, ext) {
			continue
		}
		file := path.Join(prefix, name)
		if include != nil && !include(file) {
			continue
		}
		title := PageTitle
		if ext == featureExt {
			title = FeatureTitle
		}
		t, err := title(root, path.Join(dir, name), name)
		if err != nil {
			return nil, err
		}
		out = append(out, templates.Entry{File: file, Title: t})
	}
	return out, nil
}

// PagesTree is Pages for the folder dir and all its subfolders. Each File
// is prefix joined with the path below dir. A README.md in dir is not a
// page, but a README.md in a subfolder is. A hidden entry, a symlink and a
// folder that is not readable as a folder are left out.
func PagesTree(root *safefs.Root, dir, prefix string, exts []string) ([]templates.Entry, error) {
	var out []templates.Entry
	var walk func(rel string) error
	walk = func(rel string) error {
		des, err := root.ReadDir(path.Join(dir, rel))
		switch {
		case IsNotExist(err), errors.Is(err, safefs.ErrSymlink):
			return nil
		case err != nil:
			return err
		}
		for _, de := range des {
			name := de.Name()
			sub := path.Join(rel, name)
			switch {
			case strings.HasPrefix(name, "."):
			case de.IsDir():
				if err := walk(sub); err != nil {
					return err
				}
			case !de.Type().IsRegular() || !slices.Contains(exts, strings.ToLower(path.Ext(name))):
			case rel == "" && name == ReadmeName:
			default:
				t, err := PageTitle(root, path.Join(dir, sub), name)
				if err != nil {
					return err
				}
				out = append(out, templates.Entry{File: path.Join(prefix, sub), Title: t})
			}
		}
		return nil
	}
	return out, walk("")
}

// featureExt is the extension of a Gherkin page.
const featureExt = ".feature"

// FeatureTitle is the index title of the Gherkin page rel: the text after
// the first "Feature:" keyword at the start of a line (leading spaces and
// tabs allowed), trimmed. It falls back to the file name as PageTitle
// does: when there is no such line, the page cannot be read as text, or
// the title is not usable in an index.
func FeatureTitle(root *safefs.Root, rel, name string) (string, error) {
	data, ok, err := readPage(root, rel)
	switch {
	case err != nil:
		return "", err
	case !ok:
		return fileTitle(name), nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), "Feature:")
		if !found {
			continue
		}
		if t := strings.TrimSpace(rest); usableTitle(t) {
			return t, nil
		}
		break
	}
	return fileTitle(name), nil
}

// readPage reads the page rel for its title. ok is false when the page
// cannot be read as a page: too large, not a regular file, a symlink, or
// not UTF-8.
func readPage(root *safefs.Root, rel string) ([]byte, bool, error) {
	data, err := root.ReadFile(rel, MaxPageBytes)
	switch {
	case errors.Is(err, safefs.ErrTooLarge), errors.Is(err, safefs.ErrNotRegular), errors.Is(err, safefs.ErrSymlink):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !utf8.Valid(data):
		return nil, false, nil
	}
	return data, true, nil
}

// PageTitle is the index title of the page rel: the text of its first H1.
// It falls back to the file name when the page has no H1, cannot be read
// as a page, or has an H1 that would not stay one link in the index (a
// "[", "]" or backslash) or that check would report (a placeholder or a
// guidance comment).
func PageTitle(root *safefs.Root, rel, name string) (string, error) {
	data, ok, err := readPage(root, rel)
	if err != nil {
		return "", err
	}
	if !ok {
		return fileTitle(name), nil
	}
	return TitleOf(data, name), nil
}

// TitleOf is PageTitle for a page that the caller has read: the text of
// the first H1 of data, or the file name when data is not UTF-8, has no
// H1, or has an H1 that is not usable as link text.
func TitleOf(data []byte, name string) string {
	if !utf8.Valid(data) {
		return fileTitle(name)
	}
	h1, ok := markdown.Parse(string(data)).FirstH1()
	if !ok || !usableTitle(h1) {
		return fileTitle(name)
	}
	return h1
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
	return layerList(cfg, false)
}

// layerList is LayerList with a last entry for the other/ folder when
// other is true.
func layerList(cfg *project.Config, other bool) string {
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
	if other {
		entries = append(entries, templates.OtherEntry)
	}
	return templates.LayerList(entries)
}

// IsNotExist reports a missing path, including a path through a file.
func IsNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
