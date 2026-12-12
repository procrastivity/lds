package scan

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/shape"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
)

// newProject runs init in a new, canonical folder and opens the project.
func newProject(t *testing.T) *project.Project {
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

// put writes each file below root, with its folders.
func put(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func manifestPath(proj *project.Project) string {
	return filepath.Join(proj.Root, filepath.FromSlash(shape.File))
}

// readManifest returns the shape manifest's bytes, or nil when it does
// not exist.
func readManifest(t *testing.T, proj *project.Project) []byte {
	t.Helper()
	data, err := os.ReadFile(manifestPath(proj))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// parsed parses the shape manifest.
func parsed(t *testing.T, proj *project.Project) *shape.Manifest {
	t.Helper()
	m, err := shape.Parse(shape.File, readManifest(t, proj))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func codeOf(err error) string {
	var lerr *ldserr.Error
	if errors.As(err, &lerr) {
		return lerr.Code
	}
	return ""
}

// scan runs Run from the root with paths and removes, and fails on an
// error.
func scan(t *testing.T, proj *project.Project, paths []string, remove ...string) *Result {
	t.Helper()
	res, err := Run(proj, Options{Paths: paths, Remove: remove, Cwd: proj.Root})
	if err != nil {
		t.Fatalf("Run(%v, --remove %v): %v", paths, remove, err)
	}
	return res
}

// statuses maps each source of res to its status.
func statuses(res *Result) map[string]string {
	out := map[string]string{}
	for _, s := range res.Sources {
		out[s.Path] = s.Status
	}
	return out
}

func TestRun_Statuses(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{
		"notes.md": "one\ntwo\n",
		"plan.txt": "a\nb\nc",
		"gone.md":  "x\n",
		"empty.md": "",
	})

	res := scan(t, proj, []string{"notes.md", "plan.txt", "gone.md", "empty.md"})
	if res.Manifest != ManifestCreated || res.SchemaVersion != 1 || res.Root != proj.Root {
		t.Fatalf("result = %+v", res)
	}
	want := []Source{
		{Path: "empty.md", Status: StatusAdded, SHA256: shape.Hash(nil), Lines: 0},
		{Path: "gone.md", Status: StatusAdded, SHA256: shape.Hash([]byte("x\n")), Lines: 1},
		{Path: "notes.md", Status: StatusAdded, SHA256: shape.Hash([]byte("one\ntwo\n")), Lines: 2},
		{Path: "plan.txt", Status: StatusAdded, SHA256: shape.Hash([]byte("a\nb\nc")), Lines: 3},
	}
	if !reflect.DeepEqual(res.Sources, want) {
		t.Fatalf("sources = %+v, want %+v", res.Sources, want)
	}
	m := parsed(t, proj)
	if len(m.Sources) != 4 || m.Sources["plan.txt"].Lines != 3 || len(m.Entries) != 0 || len(m.Excluded) != 0 {
		t.Fatalf("manifest = %+v", m)
	}

	// A refresh of every recorded source.
	put(t, proj.Root, map[string]string{"notes.md": "one\ntwo\nthree\n"})
	if err := os.Remove(filepath.Join(proj.Root, "gone.md")); err != nil {
		t.Fatal(err)
	}
	res = scan(t, proj, nil)
	wantStatus := map[string]string{
		"empty.md": StatusUnchanged,
		"gone.md":  StatusMissing,
		"notes.md": StatusChanged,
		"plan.txt": StatusUnchanged,
	}
	if res.Manifest != ManifestUpdated || !reflect.DeepEqual(statuses(res), wantStatus) {
		t.Fatalf("refresh = %+v", res)
	}
	m = parsed(t, proj)
	if m.Sources["notes.md"].Lines != 3 || m.Sources["notes.md"].SHA256 != shape.Hash([]byte("one\ntwo\nthree\n")) {
		t.Fatalf("notes.md = %+v", m.Sources["notes.md"])
	}
	// A missing source stays as it was.
	if g := m.Sources["gone.md"]; g.SHA256 != shape.Hash([]byte("x\n")) || g.Lines != 1 {
		t.Fatalf("gone.md = %+v", g)
	}
	if res.Sources[1].SHA256 != shape.Hash([]byte("x\n")) || res.Sources[1].Lines != 1 {
		t.Fatalf("missing source in result = %+v", res.Sources[1])
	}

	// --remove drops it.
	res = scan(t, proj, nil, "gone.md")
	if res.Manifest != ManifestUpdated || !reflect.DeepEqual(res.Sources, []Source{
		{Path: "gone.md", Status: StatusRemoved, SHA256: shape.Hash([]byte("x\n")), Lines: 1},
	}) {
		t.Fatalf("remove = %+v", res)
	}
	if _, ok := parsed(t, proj).Sources["gone.md"]; ok {
		t.Fatal("gone.md is still recorded")
	}
}

// TestRun_NamedOnly checks that a scan with paths touches only those
// sources.
func TestRun_NamedOnly(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"a.md": "a\n", "b.md": "b\n"})
	scan(t, proj, []string{"a.md", "b.md"})
	put(t, proj.Root, map[string]string{"a.md": "a2\n", "b.md": "b2\n"})

	res := scan(t, proj, []string{"a.md"})
	if !reflect.DeepEqual(statuses(res), map[string]string{"a.md": StatusChanged}) {
		t.Fatalf("sources = %+v", res.Sources)
	}
	if got := parsed(t, proj).Sources["b.md"].SHA256; got != shape.Hash([]byte("b\n")) {
		t.Fatal("b.md was refreshed, but the run did not name it")
	}
}

// TestRun_FromSubfolder checks that a path is from the current folder.
func TestRun_FromSubfolder(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes/a.md": "a\n", "top.md": "t\n"})
	res, err := Run(proj, Options{Paths: []string{"a.md", "../top.md", filepath.Join(proj.Root, "notes")}, Cwd: filepath.Join(proj.Root, "notes")})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(statuses(res), map[string]string{"notes/a.md": StatusAdded, "top.md": StatusAdded}) {
		t.Fatalf("sources = %+v", res.Sources)
	}
}

func TestRun_FolderWalk(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{
		"notes/a.md":           "a\n",
		"notes/UPPER.MD":       "u\n",
		"notes/deep/er/b.Md":   "b\n",
		"notes/c.txt":          "not markdown\n",
		"notes/.hidden.md":     "h\n",
		"notes/.cache/x.md":    "x\n",
		"notes/.hidden.txt":    "quiet\n",
		"notes/empty/keep.txt": "",
	})
	res := scan(t, proj, []string{"notes", "notes/empty"})
	wantStatus := map[string]string{
		"notes/UPPER.MD":     StatusAdded,
		"notes/a.md":         StatusAdded,
		"notes/deep/er/b.Md": StatusAdded,
	}
	if !reflect.DeepEqual(statuses(res), wantStatus) {
		t.Fatalf("sources = %+v", res.Sources)
	}
	wantSkipped := []Skipped{
		{Path: "notes/.cache", Reason: SkipHidden},
		{Path: "notes/.hidden.md", Reason: SkipHidden},
		{Path: "notes/empty", Reason: SkipNoMarkdown},
	}
	if !reflect.DeepEqual(res.Skipped, wantSkipped) {
		t.Fatalf("skipped = %+v, want %+v", res.Skipped, wantSkipped)
	}

	// A named file is a source whatever its extension, and a file that two
	// paths give is scanned once.
	res = scan(t, proj, []string{"notes/c.txt", "notes", "notes/a.md"})
	if len(res.Sources) != 4 || statuses(res)["notes/c.txt"] != StatusAdded || statuses(res)["notes/a.md"] != StatusUnchanged {
		t.Fatalf("sources = %+v", res.Sources)
	}
}

