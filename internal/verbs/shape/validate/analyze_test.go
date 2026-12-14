package validate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/shape"
)

// notes is the usual source: line 5 is blank.
const notes = "# Notes\nIntro.\n## Decision\nUse Go.\n\n## Plan\nStep one.\n"

// testConfig is a project with both tracks, behaviors set to skip, and
// the implementation layer moved to impl/.
func testConfig() *project.Config {
	cfg := &project.Config{Version: 1, Tracks: project.Tracks{Engineering: "engineering", User: "docs"}}
	for _, name := range project.LayerNames {
		l := project.Layer{Name: name, Template: "x"}
		switch name {
		case "behaviors":
			l = project.Layer{Name: name, Skip: true}
		case "implementation":
			l.Path = "impl"
		}
		cfg.Layers = append(cfg.Layers, l)
	}
	return cfg
}

// fixture is one project for Analyze.
type fixture struct {
	// recorded are the sources as scan recorded them, path to content.
	recorded map[string]string
	// disk are the files on disk. A recorded source is on disk as
	// recorded unless disk names it; "" in disk removes it.
	disk map[string]string
	// body is the manifest after sources: entries and excluded.
	body string
}

// manifestText renders the manifest: sources sorted by path, one line
// each, from line 3, then the body.
func manifestText(recorded map[string]string, body string) string {
	var b strings.Builder
	b.WriteString("version: 1\nsources:")
	if len(recorded) == 0 {
		b.WriteString(" {}")
	}
	b.WriteString("\n")
	paths := make([]string, 0, len(recorded))
	for p := range recorded {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		data := []byte(recorded[p])
		fmt.Fprintf(&b, "  %s: {sha256: %q, lines: %d}\n", p, shape.Hash(data), shape.CountLines(data))
	}
	b.WriteString(body)
	return b.String()
}

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) setup(t *testing.T) (*project.Project, *safefs.Root, *shape.Manifest) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for p, data := range f.recorded {
		if _, named := f.disk[p]; !named {
			write(t, root, p, data)
		}
	}
	for p, data := range f.disk {
		if data != "" {
			write(t, root, p, data)
		}
	}
	m, err := shape.Parse(shape.File, []byte(manifestText(f.recorded, f.body)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := safefs.New(root)
	if err != nil {
		t.Fatal(err)
	}
	return &project.Project{Root: root, Config: testConfig()}, r, m
}

func (f fixture) analyze(t *testing.T) *Report {
	t.Helper()
	proj, root, m := f.setup(t)
	report, err := Analyze(proj, root, m)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// entry renders one entry of the body.
func entry(id, to, title string, ranges ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  - id: %s\n    from:\n", id)
	for _, r := range ranges {
		file, lines, _ := strings.Cut(r, ":")
		fmt.Fprintf(&b, "      - {file: %s, lines: %s}\n", file, lines)
	}
	fmt.Fprintf(&b, "    to: %s\n", to)
	if title != "" {
		fmt.Fprintf(&b, "    title: %s\n", title)
	}
	b.WriteString("    confidence: high\n    reason: a test\n")
	return b.String()
}

func entries(es ...string) string {
	if len(es) == 0 {
		return "entries: []\n"
	}
	return "entries:\n" + strings.Join(es, "")
}

func excluded(ranges ...string) string {
	if len(ranges) == 0 {
		return "excluded: []\n"
	}
	var b strings.Builder
	b.WriteString("excluded:\n")
	for _, r := range ranges {
		file, lines, _ := strings.Cut(r, ":")
		fmt.Fprintf(&b, "  - {file: %s, lines: %s, reason: not needed}\n", file, lines)
	}
	return b.String()
}

func codes(r *Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return out
}

const adr1 = "engineering/decisions/0001-use-go.md"

func TestAnalyze_Clean(t *testing.T) {
	f := fixture{
		recorded: map[string]string{"notes.md": notes},
		body:     entries(entry("use-go", adr1, "", "notes.md:3-4"), entry("intro", "docs/intro.md", "", "notes.md:1-2")) + excluded("notes.md:6-7"),
	}
	r := f.analyze(t)
	if len(r.Findings) != 0 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	want := Source{Path: "notes.md", Lines: 7, Placed: 4, Excluded: 2, Blank: 1, Status: StatusFresh}
	if len(r.Sources) != 1 || r.Sources[0] != want {
		t.Fatalf("sources = %+v, want %+v", r.Sources, want)
	}
	if len(r.Targets) != 2 || r.Targets[0].State != StatePending || r.Targets[0].Lines != 2 || string(r.Targets[0].Data) != "# Decision\nUse Go.\n" ||
		r.Targets[1].ID != "intro" || r.Targets[1].State != StatePending {
		t.Fatalf("targets = %+v", r.Targets)
	}
	if r.Manifest != shape.File || r.SchemaVersion != 1 || r.Errors() != 0 || FindingsError(r) != nil {
		t.Fatalf("report = %+v", r)
	}
}

func TestAnalyze_Empty(t *testing.T) {
	r := fixture{body: entries() + excluded()}.analyze(t)
	if len(r.Findings) != 0 || len(r.Sources) != 0 || len(r.Targets) != 0 {
		t.Fatalf("report = %+v", r)
	}
}

// TestAnalyze_Findings gives one fixture for each finding code. Each case
// lists the codes it wants, in report order.
func TestAnalyze_Findings(t *testing.T) {
	src := map[string]string{"notes.md": notes}
	cover := excluded("notes.md:1-7")
	tests := []struct {
		name string
		f    fixture
		want []string
	}{
		{
			name: "source missing",
			f:    fixture{recorded: src, disk: map[string]string{"notes.md": ""}, body: entries() + cover},
			want: []string{CodeSourceMissing},
		},
		{
			name: "source stale",
			f:    fixture{recorded: src, disk: map[string]string{"notes.md": notes + "More.\n"}, body: entries() + cover},
			want: []string{CodeSourceStale},
		},
		{
			name: "source unknown",
			f:    fixture{recorded: src, body: entries(entry("e", "docs/e.md", "", "other.md:1")) + cover},
			want: []string{CodeSourceUnknown},
		},
		{
			name: "range invalid",
			f:    fixture{recorded: src, body: entries() + excluded("notes.md:1-9")},
			want: []string{CodeRangeInvalid},
		},
		{
			name: "overlap, placed and excluded",
			f:    fixture{recorded: src, body: entries(entry("e", "docs/e.md", "", "notes.md:1-4")) + excluded("notes.md:4-7")},
			want: []string{CodeOverlap},
		},
		{
			name: "overlap in one entry's from",
			f:    fixture{recorded: src, body: entries(entry("e", "docs/e.md", "", "notes.md:1-3", "notes.md:3-4")) + excluded("notes.md:5-7")},
			want: []string{CodeOverlap},
		},
		{
			name: "overlap, two exclusions",
			f:    fixture{recorded: src, body: entries() + excluded("notes.md:1-4", "notes.md:2-7")},
			want: []string{CodeOverlap},
		},
		{
			name: "gap",
			f:    fixture{recorded: src, body: entries() + excluded("notes.md:1-2", "notes.md:6-7")},
			want: []string{CodeGap},
		},
		{
			name: "duplicate id",
			f:    fixture{recorded: src, body: entries(entry("e", "docs/a.md", "", "notes.md:1-2"), entry("e", "docs/b.md", "", "notes.md:3-4")) + excluded("notes.md:5-7")},
			want: []string{CodeDuplicateID},
		},
		{
			name: "duplicate target",
			f:    fixture{recorded: src, body: entries(entry("a", "docs/a.md", "", "notes.md:1-2"), entry("b", "docs/./a.md", "", "notes.md:3-4")) + excluded("notes.md:5-7")},
			want: []string{CodeDuplicateTarget, CodeTargetInvalid},
		},
		{
			name: "target skipped",
			f:    fixture{recorded: src, body: entries(entry("e", "engineering/behaviors/e.md", "", "notes.md:1-4")) + excluded("notes.md:5-7")},
			want: []string{CodeTargetSkipped},
		},
		{
			name: "adr name",
			f:    fixture{recorded: src, body: entries(entry("e", "engineering/decisions/use-go.md", "", "notes.md:1-4")) + excluded("notes.md:5-7")},
			want: []string{CodeADRName},
		},
		{
			name: "adr number, two entries",
			f: fixture{recorded: src, body: entries(
				entry("a", "engineering/decisions/0003-a.md", "", "notes.md:1-2"),
				entry("b", "engineering/decisions/0003-b.md", "", "notes.md:3-4")) + excluded("notes.md:5-7")},
			want: []string{CodeADRNumber},
		},
		{
			name: "adr number, an existing ADR",
			f: fixture{
				recorded: src,
				disk:     map[string]string{"engineering/decisions/0001-old.md": "# Old\n"},
				body:     entries(entry("e", adr1, "", "notes.md:1-4")) + excluded("notes.md:5-7"),
			},
			want: []string{CodeADRNumber},
		},
		{
			name: "setext heading",
			f: fixture{
				recorded: map[string]string{"s.md": "Title\n=====\ntext\n"},
				body:     entries(entry("e", "docs/e.md", "T", "s.md:1-3")) + excluded(),
			},
			want: []string{CodeSetextHeading},
		},
		{
			name: "heading depth",
			f: fixture{
				recorded: map[string]string{"d.md": "# A\n###### F\n"},
				body:     entries(entry("e", "docs/e.md", "T", "d.md:1-2")) + excluded(),
			},
			want: []string{CodeHeadingDepth},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.f.analyze(t)
			if got := codes(r); !slices.Equal(got, tt.want) {
				t.Fatalf("codes = %v, want %v\n%+v", got, tt.want, r.Findings)
			}
			for _, f := range r.Findings {
				if f.Severity != SeverityError || f.Line == 0 || f.Message == "" {
					t.Fatalf("finding = %+v", f)
				}
			}
			// The entry with the finding, the last one, has no state.
			if n := len(r.Targets); n > 0 && r.Targets[n-1].State != StateUnknown {
				t.Fatalf("target %+v, want state unknown", r.Targets[n-1])
			}
			var lerr *ldserr.Error
			if err := FindingsError(r); !errors.As(err, &lerr) || lerr.Code != CodeFindingsPresent {
				t.Fatalf("FindingsError = %v", err)
			}
		})
	}
}

func TestAnalyze_FindingPlaces(t *testing.T) {
	// Sources are on manifest lines 3 and 4; entries start on line 6.
	f := fixture{
		recorded: map[string]string{"a.md": "a\n", "notes.md": notes},
		disk:     map[string]string{"a.md": ""},
		body:     entries(entry("e", "docs/e.md", "", "notes.md:1-3", "notes.md:3")) + excluded(),
	}
	r := f.analyze(t)
	want := []Finding{
		{Code: CodeSourceMissing, Path: shape.File, Line: 3},
		{Code: CodeOverlap, Path: shape.File, Line: 9},
		{Code: CodeGap, Path: "notes.md", Line: 4},
	}
	if len(r.Findings) != len(want) {
		t.Fatalf("findings = %+v", r.Findings)
	}
	for i, w := range want {
		g := r.Findings[i]
		if g.Code != w.Code || g.Path != w.Path || g.Line != w.Line {
			t.Fatalf("finding %d = %+v, want %+v", i, g, w)
		}
	}
	if !strings.Contains(r.Findings[1].Message, "at line 3;") {
		t.Fatalf("overlap message = %q", r.Findings[1].Message)
	}
	if !strings.Contains(r.Findings[2].Message, "lines 4-7 of notes.md are in no entry") {
		t.Fatalf("gap message = %q", r.Findings[2].Message)
	}
}

func TestAnalyze_BlankLines(t *testing.T) {
	src := "a\n\n  \nb\n\t\n\nc\n"
	tests := []struct {
		name     string
		excluded []string
		gaps     []string
		blank    int
	}{
		{name: "blank lines only are free", excluded: []string{"s.md:1", "s.md:4", "s.md:7"}, blank: 4},
		{name: "a gap is trimmed of blank lines", excluded: []string{"s.md:1", "s.md:7"}, gaps: []string{"line 4 of s.md is"}, blank: 4},
		{name: "a gap keeps its inner blank lines", excluded: []string{"s.md:2"}, gaps: []string{"line 1 of s.md is", "lines 4-7 of s.md are"}, blank: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fixture{recorded: map[string]string{"s.md": src}, body: entries() + excluded(tt.excluded...)}.analyze(t)
			var got []string
			for _, f := range r.Findings {
				if f.Code != CodeGap {
					t.Fatalf("finding = %+v", f)
				}
				got = append(got, f.Message[:strings.Index(f.Message, " in no entry")])
			}
			if !slices.Equal(got, tt.gaps) {
				t.Fatalf("gaps = %q, want %q", got, tt.gaps)
			}
			if r.Sources[0].Blank != tt.blank {
				t.Fatalf("blank = %d, want %d", r.Sources[0].Blank, tt.blank)
			}
		})
	}
}

