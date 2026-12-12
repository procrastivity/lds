package scan

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
)

// verb is the leaf's name in messages.
const verb = "shape scan"

// The codes of the failures that Run raises itself. Package shape gives
// shape.CodeManifestInvalid, and package scaffold gives
// scaffold.CodeUnsafePath for a symlink on the manifest's path.
const (
	// CodeSource is a path that cannot be a source: outside the root,
	// under .lds/, a symlink, not a regular file, over
	// shape.MaxSourceBytes, not UTF-8, or with a NUL byte.
	CodeSource = "refusal.shape-source"
	// CodePathNotFound is a named path that does not exist.
	CodePathNotFound = "not-found.path"
	// CodeRemove is a --remove path that is not a recorded source, or a
	// path that the run both scans and removes.
	CodeRemove = "validation.shape-remove"
)

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// Status values of a source in a Result.
const (
	// StatusAdded is a source that the manifest did not record.
	StatusAdded = "added"
	// StatusUnchanged is a source whose hash and line count are as
	// recorded.
	StatusUnchanged = "unchanged"
	// StatusChanged is a source whose hash or line count changed.
	StatusChanged = "changed"
	// StatusMissing is a recorded source that no longer exists. Its entry
	// stays in the manifest as it is.
	StatusMissing = "missing"
	// StatusRemoved is a source that --remove dropped.
	StatusRemoved = "removed"
)

// Status values of the shape manifest in a Result.
const (
	ManifestCreated   = "created"
	ManifestUpdated   = "updated"
	ManifestUnchanged = "unchanged"
)

// Reasons of a Skipped entry.
const (
	// SkipHidden is a hidden folder, or a hidden .md file, in a named
	// folder.
	SkipHidden = "hidden"
	// SkipSymlink is a symlink in a named folder.
	SkipSymlink = "symlink"
	// SkipNotRegular is a .md entry in a named folder that is not a
	// regular file or a folder, such as a FIFO.
	SkipNotRegular = "not-regular"
	// SkipNoMarkdown is a named folder that holds no .md file.
	SkipNoMarkdown = "no-markdown"
)

// Options are the arguments and flags of one run.
type Options struct {
	// Paths are the files and folders to scan, absolute or relative to
	// Cwd. With no Paths and no Remove, Run refreshes every recorded
	// source.
	Paths []string
	// Remove are the recorded sources to drop (--remove), absolute or
	// relative to Cwd.
	Remove []string
	// Cwd is the folder that relative paths start from. "" is the
	// process's current folder.
	Cwd string
}

// Source is one source that the run scanned or removed.
type Source struct {
	// Path is relative to the root.
	Path string `json:"path"`
	// Status is one of the Status* values.
	Status string `json:"status"`
	// SHA256 and Lines are what the manifest records now. For a missing
	// or removed source, they are what it recorded.
	SHA256 string `json:"sha256"`
	Lines  int    `json:"lines"`
}

// Skipped is an entry that a folder walk did not scan, or a folder with
// no .md file.
type Skipped struct {
	// Path is relative to the root.
	Path string `json:"path"`
	// Reason is one of the Skip* values.
	Reason string `json:"reason"`
}

// Result is the outcome of one run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Manifest is ManifestCreated, ManifestUpdated or ManifestUnchanged.
	Manifest string `json:"manifest"`
	// Sources are sorted by path.
	Sources []Source `json:"sources"`
	// Skipped are sorted by path.
	Skipped []Skipped `json:"skipped"`
	// Entries are the whole-file entries that the run wrote from the
	// survey, sorted by file.
	Entries []Added `json:"entries"`
}