// TestRun_EmptyFolder checks a folder with no .md file: a warning, and a
// manifest with no sources.
func TestRun_EmptyFolder(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes/a.txt": "a\n"})
	res := scan(t, proj, []string{"notes"})
	if res.Manifest != ManifestCreated || len(res.Sources) != 0 ||
		!reflect.DeepEqual(res.Skipped, []Skipped{{Path: "notes", Reason: SkipNoMarkdown}}) {
		t.Fatalf("result = %+v", res)
	}
	if m := parsed(t, proj); len(m.Sources) != 0 {
		t.Fatalf("sources = %+v", m.Sources)
	}
}

// TestRun_Refusals checks each refusal, and that it writes nothing.
func TestRun_Refusals(t *testing.T) {
	big := strings.Repeat("a", shape.MaxSourceBytes+1)
	tests := []struct {
		name  string
		files map[string]string
		paths []string
		code  string
		msg   string
	}{
		{name: "empty path", paths: []string{""}, code: CodeSource, msg: "the path is empty"},
		{name: "outside the root", paths: []string{"../elsewhere.md"}, code: CodeSource, msg: "../elsewhere.md is outside the project root"},
		{name: "absolute outside the root", paths: []string{"/"}, code: CodeSource, msg: "/ is outside the project root"},
		{name: "the marker folder", paths: []string{".lds"}, code: CodeSource, msg: ".lds is in .lds/"},
		{name: "under .lds", paths: []string{".lds/config.yaml"}, code: CodeSource, msg: ".lds/config.yaml is in .lds/"},
		{name: "over 1 MiB", files: map[string]string{"big.md": big}, paths: []string{"big.md"}, code: CodeSource, msg: "big.md is over 1048576 bytes"},
		{name: "over 1 MiB in a folder", files: map[string]string{"d/big.md": big}, paths: []string{"d"}, code: CodeSource, msg: "d/big.md is over"},
		{name: "invalid UTF-8", files: map[string]string{"bad.md": "a\xffb\n"}, paths: []string{"bad.md"}, code: CodeSource, msg: "bad.md is not valid UTF-8"},
		{name: "NUL byte", files: map[string]string{"nul.md": "a\x00b\n"}, paths: []string{"nul.md"}, code: CodeSource, msg: "nul.md holds a NUL byte"},
		{name: "backslash in the name", files: map[string]string{`d/a\b.md`: "x\n"}, paths: []string{"d"}, code: CodeSource, msg: `d/a\b.md cannot be a source`},
		{name: "not found", paths: []string{"nope.md"}, code: CodePathNotFound, msg: "nope.md does not exist"},
		{name: "through a file", files: map[string]string{"f.md": "x\n"}, paths: []string{"f.md/x.md"}, code: CodePathNotFound, msg: "f.md/x.md does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t)
			put(t, proj.Root, map[string]string{"ok.md": "fine\n"})
			put(t, proj.Root, tt.files)
			// ok.md comes first: the refusal must still write nothing.
			_, err := Run(proj, Options{Paths: append([]string{"ok.md"}, tt.paths...), Cwd: proj.Root})
			if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), tt.code, tt.msg)
			}
			if readManifest(t, proj) != nil {
				t.Fatal("a refused run created the manifest")
			}
		})
	}
}