func TestAnalyze_Targets(t *testing.T) {
	tests := []struct {
		name string
		to   string
		disk map[string]string
		want string // a finding code, or ""
	}{
		{name: "engineering track", to: "engineering/specs/e.md"},
		{name: "user track", to: "docs/guide/e.md"},
		{name: "engineering other folder", to: "engineering/other/release/HANDOFF.md"},
		{name: "user other folder", to: "docs/other/handoffs/2026-11.md"},
		{name: "moved layer folder", to: "impl/e.md"},
		{name: "upper-case extension", to: "docs/E.MD"},
		{name: "ADR number 0000, as check allows", to: "engineering/decisions/0000-zero.md"},
		{name: "not md", to: "docs/e.txt", want: CodeTargetInvalid},
		{name: "README", to: "docs/readme.md", want: CodeTargetInvalid},
		{name: "moved README in other", to: "docs/other/handoffs/README.md"},
		{name: "moved README in engineering other", to: "engineering/other/release/README.md"},
		{name: "other root README", to: "docs/other/README.md", want: CodeTargetInvalid},
		{name: "in .lds", to: ".lds/e.md", want: CodeTargetInvalid},
		{name: "not clean", to: "docs/../e.md", want: CodeTargetInvalid},
		{name: "absolute", to: "/docs/e.md", want: CodeTargetInvalid},
		{name: "a source", to: "docs/s.md", disk: map[string]string{"docs/s.md": "s\n"}, want: CodeTargetInvalid},
		{name: "outside the tracks", to: "other/e.md", want: CodeTargetInvalid},
		{name: "a folder", to: "docs/e.md", disk: map[string]string{"docs/e.md/x": "x\n"}, want: CodeTargetInvalid},
		{name: "through a file", to: "docs/f/e.md", disk: map[string]string{"docs/f": "x\n"}, want: CodeTargetInvalid},
		{name: "ADR in a subfolder is not an ADR", to: "engineering/decisions/sub/e.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorded := map[string]string{"notes.md": notes}
			body := entries(entry("e", tt.to, "", "notes.md:1-7")) + excluded()
			if tt.name == "a source" {
				// docs/s.md has no range: its gap is ignored below.
				recorded["docs/s.md"] = "s\n"
			}
			r := fixture{recorded: recorded, disk: tt.disk, body: body}.analyze(t)
			var got []string
			for _, f := range r.Findings {
				if f.Code != CodeGap {
					got = append(got, f.Code)
				}
			}
			want := []string(nil)
			if tt.want != "" {
				want = []string{tt.want}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("codes = %v, want %v\n%+v", got, want, r.Findings)
			}
		})
	}
}