// Run scans the sources of opts into the shape manifest of proj (shape
// plan, item C). It resolves every path, reads the manifest, walks the
// folders and reads every source before it writes anything, so a failure
// writes nothing. Then it creates the manifest, or replaces it when its
// sources changed. It does not write a manifest whose sources are
// current.
func Run(proj *project.Project, opts Options) (*Result, error) {
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	cwd, err := currentDir(opts.Cwd)
	if err != nil {
		return nil, err
	}
	named := make([]string, 0, len(opts.Paths))
	for _, p := range opts.Paths {
		rel, err := sourcePath(proj.Root, cwd, p)
		if err != nil {
			return nil, err
		}
		named = append(named, rel)
	}

	data, present, err := shape.Read(root, verb)
	if err != nil {
		return nil, err
	}
	recorded := map[string]shape.Source{}
	m := &shape.Manifest{Version: shape.Version, Sources: recorded}
	if present {
		if m, err = shape.Parse(filepath.Join(proj.Root, filepath.FromSlash(shape.File)), data); err != nil {
			return nil, err
		}
		recorded = m.Sources
	}
	if _, err := shape.LoadEvidence(root, verb, m.Route); err != nil {
		return nil, err
	}

	removed := map[string]bool{}
	for _, p := range opts.Remove {
		rel, ok := rootRel(proj.Root, cwd, p)
		if _, known := recorded[rel]; !ok || !known {
			return nil, ldserr.New(CodeRemove, fmt.Sprintf("%s is not a recorded source; --remove takes a source path from %s", p, shape.File))
		}
		removed[rel] = true
	}

	res := &Result{SchemaVersion: SchemaVersion, Root: proj.Root, Sources: []Source{}, Skipped: []Skipped{}, Entries: []Added{}}
	var files []string
	var sv *surveyFiles
	if len(named) > 0 {
		if files, res.Skipped, err = collect(root, named); err != nil {
			return nil, err
		}
	} else if len(opts.Remove) == 0 {
		files = slices.Sorted(maps.Keys(recorded))
		// With no path, the survey state adds its shape and move-other
		// files to the recorded sources.
		if sv, err = loadSurvey(root, proj.Config); err != nil {
			return nil, err
		}
		if sv != nil {
			files = slices.Compact(slices.Sorted(slices.Values(append(files, sv.scan...))))
		}
	}
	for _, f := range files {
		if removed[f] {
			return nil, ldserr.New(CodeRemove, fmt.Sprintf("%s is both scanned and removed in this run; scan it or remove it, not both", f))
		}
	}

	sources := maps.Clone(recorded)
	for _, f := range files {
		content, err := readSource(root, f, len(named) > 0)
		if err != nil {
			return nil, err
		}
		old, known := recorded[f]
		if content == nil && !known {
			// A survey file that is gone and was never recorded.
			continue
		}
		if content == nil {
			res.Sources = append(res.Sources, Source{Path: f, Status: StatusMissing, SHA256: old.SHA256, Lines: old.Lines})
			continue
		}
		src := shape.Source{SHA256: shape.Hash(content), Lines: shape.CountLines(content)}
		status := StatusAdded
		if known {
			status = StatusChanged
			if old.SHA256 == src.SHA256 && old.Lines == src.Lines {
				status = StatusUnchanged
			}
		}
		sources[f] = src
		res.Sources = append(res.Sources, Source{Path: f, Status: status, SHA256: src.SHA256, Lines: src.Lines})
	}
	for f := range removed {
		old := recorded[f]
		delete(sources, f)
		res.Sources = append(res.Sources, Source{Path: f, Status: StatusRemoved, SHA256: old.SHA256, Lines: old.Lines})
	}
	slices.SortFunc(res.Sources, func(a, b Source) int { return strings.Compare(a.Path, b.Path) })

	var entries []shape.Entry
	if sv != nil {
		entries = planEntries(proj.Config, m, sources, sv)
		for _, e := range entries {
			res.Entries = append(res.Entries, Added{ID: e.ID, File: e.From[0].File, To: e.To})
		}
	}

	res.Manifest, err = write(root, data, present, recorded, sources, entries)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// write creates or replaces the shape manifest with sources, and returns
// its status. data is the manifest's current bytes, and recorded its
// current sources. entries are the whole-file entries to add. It does
// not write when the manifest exists, its sources are sources, and there
// is no entry to add.
func write(root *safefs.Root, data []byte, present bool, recorded, sources map[string]shape.Source, entries []shape.Entry) (string, error) {
	same := maps.EqualFunc(recorded, sources, func(a, b shape.Source) bool {
		return a.SHA256 == b.SHA256 && a.Lines == b.Lines
	})
	if present && same && len(entries) == 0 {
		return ManifestUnchanged, nil
	}
	var base []byte
	if present {
		base = data
	}
	out, err := shape.WithSources(base, sources)
	if err != nil {
		return "", fmt.Errorf("%s: %w", verb, err)
	}
	if len(entries) > 0 {
		if out, err = shape.WithEntries(out, entries); err != nil {
			return "", fmt.Errorf("%s: %w", verb, err)
		}
	}
	if err := root.MkdirAll(shape.Dir); err != nil {
		return "", scaffold.WriteError(verb, shape.Dir, err)
	}
	if !present {
		if err := root.CreateExclusive(shape.File, out); err != nil {
			return "", scaffold.WriteError(verb, shape.File, err)
		}
		return ManifestCreated, nil
	}
	if err := root.ReplaceAtomic(shape.File, out); err != nil {
		return "", scaffold.WriteError(verb, shape.File, err)
	}
	return ManifestUpdated, nil
}

// currentDir is cwd, or the process's current folder, free of symlinks
// when it can be. The root is free of them (project.FindRoot), so a path
// from the current folder compares with it.
func currentDir(cwd string) (string, error) {
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return "", err
		}
	}
	if canon, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = canon
	}
	return cwd, nil
}