// TestRun_RefusalKeepsManifest checks that a refusal does not change a
// manifest that exists.
func TestRun_RefusalKeepsManifest(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"a.md": "a\n"})
	scan(t, proj, []string{"a.md"})
	before := readManifest(t, proj)
	put(t, proj.Root, map[string]string{"a.md": "changed\n", "bad.md": "\xff"})
	_, err := Run(proj, Options{Paths: []string{"a.md", "bad.md"}, Cwd: proj.Root})
	if codeOf(err) != CodeSource {
		t.Fatalf("err = %v", err)
	}
	if string(readManifest(t, proj)) != string(before) {
		t.Fatal("a refused run changed the manifest")
	}
}

func TestRun_Remove(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"a.md": "a\n", "b.md": "b\n", "c.md": "c\n"})
	scan(t, proj, []string{"a.md", "b.md"})
	before := readManifest(t, proj)

	tests := []struct {
		name   string
		paths  []string
		remove []string
		msg    string
	}{
		{name: "not recorded", remove: []string{"c.md"}, msg: "c.md is not a recorded source"},
		{name: "outside the root", remove: []string{"../a.md"}, msg: "../a.md is not a recorded source"},
		{name: "empty", remove: []string{""}, msg: " is not a recorded source"},
		{name: "scanned and removed", paths: []string{"a.md"}, remove: []string{"a.md"}, msg: "a.md is both scanned and removed"},
		{name: "removed and in a scanned folder", paths: []string{"."}, remove: []string{"b.md"}, msg: "b.md is both scanned and removed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Run(proj, Options{Paths: tt.paths, Remove: tt.remove, Cwd: proj.Root})
			if codeOf(err) != CodeRemove || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), CodeRemove, tt.msg)
			}
			if string(readManifest(t, proj)) != string(before) {
				t.Fatal("a failed run changed the manifest")
			}
		})
	}

	// Paths and --remove in one run; the file of a removed source stays.
	res := scan(t, proj, []string{"c.md"}, "a.md", "a.md")
	want := map[string]string{"a.md": StatusRemoved, "c.md": StatusAdded}
	if !reflect.DeepEqual(statuses(res), want) {
		t.Fatalf("sources = %+v", res.Sources)
	}
	m := parsed(t, proj)
	if _, ok := m.Sources["a.md"]; ok || len(m.Sources) != 2 {
		t.Fatalf("manifest sources = %+v", m.Sources)
	}
	if _, err := os.Stat(filepath.Join(proj.Root, "a.md")); err != nil {
		t.Fatalf("--remove touched the file: %v", err)
	}
}

