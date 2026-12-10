package check

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// maxPageBytes is the largest page check reads. A larger page is skipped.
const maxPageBytes = 1 << 20

// Skip codes for files that the scan does not read.
const (
	skipScanSymlink     = "scan.symlink"
	skipScanNotFolder   = "scan.not-folder"
	skipScanTooLarge    = "scan.too-large"
	skipScanInvalidUTF8 = "scan.invalid-utf8"
	skipScanNotRegular  = "scan.not-regular"
)

// behaviorsLayer is the layer whose folder holds .feature pages.
const behaviorsLayer = "behaviors"

// page is one Markdown or .feature file below the project root. A Markdown
// page is parsed; a .feature page keeps its raw lines, since it is not
// Markdown. When reason is set, the file could not be read as a page, and
// parsed and lines are nil.
type page struct {
	path   string
	parsed *markdown.Page
	lines  []string
	reason string
	code   string
}

// pageSet holds the scanned pages, and caches every other page that a link
// needs (a fragment on a page outside the tracks).
type pageSet struct {
	root     *safefs.Root
	scanned  []string // sorted paths of the Markdown pages check examines
	features []string // sorted paths of the .feature pages check examines
	pages    map[string]*page
}

// featureDir returns the behaviors layer folder, where check examines
// .feature pages, or "" when the layer is skipped.
func featureDir(cfg *project.Config) string {
	l, ok := cfg.Layer(behaviorsLayer)
	if !ok || l.Skip {
		return ""
	}
	return cfg.LayerDir(l)
}

// scanRoots returns the folders check scans: both track roots, and any
// used layer folder that the config moves outside them. A folder inside
// another one is dropped.
func scanRoots(cfg *project.Config) []string {
	roots := []string{cfg.Tracks.Engineering}
	if cfg.Tracks.User != "" {
		roots = append(roots, cfg.Tracks.User)
	}
	for _, l := range cfg.Layers {
		if !l.Skip && l.Path != "" {
			roots = append(roots, l.Path)
		}
	}
	sort.Strings(roots)
	var out []string
	for _, r := range roots {
		if len(out) > 0 && within(r, out[len(out)-1]) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// within reports whether rel is dir or below it.
func within(rel, dir string) bool {
	return rel == dir || strings.HasPrefix(rel, dir+"/")
}

// scanPages finds the pages check examines: the root README.md, every .md
// file below the scan roots, and each .feature file directly in the
// behaviors layer folder, as the folder's README index lists them. A
// missing root is not a finding: a project need not have a user track
// yet. Symlinks are skipped, never followed.
func scanPages(r *Report, t *safefs.Root, cfg *project.Config) (*pageSet, error) {
	ps := &pageSet{root: t, pages: map[string]*page{}}
	features := featureDir(cfg)

	info, err := t.Stat("README.md")
	switch {
	case errors.Is(err, safefs.ErrSymlink):
		r.Skip(Skipped{Path: "README.md", Code: skipScanSymlink, Reason: "symlink not followed"})
	case err == nil && info.Mode().IsRegular():
		ps.scanned = append(ps.scanned, "README.md")
	case err != nil && !isNotExist(err):
		return nil, err
	}

	var walk func(rel string) error
	walk = func(rel string) error {
		entries, err := t.ReadDir(rel)
		if err != nil {
			return err
		}
		for _, e := range entries {
			child := path.Join(rel, e.Name())
			switch {
			case e.Type()&fs.ModeSymlink != 0:
				r.Skip(Skipped{Path: child, Code: skipScanSymlink, Reason: "symlink not followed"})
			case e.IsDir():
				if err := walk(child); err != nil {
					return err
				}
			case e.Type().IsRegular() && isMarkdown(child):
				ps.scanned = append(ps.scanned, child)
			case e.Type().IsRegular() && isFeature(child) && rel == features:
				ps.features = append(ps.features, child)
			}
		}
		return nil
	}
	for _, root := range scanRoots(cfg) {
		info, err := t.Stat(root)
		switch {
		case isNotExist(err):
			continue
		case errors.Is(err, safefs.ErrSymlink):
			r.Skip(Skipped{Path: root, Code: skipScanSymlink, Reason: "symlink not followed"})
			continue
		case err != nil:
			return nil, err
		case !info.IsDir():
			r.Skip(Skipped{Path: root, Code: skipScanNotFolder, Reason: "track or layer root is not a folder"})
			continue
		}
		if err := walk(root); err != nil {
			return nil, err
		}
	}
	sort.Strings(ps.scanned)
	sort.Strings(ps.features)

	for _, rel := range slices.Concat(ps.scanned, ps.features) {
		p, err := ps.get(rel)
		if err != nil {
			return nil, err
		}
		if p.reason != "" {
			r.Skip(Skipped{Path: rel, Code: p.code, Reason: p.reason})
		}
	}
	return ps, nil
}

// get returns the page at rel, reading and parsing it on first use. A
// .feature page is split into lines, not parsed. A page over maxPageBytes,
// or not valid UTF-8, comes back with a reason.
func (ps *pageSet) get(rel string) (*page, error) {
	if p, ok := ps.pages[rel]; ok {
		return p, nil
	}
	p := &page{path: rel}
	data, err := ps.root.ReadFile(rel, maxPageBytes)
	switch {
	case errors.Is(err, safefs.ErrSymlink):
		p.code, p.reason = skipScanSymlink, "symlink not followed"
	case errors.Is(err, safefs.ErrNotRegular):
		p.code, p.reason = skipScanNotRegular, "not a regular file"
	case errors.Is(err, safefs.ErrTooLarge):
		p.code, p.reason = skipScanTooLarge, "page is over 1 MiB"
	case err != nil:
		return nil, err
	case !utf8.Valid(data):
		p.code, p.reason = skipScanInvalidUTF8, "page is not valid UTF-8"
	case isFeature(rel):
		p.lines = splitLines(string(data))
	default:
		p.parsed = markdown.Parse(string(data))
	}
	ps.pages[rel] = p
	return p, nil
}

func isMarkdown(rel string) bool {
	return strings.HasSuffix(strings.ToLower(rel), ".md")
}

func isFeature(rel string) bool {
	return strings.HasSuffix(strings.ToLower(rel), ".feature")
}

// splitLines splits text into lines as markdown.Parse does: a last empty
// line is dropped, and so is a "\r" at the end of each line.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

// isNotExist reports a missing path, including a path through a file.
func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
