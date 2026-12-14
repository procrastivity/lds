package validate

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
)

// verb is the leaf's name in messages.
const verb = "shape validate"

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// The codes of the failures of a run. CodeParity is in compose.go.
const (
	// CodeManifestMissing is a project with no shape manifest.
	CodeManifestMissing = "not-found.shape-manifest"
	// CodeFindingsPresent makes a run with an error finding exit 1. The
	// findings stay on stdout, as lds check does.
	CodeFindingsPresent = "shape.findings-present"
)

// Finding codes (shape plan, item D).
const (
	// CodeSourceMissing is a recorded source that does not exist, or that
	// lds cannot read as a source: a symlink, not a regular file, or over
	// shape.MaxSourceBytes.
	CodeSourceMissing = "shape.source-missing"
	// CodeSourceStale is a source whose sha256 or line count is not what
	// the manifest records.
	CodeSourceStale = "shape.source-stale"
	// CodeSourceUnknown is a from or excluded file that is not a recorded
	// source.
	CodeSourceUnknown = "shape.source-unknown"
	// CodeRangeInvalid is a range that ends past its source's last line.
	CodeRangeInvalid = "shape.range-invalid"
	// CodeOverlap is two ranges in one file that share a line.
	CodeOverlap = "shape.overlap"
	// CodeGap is a run of non-blank source lines that are in no range.
	CodeGap = "shape.gap"
	// CodeDuplicateID is an entry id that an earlier entry has.
	CodeDuplicateID = "shape.duplicate-id"
	// CodeDuplicateTarget is a to that an earlier entry has.
	CodeDuplicateTarget = "shape.duplicate-target"
	// CodeTargetInvalid is a to that cannot be a page (see targetProblem).
	CodeTargetInvalid = "shape.target-invalid"
	// CodeTargetSkipped is a to in the folder of a skipped layer.
	CodeTargetSkipped = "shape.target-skipped"
	// CodeADRName is a to in the decisions folder that is not
	// NNNN-kebab-title.md.
	CodeADRName = "shape.adr-name"
	// CodeADRNumber is an ADR number that another entry or an existing ADR
	// has.
	CodeADRNumber = "shape.adr-number"
	// CodeSetextHeading is a titled entry with a Setext heading in its
	// ranges.
	CodeSetextHeading = "shape.setext-heading"
	// CodeHeaderInvalid is an entry whose header is not a table header and
	// delimiter row, or whose first range does not start with a table row.
	CodeHeaderInvalid = "shape.header-invalid"
	// CodeHeadingDepth is a titled entry whose headings would pass H6.
	CodeHeadingDepth = "shape.heading-depth"
)

// Severities of a finding. The values are the ones of lds check.
const (
	// SeverityError is the severity of a finding that fails the run.
	SeverityError = "error"
	// SeverityAdvisory is the severity of a finding that never fails the
	// run.
	SeverityAdvisory = "advisory"
)

// Status values of a source.
const (
	// StatusFresh is a source whose bytes are as recorded.
	StatusFresh = "fresh"
	// StatusStale is a source whose sha256 or line count changed.
	StatusStale = "stale"
	// StatusMissing is a source that does not exist or does not read.
	StatusMissing = "missing"
)

// State values of a target.
const (
	// StatePending is a target that does not exist.
	StatePending = "pending"
	// StateExtracted is a target whose bytes are the composed page.
	StateExtracted = "extracted"
	// StateChanged is a target that exists with other bytes.
	StateChanged = "changed"
	// StateUnknown is a target whose entry has a finding, or a source that
	// is not fresh.
	StateUnknown = "unknown"
)

// Finding is one problem, in the form of lds check's findings. Path is
// relative to the root: the shape manifest, or the source of a gap.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// Source is the coverage of one recorded source.
type Source struct {
	Path string `json:"path"`
	// Lines is the recorded line count.
	Lines int `json:"lines"`
	// Placed and Excluded count the lines in an entry's range and in an
	// exclusion. A line in both counts in both.
	Placed   int `json:"placed"`
	Excluded int `json:"excluded"`
	// Blank counts the blank lines in no range. It is 0 for a source that
	// is not fresh.
	Blank int `json:"blank"`
	// Status is one of the Status* values.
	Status string `json:"status"`
}