// keptManifest has entries, exclusions and comments that a scan keeps.
const keptManifest = `# The shape of notes.md.
version: 1
sources:
  notes.md: {sha256: "0000000000000000000000000000000000000000000000000000000000000000", lines: 1}
entries:
  # The first ADR.
  - id: first
    from:
      - {file: notes.md, lines: 1-2}
    to: engineering/decisions/0001-first.md
    title: First
    confidence: high
    reason: chooses between alternatives
excluded:
  - {file: notes.md, lines: 3, reason: plan steps} # kept out
`

func TestRun_KeepsEntries(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{
		shape.File: keptManifest,
		"notes.md": "one\ntwo\nthree\n",
		"more.md":  "more\n",
	})
	before, err := shape.Parse(shape.File, []byte(keptManifest))
	if err != nil {
		t.Fatal(err)
	}

	res := scan(t, proj, []string{"notes.md", "more.md"})
	if res.Manifest != ManifestUpdated || !reflect.DeepEqual(statuses(res), map[string]string{"notes.md": StatusChanged, "more.md": StatusAdded}) {
		t.Fatalf("result = %+v", res)
	}
	data := string(readManifest(t, proj))
	for _, want := range []string{"# The shape of notes.md.", "# The first ADR.", "# kept out", "reason: chooses between alternatives"} {
		if !strings.Contains(data, want) {
			t.Errorf("the manifest lost %q:\n%s", want, data)
		}
	}
	after := parsed(t, proj)
	for i := range before.Entries {
		before.Entries[i].Line, before.Entries[i].From[0].Line = 0, 0
		after.Entries[i].Line, after.Entries[i].From[0].Line = 0, 0
	}
	before.Excluded[0].Line, after.Excluded[0].Line = 0, 0
	if !reflect.DeepEqual(before.Entries, after.Entries) || !reflect.DeepEqual(before.Excluded, after.Excluded) {
		t.Fatalf("entries or excluded changed:\nbefore %+v %+v\nafter  %+v %+v", before.Entries, before.Excluded, after.Entries, after.Excluded)
	}
	if after.Sources["notes.md"].Lines != 3 || after.Sources["more.md"].Lines != 1 {
		t.Fatalf("sources = %+v", after.Sources)
	}
}