// rootRel returns p, absolute or relative to cwd, as a clean path relative
// to rootPath with forward slashes: "." is the root. It reports false when
// p is empty or outside the root. It does not read the file system.
func rootRel(rootPath, cwd, p string) (string, bool) {
	if p == "" {
		return "", false
	}
	abs := filepath.Clean(p)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, p)
	}
	r, err := filepath.Rel(rootPath, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// sourcePath is rootRel for a path to scan. It refuses an empty path, a
// path outside the root, and a path in .lds/.
func sourcePath(rootPath, cwd, p string) (string, error) {
	if p == "" {
		return "", ldserr.New(CodeSource, "the path is empty; name a file or a folder to scan")
	}
	rel, ok := rootRel(rootPath, cwd, p)
	if !ok {
		return "", ldserr.New(CodeSource, fmt.Sprintf("%s is outside the project root %s; a source is a file in the project", p, rootPath))
	}
	if rel == project.MarkerDir || strings.HasPrefix(rel, project.MarkerDir+"/") {
		return "", refuse(rel, fmt.Sprintf("is in %s/, which holds lds's own files; a source is a file of the project's documents", project.MarkerDir))
	}
	return rel, nil
}

// collect returns the files that the named paths give, sorted and each
// once, with the entries that the folder walks skipped. A named file is a
// source whatever its extension. A named folder gives every .md file
// below it.
func collect(root *safefs.Root, named []string) ([]string, []Skipped, error) {
	seen := map[string]bool{}
	var files []string
	skipped := []Skipped{}
	add := func(rel string) {
		if !seen[rel] {
			seen[rel] = true
			files = append(files, rel)
		}
	}
	for _, rel := range named {
		info, err := statPath(root, rel)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case info.IsDir():
			n, err := walk(root, rel, add, &skipped)
			if err != nil {
				return nil, nil, err
			}
			if n == 0 {
				skipped = append(skipped, Skipped{Path: rel, Reason: SkipNoMarkdown})
			}
		case info.Mode().IsRegular():
			add(rel)
		default:
			return nil, nil, refuse(rel, "is not a regular file; a source is a regular file")
		}
	}
	slices.Sort(files)
	slices.SortFunc(skipped, func(a, b Skipped) int { return strings.Compare(a.Path, b.Path) })
	skipped = slices.Compact(skipped)
	return files, skipped, nil
}