// Target is the state of one entry's page.
type Target struct {
	ID string `json:"id"`
	To string `json:"to"`
	// State is one of the State* values.
	State string `json:"state"`
	// Lines is the composed page's line count, or 0 when State is
	// StateUnknown.
	Lines int `json:"lines"`
	// Data is the composed page, what lds shape extract writes. It is nil
	// when State is StateUnknown.
	Data    []byte `json:"-"`
	Mapping string `json:"-"`
	// Baseline names the matching record's origin, or is empty without one.
	Baseline string `json:"baseline"`
}

// Report is the result of one analysis, and the --json payload.
type Report struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	// Manifest is the shape manifest's path below the root.
	Manifest string `json:"manifest"`
	// Findings are sorted by path, line and code.
	Findings []Finding `json:"findings"`
	// Sources are sorted by path.
	Sources []Source `json:"sources"`
	// Targets are in the order of the manifest's entries: Targets[i] is
	// the page of Entries[i].
	Targets []Target `json:"targets"`
	// FormerIDs is the former-ID page that lds shape extract writes, merged
	// with the page on disk. It is nil when there is nothing to write: no
	// entry has an alias and the page has no row of these sources, or the
	// project skips the reference layer.
	FormerIDs *FormerIDs     `json:"-"`
	Evidence  shape.Evidence `json:"-"`
}

// BaselineProblem explains how to recover differing pages without evidence.
func (r *Report) BaselineProblem() string {
	var paths []string
	for _, t := range r.Targets {
		if t.State == StateChanged && t.Baseline == "" {
			paths = append(paths, t.To)
		}
	}
	if len(paths) == 0 {
		return ""
	}
	return "no matching extraction baseline for " + strings.Join(paths, ", ") +
		". Save your edits, restore the original pages or move them aside, then run lds shape extract before reapplying edits"
}

// Errors is the number of error findings.
func (r *Report) Errors() int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == SeverityError {
			n++
		}
	}
	return n
}

// Run reads the shape manifest of proj and analyzes it. A project with no
// shape manifest is a CodeManifestMissing failure.
func Run(proj *project.Project) (*Report, error) {
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	m, present, err := shape.Load(root, verb)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, ldserr.New(CodeManifestMissing, fmt.Sprintf("%s does not exist; run lds shape scan <path> to record the source files and create it", shape.File))
	}
	return Analyze(proj, root, m)
}

// Analyze checks the shape manifest m of proj against the sources and the
// project (shape plan, item D). It reads each source once, and gives the
// findings, the coverage of each source, and the state of each target,
// with the page that lds shape extract would write. It writes nothing.
// lds shape extract and lds shape close call it before they act.
func Analyze(proj *project.Project, root *safefs.Root, m *shape.Manifest) (*Report, error) {
	a := &analysis{
		cfg:    proj.Config,
		root:   root,
		m:      m,
		texts:  map[string]*Text{},
		status: map[string]string{},
		bad:    map[int]bool{},
		exists: map[int]bool{},
		report: &Report{
			SchemaVersion: SchemaVersion,
			Root:          proj.Root,
			Manifest:      shape.File,
			Findings:      []Finding{},
			Sources:       []Source{},
			Targets:       []Target{},
		},
	}
	steps := []func() error{a.sources, a.ranges, a.coverage, a.entries, a.aliases, a.partialAliases, a.everyRowADR, a.targets, a.titles, a.headers, a.states, a.formerIDs}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(a.report.Findings, func(i, j int) bool {
		x, y := a.report.Findings[i], a.report.Findings[j]
		if x.Path != y.Path {
			return x.Path < y.Path
		}
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		return x.Code < y.Code
	})
	return a.report, nil
}

type analysis struct {
	cfg    *project.Config
	root   *safefs.Root
	m      *shape.Manifest
	report *Report
	// texts holds each fresh source.
	texts map[string]*Text
	// status maps each recorded source to its Status* value.
	status map[string]string
	// bad marks the entries, by index, that have a finding.
	bad map[int]bool
	// exists marks the entries, by index, whose target exists.
	exists map[int]bool
}

// add records a finding in the shape manifest at line.
func (a *analysis) add(code string, line int, format string, args ...any) {
	a.addAt(shape.File, code, line, format, args...)
}