func TestAnalyze_ADRAfterExtract(t *testing.T) {
	// The target exists with the entry's number: it does not clash with
	// itself.
	data := "# Decision\nUse Go.\n"
	f := fixture{
		recorded: map[string]string{"notes.md": notes},
		disk:     map[string]string{adr1: data},
		body:     entries(entry("use-go", adr1, "", "notes.md:3-4")) + excluded("notes.md:1-2", "notes.md:6-7"),
	}
	r := f.analyze(t)
	if len(r.Findings) != 0 || r.Targets[0].State != StateExtracted {
		t.Fatalf("findings = %+v, targets = %+v", r.Findings, r.Targets)
	}
}

func TestAnalyze_States(t *testing.T) {
	composed := "# Use Go\n\n## Decision\nUse Go.\n"
	tests := []struct {
		name string
		disk map[string]string
		body string
		want string
	}{
		{name: "pending", want: StatePending},
		{name: "extracted", disk: map[string]string{adr1: composed}, want: StateExtracted},
		{name: "changed", disk: map[string]string{adr1: composed + "Edited.\n"}, want: StateChanged},
		{name: "changed, shorter", disk: map[string]string{adr1: "x\n"}, want: StateChanged},
		{name: "unknown, a stale source", disk: map[string]string{"notes.md": "# Notes\nIntro!\n## Decision\nUse Go.\n\n## Plan\nStep one.\n"}, want: StateUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := fixture{
				recorded: map[string]string{"notes.md": notes},
				disk:     tt.disk,
				body:     entries(entry("use-go", adr1, "Use Go", "notes.md:3-4")) + excluded("notes.md:1-2", "notes.md:6-7"),
			}
			r := f.analyze(t)
			tg := r.Targets[0]
			if tg.State != tt.want {
				t.Fatalf("state = %s, want %s; findings %+v", tg.State, tt.want, r.Findings)
			}
			if tt.want == StateUnknown {
				if tg.Data != nil || tg.Lines != 0 {
					t.Fatalf("unknown target = %+v", tg)
				}
				return
			}
			if string(tg.Data) != composed || tg.Lines != 4 {
				t.Fatalf("target = %+v", tg)
			}
		})
	}
}

