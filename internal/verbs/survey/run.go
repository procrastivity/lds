package surveyverb

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/survey"
	"github.com/procrastivity/lds/internal/templates"
	checkverb "github.com/procrastivity/lds/internal/verbs/check"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

// verb is the verb's name in messages.
const verb = "survey"

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// MaxCitedBy is the most cited_by entries that the state records for one
// file. The next entries only add to cited_more.
const MaxCitedBy = 20

// Limits of what the survey reads.
const (
	maxMarkdownBytes = 8 << 20
	maxCitingBytes   = 2 << 20
)

// Status values of the survey state in a Result.
const (
	StateCreated   = "created"
	StateUpdated   = "updated"
	StateUnchanged = "unchanged"
)

// The steps of Next, in the order of the spec's report.
const (
	StepCheckChanged = "check-changed"
	StepDecide       = "decide"
	StepInit         = "init"
	StepShapeScan    = "shape-scan"
	StepShapeNext    = "shape-next"
	StepCheck        = "check"
	StepNone         = "none"
)

// Options are the flags of the verb.
type Options struct {
	// Cwd is the folder that the run starts from.
	Cwd string
	// ProjectRoot is the --project-root flag.
	ProjectRoot string
	// Untracked also lists the untracked files that git does not ignore.
	Untracked bool
	// Fresh deletes the survey state and runs as the first run.
	Fresh bool
}

// Entry is a file in a list of the Result.
type Entry struct {
	Path  string `json:"path"`
	Kind  string `json:"kind,omitempty"`
	Lines int    `json:"lines,omitempty"`
}

