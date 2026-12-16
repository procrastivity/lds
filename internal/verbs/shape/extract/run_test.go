package extract

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
	"github.com/procrastivity/lds/internal/verbs/shape/validate"
)

func codeOf(err error) string {
	var lerr *ldserr.Error
	if errors.As(err, &lerr) {
		return lerr.Code
	}
	return ""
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

func read(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tree maps every regular file below root to its bytes.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// newProject runs lds init in a new folder, writes the sources, and
// writes a shape manifest that records them, with body after sources.
func newProject(t *testing.T, sources map[string]string, body string) *project.Project {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initverb.Run(root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("version: 1\nsources:\n")
	for _, p := range slices.Sorted(maps.Keys(sources)) {
		data := []byte(sources[p])
		write(t, root, p, sources[p])
		fmt.Fprintf(&b, "  %s: {sha256: %q, lines: %d}\n", p, shape.Hash(data), shape.CountLines(data))
	}
	b.WriteString(body)
	write(t, root, shape.File, b.String())
	proj, err := project.Open(root, root)
	if err != nil {
		t.Fatal(err)
	}
	return proj
}

// entry renders one entry of the body. Each range is "file:lines".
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

// body renders the entries and an empty excluded list.
func body(es ...string) string {
	return "entries:\n" + strings.Join(es, "") + "excluded: []\n"
}

func run(t *testing.T, proj *project.Project) *Result {
	t.Helper()
	_, res, err := Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRun_Pages(t *testing.T) {
	const to = "engineering/specs/page.md"
	tests := []struct {
		name   string
		source string
		title  string
		ranges []string
		want   string
	}{
		{
			name:   "one range",
			source: "# A\none\ntwo\n",
			ranges: []string{"1-3"},
			want:   "# A\none\ntwo\n",
		},
		{
			name:   "several ranges joined",
			source: "a\nb\nc\nd\n",
			ranges: []string{"3-4", "1", "2"},
			want:   "c\nd\n\na\n\nb\n",
		},
		{
			name:   "title shifts H1 down",
			source: "# A\ntext\n## B\n",
			title:  "T",
			ranges: []string{"1-3"},
			want:   "# T\n\n## A\ntext\n### B\n",
		},
		{
			name:   "title shifts H3 up",
			source: "### A\n#### B\ntext\n",
			title:  "T",
			ranges: []string{"1-3"},
			want:   "# T\n\n## A\n### B\ntext\n",
		},
		{
			name:   "last line with no newline",
			source: "a\nb",
			ranges: []string{"2", "1"},
			want:   "b\n\na\n",
		},
		{
			name:   "CRLF kept",
			source: "# A\r\none\r\n",
			title:  "T",
			ranges: []string{"1-2"},
			want:   "# T\n\n## A\r\none\r\n",
		},
		{
			name:   "code fence lines stay",
			source: "### A\n```sh\n# a comment\n## another\n```\n",
			title:  "T",
			ranges: []string{"1-5"},
			want:   "# T\n\n## A\n```sh\n# a comment\n## another\n```\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ranges := make([]string, len(tt.ranges))
			sum := len(tt.ranges) - 1
			for i, r := range tt.ranges {
				ranges[i] = "notes.md:" + r
				rg, err := shape.ParseRange(r)
				if err != nil {
					t.Fatal(err)
				}
				sum += rg.Len()
			}
			if tt.title != "" {
				sum += 2
			}
			proj := newProject(t, map[string]string{"notes.md": tt.source}, body(entry("page", to, tt.title, ranges...)))
			res := run(t, proj)
			if got := read(t, proj.Root, to); got != tt.want {
				t.Fatalf("page = %q, want %q", got, tt.want)
			}
			want := Target{ID: "page", To: to, State: StateCreated, SHA256: templates.Hash([]byte(tt.want)), Lines: sum}
			if len(res.Targets) != 1 || res.Targets[0] != want {
				t.Fatalf("targets = %+v, want %+v", res.Targets, want)
			}
			// Parity: the page's line count is the sum.
			if n := shape.CountLines([]byte(tt.want)); n != sum {
				t.Fatalf("the page has %d lines, want %d", n, sum)
			}
		})
	}
}

// twoPages is a source with two entries: one in the specs folder and one
// in the decisions folder.
const twoSource = "# Spec\nText.\n\n# Decision\nUse Go.\n"

func twoPages() string {
	return body(
		entry("spec", "engineering/specs/spec.md", "", "notes.md:1-2"),
		entry("use-go", "engineering/decisions/0001-use-go.md", "", "notes.md:4-5"),
	)
}

func TestRun_AlreadyCurrent(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	run(t, proj)
	before := tree(t, proj.Root)

	res := run(t, proj)
	for _, tg := range res.Targets {
		if tg.State != StateCurrent || len(tg.SHA256) != 64 || tg.Lines != 2 {
			t.Fatalf("target = %+v, want current", tg)
		}
	}
	if res.Created() || len(res.Readmes) != 0 || res.Manifest != ManifestUnchanged {
		t.Fatalf("result = %+v", res)
	}
	var out bytes.Buffer
	if err := WriteText(&out, res); err != nil || out.String() != AlreadyCurrent+"\n" {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
	if after := tree(t, proj.Root); !maps.Equal(before, after) {
		t.Fatal("a second run changed files")
	}
}

func TestRun_TargetChanged(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	write(t, proj.Root, "engineering/decisions/0001-use-go.md", "# Mine\n")
	before := tree(t, proj.Root)

	_, _, err := Run(proj)
	if codeOf(err) != CodeTargetExists || !strings.Contains(err.Error(), "engineering/decisions/0001-use-go.md exists") {
		t.Fatalf("Run = %v, want %s", err, CodeTargetExists)
	}
	if after := tree(t, proj.Root); !maps.Equal(before, after) {
		t.Fatal("a refused run wrote files")
	}

	// Every changed target is named.
	write(t, proj.Root, "engineering/specs/spec.md", "# Mine\n")
	_, _, err = Run(proj)
	if codeOf(err) != CodeTargetExists || !strings.Contains(err.Error(), "engineering/specs/spec.md, engineering/decisions/0001-use-go.md exist") {
		t.Fatalf("Run = %v", err)
	}
}

func TestRun_Findings(t *testing.T) {
	// Line 3 is in no range: a gap.
	proj := newProject(t, map[string]string{"notes.md": "a\nb\nc\n"},
		body(entry("page", "engineering/specs/page.md", "", "notes.md:1-2")))
	before := tree(t, proj.Root)

	report, res, err := Run(proj)
	if codeOf(err) != validate.CodeFindingsPresent || res != nil {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if report == nil || len(report.Findings) != 1 || report.Findings[0].Code != validate.CodeGap {
		t.Fatalf("report = %+v", report)
	}
	if after := tree(t, proj.Root); !maps.Equal(before, after) {
		t.Fatal("a run with a finding wrote files")
	}
}

// manifestEntry returns the entry of rel in the project manifest.
func manifestEntry(t *testing.T, root, rel string) (project.Entry, bool) {
	t.Helper()
	m, err := project.ParseManifest(project.ManifestFile, []byte(read(t, root, project.ManifestFile)))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(m.Files, func(e project.Entry) bool { return e.Path == rel })
	if i < 0 {
		return project.Entry{}, false
	}
	return m.Files[i], true
}

// noIndexFindings runs check on proj and fails on any index.* finding.
func noIndexFindings(t *testing.T, proj *project.Project) {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if strings.HasPrefix(f.Code, "index.") {
			t.Errorf("%s:%d: %s: %s", f.Path, f.Line, f.Code, f.Message)
		}
	}
}

func TestRun_IndexUpdated(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	const readme = "engineering/decisions/README.md"
	before, _ := manifestEntry(t, proj.Root, readme)

	res := run(t, proj)
	want := []Readme{
		{Path: "engineering/specs/README.md", Status: ReadmeUpdated, Pages: []string{"engineering/specs/spec.md"}},
		{Path: readme, Status: ReadmeUpdated, Pages: []string{"engineering/decisions/0001-use-go.md"}},
	}
	if !slices.EqualFunc(res.Readmes, want, readmeEqual) || res.Manifest != ManifestUpdated {
		t.Fatalf("readmes = %+v, manifest %s", res.Readmes, res.Manifest)
	}
	if got := read(t, proj.Root, readme); !strings.HasSuffix(got, "\n- [Decision](0001-use-go.md)\n") {
		t.Fatalf("README:\n%s", got)
	}
	after, _ := manifestEntry(t, proj.Root, readme)
	if after.Template != before.Template || after.Rendered != project.HashPrefix+templates.Hash([]byte(read(t, proj.Root, readme))) {
		t.Fatalf("entry = %+v, before %+v", after, before)
	}
	for _, p := range []string{"engineering/specs/spec.md", "engineering/decisions/0001-use-go.md"} {
		if _, ok := manifestEntry(t, proj.Root, p); ok {
			t.Fatalf("the manifest has an entry for the extracted page %s", p)
		}
	}
	var out bytes.Buffer
	if err := WriteText(&out, res); err != nil {
		t.Fatal(err)
	}
	wantText := "created engineering/specs/spec.md (2 lines)\ncreated engineering/decisions/0001-use-go.md (2 lines)\n" +
		"updated engineering/specs/README.md\nupdated engineering/decisions/README.md\n"
	if out.String() != wantText {
		t.Fatalf("text = %q, want %q", out.String(), wantText)
	}
	noIndexFindings(t, proj)

	// lds init still finds the READMEs and the manifest current.
	ir, err := initverb.Run(proj.Root, initverb.Options{})
	if err != nil || ir.Status != initverb.StatusCurrent {
		t.Fatalf("init after extract = %+v, %v", ir, err)
	}
}

func readmeEqual(a, b Readme) bool {
	return a.Path == b.Path && a.Status == b.Status && a.Warning == b.Warning && slices.Equal(a.Pages, b.Pages)
}

func TestRun_IndexTwoPagesOneFolder(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(
		entry("spec", "engineering/specs/spec.md", "", "notes.md:1-2"),
		entry("other", "engineering/specs/other.md", "", "notes.md:4-5"),
	))
	res := run(t, proj)
	want := []Readme{{Path: "engineering/specs/README.md", Status: ReadmeUpdated, Pages: []string{"engineering/specs/spec.md", "engineering/specs/other.md"}}}
	if !slices.EqualFunc(res.Readmes, want, readmeEqual) {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	got := read(t, proj.Root, "engineering/specs/README.md")
	if !strings.Contains(got, "- [Decision](other.md)\n- [Spec](spec.md)\n") {
		t.Fatalf("README:\n%s", got)
	}
	noIndexFindings(t, proj)
}

// TestRun_IndexUserFolders checks two pages in two folders of the user
// README: both index variables are rebuilt, and the README is one Readme.
func TestRun_IndexUserFolders(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(
		entry("guide", "docs/guides/guide.md", "", "notes.md:1-2"),
		entry("ref", "docs/reference/ref.md", "", "notes.md:4-5"),
	))
	res := run(t, proj)
	want := []Readme{
		{Path: "docs/README.md", Status: ReadmeUpdated, Pages: []string{"docs/guides/guide.md", "docs/reference/ref.md"}},
		{Path: "docs/guides/README.md", Status: ReadmeCreated, Pages: []string{"docs/guides/guide.md"}},
		{Path: "docs/reference/README.md", Status: ReadmeCreated, Pages: []string{"docs/reference/ref.md"}},
	}
	if !slices.EqualFunc(res.Readmes, want, readmeEqual) {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	got := read(t, proj.Root, "docs/README.md")
	if !strings.Contains(got, "(guides/guide.md)") || !strings.Contains(got, "(reference/ref.md)") {
		t.Fatalf("README:\n%s", got)
	}
	noIndexFindings(t, proj)
	if ir, err := initverb.Run(proj.Root, initverb.Options{}); err != nil || ir.Status != initverb.StatusCurrent {
		t.Fatalf("init after extract = %+v, %v", ir, err)
	}
}

func TestRun_IndexKept(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	const readme = "engineering/decisions/README.md"
	edited := read(t, proj.Root, readme) + "\nA person's note.\n"
	write(t, proj.Root, readme, edited)
	before, _ := manifestEntry(t, proj.Root, readme)

	res := run(t, proj)
	warning := "kept " + readme + ": it differs from its manifest entry; link engineering/decisions/0001-use-go.md by hand"
	if len(res.Readmes) != 2 || !readmeEqual(res.Readmes[1], Readme{Path: readme, Status: ReadmeKeptModified, Warning: warning, Pages: []string{"engineering/decisions/0001-use-go.md"}}) {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	if read(t, proj.Root, readme) != edited {
		t.Fatal("the hand-edited README changed")
	}
	if after, _ := manifestEntry(t, proj.Root, readme); after.Rendered != before.Rendered {
		t.Fatal("the kept README's entry changed")
	}
	var errOut bytes.Buffer
	if err := WriteWarnings(&errOut, res); err != nil || errOut.String() != "lds: shape extract: "+warning+"\n" {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

func TestRun_NoIndex(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(
		entry("app", "engineering/specs/appendices/spec/app.md", "", "notes.md:1-5"),
	))
	before := read(t, proj.Root, project.ManifestFile)
	res := run(t, proj)
	want := []Readme{{Status: ReadmeNone, Pages: []string{"engineering/specs/appendices/spec/app.md"}}}
	if !slices.EqualFunc(res.Readmes, want, readmeEqual) || res.Manifest != ManifestUnchanged {
		t.Fatalf("readmes = %+v, manifest %s", res.Readmes, res.Manifest)
	}
	if read(t, proj.Root, project.ManifestFile) != before {
		t.Fatal("the manifest changed")
	}
	var out bytes.Buffer
	if err := WriteText(&out, res); err != nil || out.String() != "created engineering/specs/appendices/spec/app.md (5 lines)\n" {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
}

func TestRun_UpgradeKeepsReviewedMapping(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	before := "# reviewed\n" + read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, before)
	run(t, proj)
	after := read(t, proj.Root, shape.File)
	m, err := shape.Parse(shape.File, []byte(after))
	if err != nil || m.Version != 2 || m.Route == "" || !strings.HasPrefix(after, strings.Replace(before, "version: 1", "version: 2", 1)) || read(t, proj.Root, "notes.md") != twoSource {
		t.Fatalf("upgrade: %v\n%s", err, after)
	}
}

// TestRun_OtherFolders moves a file whole into the other/ folder of each
// track. The first page creates the other/ README, and the track README
// links the folder, when its recorded template has the {{other}} variable.
func TestRun_OtherFolders(t *testing.T) {
	src := "# Handoff\n\nNotes.\n"
	proj := newProject(t, map[string]string{"HANDOFF.md": src, "docs-old/x.md": src}, body(
		entry("eng", "engineering/other/release/HANDOFF.md", "", "HANDOFF.md:1-3"),
		entry("usr", "docs/other/handoffs/x.md", "", "docs-old/x.md:1-3"),
	))
	res := run(t, proj)
	if res.Manifest != ManifestUpdated {
		t.Fatalf("manifest = %s", res.Manifest)
	}
	got := map[string]string{}
	for _, r := range res.Readmes {
		got[r.Path] = r.Status
	}
	for _, p := range []string{"engineering/other/README.md", "docs/other/README.md"} {
		if got[p] != ReadmeCreated {
			t.Errorf("%s status = %q, want created (%v)", p, got[p], got)
		}
	}
	idx := read(t, proj.Root, "engineering/other/README.md")
	if !strings.Contains(idx, "- [Handoff](release/HANDOFF.md)") {
		t.Fatalf("index does not list the moved page:\n%s", idx)
	}
	if !strings.Contains(read(t, proj.Root, "docs/other/README.md"), "- [Handoff](handoffs/x.md)") {
		t.Fatal("user index does not list the moved page")
	}
	for p, want := range map[string]string{"engineering/README.md": "(other/)", "docs/README.md": "(other/)"} {
		if !strings.Contains(read(t, proj.Root, p), want) {
			t.Errorf("%s does not link the other/ folder:\n%s", p, read(t, proj.Root, p))
		}
	}
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if f.Severity == check.Error {
			t.Errorf("check error after the move: %+v", f)
		}
	}
}

// TestRun_OtherFoldersHealLinks checks that a whole-file move into an
// other/ folder keeps each relative link pointing at its old target, and
// that check is clean after the move.
func TestRun_OtherFoldersHealLinks(t *testing.T) {
	a := "# A\n\n[root](../../README.md) [guide](../getting-started/README.md#getting-started) ![shot](shot.png)\n[sibling](b.md) [site](https://example.com) [here](#a)\n"
	b := "# B\n\n[back](a.md)\n"
	proj := newProject(t, map[string]string{"docs/handoffs/a.md": a, "docs/handoffs/b.md": b}, body(
		entry("a", "docs/other/handoffs/a.md", "", "docs/handoffs/a.md:1-4"),
		entry("b", "docs/other/handoffs/b.md", "", "docs/handoffs/b.md:1-3"),
	))
	write(t, proj.Root, "README.md", "# Project\n")
	// init no longer creates the type README that a.md links to.
	write(t, proj.Root, "docs/getting-started/README.md", "# Getting started\n\n## Getting started\n")
	write(t, proj.Root, "docs/handoffs/shot.png", "png")
	rep, _, err := Run(proj)
	if err != nil {
		t.Fatalf("%v\n%+v", err, rep.Findings)
	}
	want := "# A\n\n[root](../../../README.md) [guide](../../getting-started/README.md#getting-started) ![shot](../../handoffs/shot.png)\n[sibling](b.md) [site](https://example.com) [here](#a)\n"
	if got := read(t, proj.Root, "docs/other/handoffs/a.md"); got != want {
		t.Fatalf("a.md:\n%s\nwant:\n%s", got, want)
	}
	if got := read(t, proj.Root, "docs/other/handoffs/b.md"); got != b {
		t.Fatalf("b.md changed:\n%s", got)
	}
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if f.Severity == check.Error || strings.HasPrefix(f.Code, "link.") {
			t.Errorf("finding after the move: %+v", f)
		}
	}
}

// TestRun_OtherFolderOldUserReadme checks that a user README from the
// template with no {{other}} variable stays, and that the warning says
// which command gives it the variable.
func TestRun_OtherFolderOldUserReadme(t *testing.T) {
	src := "# Handoff\n\nNotes.\n"
	proj := newProject(t, map[string]string{"docs-old/x.md": src}, body(
		entry("usr", "docs/other/handoffs/x.md", "", "docs-old/x.md:1-3"),
	))
	const oldSHA = "616a10c402aae45fe35ecb3b9b6e3dcd7be3f61838cc8000a736523969ec4e12"
	old, ok := templates.ByHash(oldSHA)
	if !ok {
		t.Fatal("the history has no old readme-user.md")
	}
	mpath := filepath.Join(proj.Root, filepath.FromSlash(project.ManifestFile))
	data, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	m, err := project.ParseManifest(mpath, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Files {
		if e.Path != "docs/README.md" {
			continue
		}
		delete(e.Vars, templates.VarOther)
		delete(e.Vars, templates.VarStay)
		out, err := templates.Render(old, e.Vars)
		if err != nil {
			t.Fatal(err)
		}
		write(t, proj.Root, e.Path, string(out))
		e.Template = project.HashPrefix + oldSHA
		e.Rendered = project.HashPrefix + templates.Hash(out)
		m.Merge([]project.Entry{e})
	}
	if data, err = m.Encode(); err != nil {
		t.Fatal(err)
	}
	write(t, proj.Root, project.ManifestFile, string(data))

	res := run(t, proj)
	for _, r := range res.Readmes {
		if r.Path == "docs/README.md" {
			if r.Status != ReadmeKeptBaseUnknown || !strings.Contains(r.Warning, "lds template update docs/README.md") {
				t.Fatalf("docs/README.md: status %q, warning %q", r.Status, r.Warning)
			}
			return
		}
	}
	t.Fatal("no result for docs/README.md")
}

// aliased renders an entry with aliases.
func aliased(id, to, aliases string, ranges ...string) string {
	return strings.TrimSuffix(entry(id, to, "", ranges...), "\n") + "\n    aliases: " + aliases + "\n"
}

func TestRun_FormerIDs(t *testing.T) {
	const page = "engineering/reference/former-ids.md"
	proj := newProject(t, map[string]string{"a.md": "one\n", "b.md": "two\n"},
		body(aliased("one", "engineering/specs/one.md", "[D1]", "a.md:1"), aliased("two", "engineering/specs/two.md", "[R8, R9]", "b.md:1")))
	res := run(t, proj)
	if res.FormerIDs == nil || res.FormerIDs.State != StateCreated || res.FormerIDs.Rows != 3 {
		t.Fatalf("former IDs = %+v", res.FormerIDs)
	}
	text := read(t, proj.Root, page)
	if strings.Count(text, "\n| ") != 5 { // the header, the rule and three rows
		t.Errorf("page:\n%s", text)
	}
	if !strings.Contains(read(t, proj.Root, "engineering/reference/README.md"), "(former-ids.md)") {
		t.Error("the reference README does not link the page")
	}
	// The page has no manifest entry.
	if strings.Contains(read(t, proj.Root, ".lds/manifest.yaml"), "path: "+page) {
		t.Error("the page has a manifest entry")
	}

	// A second run changes nothing.
	if res = run(t, proj); res.Wrote() || res.FormerIDs.State != StateCurrent {
		t.Errorf("second run: %+v", res)
	}

	// A new alias writes the page again, and the index stays.
	m := read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, strings.Replace(m, "[D1]", "[D1, D2]", 1))
	res = run(t, proj)
	if res.FormerIDs.State != StateUpdated || res.FormerIDs.Rows != 4 || !res.Wrote() {
		t.Fatalf("third run: %+v", res.FormerIDs)
	}
	if strings.Count(read(t, proj.Root, page), "\n| ") != 6 {
		t.Errorf("page:\n%s", read(t, proj.Root, page))
	}
	if len(res.Readmes) != 0 {
		t.Errorf("readmes = %+v", res.Readmes)
	}
}

func TestRun_FormerIDsRefusesForeignPage(t *testing.T) {
	proj := newProject(t, map[string]string{"a.md": "one\n"}, body(aliased("one", "engineering/specs/one.md", "[D1]", "a.md:1")))
	write(t, proj.Root, "engineering/reference/former-ids.md", "# Mine\n")
	_, _, err := Run(proj)
	if codeOf(err) != CodeTargetExists {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(proj.Root, "engineering/specs/one.md")); statErr == nil {
		t.Error("a page was written before the refusal")
	}
	if read(t, proj.Root, "engineering/reference/former-ids.md") != "# Mine\n" {
		t.Error("the page changed")
	}
}

const fidPage = "engineering/reference/former-ids.md"

// oldRow is a row of an earlier route: its source is not in the manifest.
const oldRow = "| `X1` | `old.md` | [old](../specs/old.md) |\n"

func TestRun_FormerIDsKeepsRowsOfOtherSources(t *testing.T) {
	proj := newProject(t, map[string]string{"a.md": "one\n"}, body(aliased("one", "engineering/specs/one.md", "[D1]", "a.md:1")))
	write(t, proj.Root, fidPage, validate.FormerIDsTitle+"\n\n| Former ID | Source | Page |\n| --- | --- | --- |\n"+oldRow)
	res := run(t, proj)
	if res.FormerIDs.State != StateUpdated || res.FormerIDs.Rows != 2 {
		t.Fatalf("former IDs = %+v", res.FormerIDs)
	}
	text := read(t, proj.Root, fidPage)
	if i, j := strings.Index(text, "`X1`"), strings.Index(text, "`D1`"); i < 0 || j < 0 || i > j {
		t.Errorf("the rows are not in the stable order:\n%s", text)
	}
	// A second run keeps the page.
	if res = run(t, proj); res.Wrote() {
		t.Errorf("second run wrote: %+v", res)
	}

	// Remove every alias: the rows of this manifest go, the others stay.
	m := read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, strings.Replace(m, "    aliases: [D1]\n", "", 1))
	res = run(t, proj)
	if res.FormerIDs == nil || res.FormerIDs.State != StateUpdated || res.FormerIDs.Rows != 1 {
		t.Fatalf("after removal: %+v", res.FormerIDs)
	}
	text = read(t, proj.Root, fidPage)
	if strings.Contains(text, "`D1`") || !strings.Contains(text, oldRow) {
		t.Errorf("page:\n%s", text)
	}
	// With nothing left to change, the page stays.
	if res = run(t, proj); res.Wrote() {
		t.Errorf("run after removal wrote: %+v", res)
	}
}

func TestRun_FormerIDsAfterReshape(t *testing.T) {
	proj := newProject(t, map[string]string{"a.md": "one\n"}, body(aliased("one", "engineering/specs/one.md", "[D1]", "a.md:1")))
	run(t, proj)
	// A reshape changes the page of the entry.
	write(t, proj.Root, "engineering/specs/one.md", "one, reshaped\n")
	// With no former-ID work, a changed page is still a refusal.
	if _, _, err := Run(proj); codeOf(err) != CodeTargetExists {
		t.Fatalf("err = %v", err)
	}
	// A new alias needs the page again: the run writes only that page.
	m := read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, strings.Replace(m, "[D1]", "[D1, D2]", 1))
	res := run(t, proj)
	if res.FormerIDs.State != StateUpdated || !strings.Contains(read(t, proj.Root, fidPage), "`D2`") {
		t.Fatalf("former IDs = %+v", res.FormerIDs)
	}
	if read(t, proj.Root, "engineering/specs/one.md") != "one, reshaped\n" {
		t.Error("a changed page was written again")
	}
}

// A hand-written page at an entry's target is a changed page. With
// aliases, extract still writes the former-ID page, but it reports the
// hand-written page as changed, and it warns.
func TestRun_FormerIDsKeepsAHandWrittenTarget(t *testing.T) {
	proj := newProject(t, map[string]string{"a.md": "one\n"}, body(aliased("one", "engineering/specs/existing.md", "[D1]", "a.md:1")))
	write(t, proj.Root, "engineering/specs/existing.md", "# Mine\n")
	res := run(t, proj)
	if len(res.Targets) != 1 || res.Targets[0].State != StateChanged || res.Targets[0].SHA256 != templates.Hash([]byte("# Mine\n")) || res.Targets[0].Lines != 1 {
		t.Fatalf("targets = %+v", res.Targets)
	}
	if read(t, proj.Root, "engineering/specs/existing.md") != "# Mine\n" {
		t.Fatal("the page changed")
	}
	var out, errOut bytes.Buffer
	if err := WriteText(&out, res); err != nil || !strings.Contains(out.String(), "kept engineering/specs/existing.md (changed)") {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
	if err := WriteWarnings(&errOut, res); err != nil || !strings.Contains(errOut.String(), "engineering/specs/existing.md") || !strings.Contains(errOut.String(), "lds shape close") {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

func TestRun_HeaderRepeated(t *testing.T) {
	src := "| a | b |\n| - | - |\n| 1 | 2 |\n| 3 | 4 |\n| 5 | 6 |\n"
	first := entry("first", "engineering/specs/first.md", "", "notes.md:1-3")
	second := strings.Replace(entry("second", "engineering/specs/second.md", "", "notes.md:4-5"),
		"    to:", "    header: {file: notes.md, lines: 1-2}\n    to:", 1)
	proj := newProject(t, map[string]string{"notes.md": src}, body(first, second))
	res := run(t, proj)
	if got, want := read(t, proj.Root, "engineering/specs/second.md"), "| a | b |\n| - | - |\n| 3 | 4 |\n| 5 | 6 |\n"; got != want {
		t.Fatalf("page = %q, want %q", got, want)
	}
	if res.Targets[1].Lines != 4 {
		t.Fatalf("lines = %d, want 4", res.Targets[1].Lines)
	}
	if got := read(t, proj.Root, "engineering/specs/first.md"); got != "| a | b |\n| - | - |\n| 1 | 2 |\n" {
		t.Fatalf("first page = %q", got)
	}
}
