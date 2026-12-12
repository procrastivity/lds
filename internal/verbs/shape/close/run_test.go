package closeverb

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
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
	newverb "github.com/procrastivity/lds/internal/verbs/new"
	"github.com/procrastivity/lds/internal/verbs/shape/extract"
	"github.com/procrastivity/lds/internal/verbs/shape/scan"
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

func exists(t *testing.T, root, rel string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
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

// initProject runs lds init in a new folder.
func initProject(t *testing.T) *project.Project {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initverb.Run(root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
	proj, err := project.Open(root, root)
	if err != nil {
		t.Fatal(err)
	}
	return proj
}

// writeShape writes a shape manifest that records the sources as they
// are on disk, with body after sources.
func writeShape(t *testing.T, proj *project.Project, body string, sources ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 1\nsources:\n")
	for _, p := range slices.Sorted(slices.Values(sources)) {
		data := []byte(read(t, proj.Root, p))
		fmt.Fprintf(&b, "  %s: {sha256: %q, lines: %d}\n", p, shape.Hash(data), shape.CountLines(data))
	}
	b.WriteString(body)
	write(t, proj.Root, shape.File, b.String())
}

// newProject runs lds init, writes the sources, and writes a shape
// manifest that records them, with body after sources.
func newProject(t *testing.T, sources map[string]string, body string) *project.Project {
	t.Helper()
	proj := initProject(t)
	for p, data := range sources {
		write(t, proj.Root, p, data)
	}
	writeShape(t, proj, body, slices.Collect(maps.Keys(sources))...)
	return proj
}

// entry renders one entry of the body. Each range is "file:lines".
func entry(id, to string, ranges ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  - id: %s\n    from:\n", id)
	for _, r := range ranges {
		file, lines, _ := strings.Cut(r, ":")
		fmt.Fprintf(&b, "      - {file: %s, lines: %s}\n", file, lines)
	}
	fmt.Fprintf(&b, "    to: %s\n    confidence: high\n    reason: a test\n", to)
	return b.String()
}

// body renders the entries and an empty excluded list.
func body(es ...string) string {
	return "entries:\n" + strings.Join(es, "") + "excluded: []\n"
}

const twoSource = "# Spec\nText.\n\n# Decision\nUse Go.\n"

func twoPages() string {
	return body(
		entry("spec", "engineering/specs/spec.md", "notes.md:1-2"),
		entry("use-go", "engineering/decisions/0001-use-go.md", "notes.md:4-5"),
	)
}

// extractAll runs lds shape extract on proj.
func extractAll(t *testing.T, proj *project.Project) {
	t.Helper()
	if _, _, err := extract.Run(proj); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, proj *project.Project) *Result {
	t.Helper()
	_, res, err := Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// refused runs close on proj, checks that it refuses with
// CodeShapeOpen and a message that holds want, and that no file changed.
func refused(t *testing.T, proj *project.Project, want string) {
	t.Helper()
	before := tree(t, proj.Root)
	_, res, err := Run(proj)
	if codeOf(err) != CodeShapeOpen || res != nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Run = %+v, %v; want %s with %q", res, err, CodeShapeOpen, want)
	}
	if after := tree(t, proj.Root); !maps.Equal(before, after) {
		t.Fatal("a refused run changed files")
	}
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

// initCurrent checks that lds init reports proj as current.
func initCurrent(t *testing.T, proj *project.Project) {
	t.Helper()
	if ir, err := initverb.Run(proj.Root, initverb.Options{}); err != nil || ir.Status != initverb.StatusCurrent {
		t.Fatalf("init after close = %+v, %v", ir, err)
	}
}

func TestRun_Pending(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	refused(t, proj, "engineering/specs/spec.md, engineering/decisions/0001-use-go.md are pending")
	refused(t, proj, "run lds shape extract first")

	// One page written, one pending.
	extractAll(t, proj)
	if err := os.Remove(filepath.Join(proj.Root, "engineering", "specs", "spec.md")); err != nil {
		t.Fatal(err)
	}
	refused(t, proj, "engineering/specs/spec.md is pending")
}

func TestRun_StaleSource(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	write(t, proj.Root, "notes.md", twoSource+"A late note.\n")
	before := tree(t, proj.Root)

	report, res, err := Run(proj)
	if codeOf(err) != CodeShapeOpen || res != nil || !strings.Contains(err.Error(), "notes.md changed after lds shape scan, and deleting it would lose its changes") {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if report == nil || report.Errors() == 0 || !slices.ContainsFunc(report.Findings, func(f validate.Finding) bool { return f.Code == "shape.source-stale" }) {
		t.Fatalf("report = %+v", report)
	}
	if after := tree(t, proj.Root); !maps.Equal(before, after) || !exists(t, proj.Root, "notes.md") {
		t.Fatal("a refused run changed files")
	}
}

func TestRun_Findings(t *testing.T) {
	// Line 2 is in no range: a gap.
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(
		entry("spec", "engineering/specs/spec.md", "notes.md:1"),
		entry("use-go", "engineering/decisions/0001-use-go.md", "notes.md:4-5"),
	))
	refused(t, proj, "1 error finding(s) reported; see above")
	report, _, _ := Run(proj)
	if report == nil || len(report.Findings) != 1 || report.Findings[0].Code != "shape.gap" {
		t.Fatalf("report = %+v", report)
	}
}

func TestRun_NoManifest(t *testing.T) {
	proj := initProject(t)
	if _, _, err := Run(proj); codeOf(err) != "not-found.shape-manifest" {
		t.Fatalf("Run = %v, want not-found.shape-manifest", err)
	}
}

func TestRun_Closes(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	manifest := read(t, proj.Root, project.ManifestFile)

	res := run(t, proj)
	want := &Result{
		SchemaVersion: SchemaVersion, Root: proj.Root,
		Deleted: []string{"notes.md"}, ManifestEntries: []string{},
		Readmes:   []scaffold.IndexResult{{Status: scaffold.IndexNone, Pages: []string{"notes.md"}}},
		Workspace: WorkspaceRemoved, Links: []Link{},
	}
	if fmt.Sprintf("%+v", res) != fmt.Sprintf("%+v", want) {
		t.Fatalf("result = %+v\nwant %+v", res, want)
	}
	if exists(t, proj.Root, "notes.md") || exists(t, proj.Root, shape.File) || exists(t, proj.Root, shape.Dir) {
		t.Fatal("close left a source or the workspace")
	}
	if !exists(t, proj.Root, "engineering/specs/spec.md") || !exists(t, proj.Root, "engineering/decisions/0001-use-go.md") {
		t.Fatal("close deleted a page")
	}
	if read(t, proj.Root, project.ManifestFile) != manifest {
		t.Fatal("close changed .lds/manifest.yaml with no entry to remove")
	}

	var out, errOut bytes.Buffer
	if err := WriteText(&out, res); err != nil || out.String() != "deleted notes.md\ndeleted .lds/shape/manifest.yaml\nremoved .lds/shape/\n" {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
	if err := WriteWarnings(&errOut, res); err != nil || errOut.String() != "" {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
	var j bytes.Buffer
	if err := WriteJSON(&j, res); err != nil || !strings.Contains(j.String(), `"deleted":["notes.md"],"manifestEntries":[],"readmes":[{"path":"","status":"none","pages":["notes.md"]}],"workspace":"removed","links":[],"mentions":[]}`) {
		t.Fatalf("json = %s, %v", j.String(), err)
	}
	initCurrent(t, proj)

	// A second run has no shape manifest.
	if _, _, err := Run(proj); codeOf(err) != "not-found.shape-manifest" {
		t.Fatalf("second Run = %v", err)
	}
}

func TestRun_UnverifiedTarget(t *testing.T) {
	const page = "engineering/specs/spec.md"
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	write(t, proj.Root, page, "# Unrelated page\nKeep me.\n")
	write(t, proj.Root, "engineering/decisions/0001-use-go.md", "# Decision\nUse Go.\n")
	refused(t, proj, page)
	if _, _, err := extract.Run(proj); codeOf(err) != extract.CodeTargetExists {
		t.Fatalf("extract = %v", err)
	}
	refused(t, proj, page)

	write(t, proj.Root, page, "# Spec\nText.\n")
	_, result, err := extract.Run(proj)
	if err != nil || result.Created() || !result.EvidenceUpdated {
		t.Fatalf("verification = %+v, %v", result, err)
	}
	before := tree(t, proj.Root)
	extractAll(t, proj)
	if !maps.Equal(before, tree(t, proj.Root)) {
		t.Fatal("repeat verification changed files")
	}
	write(t, proj.Root, page, "# Spec\n\nText.\n")
	report, err := validate.Run(proj)
	if err != nil || report.Targets[0].Baseline != "verified" {
		t.Fatalf("verified baseline = %+v, %v", report, err)
	}
	run(t, proj)
}

func TestRun_LegacyExactNeedsNoEvidence(t *testing.T) {
	const page = "engineering/specs/spec.md"
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(entry("spec", page, "notes.md:1-5")))
	write(t, proj.Root, page, twoSource)
	run(t, proj)
	if exists(t, proj.Root, "notes.md") || exists(t, proj.Root, shape.Dir) {
		t.Fatal("exact legacy route did not close")
	}
}

func TestRun_EqualTextDifferentMapping(t *testing.T) {
	const page = "engineering/specs/spec.md"
	proj := newProject(t, map[string]string{"a.md": "Same\n", "b.md": "Same\n"}, body(
		entry("spec", page, "a.md:1", "b.md:1")))
	extractAll(t, proj)
	write(t, proj.Root, page, "# Reshape\nSame\n\nSame\n")
	m := read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, strings.NewReplacer("file: a.md", "file: b.md", "file: b.md", "file: a.md").Replace(m))
	refused(t, proj, page)
	write(t, proj.Root, shape.File, strings.Replace(m, "reason: a test", "reason: reviewed", 1))
	run(t, proj)
}

func TestRun_RescanInvalidatesReshape(t *testing.T) {
	const page = "engineering/specs/spec.md"
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	write(t, proj.Root, page, "# Spec\n\nText.\n")
	// Only the other page's range changed. The composed spec is identical,
	// but the source snapshot that its reshape used is no longer current.
	write(t, proj.Root, "notes.md", strings.Replace(twoSource, "Go", "Rust", 1))
	write(t, proj.Root, "engineering/decisions/0001-use-go.md", "# Decision\nUse Rust.\n")
	if _, err := scan.Run(proj, scan.Options{Cwd: proj.Root}); err != nil {
		t.Fatal(err)
	}
	refused(t, proj, page)
}

func TestRun_EvidenceMustMatch(t *testing.T) {
	const page = "engineering/specs/spec.md"
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	write(t, proj.Root, page, "# Reshape\n")
	ev := read(t, proj.Root, shape.EvidenceFile)
	for _, bad := range []string{
		strings.Replace(ev, "version: 1", "version: 2", 1),
		strings.Replace(ev, "origin: created", "origin: kept", 1),
		ev + "version: 1\n", ev + "---\n{}\n", "not evidence",
	} {
		write(t, proj.Root, shape.EvidenceFile, bad)
		before := tree(t, proj.Root)
		if _, _, err := Run(proj); codeOf(err) != shape.CodeManifestInvalid || !maps.Equal(before, tree(t, proj.Root)) {
			t.Fatalf("invalid evidence: %v\n%s", err, bad)
		}
	}
	write(t, proj.Root, shape.EvidenceFile, strings.Replace(ev, shape.Hash([]byte("# Spec\nText.\n")), strings.Repeat("0", 64), 1))
	refused(t, proj, page)
	if err := os.Remove(filepath.Join(proj.Root, shape.EvidenceFile)); err != nil {
		t.Fatal(err)
	}
	refused(t, proj, page)
	write(t, proj.Root, page, "# Spec\nText.\n")
	writeShape(t, proj, twoPages(), "notes.md")
	extractAll(t, proj)
	write(t, proj.Root, shape.EvidenceFile, ev)
	before := tree(t, proj.Root)
	if _, _, err := Run(proj); codeOf(err) != shape.CodeManifestInvalid || !maps.Equal(before, tree(t, proj.Root)) {
		t.Fatalf("foreign route: %v", err)
	}
}

func TestRun_FormerIDsCannotVerifyCollision(t *testing.T) {
	const page = "engineering/specs/spec.md"
	aliased := entry("spec", page, "notes.md:1-5") + "    aliases: [D1]\n"
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(aliased))
	write(t, proj.Root, page, "# Unrelated\n")
	extractAll(t, proj)
	if !exists(t, proj.Root, "engineering/reference/former-ids.md") {
		t.Fatal("expected a former-ID repair")
	}
	refused(t, proj, page)
}

func TestRun_ChangedTarget(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	write(t, proj.Root, "engineering/specs/spec.md", "# Spec\n\nReshaped.\n")

	res := run(t, proj)
	if !slices.Equal(res.Deleted, []string{"notes.md"}) || exists(t, proj.Root, "notes.md") {
		t.Fatalf("result = %+v", res)
	}
	if read(t, proj.Root, "engineering/specs/spec.md") != "# Spec\n\nReshaped.\n" {
		t.Fatal("close changed a reshaped page")
	}
}

// TestRun_LayerSource deletes a source in a layer folder: the folder's
// README index loses the page, and lds init stays current.
func TestRun_LayerSource(t *testing.T) {
	const src = "engineering/specs/draft.md"
	const readme = "engineering/specs/README.md"
	proj := newProject(t, map[string]string{src: "# Draft\nA user logs in.\n"}, body(
		entry("login", "engineering/specs/login.md", src+":1-2"),
	))
	extractAll(t, proj)
	if got := read(t, proj.Root, readme); !strings.Contains(got, "(draft.md)") || !strings.Contains(got, "(login.md)") {
		t.Fatalf("README after extract:\n%s", got)
	}

	res := run(t, proj)
	want := []scaffold.IndexResult{{Path: readme, Status: scaffold.IndexUpdated, Pages: []string{src}}}
	if !slices.EqualFunc(res.Readmes, want, indexEqual) || len(res.ManifestEntries) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if got := read(t, proj.Root, readme); strings.Contains(got, "draft.md") || !strings.Contains(got, "(login.md)") {
		t.Fatalf("README after close:\n%s", got)
	}
	var out bytes.Buffer
	if err := WriteText(&out, res); err != nil || out.String() != "deleted "+src+"\nupdated "+readme+"\ndeleted .lds/shape/manifest.yaml\nremoved .lds/shape/\n" {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
	noIndexFindings(t, proj)
	initCurrent(t, proj)
}

func TestRun_UserSourceIndexes(t *testing.T) {
	const src = "docs/guides/draft.md"
	proj := initProject(t)
	if _, err := newverb.Run(proj, newverb.Options{Kind: "guide", Title: "Draft"}); err != nil {
		t.Fatal(err)
	}
	lines := shape.CountLines([]byte(read(t, proj.Root, src)))
	writeShape(t, proj, body(entry("login", "engineering/specs/login.md", fmt.Sprintf("%s:1-%d", src, lines))), src)
	extractAll(t, proj)
	res := run(t, proj)
	want := []scaffold.IndexResult{
		{Path: "docs/README.md", Status: scaffold.IndexUpdated, Pages: []string{src}},
		{Path: "docs/guides/README.md", Status: scaffold.IndexUpdated, Pages: []string{src}},
	}
	if !slices.EqualFunc(res.Readmes, want, indexEqual) {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	for _, idx := range want {
		if got := read(t, proj.Root, idx.Path); strings.Contains(got, "draft.md") || strings.Contains(got, "(guides/)") {
			t.Fatalf("stale index after removing last user page:\n%s", got)
		}
	}
	noIndexFindings(t, proj)
	initCurrent(t, proj)
}

// TestRun_NewPageSource deletes a source that lds new made: its
// .lds/manifest.yaml entry goes, and its README index loses it.
func TestRun_NewPageSource(t *testing.T) {
	proj := initProject(t)
	nr, err := newverb.Run(proj, newverb.Options{Kind: "spec", Title: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	src := nr.Created.Path
	if _, ok := manifestEntry(t, proj.Root, src); !ok {
		t.Fatalf("lds new gave %s no manifest entry", src)
	}
	lines := shape.CountLines([]byte(read(t, proj.Root, src)))
	writeShape(t, proj, body(entry("login", "engineering/specs/login.md", fmt.Sprintf("%s:1-%d", src, lines))), src)
	extractAll(t, proj)

	res := run(t, proj)
	if !slices.Equal(res.Deleted, []string{src}) || !slices.Equal(res.ManifestEntries, []string{src}) {
		t.Fatalf("result = %+v", res)
	}
	if _, ok := manifestEntry(t, proj.Root, src); ok {
		t.Fatal("the source's manifest entry is still there")
	}
	if len(res.Readmes) != 1 || res.Readmes[0].Status != scaffold.IndexUpdated {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	if strings.Contains(read(t, proj.Root, res.Readmes[0].Path), filepath.Base(src)) {
		t.Fatal("the README still links the source")
	}
	noIndexFindings(t, proj)
	initCurrent(t, proj)
}

// TestRun_IndexKept keeps a hand-edited README, with a warning.
func TestRun_IndexKept(t *testing.T) {
	const src = "engineering/specs/draft.md"
	const readme = "engineering/specs/README.md"
	proj := newProject(t, map[string]string{src: "# Draft\nA user logs in.\n"}, body(
		entry("login", "engineering/specs/login.md", src+":1-2"),
	))
	extractAll(t, proj)
	edited := read(t, proj.Root, readme) + "\nA person's note.\n"
	write(t, proj.Root, readme, edited)

	res := run(t, proj)
	warning := "kept " + readme + ": it differs from its manifest entry; remove its link to " + src + " by hand"
	if len(res.Readmes) != 1 || res.Readmes[0].Status != scaffold.IndexKeptModified || res.Readmes[0].Warning != warning {
		t.Fatalf("readmes = %+v", res.Readmes)
	}
	if read(t, proj.Root, readme) != edited {
		t.Fatal("the hand-edited README changed")
	}
	var errOut bytes.Buffer
	// The kept README still links the source.
	line := slices.IndexFunc(strings.Split(edited, "\n"), func(l string) bool { return strings.Contains(l, "(draft.md)") }) + 1
	wantErr := "lds: shape close: " + warning + "\n" +
		fmt.Sprintf("lds: shape close: %s:%d: links to deleted %s\n", readme, line, src)
	if err := WriteWarnings(&errOut, res); err != nil || errOut.String() != wantErr {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

// TestRun_InboundLinks warns about a target page and another page that
// link to a deleted source.
func TestRun_InboundLinks(t *testing.T) {
	const src = "engineering/specs/draft.md"
	proj := newProject(t, map[string]string{src: "# Draft\nSee [the draft](draft.md#draft).\n"}, body(
		entry("login", "engineering/specs/login.md", src+":1-2"),
	))
	extractAll(t, proj)
	write(t, proj.Root, "engineering/decisions/0001-use-go.md", "# Use Go\n\nOne.\nThe [draft](../specs/draft.md) says why.\n")

	res := run(t, proj)
	want := []Link{
		{Page: "engineering/decisions/0001-use-go.md", Line: 4, Source: src},
		{Page: "engineering/specs/login.md", Line: 2, Source: src},
	}
	if !slices.Equal(res.Links, want) {
		t.Fatalf("links = %+v", res.Links)
	}
	var errOut bytes.Buffer
	wantErr := "lds: shape close: engineering/decisions/0001-use-go.md:4: links to deleted " + src + "\n" +
		"lds: shape close: engineering/specs/login.md:2: links to deleted " + src + "\n"
	if err := WriteWarnings(&errOut, res); err != nil || errOut.String() != wantErr {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

// TestRun_Mentions finds a plain-text or code-span mention of a deleted
// source in a page, an other/ page and code, and does not repeat a link.
func TestRun_Mentions(t *testing.T) {
	const src = "engineering/specs/draft.md"
	proj := newProject(t, map[string]string{src: "# Draft\nSee [the draft](draft.md#draft).\n"}, body(
		entry("login", "engineering/specs/login.md", src+":1-2"),
	))
	extractAll(t, proj)
	write(t, proj.Root, "engineering/decisions/0001-use-go.md", "# Use Go\n\nThe [draft](../specs/draft.md) says why.\nSee `engineering/specs/draft.md` for it.\n")
	write(t, proj.Root, "engineering/other/old.md", "# Old\nRead engineering/specs/draft.md first.\n")
	write(t, proj.Root, "src/app.go", "package app\n\n// see engineering/specs/draft.md, section 3\n// not engineering/specs/draft.mdx\n")
	write(t, proj.Root, "scripts/run.sh", "cat ./engineering/specs/draft.md\n")
	write(t, proj.Root, "engineering/specs/note.txt", "the draft.md file, and ./draft.md\n")
	write(t, proj.Root, "engineering/other/deep/far.md", "# Far\nsee ../../specs/draft.md\n")

	res := run(t, proj)
	want := []Mention{
		{File: "engineering/decisions/0001-use-go.md", Line: 4, Source: src},
		{File: "engineering/other/deep/far.md", Line: 2, Source: src},
		{File: "engineering/other/old.md", Line: 2, Source: src},
		{File: "engineering/specs/note.txt", Line: 1, Source: src},
		{File: "scripts/run.sh", Line: 1, Source: src},
		{File: "src/app.go", Line: 3, Source: src},
	}
	if !slices.Equal(res.Mentions, want) {
		t.Fatalf("mentions = %+v\nwant %+v", res.Mentions, want)
	}
	var errOut bytes.Buffer
	if err := WriteWarnings(&errOut, res); err != nil ||
		!strings.Contains(errOut.String(), "lds: shape close: src/app.go:3: names deleted "+src+"\n") {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

// TestRun_WorkspaceKept keeps .lds/shape/ when it holds another file.
func TestRun_WorkspaceKept(t *testing.T) {
	proj := newProject(t, map[string]string{"notes.md": twoSource}, twoPages())
	extractAll(t, proj)
	write(t, proj.Root, shape.Dir+"/notes.txt", "mine\n")

	res := run(t, proj)
	if res.Workspace != WorkspaceKept || exists(t, proj.Root, shape.File) || exists(t, proj.Root, shape.EvidenceFile) || !exists(t, proj.Root, shape.Dir+"/notes.txt") {
		t.Fatalf("result = %+v", res)
	}
	var out, errOut bytes.Buffer
	if err := WriteText(&out, res); err != nil || out.String() != "deleted notes.md\ndeleted .lds/shape/manifest.yaml\n" {
		t.Fatalf("text = %q, %v", out.String(), err)
	}
	if err := WriteWarnings(&errOut, res); err != nil || errOut.String() != "lds: shape close: kept .lds/shape/: it holds other files\n" {
		t.Fatalf("warnings = %q, %v", errOut.String(), err)
	}
}

func indexEqual(a, b scaffold.IndexResult) bool {
	return a.Path == b.Path && a.Status == b.Status && a.Warning == b.Warning && slices.Equal(a.Pages, b.Pages)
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

// TestRun_LastPageLeavesOther checks that the other/ README renders the
// empty index when its last page leaves the folder, so it keeps no link to
// the deleted page.
func TestRun_LastPageLeavesOther(t *testing.T) {
	proj := initProject(t)
	write(t, proj.Root, "docs/other/notes/h2.md", "# H2\n\nA guide.\n")
	if _, err := initverb.Run(proj.Root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, proj.Root, "docs/other/README.md"); !strings.Contains(got, "(notes/h2.md)") {
		t.Fatalf("the other/ README does not list the page:\n%s", got)
	}
	writeShape(t, proj, body(entry("h2", "docs/guides/h2.md", "docs/other/notes/h2.md:1-3")), "docs/other/notes/h2.md")
	extractAll(t, proj)
	run(t, proj)
	if exists(t, proj.Root, "docs/other/notes/h2.md") {
		t.Fatal("the source still exists")
	}
	got := read(t, proj.Root, "docs/other/README.md")
	if strings.Contains(got, "h2.md") || !strings.Contains(got, "No pages yet.") {
		t.Fatalf("the other/ README keeps the deleted page:\n%s", got)
	}
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if strings.HasPrefix(f.Code, "link.") {
			t.Errorf("%s:%d: %s: %s", f.Path, f.Line, f.Code, f.Message)
		}
	}
}

// TestRun_PageLeavesOtherOldUserReadme checks that a user README from the
// template with no {{other}} variable stays as it is, with no warning,
// when a page leaves docs/other/: it never had a link to remove.
func TestRun_PageLeavesOtherOldUserReadme(t *testing.T) {
	proj := initProject(t)
	write(t, proj.Root, "docs/other/notes/h.md", "# H\n\nA guide.\n")
	if _, err := initverb.Run(proj.Root, initverb.Options{}); err != nil {
		t.Fatal(err)
	}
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

	writeShape(t, proj, body(entry("h", "docs/guides/h.md", "docs/other/notes/h.md:1-3")), "docs/other/notes/h.md")
	extractAll(t, proj)
	res := run(t, proj)
	found := false
	for _, r := range res.Readmes {
		if r.Path == "docs/README.md" {
			found = true
			if r.Warning != "" || strings.Contains(r.Status, "kept") {
				t.Fatalf("docs/README.md: status %q, warning %q", r.Status, r.Warning)
			}
		}
	}
	if !found {
		t.Fatalf("no result for docs/README.md: %+v", res.Readmes)
	}
}

func TestRun_RefusesWithAStaleFormerIDPage(t *testing.T) {
	aliased := strings.Replace(entry("spec", "engineering/specs/spec.md", "notes.md:1-3"), "    to:", "    aliases: [D1]\n    to:", 1)
	rest := entry("decision", "engineering/decisions/0001-use-go.md", "notes.md:4-5")
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(aliased, rest))
	if _, _, err := Run(proj); codeOf(err) != CodeShapeOpen {
		t.Fatalf("before extract: %v", err)
	}
	extractAll(t, proj)
	// An alias changes after the extract: the page is out of date.
	m := read(t, proj.Root, shape.File)
	write(t, proj.Root, shape.File, strings.Replace(m, "[D1]", "[D1, D2]", 1))
	_, _, err := Run(proj)
	if codeOf(err) != CodeShapeOpen || !strings.Contains(err.Error(), "former-ids.md") {
		t.Fatalf("Run = %v", err)
	}
	if !exists(t, proj.Root, "notes.md") {
		t.Fatal("close deleted a source")
	}
	extractAll(t, proj)
	run(t, proj)
	if !strings.Contains(read(t, proj.Root, "engineering/reference/former-ids.md"), "`D2`") {
		t.Fatal("the page lost the new alias")
	}
}

func TestRun_RefusesWithAForeignFormerIDPage(t *testing.T) {
	aliased := strings.Replace(entry("spec", "engineering/specs/spec.md", "notes.md:1-5"), "    to:", "    aliases: [D1]\n    to:", 1)
	proj := newProject(t, map[string]string{"notes.md": twoSource}, body(aliased))
	write(t, proj.Root, "engineering/specs/spec.md", twoSource)
	write(t, proj.Root, "engineering/reference/former-ids.md", "# Mine\n")
	_, _, err := Run(proj)
	if codeOf(err) != CodeShapeOpen || !strings.Contains(err.Error(), "move it, or remove the aliases") {
		t.Fatalf("Run = %v", err)
	}
}