func (a *analysis) addAt(file, code string, line int, format string, args ...any) {
	a.addSeverity(SeverityError, file, code, line, format, args...)
}

func (a *analysis) addSeverity(severity, file, code string, line int, format string, args ...any) {
	a.report.Findings = append(a.report.Findings, Finding{
		Code: code, Severity: severity, Path: file, Line: line, Message: fmt.Sprintf(format, args...),
	})
}

// sources reads each recorded source, and reports the missing and the
// stale ones.
func (a *analysis) sources() error {
	for _, p := range slices.Sorted(maps.Keys(a.m.Sources)) {
		src := a.m.Sources[p]
		data, err := a.root.ReadFile(p, shape.MaxSourceBytes)
		why := ""
		switch {
		case err == nil:
		case scaffold.IsNotExist(err):
			why = "does not exist"
		case errors.Is(err, safefs.ErrSymlink):
			why = "is a symlink or has one on its path, and lds does not follow a symlink"
		case errors.Is(err, safefs.ErrNotRegular):
			why = "is not a regular file"
		case errors.Is(err, safefs.ErrTooLarge):
			why = fmt.Sprintf("is over %d bytes (1 MiB), the largest source that lds reads", shape.MaxSourceBytes)
		default:
			return fmt.Errorf("%s: reading %s: %w", verb, p, scaffold.UnwrapPath(err))
		}
		switch {
		case why != "":
			a.status[p] = StatusMissing
			a.add(CodeSourceMissing, src.Line, "source %s %s; restore the file, or remove its ranges and run lds shape scan --remove %s", p, why, p)
		case shape.Hash(data) != src.SHA256 || shape.CountLines(data) != src.Lines:
			a.status[p] = StatusStale
			a.add(CodeSourceStale, src.Line, "source %s changed after lds shape scan (its sha256 or line count differs); check its ranges, then run lds shape scan %s", p, p)
		default:
			a.status[p] = StatusFresh
			a.texts[p] = NewText(data)
		}
	}
	return nil
}

// rng is one range of the manifest: an entry's from item, or an
// exclusion.
type rng struct {
	file  string
	lines shape.Range
	// line is the manifest line of the from item or the exclusion.
	line int
	// entry is the index of the entry, or -1 for an exclusion.
	entry int
}

func (a *analysis) label(r rng) string {
	if r.entry < 0 {
		return fmt.Sprintf("the exclusion at line %d (lines %s)", r.line, r.lines)
	}
	return fmt.Sprintf("entry %s (lines %s)", a.m.Entries[r.entry].ID, r.lines)
}

// all lists every range, the entries' first.
func (a *analysis) all() []rng {
	var out []rng
	for i, e := range a.m.Entries {
		for _, s := range e.From {
			out = append(out, rng{file: s.File, lines: s.Lines, line: s.Line, entry: i})
		}
	}
	for _, x := range a.m.Excluded {
		out = append(out, rng{file: x.File, lines: x.Lines, line: x.Line, entry: -1})
	}
	return out
}

// markBad marks the entry of r, when r is an entry's range.
func (a *analysis) markBad(r rng) {
	if r.entry >= 0 {
		a.bad[r.entry] = true
	}
}