// TestRun_UnchangedNoWrite checks that a scan with no change does not
// write the manifest: its bytes, including a hand layout, and its mtime
// stay.
func TestRun_UnchangedNoWrite(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes.md": "one\n"})
	hand := "version: 1   # by hand\nsources:\n    notes.md:   {lines: 1, sha256: \"" + shape.Hash([]byte("one\n")) + "\"}\nentries: []\nexcluded: []\n"
	put(t, proj.Root, map[string]string{shape.File: hand})
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(manifestPath(proj), old, old); err != nil {
		t.Fatal(err)
	}

	for _, paths := range [][]string{nil, {"notes.md"}} {
		res := scan(t, proj, paths)
		if res.Manifest != ManifestUnchanged || !reflect.DeepEqual(statuses(res), map[string]string{"notes.md": StatusUnchanged}) {
			t.Fatalf("scan %v = %+v", paths, res)
		}
	}
	if string(readManifest(t, proj)) != hand {
		t.Fatal("the manifest was rewritten")
	}
	info, err := os.Stat(manifestPath(proj))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("mtime = %v, want %v", info.ModTime(), old)
	}
}

// TestRun_NoManifestNoPaths checks a scan with no path and no manifest: it
// creates an empty manifest.
func TestRun_NoManifestNoPaths(t *testing.T) {
	proj := newProject(t)
	res := scan(t, proj, nil)
	if res.Manifest != ManifestCreated || len(res.Sources) != 0 {
		t.Fatalf("result = %+v", res)
	}
	m, err := shape.Parse(shape.File, readManifest(t, proj))
	if err != nil || m.Version != 2 || m.Route == "" || len(m.Sources)+len(m.Entries)+len(m.Excluded) != 0 {
		t.Fatalf("manifest = %+v, %v", m, err)
	}
}

func TestRun_InvalidManifest(t *testing.T) {
	proj := newProject(t)
	bad := "version: 1\nsources: {}\nentries: []\nexcluded: []\nextra: 1\n"
	put(t, proj.Root, map[string]string{shape.File: bad, "a.md": "a\n"})
	_, err := Run(proj, Options{Paths: []string{"a.md"}, Cwd: proj.Root})
	if codeOf(err) != shape.CodeManifestInvalid || !strings.Contains(err.Error(), manifestPath(proj)+":5:") {
		t.Fatalf("err = %v (%s)", err, codeOf(err))
	}
	if string(readManifest(t, proj)) != bad {
		t.Fatal("the manifest changed")
	}
}

func TestWriteText(t *testing.T) {
	var b strings.Builder
	res := &Result{Manifest: ManifestUpdated, Sources: []Source{
		{Path: "a.md", Status: StatusAdded, Lines: 1},
		{Path: "b.md", Status: StatusChanged, Lines: 12},
	}}
	if err := WriteText(&b, res); err != nil {
		t.Fatal(err)
	}
	if want := "added a.md (1 line)\nchanged b.md (12 lines)\nupdated .lds/shape/manifest.yaml\n"; b.String() != want {
		t.Fatalf("text = %q, want %q", b.String(), want)
	}

	b.Reset()
	res.Skipped = []Skipped{{Path: "notes/.cache", Reason: SkipHidden}, {Path: "notes", Reason: SkipNoMarkdown}}
	if err := WriteWarnings(&b, res); err != nil {
		t.Fatal(err)
	}
	want := "lds: shape scan: skipped notes/.cache: it is hidden\nlds: shape scan: skipped notes: the folder holds no .md file\n"
	if b.String() != want {
		t.Fatalf("warnings = %q, want %q", b.String(), want)
	}
}

// writeSurvey writes a survey state with the given files: path to
// "disposition" or "disposition:track".
func writeSurvey(t *testing.T, proj *project.Project, files map[string]string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 1\nhead: abc\ndirty: false\nfiles:\n")
	for p, d := range files {
		disp, track, _ := strings.Cut(d, ":")
		b.WriteString("  " + p + ":\n    sha256: " + strings.Repeat("0", 64) + "\n    lines: 1\n    kind: doc\n    disposition: " + disp + "\n")
		if track != "" {
			b.WriteString("    track: " + track + "\n")
		}
	}
	put(t, proj.Root, map[string]string{".lds/survey/manifest.yaml": b.String()})
}