func TestRun_ManifestMissing(t *testing.T) {
	proj, _, _ := fixture{body: entries() + excluded()}.setup(t)
	_, err := Run(proj)
	var lerr *ldserr.Error
	if !errors.As(err, &lerr) || lerr.Code != CodeManifestMissing {
		t.Fatalf("Run = %v, want %s", err, CodeManifestMissing)
	}
}

func TestRun_ManifestInvalid(t *testing.T) {
	proj, _, _ := fixture{body: entries() + excluded()}.setup(t)
	write(t, proj.Root, shape.File, "version: 1\nsources: {}\nbogus: 1\n")
	_, err := Run(proj)
	var lerr *ldserr.Error
	if !errors.As(err, &lerr) || lerr.Code != shape.CodeManifestInvalid {
		t.Fatalf("Run = %v, want %s", err, shape.CodeManifestInvalid)
	}
}

func TestWriteText(t *testing.T) {
	f := fixture{
		recorded: map[string]string{"notes.md": notes},
		body:     entries(entry("use-go", adr1, "", "notes.md:3-4")) + excluded("notes.md:6-7"),
	}
	r := f.analyze(t)
	r.Findings = append(r.Findings, Finding{Path: shape.File, Severity: SeverityError, Code: "shape.test", Message: "whole manifest"})
	var b strings.Builder
	if err := WriteText(&b, r); err != nil {
		t.Fatal(err)
	}
	want := "notes.md:1: error: shape.gap: lines 1-2 of notes.md are in no entry and no exclusion; add them to an entry's range, or exclude them with a reason\n" +
		shape.File + ": error: shape.test: whole manifest\n" +
		"notes.md: 2 placed, 2 excluded, 1 blank free, 7 lines\n" +
		"pending " + adr1 + "\n"
	if b.String() != want {
		t.Fatalf("text = %q\nwant   %q", b.String(), want)
	}
}

