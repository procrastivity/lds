package check

import (
	"errors"
	"io/fs"
	"path"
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

// page is one Markdown file below the project root. When reason is set,
// the file could not be read as a page, and parsed is nil.
type page struct {
	path   string
	parsed *markdown.Page
	reason string
	code   string
}

// pageSet holds the scanned pages, and caches every other page that a link
// needs (a fragment on a page outside the tracks).
type pageSet struct {
	root    *safefs.Root
	scanned []string // sorted paths of the pages check examines
	pages   map[string]*page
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

// scanPages finds the pages check examines: the root README.md, and every
// .md file below the scan roots. A missing root is not a finding: a
// project need not have a user track yet. Symlinks are skipped, never
// followed.
func scanPages(r *Report, t *safefs.Root, cfg *project.Config) (*pageSet, error) {
	ps := &pageSet{root: t, pages: map[string]*page{}}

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

	for _, rel := range ps.scanned {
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

// get returns the page at rel, reading and parsing it on first use. A page
// over maxPageBytes, or not valid UTF-8, comes back with a reason.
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
	default:
		p.parsed = markdown.Parse(string(data))
	}
	ps.pages[rel] = p
	return p, nil
}

func isMarkdown(rel string) bool {
	return strings.HasSuffix(strings.ToLower(rel), ".md")
}

// isNotExist reports a missing path, including a path through a file.
func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