// KindChange is a file whose kind changed between two runs.
type KindChange struct {
	Path string `json:"path"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Next is the next step.
type Next struct {
	Step    string `json:"step"`
	Message string `json:"message"`
}

// Result is what a run reports, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// State is StateCreated, StateUpdated or StateUnchanged.
	State string `json:"state"`
	Head  string `json:"head"`
	Dirty bool   `json:"dirty"`
	// First is true when the run found no survey state.
	First bool `json:"first"`
	// Files is the number of Markdown files in the state.
	Files int `json:"files"`
	// Kinds counts the files of each kind.
	Kinds map[string]int `json:"kinds"`
	// New, Changed and Deleted are the differences from the last run.
	New     []Entry `json:"new"`
	Changed []Entry `json:"changed"`
	Deleted []Entry `json:"deleted"`
	// KindChanged are the files whose suggested kind differs from the
	// last run.
	KindChanged []KindChange `json:"kindChanged"`
	// Flagged are the files with a disposition and the changed flag.
	Flagged []Entry `json:"flagged"`
	// Undecided are the files that wait for a disposition.
	Undecided []Entry `json:"undecided"`
	// CheckErrors is the number of error findings of lds check, or -1
	// when the run did not check.
	CheckErrors int      `json:"checkErrors"`
	Next        Next     `json:"next"`
	Warnings    []string `json:"warnings"`
}

// Run surveys the project. It writes only the survey state.
func Run(opts Options) (*Result, error) {
	root, err := findRoot(opts.Cwd, opts.ProjectRoot)
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfig(root)
	if err != nil {
		return nil, err
	}
	if err := checkWorkTree(root); err != nil {
		return nil, err
	}
	sroot, err := safefs.New(root)
	if err != nil {
		return nil, err
	}

	var old *survey.State
	if !opts.Fresh {
		if old, err = loadState(sroot, root, cfg); err != nil {
			return nil, err
		}
	}
	res := &Result{
		SchemaVersion: SchemaVersion, Root: root, First: old == nil, CheckErrors: -1,
		Kinds: map[string]int{}, New: []Entry{}, Changed: []Entry{}, Deleted: []Entry{},
		KindChanged: []KindChange{}, Flagged: []Entry{}, Undecided: []Entry{}, Warnings: []string{},
	}

	if res.Head, err = head(root); err != nil {
		return nil, err
	}
	if res.Dirty, err = dirty(root, survey.Dir); err != nil {
		return nil, err
	}
	if res.Dirty {
		res.Warnings = append(res.Warnings, "the git work tree has changes; the survey ran anyway")
	}

	tracked, err := listFiles(root, false)
	if err != nil {
		return nil, err
	}
	listed := tracked
	if opts.Untracked {
		others, err := listFiles(root, true)
		if err != nil {
			return nil, err
		}
		listed = append(slices.Clone(tracked), others...)
	}

	var mdPaths, codePaths []string
	for _, p := range listed {
		if isMarkdown(p) {
			mdPaths = append(mdPaths, p)
		}
	}
	trackedSet := map[string]bool{}
	codeDirs := map[string]bool{}
	for _, p := range tracked {
		trackedSet[p] = true
		if !isMarkdown(p) {
			codeDirs[path.Dir(p)] = true
			if !inLDS(p) && !inVendor(p) && !survey.InFixtureFolder(p) {
				codePaths = append(codePaths, p)
			}
		}
	}

	items := map[string]survey.Item{}
	kept := map[string]bool{}
	for _, p := range slices.Compact(slices.Sorted(slices.Values(mdPaths))) {
		content, warn, err := readMarkdown(sroot, p)
		if err != nil {
			return nil, err
		}
		if warn != "" {
			res.Warnings = append(res.Warnings, warn)
			if prev, ok := stateGet(old, p); ok {
				items[p] = prev // keep the entry as it was
				kept[p] = true
			}
			continue
		}
		if content == nil {
			continue
		}
		items[p] = survey.Item{SHA256: shape.Hash(content), Lines: shape.CountLines(content)}
	}

	var md []string
	for p := range items {
		if !kept[p] {
			md = append(md, p)
		}
	}
	slices.Sort(md)
	hasConfig := cfg != nil
	// The files that a citation can name. A page that lds manages is not
	// one of them for a base name or a folder, but a full path still names
	// it.
	var cite []string
	for _, p := range md {
		if !hasConfig || !isLDSPage(cfg, p) {
			cite = append(cite, p)
		}
	}
	bases := distinctBase(md)
	for p := range bases {
		if !slices.Contains(cite, p) {
			delete(bases, p)
		}
	}
	stems := stemTargets(md, cite)
	// A folder that holds a listed file that is not Markdown, at any depth,
	// is not a docs folder: no folder mention cites the files below it. An
	// image or a placeholder does not count.
	mixed := map[string]bool{}
	for _, p := range listed {
		if !isMarkdown(p) && !neutralFile(p) {
			for d := path.Dir(p); d != "."; d = path.Dir(d) {
				mixed[d] = true
			}
		}
	}
	cites := map[string]map[string][]int{}
	sets := map[string]*needleSet{}
	scan := func(c string, data []byte) {
		dir := path.Dir(c)
		if sets[dir] == nil {
			sets[dir] = needlesFor(dir, md, cite, bases, mixed)
			sets[dir].stems = stems
		}
		found := citations(data, sets[dir], isTestFile(c))
		delete(found, c)
		if path.Ext(c) == ".go" {
			var below []string
			for _, p := range md {
				if dir == "." || strings.HasPrefix(p, dir+"/") {
					below = append(below, p)
				}
			}
			for p, lines := range embedCitations(data, dir, below) {
				if found == nil {
					found = map[string][]int{}
				}
				for _, l := range lines {
					if !slices.Contains(found[p], l) {
						found[p] = append(found[p], l)
					}
				}
			}
		}
		for p, lines := range found {
			if cites[p] == nil {
				cites[p] = map[string][]int{}
			}
			slices.Sort(lines)
			cites[p][c] = lines
		}
	}
	for _, c := range codePaths {
		data, err := sroot.ReadFile(c, maxCitingBytes)
		if err != nil {
			continue // a link, a large file or a file that is gone: not a source of citations
		}
		scan(c, data)
	}
	// A Markdown file that stays, or that code cites and nobody has
	// decided, can also cite a file: a rule file that a tool reads, or a
	// README that names a folder.
	var citers []string
	for _, p := range md {
		if hasConfig && isLDSPage(cfg, p) || inLDS(p) || inVendor(p) || inDotFolder(p) || survey.InFixtureFolder(p) {
			continue
		}
		prev, had := stateGet(old, p)
		if (had && prev.Disposition == survey.DispStay) || (prev.Disposition == "" && len(cites[p]) > 0) {
			citers = append(citers, p)
		}
	}
	var pageCiters []string
	for _, p := range md {
		if hasConfig && isLDSPage(cfg, p) && !inLDS(p) && !inVendor(p) && !inDotFolder(p) && !survey.InFixtureFolder(p) {
			pageCiters = append(pageCiters, p)
		}
	}
	for _, p := range citers {
		if data, err := sroot.ReadFile(p, maxCitingBytes); err == nil {
			scan(p, data)
		}
	}
	// A page that lds manages cites a file that lds does not manage, by a
	// path or by a Markdown link. It does not cite by base name, stem or
	// folder: prose in a page names these without a citation.
	if len(pageCiters) > 0 {
		targets := map[string]bool{}
		var targetList []string
		for _, p := range cite {
			targets[p] = true
			targetList = append(targetList, p)
		}
		for _, c := range pageCiters {
			data, err := sroot.ReadFile(c, maxCitingBytes)
			if err != nil {
				continue
			}
			set := needlesFor(path.Dir(c), targetList, nil, nil, nil)
			// A path with no folder is the text of a base name: a page
			// cites such a file only by link.
			for ext, ns := range set.byExt {
				set.byExt[ext] = slices.DeleteFunc(ns, func(n needle) bool { return !strings.Contains(n.text, "/") })
			}
			found := citations(data, set, false)
			for t, lines := range linkCitations(data, path.Dir(c), targets) {
				if found == nil {
					found = map[string][]int{}
				}
				for _, l := range lines {
					if !slices.Contains(found[t], l) {
						found[t] = append(found[t], l)
					}
				}
			}
			for t, lines := range found {
				if cites[t] == nil {
					cites[t] = map[string][]int{}
				}
				slices.Sort(lines)
				cites[t][c] = lines
			}
		}
	}

	for p, it := range items {
		if kept[p] {
			res.Kinds[it.Kind]++
			continue
		}
		it.CitedBy, it.CitedMore = citedBy(cites[p], MaxCitedBy)
		it.Kind = survey.Classify(p, survey.Facts{
			Cited:         len(it.CitedBy) > 0 || it.CitedMore > 0,
			LDSPage:       hasConfig && isLDSPage(cfg, p),
			FolderHasCode: codeDirs[path.Dir(p)],
		})
		if prev, ok := stateGet(old, p); ok {
			it.Disposition, it.Track, it.Note = prev.Disposition, prev.Track, prev.Note
			it.Changed = prev.Changed && prev.Disposition != ""
			if prev.Kind != it.Kind {
				res.KindChanged = append(res.KindChanged, KindChange{Path: p, From: prev.Kind, To: it.Kind})
			}
			if prev.SHA256 != it.SHA256 || prev.Lines != it.Lines {
				it.Changed = it.Disposition != ""
				res.Changed = append(res.Changed, Entry{Path: p, Kind: it.Kind, Lines: it.Lines})
			}
		} else if old != nil {
			res.New = append(res.New, Entry{Path: p, Kind: it.Kind, Lines: it.Lines})
		}
		items[p] = it
		res.Kinds[it.Kind]++
	}
	if old != nil {
		for _, p := range old.Paths() {
			if _, ok := items[p]; !ok {
				it := old.Files[p]
				res.Deleted = append(res.Deleted, Entry{Path: p, Kind: it.Kind, Lines: it.Lines})
			}
		}
	}
	res.Files = len(items)

	state := &survey.State{Version: survey.Version, Head: res.Head, Dirty: res.Dirty, Files: items}
	if old != nil && sameFiles(old, state) {
		// Only head or dirty differ: keep the old values, so that a
		// read-only run leaves the committed file alone.
		state.Head, state.Dirty = old.Head, old.Dirty
	}
	if res.State, err = write(sroot, state, old != nil); err != nil {
		return nil, err
	}

	for _, p := range state.Paths() {
		it := state.Files[p]
		e := Entry{Path: p, Kind: it.Kind, Lines: it.Lines}
		switch {
		case it.Disposition == "" && survey.NeedsDisposition(it.Kind):
			res.Undecided = append(res.Undecided, e)
		case it.Disposition != "" && it.Changed:
			res.Flagged = append(res.Flagged, e)
		}
	}
	slices.SortFunc(res.KindChanged, func(a, b KindChange) int { return strings.Compare(a.Path, b.Path) })
	for _, l := range []*[]Entry{&res.New, &res.Changed, &res.Deleted} {
		slices.SortFunc(*l, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	}
	if err := res.nextStep(root, sroot, cfg, state); err != nil {
		return nil, err
	}
	return res, nil
}

// sameFiles reports whether two states hold the same files, and so differ
// at most in head and dirty.
func sameFiles(a, b *survey.State) bool {
	x, y := *a, *b
	x.Head, x.Dirty, y.Head, y.Dirty = "", false, "", false
	ea, err1 := x.Encode()
	eb, err2 := y.Encode()
	return err1 == nil && err2 == nil && bytes.Equal(ea, eb)
}

// nextStep sets Next, and CheckErrors when the run reaches the check.
func (r *Result) nextStep(root string, sroot *safefs.Root, cfg *project.Config, st *survey.State) error {
	switch {
	case len(r.Flagged) > 0:
		r.Next = Next{StepCheckChanged, fmt.Sprintf("check that the disposition of each changed file still fits (%d)", len(r.Flagged))}
		return nil
	case len(r.Undecided) > 0:
		r.Next = Next{StepDecide, fmt.Sprintf("give a disposition to each file that has none (%d)", len(r.Undecided))}
		return nil
	case cfg == nil:
		r.Next = Next{StepInit, "run lds init"}
		return nil
	}
	sm, present, err := shape.Load(sroot, verb)
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, e := range sm.Entries {
		for _, f := range e.From {
			named[f.File] = true
		}
	}
	for _, x := range sm.Excluded {
		named[x.File] = true
	}
	for _, p := range st.Paths() {
		it := st.Files[p]
		_, recorded := sm.Sources[p]
		switch {
		case it.Disposition != survey.DispShape && it.Disposition != survey.DispMoveOther:
		case !recorded:
			r.Next = Next{StepShapeScan, "run lds shape scan"}
			return nil
		case it.Disposition == survey.DispMoveOther && it.Lines > 0 && !named[p]:
			// The scan writes the whole-file entry of the file.
			r.Next = Next{StepShapeScan, "run lds shape scan"}
			return nil
		}
	}
	if present {
		return r.shapeNext(root, sroot, cfg, sm)
	}
	proj := &project.Project{Root: root, Config: cfg}
	rep, err := checkverb.Run(proj)
	if err != nil {
		return err
	}
	r.CheckErrors = rep.Summary.Errors
	if rep.Summary.Errors > 0 {
		r.Next = Next{StepCheck, fmt.Sprintf("run lds check, and fix the error findings (%d)", rep.Summary.Errors)}
		return nil
	}
	r.Next = Next{StepNone, "nothing to do"}
	return nil
}

// shapeNext sets Next to the next shape verb, for a project whose shape
// manifest sm exists:
//
//   - lds shape scan, when a source changed
//   - lds shape validate, when the manifest has a finding (a missing source
//     is a finding), or has no entry
//   - lds shape extract, when a page is not written yet, or the
//     former-ID page differs from the aliases
//   - lds shape close, when each page matches or has a recorded baseline.
func (r *Result) shapeNext(root string, sroot *safefs.Root, cfg *project.Config, sm *shape.Manifest) error {
	rep, err := validate.Analyze(&project.Project{Root: root, Config: cfg}, sroot, sm)
	if err != nil {
		return err
	}
	pending := 0
	for _, t := range rep.Targets {
		if t.State == validate.StatePending {
			pending++
		}
	}
	for _, src := range rep.Sources {
		if src.Status == validate.StatusStale {
			r.Next = Next{StepShapeScan, "run lds shape scan, because a source of the shape manifest changed"}
			return nil
		}
	}
	switch problem := rep.BaselineProblem(); {
	case rep.FormerIDs != nil && rep.FormerIDs.State == validate.FormerIDsForeign && rep.Errors() == 0:
		r.Next = Next{StepShapeNext, fmt.Sprintf("%s is not the page that lds shape extract writes: move it, or remove the aliases from the shape manifest", rep.FormerIDs.Path)}
	case rep.Errors() > 0:
		r.Next = Next{StepShapeNext, fmt.Sprintf("run lds shape validate, and fix the findings (%d)", rep.Errors())}
	case len(rep.Targets) == 0:
		r.Next = Next{StepShapeNext, "run lds shape validate"}
	case problem != "":
		r.Next = Next{StepShapeNext, problem}
	case pending > 0 || (rep.FormerIDs != nil && rep.FormerIDs.State != validate.FormerIDsCurrent):
		r.Next = Next{StepShapeNext, "run lds shape extract"}
	default:
		r.Next = Next{StepShapeNext, "run lds shape close"}
	}
	return nil
}

// stateGet returns the item of p, and false when the state is nil or has none.
func stateGet(s *survey.State, p string) (survey.Item, bool) {
	if s == nil {
		return survey.Item{}, false
	}
	it, ok := s.Files[p]
	return it, ok
}

// findRoot is the nearest folder from start upward that holds .lds/, or
// start itself. --project-root overrides both.
func findRoot(start, override string) (string, error) {
	if start == "" {
		var err error
		if start, err = os.Getwd(); err != nil {
			return "", err
		}
	}
	if override != "" {
		root, err := canonical(override)
		var le *ldserr.Error
		if errors.As(err, &le) {
			return "", ldserr.New(le.Code, "--project-root "+le.Message)
		}
		return root, err
	}
	root, err := project.FindRoot(start, "")
	var le *ldserr.Error
	if errors.As(err, &le) && le.Code == project.CodeRootNotFound {
		return canonical(start)
	}
	return root, err
}

func canonical(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	res, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", ldserr.New(project.CodeRootNotFound, fmt.Sprintf("%s: %v", dir, err))
	}
	if info, err := os.Stat(res); err != nil || !info.IsDir() {
		return "", ldserr.New(project.CodeRootNotFound, fmt.Sprintf("%s: not a folder", dir))
	}
	return res, nil
}

// loadConfig returns the config, or nil when the project has none.
func loadConfig(root string) (*project.Config, error) {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(project.ConfigFile))); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return project.LoadConfig(root)
}

// loadState reads and validates the survey state. It returns nil when
// there is none.
func loadState(sroot *safefs.Root, root string, cfg *project.Config) (*survey.State, error) {
	present, err := scaffold.Probe(sroot, verb, survey.File)
	if err != nil || !present {
		return nil, err
	}
	file := filepath.Join(root, filepath.FromSlash(survey.File))
	data, err := sroot.ReadFile(survey.File, scaffold.MaxStateBytes)
	if err != nil {
		return nil, ldserr.New(survey.CodeInvalid, fmt.Sprintf("%s: %v; fix the file (lds survey --fresh would drop every disposition)", file, scaffold.UnwrapPath(err)))
	}
	st, err := survey.Parse(file, data)
	if err != nil {
		return nil, err
	}
	if err := st.Validate(file, cfg == nil || cfg.Tracks.User != ""); err != nil {
		return nil, err
	}
	return st, nil
}

// write saves the state when its bytes changed, and returns its status.
func write(sroot *safefs.Root, st *survey.State, had bool) (string, error) {
	out, err := st.Encode()
	if err != nil {
		return "", fmt.Errorf("%s: %w", verb, err)
	}
	if had {
		if cur, err := sroot.ReadFile(survey.File, scaffold.MaxStateBytes); err == nil && bytes.Equal(cur, out) {
			return StateUnchanged, nil
		}
	}
	if err := sroot.MkdirAll(survey.Dir); err != nil {
		return "", scaffold.WriteError(verb, survey.Dir, err)
	}
	if err := sroot.ReplaceAtomic(survey.File, out); err != nil {
		return "", scaffold.WriteError(verb, survey.File, err)
	}
	if had {
		return StateUpdated, nil
	}
	return StateCreated, nil
}

// readMarkdown reads a listed file. It returns nil content and no warning
// for a file that is gone. It returns a warning for a symbolic link, a
// file that is not regular, and a file that is too large.
func readMarkdown(sroot *safefs.Root, p string) ([]byte, string, error) {
	data, err := sroot.ReadFile(p, maxMarkdownBytes)
	switch {
	case err == nil:
		return data, "", nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", nil
	case errors.Is(err, safefs.ErrSymlink):
		return nil, fmt.Sprintf("skipped %s: it is a symbolic link, and lds does not follow one", p), nil
	case errors.Is(err, safefs.ErrNotRegular):
		return nil, fmt.Sprintf("skipped %s: it is not a regular file", p), nil
	case errors.Is(err, safefs.ErrTooLarge):
		return nil, fmt.Sprintf("skipped %s: it is over %d MiB", p, maxMarkdownBytes>>20), nil
	}
	return nil, "", fmt.Errorf("%s: reading %s: %w", verb, p, scaffold.UnwrapPath(err))
}

func isMarkdown(p string) bool { return strings.EqualFold(path.Ext(p), ".md") }

func inLDS(p string) bool {
	return p == project.MarkerDir || strings.HasPrefix(p, project.MarkerDir+"/")
}

func inDotFolder(p string) bool {
	for _, d := range strings.Split(path.Dir(p), "/") {
		if strings.HasPrefix(d, ".") && d != "." {
			return true
		}
	}
	return false
}

// neutralFile reports whether p is an image or a placeholder. Such a file
// does not stop a folder from being a docs folder.
func neutralFile(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp":
		return true
	}
	base := path.Base(p)
	return base == ".gitkeep" || base == ".keep"
}

// isTestFile reports whether p is a test file or a fixture, by its name
// or by a folder in its path.
func isTestFile(p string) bool {
	base := strings.ToLower(path.Base(p))
	stem := strings.TrimSuffix(base, path.Ext(base))
	if strings.HasSuffix(strings.TrimSuffix(path.Base(p), path.Ext(p)), "Test") && len(stem) > 4 {
		return true // FooTest.php
	}
	if strings.HasSuffix(stem, "_spec") || strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") ||
		strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "-test") {
		return true
	}
	for _, d := range strings.Split(path.Dir(p), "/") {
		switch strings.ToLower(d) {
		case "test", "tests", "testdata", "__tests__", "fixtures", "fixture", "spec", "specs":
			return true
		}
	}
	return false
}

func inVendor(p string) bool {
	for _, d := range strings.Split(path.Dir(p), "/") {
		if d == "vendor" || d == "node_modules" {
			return true
		}
	}
	return false
}

// isLDSPage reports whether p is a page that lds manages: a file in a
// layer folder, in a user type folder or in an other/ folder, or the
// README of a track root. Other Markdown below a track root is not.
func isLDSPage(cfg *project.Config, p string) bool {
	under := func(dir string) bool { return dir != "" && strings.HasPrefix(p, dir+"/") }
	for _, r := range []string{cfg.Tracks.Engineering, cfg.Tracks.User} {
		if r != "" && (p == r+"/README.md" || under(r+"/other")) {
			return true
		}
	}
	for _, l := range cfg.Layers {
		if !l.Skip && under(cfg.LayerDir(l)) {
			return true
		}
	}
	if cfg.Tracks.User != "" {
		for _, f := range templates.UserFolders {
			if under(path.Join(cfg.Tracks.User, f.Folder)) {
				return true
			}
		}
	}
	return false
}