// ranges reports the ranges in a file that is not a source, the ranges
// past the end of their source, and the ranges that overlap.
func (a *analysis) ranges() error {
	byFile := map[string][]rng{}
	for _, r := range a.all() {
		src, known := a.m.Sources[r.file]
		switch {
		case !known:
			a.markBad(r)
			a.add(CodeSourceUnknown, r.line, "%s: %s is not a source in sources; fix the file path, or run lds shape scan %s", a.label(r), r.file, r.file)
		case r.lines.End > src.Lines:
			a.markBad(r)
			a.add(CodeRangeInvalid, r.line, "%s: the range ends past line %d, the last line of %s; end it at line %d or before", a.label(r), src.Lines, r.file, src.Lines)
		}
		byFile[r.file] = append(byFile[r.file], r)
	}
	// A header repeats lines that an entry owns, so it is no overlap and
	// no coverage. Only its source and its bounds are checked.
	for i, e := range a.m.Entries {
		h := e.Header
		if h == nil {
			continue
		}
		src, known := a.m.Sources[h.File]
		switch {
		case !known:
			a.bad[i] = true
			a.add(CodeSourceUnknown, h.Line, "entry %s (header lines %s): %s is not a source in sources; fix the file path, or run lds shape scan %s", e.ID, h.Lines, h.File, h.File)
		case h.Lines.End > src.Lines:
			a.bad[i] = true
			a.add(CodeRangeInvalid, h.Line, "entry %s (header lines %s): the range ends past line %d, the last line of %s; end it at line %d or before", e.ID, h.Lines, src.Lines, h.File, src.Lines)
		}
	}
	for _, file := range slices.Sorted(maps.Keys(byFile)) {
		rs := byFile[file]
		sort.SliceStable(rs, func(i, j int) bool {
			if rs[i].lines.Start != rs[j].lines.Start {
				return rs[i].lines.Start < rs[j].lines.Start
			}
			return rs[i].line < rs[j].line
		})
		for i, x := range rs {
			for _, y := range rs[i+1:] {
				if y.lines.Start > x.lines.End {
					break
				}
				first, second := x, y
				if second.line < first.line {
					first, second = second, first
				}
				shared := shape.Range{Start: y.lines.Start, End: min(x.lines.End, y.lines.End)}
				a.markBad(x)
				a.markBad(y)
				a.add(CodeOverlap, second.line, "%s overlaps %s in %s, at %s; change one range so that each line is in one range only",
					a.label(second), a.label(first), file, linesText(shared))
			}
		}
	}
	return nil
}

// linesText gives r as "line A" or "lines A-B".
func linesText(r shape.Range) string {
	if r.Start == r.End {
		return "line " + strconv.Itoa(r.Start)
	}
	return "lines " + r.String()
}

// coverage counts the placed, excluded and blank lines of each source,
// and reports the gaps of each fresh source.
func (a *analysis) coverage() error {
	byFile := map[string][]rng{}
	for _, r := range a.all() {
		byFile[r.file] = append(byFile[r.file], r)
	}
	for _, p := range slices.Sorted(maps.Keys(a.m.Sources)) {
		n := a.m.Sources[p].Lines
		placed := make([]bool, n)
		excluded := make([]bool, n)
		for _, r := range byFile[p] {
			mark := placed
			if r.entry < 0 {
				mark = excluded
			}
			for l := r.lines.Start; l <= min(r.lines.End, n); l++ {
				mark[l-1] = true
			}
		}
		s := Source{Path: p, Lines: n, Status: a.status[p], Placed: count(placed), Excluded: count(excluded)}
		if t := a.texts[p]; t != nil {
			s.Blank = a.gaps(p, t, placed, excluded)
		}
		a.report.Sources = append(a.report.Sources, s)
	}
	return nil
}

// gaps reports each run of lines of the fresh source p that are in no
// range, without the blank lines at its ends. A run of blank lines only
// is free. It returns the number of blank lines in no range.
func (a *analysis) gaps(p string, t *Text, placed, excluded []bool) int {
	blank := 0
	start := 0 // the first non-blank line of the current run, or 0
	end := 0   // the last non-blank line of the current run
	flush := func() {
		if start > 0 {
			r := shape.Range{Start: start, End: end}
			be, pronoun := "are", "them"
			if r.Start == r.End {
				be, pronoun = "is", "it"
			}
			a.addAt(p, CodeGap, start, "%s of %s %s in no entry and no exclusion; add %s to an entry's range, or exclude %s with a reason",
				linesText(r), p, be, pronoun, pronoun)
		}
		start, end = 0, 0
	}
	for i, line := range t.Lines {
		if placed[i] || excluded[i] {
			flush()
			continue
		}
		if shape.IsBlank(line) {
			blank++
			continue
		}
		if start == 0 {
			start = i + 1
		}
		end = i + 1
	}
	flush()
	return blank
}

func count(marks []bool) int {
	n := 0
	for _, m := range marks {
		if m {
			n++
		}
	}
	return n
}