func TestAnalyze_Aliases(t *testing.T) {
	alias := func(id, to string, aliases string) string {
		return strings.TrimSuffix(entry(id, to, "", "notes.md:1-7"), "\n") + "\n    aliases: " + aliases + "\n"
	}
	t.Run("former-id page", func(t *testing.T) {
		f := fixture{
			recorded: map[string]string{"notes.md": notes},
			body:     entries(alias("one", "engineering/specs/one.md", "[D1, D2]")) + "excluded: []\n",
		}
		r := f.analyze(t)
		if r.Errors() != 0 {
			t.Fatalf("findings = %+v", r.Findings)
		}
		if r.FormerIDs == nil || r.FormerIDs.Path != "engineering/reference/former-ids.md" || r.FormerIDs.Rows != 2 {
			t.Fatalf("former IDs = %+v", r.FormerIDs)
		}
		want := "| `D1` | `notes.md` | [engineering/specs/one.md](../specs/one.md) |\n| `D2` | `notes.md` | [engineering/specs/one.md](../specs/one.md) |\n"
		if !strings.Contains(string(r.FormerIDs.Data), want) || !strings.HasPrefix(string(r.FormerIDs.Data), FormerIDsTitle+"\n") {
			t.Errorf("page:\n%s", r.FormerIDs.Data)
		}
	})
	t.Run("no alias, no page", func(t *testing.T) {
		f := fixture{recorded: map[string]string{"notes.md": notes}, body: entries(entry("one", "engineering/specs/one.md", "", "notes.md:1-7")) + "excluded: []\n"}
		if r := f.analyze(t); r.FormerIDs != nil {
			t.Errorf("former IDs = %+v", r.FormerIDs)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		f := fixture{
			recorded: map[string]string{"notes.md": notes},
			body:     entries(alias("one", "engineering/specs/one.md", "[D1]"), alias("two", "engineering/specs/two.md", "[D1]")) + "excluded: []\n",
		}
		r := f.analyze(t)
		if !slices.ContainsFunc(r.Findings, func(x Finding) bool { return x.Code == CodeAliasDuplicate }) {
			t.Errorf("findings = %+v", r.Findings)
		}
	})
	t.Run("reference layer skipped", func(t *testing.T) {
		f := fixture{
			recorded: map[string]string{"notes.md": notes},
			body:     entries(alias("one", "engineering/specs/one.md", "[D1]")) + "excluded: []\n",
		}
		proj, root, m := f.setup(t)
		for i := range proj.Config.Layers {
			if proj.Config.Layers[i].Name == "reference" {
				proj.Config.Layers[i] = project.Layer{Name: "reference", Skip: true}
			}
		}
		r, err := Analyze(proj, root, m)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(r.Findings, func(x Finding) bool { return x.Code == CodeAliasesSkipped }) || r.FormerIDs != nil {
			t.Errorf("findings = %+v, former IDs = %+v", r.Findings, r.FormerIDs)
		}
	})
	t.Run("target is the page", func(t *testing.T) {
		f := fixture{
			recorded: map[string]string{"notes.md": notes},
			body:     entries(entry("one", "engineering/reference/former-ids.md", "", "notes.md:1-7")) + "excluded: []\n",
		}
		r := f.analyze(t)
		if !slices.ContainsFunc(r.Findings, func(x Finding) bool { return x.Code == CodeTargetInvalid }) {
			t.Errorf("findings = %+v", r.Findings)
		}
	})
}

func TestAnalyze_Header(t *testing.T) {
	withHeader := func(e, h string) string {
		return strings.Replace(e, "    to:", "    header: {file: "+h+"}\n    to:", 1)
	}
	// Lines 1-2 are the header, line 3 and 4 are rows, line 5 is blank.
	table := "| a | b |\n| - | - |\n| 1 | 2 |\n| 3 | 4 |\n"
	tests := []struct {
		name, src, header, from string
		want                    []string
		page                    string
	}{
		{"valid", table, "t.md, lines: 1-2", "t.md:4", nil, "| a | b |\n| - | - |\n| 3 | 4 |\n"},
		{"range past the end", table, "t.md, lines: 1-9", "t.md:4", []string{CodeRangeInvalid}, ""},
		{"unknown file", table, "other.md, lines: 1-2", "t.md:4", []string{CodeSourceUnknown}, ""},
		{"no delimiter row", table, "t.md, lines: 1", "t.md:4", []string{CodeHeaderInvalid}, ""},
		{"delimiter not last", table, "t.md, lines: 1-3", "t.md:4", []string{CodeHeaderInvalid}, ""},
		{"cell count mismatch", "| a | b |\n| - |\n| 1 | 2 |\n", "t.md, lines: 1-2", "t.md:3", []string{CodeHeaderInvalid}, ""},
		{"range starts blank", table + "\n| 5 | 6 |\n", "t.md, lines: 1-2", "t.md:5-6", []string{CodeHeaderInvalid}, ""},
		{"range starts with prose", table + "text\n", "t.md, lines: 1-2", "t.md:5", []string{CodeHeaderInvalid}, ""},
		{"range starts with heading", table + "# H\n", "t.md, lines: 1-2", "t.md:5", []string{CodeHeaderInvalid}, ""},
		{"heading with a pipe", table + "# H | x\n", "t.md, lines: 1-2", "t.md:5", []string{CodeHeaderInvalid}, ""},
		{"no leading pipes", "a | b\n--- | ---\n1 | 2\n3 | 4\n", "t.md, lines: 1-2", "t.md:4", nil, "a | b\n--- | ---\n3 | 4\n"},
		{"pipe only in a code span", table + "`a|b`\n", "t.md, lines: 1-2", "t.md:5", []string{CodeHeaderInvalid}, ""},
		{"header in a fence", "```\n| a | b |\n| - | - |\n```\n| 3 | 4 |\n", "t.md, lines: 2-3", "t.md:5", []string{CodeHeaderInvalid}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := map[string]string{"t.md": tt.src}
			// The header lines belong to the entry "a". Entry "b" repeats them.
			_, rest, _ := strings.Cut(tt.from, ":")
			var a, other string
			if strings.Contains(rest, "-") {
				start, _, _ := strings.Cut(rest, "-")
				a, other = "t.md:1-"+decr(start), "t.md:"+rest
			} else {
				a, other = "t.md:1-"+decr(rest), tt.from
			}
			f := fixture{recorded: src, body: entries(
				entry("a", adr1, "", a),
				withHeader(entry("b", "docs/b.md", "", other), tt.header),
			) + trail(tt.src, other)}
			r := f.analyze(t)
			if got := codes(r); !slices.Equal(got, tt.want) {
				t.Fatalf("codes = %v, want %v (%+v)", got, tt.want, r.Findings)
			}
			if tt.page != "" {
				if got := string(r.Targets[1].Data); got != tt.page {
					t.Fatalf("page = %q, want %q", got, tt.page)
				}
				if r.Sources[0].Placed != strings.Count(tt.src, "\n") {
					t.Fatalf("placed = %d, header lines must not count", r.Sources[0].Placed)
				}
			}
		})
	}
}

func TestAnalyze_HeaderDuplicatesOwnHeader(t *testing.T) {
	src := "| a | b |\n| - | - |\n| 1 | 2 |\n"
	e := strings.Replace(entry("b", "docs/b.md", "", "t.md:1-3"), "    to:", "    header: {file: t.md, lines: 1-2}\n    to:", 1)
	f := fixture{recorded: map[string]string{"t.md": src}, body: entries(e) + excluded()}
	if got := codes(f.analyze(t)); !slices.Equal(got, []string{CodeHeaderInvalid}) {
		t.Fatalf("codes = %v, want header-invalid", got)
	}
}

func decr(s string) string {
	n, _ := strconv.Atoi(s)
	return strconv.Itoa(n - 1)
}

// trail excludes the source lines after the last line that other covers.
func trail(src, other string) string {
	_, rest, _ := strings.Cut(other, ":")
	end := rest
	if _, e, ok := strings.Cut(rest, "-"); ok {
		end = e
	}
	n, _ := strconv.Atoi(end)
	total := strings.Count(src, "\n")
	if n >= total {
		return excluded()
	}
	return excluded(fmt.Sprintf("t.md:%d-%d", n+1, total))
}