func TestRunFromSurvey(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{
		"docs/handoffs/2026-11.md": "# Handoff\n\nText.\n",
		"docs/release/HANDOFF.md":  "# Release\n",
		"notes/plan.md":            "# Plan\n",
		"notes/stay.md":            "# Stay\n",
	})
	writeSurvey(t, proj, map[string]string{
		"docs/handoffs/2026-11.md": "move-other:user",
		"docs/release/HANDOFF.md":  "move-other:engineering",
		"notes/plan.md":            "shape",
		"notes/stay.md":            "stay",
		"notes/gone.md":            "shape",
	})
	res, err := Run(proj, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest != ManifestCreated {
		t.Errorf("manifest = %s", res.Manifest)
	}
	m := parsed(t, proj)
	if len(m.Sources) != 3 || m.Sources["notes/stay.md"].SHA256 != "" || m.Sources["notes/gone.md"].SHA256 != "" {
		t.Errorf("sources = %v", m.Sources)
	}
	want := map[string]string{
		"docs/handoffs/2026-11.md": "docs/other/handoffs/2026-11.md",
		"docs/release/HANDOFF.md":  "engineering/other/release/HANDOFF.md",
	}
	if len(m.Entries) != 2 {
		t.Fatalf("entries = %+v", m.Entries)
	}
	for _, e := range m.Entries {
		if e.To != want[e.From[0].File] || e.From[0].Lines.Start != 1 || e.Confidence != shape.ConfidenceHigh {
			t.Errorf("entry = %+v", e)
		}
	}
	if len(res.Entries) != 2 {
		t.Errorf("result entries = %+v", res.Entries)
	}

	// A second run adds nothing and writes nothing.
	before := readManifest(t, proj)
	res, err = Run(proj, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest != ManifestUnchanged || len(res.Entries) != 0 || string(readManifest(t, proj)) != string(before) {
		t.Errorf("second run: %+v", res)
	}
}

func TestRunFromSurveyKeepsNamedFiles(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes/log.md": "# Log\n\nOne.\nTwo.\n"})
	writeSurvey(t, proj, map[string]string{"notes/log.md": "move-other:engineering"})
	if _, err := Run(proj, Options{Paths: []string{"notes/log.md"}, Cwd: proj.Root}); err != nil {
		t.Fatal(err)
	}
	// With paths, the run does not read the survey.
	if m := parsed(t, proj); len(m.Entries) != 0 {
		t.Fatalf("entries = %+v", m.Entries)
	}
	if _, err := Run(proj, Options{}); err != nil {
		t.Fatal(err)
	}
	if m := parsed(t, proj); len(m.Entries) != 1 || m.Entries[0].To != "engineering/other/notes/log.md" || m.Entries[0].From[0].Lines.End != 4 {
		t.Fatalf("entries = %+v", m.Entries)
	}
}

func TestRunFromSurveySkipsNamedFile(t *testing.T) {
	proj := newProject(t)
	put(t, proj.Root, map[string]string{"notes/log.md": "# Log\n\nOne.\n"})
	writeSurvey(t, proj, map[string]string{"notes/log.md": "move-other:engineering"})
	if _, err := Run(proj, Options{Paths: []string{"notes/log.md"}, Cwd: proj.Root}); err != nil {
		t.Fatal(err)
	}
	data := string(readManifest(t, proj))
	data = strings.Replace(data, "entries: []", "entries: []\n", 1)
	data = strings.Replace(data, "excluded: []", "excluded:\n  - {file: notes/log.md, lines: 1, reason: kept by hand}\n", 1)
	put(t, proj.Root, map[string]string{shape.File: data})
	if _, err := Run(proj, Options{}); err != nil {
		t.Fatal(err)
	}
	if m := parsed(t, proj); len(m.Entries) != 0 {
		t.Fatalf("entries = %+v", m.Entries)
	}
}