// entries reports the duplicate ids and the duplicate targets.
func (a *analysis) entries() error {
	ids := map[string]int{}
	targets := map[string]int{}
	for i, e := range a.m.Entries {
		if j, dup := ids[e.ID]; dup {
			a.bad[i] = true
			a.add(CodeDuplicateID, e.Line, "entry id %s is also the id of the entry at line %d; give each entry its own id", e.ID, a.m.Entries[j].Line)
		} else {
			ids[e.ID] = i
		}
		to := path.Clean(e.To)
		if j, dup := targets[to]; dup {
			a.bad[i] = true
			a.add(CodeDuplicateTarget, e.Line, "entry %s: target %s is also the target of entry %s; to put several ranges in one page, list them all in the from of one entry", e.ID, e.To, a.m.Entries[j].ID)
		} else {
			targets[to] = i
		}
	}
	return nil
}

// targets reports each target that cannot be a page, each target in a
// skipped layer, and the ADR names and numbers. It records which targets
// exist.
func (a *analysis) targets() error {
	dec, decUsed := a.cfg.Layer("decisions")
	decDir := ""
	if decUsed && !dec.Skip {
		decDir = a.cfg.LayerDir(dec)
	}
	type adr struct {
		entry  int
		number int
	}
	var adrs []adr
	for i, e := range a.m.Entries {
		code, why := a.targetProblem(e.To)
		if code == "" {
			present, err := scaffold.Probe(a.root, verb, e.To)
			var lerr *ldserr.Error
			switch {
			case errors.As(err, &lerr):
				code, why = CodeTargetInvalid, lerr.Message+"; remove it, or choose another target"
			case err != nil:
				return err
			default:
				a.exists[i] = present
			}
		}
		if code == "" && decDir != "" && path.Dir(e.To) == decDir {
			if m := project.ADRName.FindStringSubmatch(path.Base(e.To)); m == nil {
				code, why = CodeADRName, fmt.Sprintf("the ADR file name %s is not NNNN-kebab-title.md; name it like 0002-shape-route.md, with the next free number", path.Base(e.To))
			} else {
				n, _ := strconv.Atoi(m[1])
				adrs = append(adrs, adr{entry: i, number: n})
			}
		}
		if code != "" {
			a.bad[i] = true
			a.add(code, e.Line, "entry %s: %s", e.ID, why)
		}
	}
	if len(adrs) == 0 {
		return nil
	}

	targets := map[string]bool{}
	for _, e := range a.m.Entries {
		targets[path.Clean(e.To)] = true
	}
	existing, err := a.existingADRs(decDir)
	if err != nil {
		return err
	}
	first := map[int]int{}
	for _, x := range adrs {
		e := a.m.Entries[x.entry]
		if j, dup := first[x.number]; dup {
			if path.Clean(a.m.Entries[j].To) != path.Clean(e.To) {
				a.bad[x.entry] = true
				a.add(CodeADRNumber, e.Line, "entry %s: ADR number %04d is also the number of entry %s; give each ADR its own number", e.ID, x.number, a.m.Entries[j].ID)
			}
			continue
		}
		first[x.number] = x.entry
		for _, file := range existing[x.number] {
			if !targets[file] {
				a.bad[x.entry] = true
				a.add(CodeADRNumber, e.Line, "entry %s: ADR number %04d is the number of the existing ADR %s; ADR numbers are never used again, so choose the next free number", e.ID, x.number, file)
				break
			}
		}
	}
	return nil
}