// walk calls add for each .md file below the folder dir, and adds to
// skipped each hidden folder, hidden .md file, symlink, and .md entry
// that is not a regular file. It returns the number of .md files that
// it found. The match of .md ignores case.
func walk(root *safefs.Root, dir string, add func(string), skipped *[]Skipped) (int, error) {
	des, err := root.ReadDir(dir)
	if err != nil {
		if errors.Is(err, safefs.ErrSymlink) {
			return 0, refuse(dir, "is on a path with a symlink; lds "+verb+" does not follow a symlink")
		}
		return 0, fmt.Errorf("%s: reading %s: %w", verb, dir, scaffold.UnwrapPath(err))
	}
	found := 0
	for _, de := range des {
		name := de.Name()
		rel := path.Join(dir, name)
		t := de.Type()
		switch {
		case strings.HasPrefix(name, "."):
			if t.IsDir() || isMarkdown(name) {
				*skipped = append(*skipped, Skipped{Path: rel, Reason: SkipHidden})
			}
		case t&fs.ModeSymlink != 0:
			*skipped = append(*skipped, Skipped{Path: rel, Reason: SkipSymlink})
		case t.IsDir():
			n, err := walk(root, rel, add, skipped)
			if err != nil {
				return 0, err
			}
			found += n
		case !isMarkdown(name):
		case !t.IsRegular():
			*skipped = append(*skipped, Skipped{Path: rel, Reason: SkipNotRegular})
		default:
			add(rel)
			found++
		}
	}
	return found, nil
}

// isMarkdown reports a name that ends in .md, in any case, as check
// does.
func isMarkdown(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".md")
}

// statPath returns the info of the named path rel, without following a
// symlink. A symlink on the path is a CodeSource refusal, and a missing
// path is CodePathNotFound.
func statPath(root *safefs.Root, rel string) (fs.FileInfo, error) {
	info, err := root.Stat(rel)
	switch {
	case err == nil:
		return info, nil
	case errors.Is(err, safefs.ErrSymlink):
		return nil, symlinkRefusal(root, rel)
	case scaffold.IsNotExist(err):
		return nil, ldserr.New(CodePathNotFound, fmt.Sprintf("%s does not exist; name a file or a folder, as a path from the current folder", rel))
	default:
		return nil, fmt.Errorf("%s: reading %s: %w", verb, rel, scaffold.UnwrapPath(err))
	}
}

// readSource reads the source rel and checks it. When rel does not exist,
// it returns nil data, or a CodePathNotFound failure when named is true.
// A path that cannot be a source is a CodeSource refusal.
func readSource(root *safefs.Root, rel string, named bool) ([]byte, error) {
	if err := project.CheckPath("a source path", rel); err != nil {
		return nil, refuse(rel, "cannot be a source: "+err.Error())
	}
	data, err := root.ReadFile(rel, shape.MaxSourceBytes)
	switch {
	case err == nil:
	case errors.Is(err, safefs.ErrSymlink):
		return nil, symlinkRefusal(root, rel)
	case errors.Is(err, safefs.ErrNotRegular):
		return nil, refuse(rel, "is not a regular file; a source is a regular file")
	case errors.Is(err, safefs.ErrTooLarge):
		return nil, refuse(rel, fmt.Sprintf("is over %d bytes (1 MiB), the largest source that lds %s reads", shape.MaxSourceBytes, verb))
	case scaffold.IsNotExist(err):
		if named {
			return nil, ldserr.New(CodePathNotFound, fmt.Sprintf("%s does not exist; name a file or a folder, as a path from the current folder", rel))
		}
		return nil, nil
	default:
		return nil, fmt.Errorf("%s: reading %s: %w", verb, rel, scaffold.UnwrapPath(err))
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, refuse(rel, "holds a NUL byte; a source is text")
	}
	if !utf8.Valid(data) {
		return nil, refuse(rel, "is not valid UTF-8; a source is UTF-8 text")
	}
	if data == nil {
		// An empty file is a source with no lines, not a missing one.
		data = []byte{}
	}
	return data, nil
}

// symlinkRefusal is the CodeSource refusal for rel, which is a symlink or
// has one on its path. It names the first symlink on the path.
func symlinkRefusal(root *safefs.Root, rel string) error {
	parts := strings.Split(rel, "/")
	for i := range parts[:len(parts)-1] {
		cur := strings.Join(parts[:i+1], "/")
		if _, err := root.Stat(cur); errors.Is(err, safefs.ErrSymlink) {
			return refuse(rel, fmt.Sprintf("has a symlink on its path (%s); lds %s does not follow a symlink", cur, verb))
		}
	}
	return refuse(rel, "is a symlink; lds "+verb+" does not follow a symlink")
}

// refuse is the CodeSource refusal for rel, with the reason why.
func refuse(rel, why string) error {
	return ldserr.New(CodeSource, rel+" "+why)
}