// targetProblem returns the finding code and the reason when to cannot be
// a page, or "" when the path is good. It does not read the file system.
func (a *analysis) targetProblem(to string) (code, why string) {
	cfg := a.cfg
	if err := project.CheckPath("the target", to); err != nil {
		return CodeTargetInvalid, err.Error() + "; give a path from the project root, such as engineering/specs/page.md"
	}
	base := path.Base(to)
	switch {
	case !strings.HasSuffix(strings.ToLower(base), ".md"):
		return CodeTargetInvalid, fmt.Sprintf("the target %s is not a .md file; name a .md page", to)
	case strings.EqualFold(base, scaffold.ReadmeName) && !a.movedReadme(to):
		return CodeTargetInvalid, fmt.Sprintf("the target %s is a %s, which is the folder's index; name another page", to, scaffold.ReadmeName)
	}
	if fid, ok := FormerIDsPath(cfg); ok && path.Clean(to) == fid {
		return CodeTargetInvalid, fmt.Sprintf("the target %s is the former-ID page, which lds shape extract writes from the aliases; name another page", to)
	}
	if _, isSource := a.m.Sources[to]; isSource {
		return CodeTargetInvalid, fmt.Sprintf("the target %s is a source, and lds shape close deletes the sources; name a new page", to)
	}
	for _, l := range cfg.Layers {
		if l.Skip && inside(to, cfg.LayerDir(l)) {
			return CodeTargetSkipped, fmt.Sprintf("the target %s is in %s, the folder of layer %s, which %s sets to skip; choose a page in a used layer, or give the layer a template in the config",
				to, cfg.LayerDir(l), l.Name, project.ConfigFile)
		}
	}
	// The other/ folder of each track is below its track root, so the
	// target rule accepts it (ADR-0007).
	areas := []string{cfg.Tracks.Engineering}
	if cfg.Tracks.User != "" {
		areas = append(areas, cfg.Tracks.User)
	}
	for _, l := range cfg.Layers {
		if !l.Skip && l.Path != "" {
			areas = append(areas, l.Path)
		}
	}
	for _, dir := range areas {
		if inside(to, dir) {
			return "", ""
		}
	}
	return CodeTargetInvalid, fmt.Sprintf("the target %s is not in a track or a layer folder (%s); move it into one", to, strings.Join(areas, ", "))
}

// movedReadme reports whether the README target to is a page that moved
// into an other/ folder with its path, such as docs/other/handoffs/README.md.
// The README of the other/ folder itself is the index that lds writes.
func (a *analysis) movedReadme(to string) bool {
	return a.cfg.InOther(to) && !slices.Contains(a.cfg.OtherDirs(), path.Dir(to))
}

// inside reports whether rel is below the folder dir.
func inside(rel, dir string) bool {
	return strings.HasPrefix(rel, dir+"/")
}

// existingADRs maps each ADR number to the ADR files, sorted, that have
// it in the folder dir. A folder that does not exist, or that is a
// symlink or a file, has none.
func (a *analysis) existingADRs(dir string) (map[int][]string, error) {
	out := map[int][]string{}
	des, err := a.root.ReadDir(dir)
	switch {
	case scaffold.IsNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return out, nil
	case err != nil:
		return nil, fmt.Errorf("%s: reading %s: %w", verb, dir, scaffold.UnwrapPath(err))
	}
	for _, de := range des {
		m := project.ADRName.FindStringSubmatch(de.Name())
		if m == nil || !de.Type().IsRegular() {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		out[n] = append(out[n], path.Join(dir, de.Name()))
	}
	for _, files := range out {
		slices.Sort(files)
	}
	return out, nil
}

// titles reports, for each entry with a title and fresh sources, a Setext
// heading in its ranges and headings that the shift would move past H6.
func (a *analysis) titles() error {
	for i, e := range a.m.Entries {
		if e.Title == "" || !a.ready(e) {
			continue
		}
		if s, line, ok := a.setext(e); ok {
			a.bad[i] = true
			a.add(CodeSetextHeading, s.Line, "entry %s: line %d of %s underlines a Setext heading, and with a title lds shape extract shifts only ATX (#) headings; make it an ATX heading in the source, or remove the title", e.ID, line, s.File)
		}
		if lo, hi, ok := headingLevels(e, a.texts); ok && hi-lo+2 > 6 {
			a.bad[i] = true
			a.add(CodeHeadingDepth, e.Line, "entry %s: its headings go from H%d to H%d, and under the title they would go from H2 to H%d, past H6; make the deepest headings shallower in the source, split the entry, or remove the title", e.ID, lo, hi, hi-lo+2)
		}
	}
	return nil
}

// headers reports each header that would break its page. The header must
// end with a delimiter row that has the cell count of its first line, and
// the first range of the entry must start with a pipe row that is not the
// header row of a table with its own delimiter row. No header line may be
// code.
func (a *analysis) headers() error {
	for i, e := range a.m.Entries {
		h := e.Header
		if h == nil || !a.ready(e) {
			continue
		}
		ht := a.texts[h.File]
		first := e.From[0]
		ft := a.texts[first.File]
		head := string(ht.Lines[h.Lines.Start-1])
		delim := string(ht.Lines[h.Lines.End-1])
		row := strings.TrimSpace(markdown.StripQuote(string(ft.Lines[first.Lines.Start-1])))
		var next string
		if first.Lines.Start < len(ft.Lines) {
			next = string(ft.Lines[first.Lines.Start])
		}
		var why string
		switch {
		case slices.Contains(ht.Page.Code[h.Lines.Start-1:h.Lines.End], true):
			why = fmt.Sprintf("header lines %s are in a code block, so they are not a table header; name the lines of the table", h.Lines)
		case h.Lines.Len() < 2 || !strings.Contains(head, "|") || !markdown.IsDelimiterRow(delim) || markdown.CellCount(head) != markdown.CellCount(delim):
			why = fmt.Sprintf("header lines %s are not a table header row and a delimiter row with the same number of cells; name the header row first and the delimiter row last", h.Lines)
		case !strings.Contains(markdown.WithoutCodeSpans(row), "|") || strings.HasPrefix(row, "#") || ft.Page.Code[first.Lines.Start-1]:
			why = fmt.Sprintf("the first range starts at line %d of %s, which is not a table row; a header goes before the first range only, so start that range at the first row of the split table", first.Lines.Start, first.File)
		case markdown.IsDelimiterRow(next):
			why = fmt.Sprintf("the first range starts at line %d of %s, which is the header row of a table that has its own header; a header goes before the rows of a split table, so remove it", first.Lines.Start, first.File)
		}
		if why != "" {
			a.bad[i] = true
			a.add(CodeHeaderInvalid, h.Line, "entry %s: %s", e.ID, why)
		}
	}
	return nil
}

// ready reports whether the header and every range of e is in a fresh source and ends
// in it.
func (a *analysis) ready(e shape.Entry) bool {
	if h := e.Header; h != nil {
		t := a.texts[h.File]
		if t == nil || h.Lines.End > len(t.Lines) {
			return false
		}
	}
	for _, s := range e.From {
		t := a.texts[s.File]
		if t == nil || s.Lines.End > len(t.Lines) {
			return false
		}
	}
	return true
}

// setext returns the first range of e, and its line, that holds a Setext
// underline.
func (a *analysis) setext(e shape.Entry) (shape.Span, int, bool) {
	for _, s := range e.From {
		for _, u := range a.texts[s.File].Setext {
			if u >= s.Lines.Start && u <= s.Lines.End {
				return s, u, true
			}
		}
	}
	return shape.Span{}, 0, false
}

// states composes the page of each entry with no finding and fresh
// sources, and compares it with the target.
func (a *analysis) states() error {
	ev, err := shape.LoadEvidence(a.root, verb, a.m.Route)
	if err != nil {
		return err
	}
	a.report.Evidence = ev
	healer := NewHealer(a.m, a.texts, a.cfg.InOther)
	for i, e := range a.m.Entries {
		t := Target{ID: e.ID, To: e.To, State: StateUnknown}
		if !a.bad[i] && a.ready(e) {
			data, err := ComposeHealed(e, a.texts, healer)
			if err != nil {
				return err
			}
			t.Data, t.Lines = data, shape.CountLines(data)
			t.Mapping = a.m.MappingHash(e)
			if b := ev.Targets[e.To]; b.Mapping == t.Mapping && b.SHA256 == shape.Hash(data) {
				t.Baseline = b.Origin
			}
			if t.State, err = a.state(e.To, a.exists[i], data); err != nil {
				return err
			}
		}
		a.report.Targets = append(a.report.Targets, t)
	}
	return nil
}

// state compares the target to, which exists or not, with data.
func (a *analysis) state(to string, exists bool, data []byte) (string, error) {
	if !exists {
		return StatePending, nil
	}
	got, err := a.root.ReadFile(to, int64(len(data)))
	switch {
	case errors.Is(err, safefs.ErrTooLarge):
		return StateChanged, nil
	case scaffold.IsNotExist(err):
		return StatePending, nil
	case err != nil:
		return "", fmt.Errorf("%s: reading %s: %w", verb, to, scaffold.UnwrapPath(err))
	case bytes.Equal(got, data):
		return StateExtracted, nil
	default:
		return StateChanged, nil
	}
}
