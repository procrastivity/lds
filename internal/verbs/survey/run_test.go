package surveyverb

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/survey"
)

// repo makes a git repository in a canonical folder, writes files, and
// stages them.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q")
	put(t, dir, files)
	return dir
}

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func load(t *testing.T, dir string) *survey.State {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(survey.File)))
	if err != nil {
		t.Fatal(err)
	}
	st, err := survey.Parse("m", data)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestRun_NotGit(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	_, err := Run(Options{Cwd: dir})
	var le *ldserr.Error
	if !errors.As(err, &le) || le.Code != CodeNotGit {
		t.Fatalf("err = %v, want %s", err, CodeNotGit)
	}
}

func TestRun_KindsCitationsAndRerun(t *testing.T) {
	dir := repo(t, map[string]string{
		".lds/config.yaml":      "version: 1\ntracks:\n  engineering: engineering\nlayers:\n  decisions: skip\n  product: skip\n  architecture: skip\n  specs: skip\n  reference: skip\n  behaviors: skip\n  implementation: skip\n",
		"engineering/README.md": "# e\n",
		".github/PULL.md":       "x\n",
		"vendor/x/README.md":    "x\n",
		"LICENSE.md":            "x\n",
		"docs/tooling.md":       "a\nb\n",
		"Makefile":              "all:\n\tcat docs/tooling.md\n\tcat mydocs/notes.md ./docs/other.md\n",
		"README.md":             "r\n",
		"cmd/README.md":         "c\n",
		"cmd/main.go":           "package main\n",
		"docs/notes.md":         "n\n",
		"docs/other.md":         "o\n",
		"bin.dat":               "docs/notes.md\x00",
		"link.md":               "",
	})
	if err := os.Remove(filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("README.md", filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")

	res, err := Run(Options{Cwd: filepath.Join(dir, "docs")})
	if err != nil {
		t.Fatal(err)
	}
	if !res.First || res.State != StateCreated || !res.Dirty {
		t.Fatalf("first run: %+v", res)
	}
	want := map[string]string{
		"engineering/README.md": survey.KindLDSPage,
		".github/PULL.md":       survey.KindToolState,
		"vendor/x/README.md":    survey.KindVendored,
		"LICENSE.md":            survey.KindLegal,
		"docs/tooling.md":       survey.KindCited,
		"docs/other.md":         survey.KindCited,
		"README.md":             survey.KindRootReadme,
		"cmd/README.md":         survey.KindLocalReadme,
		"docs/notes.md":         survey.KindDoc,
	}
	st := load(t, dir)
	for p, k := range want {
		if st.Files[p].Kind != k {
			t.Errorf("%s: kind %q, want %q", p, st.Files[p].Kind, k)
		}
	}
	if _, ok := st.Files["link.md"]; ok {
		t.Error("the symbolic link is in the state")
	}
	if len(res.Warnings) < 2 {
		t.Errorf("warnings = %v, want the dirty tree and the link", res.Warnings)
	}
	if got := st.Files["docs/tooling.md"].CitedBy; len(got) != 1 || got[0] != "Makefile:2" {
		t.Errorf("tooling cited_by = %v", got)
	}
	if got := st.Files["docs/other.md"].CitedBy; len(got) != 1 || got[0] != "Makefile:3" {
		t.Errorf("other cited_by = %v", got)
	}
	if res.Next.Step != StepDecide || len(res.Undecided) != 4 {
		t.Errorf("next = %+v, undecided = %v", res.Next, res.Undecided)
	}

	// A second run with no change writes nothing.
	if res, err = Run(Options{Cwd: dir}); err != nil || res.State != StateUnchanged || len(res.Changed)+len(res.New)+len(res.Deleted) != 0 {
		t.Fatalf("second run: %v %+v", err, res)
	}

	// Set dispositions by hand, then change, add and delete files.
	data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(survey.File)))
	text := string(data)
	for _, p := range []string{"docs/tooling.md", "docs/other.md", "README.md", "docs/notes.md"} {
		text = strings.Replace(text, "  "+p+":\n", "  "+p+":\n    disposition: stay\n", 1)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(survey.File)), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	put(t, dir, map[string]string{"docs/notes.md": "changed\n", "docs/new.md": "new\n"})
	gitIn(t, dir, "rm", "-q", "-f", "cmd/README.md")
	res, err = Run(Options{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changed) != 1 || res.Changed[0].Path != "docs/notes.md" ||
		len(res.New) != 1 || res.New[0].Path != "docs/new.md" ||
		len(res.Deleted) != 1 || res.Deleted[0].Path != "cmd/README.md" {
		t.Fatalf("changes: new %v changed %v deleted %v", res.New, res.Changed, res.Deleted)
	}
	st = load(t, dir)
	if it := st.Files["docs/notes.md"]; !it.Changed || it.Disposition != survey.DispStay {
		t.Errorf("notes: %+v", it)
	}
	if res.Next.Step != StepCheckChanged {
		t.Errorf("next = %+v", res.Next)
	}

	// --fresh drops the dispositions.
	if res, err = Run(Options{Cwd: dir, Fresh: true}); err != nil || !res.First {
		t.Fatalf("fresh: %v %+v", err, res)
	}
	if load(t, dir).Files["docs/notes.md"].Disposition != "" {
		t.Error("--fresh kept a disposition")
	}
}

func TestRun_InvalidState(t *testing.T) {
	dir := repo(t, map[string]string{"a.md": "a\n", ".lds/survey/manifest.yaml": "version: 9\n"})
	_, err := Run(Options{Cwd: dir})
	var le *ldserr.Error
	if !errors.As(err, &le) || le.Code != survey.CodeInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestRun_Untracked(t *testing.T) {
	dir := repo(t, map[string]string{"a.md": "a\n", ".gitignore": "ignored.md\n"})
	put(t, dir, nil)
	if err := os.WriteFile(filepath.Join(dir, "u.md"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.md"), []byte("i\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "reset", "-q")
	res, err := Run(Options{Cwd: dir, Untracked: true})
	if err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	if _, ok := st.Files["u.md"]; !ok || len(st.Files) != 2 {
		t.Errorf("files = %v (res %+v)", st.Paths(), res.Files)
	}
}

const layersConfig = "version: 1\ntracks:\n  engineering: engineering\n  user: docs\nlayers:\n  decisions: skip\n  product: skip\n  architecture: skip\n  specs: {template: spec-feature}\n  reference: skip\n  behaviors: skip\n  implementation: skip\n"

func TestRun_LDSPageCitesByPathAndLink(t *testing.T) {
	dir := repo(t, map[string]string{
		".lds/config.yaml":       layersConfig,
		"engineering/README.md":  "r\n",
		"engineering/specs/b.md": "b\n",
		"engineering/specs/a.md": "# A\n\nSee [rec](../../evidence/a.md#top) and [x][ref].\n\nPlain path evidence/b.md here.\nBase name c-record.md and folder evidence/ only.\nLink to [spec](b.md).\n\n[ref]: ../../evidence/d.md \"T\"\n",
		"evidence/a.md":          "a\n",
		"evidence/b.md":          "b\n",
		"evidence/c-record.md":   "c\n",
		"evidence/d.md":          "d\n",
		"AGENTS.md":              "agents\n",
		"engineering/specs/p.md": "Prose names README.md and AGENTS.md only.\n",
		"engineering/specs/q.md": "Link [readme](../../README.md).\n",
		"README.md":              "root\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	want := map[string]struct {
		kind string
		by   []string
	}{
		"evidence/a.md":          {survey.KindCited, []string{"engineering/specs/a.md:3"}},
		"evidence/b.md":          {survey.KindCited, []string{"engineering/specs/a.md:5"}},
		"evidence/d.md":          {survey.KindCited, []string{"engineering/specs/a.md:3"}},
		"evidence/c-record.md":   {survey.KindDoc, nil},
		"engineering/specs/b.md": {survey.KindLDSPage, nil},
		"engineering/specs/a.md": {survey.KindLDSPage, nil},
		"AGENTS.md":              {survey.KindDoc, nil},
		"README.md":              {survey.KindCited, []string{"engineering/specs/q.md:1"}},
	}
	for p, w := range want {
		it := st.Files[p]
		if it.Kind != w.kind {
			t.Errorf("%s: kind %q, want %q", p, it.Kind, w.kind)
		}
		if !slices.Equal(it.CitedBy, w.by) {
			t.Errorf("%s: cited_by %v, want %v", p, it.CitedBy, w.by)
		}
	}
}

func TestRun_LDSPageLinkEdgeCases(t *testing.T) {
	dir := repo(t, map[string]string{
		".lds/config.yaml":      layersConfig,
		"engineering/README.md": "r\n",
		"engineering/specs/a.md": strings.Join([]string{
			"[space](../../evidence/with%20space.md)",
			"[bad](../../evidence/bad%zz.md)",
			"[escape](../../../evidence/esc.md)",
			"`[code](../../evidence/code.md)`",
			"![image](../../evidence/img.md)",
			"[abs](/evidence/abs.md)",
			"[query](../../evidence/q.md?x=1)",
			"[net](//evidence/net.md)",
			"[short][]",
			"",
			"[short]: ../../evidence/short.md",
			"",
		}, "\n"),
		"evidence/with space.md": "s\n",
		"evidence/bad%zz.md":     "b\n",
		"evidence/esc.md":        "e\n",
		"evidence/code.md":       "c\n",
		"evidence/img.md":        "i\n",
		"evidence/abs.md":        "a\n",
		"evidence/short.md":      "s\n",
		"evidence/q.md":          "q\n",
		"evidence/net.md":        "n\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	want := map[string]string{
		"evidence/with space.md": survey.KindCited,
		"evidence/bad%zz.md":     survey.KindCited, // as lds check: a target that does not decode stays as written
		"evidence/q.md":          survey.KindDoc,
		"evidence/net.md":        survey.KindDoc,
		"evidence/esc.md":        survey.KindDoc,
		"evidence/code.md":       survey.KindDoc,
		"evidence/img.md":        survey.KindDoc,
		"evidence/abs.md":        survey.KindDoc,
		"evidence/short.md":      survey.KindCited, // a collapsed reference
	}
	for p, k := range want {
		if st.Files[p].Kind != k {
			t.Errorf("%s: kind %q, want %q (cited_by %v)", p, st.Files[p].Kind, k, st.Files[p].CitedBy)
		}
	}
}

func TestRun_LDSPageDotSlashLinkIsNotAPath(t *testing.T) {
	dir := repo(t, map[string]string{
		".lds/config.yaml":           layersConfig,
		"engineering/README.md":      "r\n",
		"engineering/specs/l.md":     "[n](./sub/n.md)\n",
		"engineering/specs/sub/n.md": "n\n",
		"sub/n.md":                   "root\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	if it := st.Files["sub/n.md"]; it.Kind != survey.KindDoc || len(it.CitedBy) != 0 {
		t.Errorf("sub/n.md: kind %q, cited_by %v, want doc with none", it.Kind, it.CitedBy)
	}
}

func TestRun_LDSPageBlanksOnlyReportedDestinations(t *testing.T) {
	page := strings.Join([]string{
		"[Note]:",
		"evidence/one.md is the record.",
		"> [q]: ./evidence/two.md",
		"[t](../../evidence/six.md \"see evidence/seven.md\")",
		"```",
		"m[0](evidence/four.md)",
		"```",
		"",
	}, "\n")
	dir := repo(t, map[string]string{
		".lds/config.yaml":       layersConfig,
		"engineering/README.md":  "r\n",
		"engineering/specs/p.md": page,
		"evidence/one.md":        "1\n",
		"evidence/two.md":        "2\n",
		"evidence/four.md":       "4\n",
		"evidence/six.md":        "6\n",
		"evidence/seven.md":      "7\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	want := map[string][]string{
		"evidence/one.md":   {"engineering/specs/p.md:2"}, // a bare "[Note]:" blanks nothing
		"evidence/two.md":   nil,                          // a definition in a quote is blanked
		"evidence/four.md":  {"engineering/specs/p.md:6"}, // fenced code is not a link
		"evidence/six.md":   {"engineering/specs/p.md:4"},
		"evidence/seven.md": {"engineering/specs/p.md:4"}, // a title is not blanked
	}
	for p, by := range want {
		if got := st.Files[p].CitedBy; !slices.Equal(got, by) {
			t.Errorf("%s: cited_by %v, want %v", p, got, by)
		}
	}
}

func TestRun_LDSPageOnlyInManagedFolders(t *testing.T) {
	dir := repo(t, map[string]string{
		".lds/config.yaml":                 layersConfig,
		"engineering/README.md":            "r\n",
		"engineering/specs/a.md":           "a\n",
		"engineering/other/x.md":           "x\n",
		"engineering/release/HANDOFF.md":   "h\n",
		"docs/README.md":                   "r\n",
		"docs/guides/g.md":                 "g\n",
		"docs/notes.md":                    "n\n",
		"docs/other/o.md":                  "o\n",
		"engineering/decisions/skipped.md": "s\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"engineering/README.md":            survey.KindLDSPage,
		"engineering/specs/a.md":           survey.KindLDSPage,
		"engineering/other/x.md":           survey.KindLDSPage,
		"engineering/release/HANDOFF.md":   survey.KindDoc,
		"docs/README.md":                   survey.KindLDSPage,
		"docs/guides/g.md":                 survey.KindLDSPage,
		"docs/notes.md":                    survey.KindDoc,
		"docs/other/o.md":                  survey.KindLDSPage,
		"engineering/decisions/skipped.md": survey.KindDoc,
	}
	st := load(t, dir)
	for p, k := range want {
		if st.Files[p].Kind != k {
			t.Errorf("%s: kind %q, want %q", p, st.Files[p].Kind, k)
		}
	}
}

func TestRun_FixtureFilesDoNotCite(t *testing.T) {
	dir := repo(t, map[string]string{
		"internal/x/x_test.go":           "package x\n\nvar _ = \"internal/x/testdata/page.md\"\n",
		"internal/x/testdata/page.md":    "# Page\n\nSee docs/guide.md\n\nAlso cmd/README.md\n",
		"internal/x/testdata/golden.txt": "docs/other.md\n",
		"docs/guide.md":                  "g\n",
		"docs/other.md":                  "o\n",
		"cmd/README.md":                  "r\n",
		"cmd/main.go":                    "package main\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	want := map[string]string{
		"internal/x/testdata/page.md": survey.KindFixture,
		"docs/guide.md":               survey.KindDoc,
		"docs/other.md":               survey.KindDoc,
		"cmd/README.md":               survey.KindLocalReadme,
	}
	for p, kind := range want {
		if got := st.Files[p].Kind; got != kind {
			t.Errorf("%s: kind %q, want %q (cited_by %v)", p, got, kind, st.Files[p].CitedBy)
		}
		if len(st.Files[p].CitedBy) > 0 && p != "internal/x/testdata/page.md" {
			t.Errorf("%s: cited_by %v, want none", p, st.Files[p].CitedBy)
		}
	}
}

func TestRun_EmbedAndRelativeCitations(t *testing.T) {
	dir := repo(t, map[string]string{
		"assets/embed.go":         "package assets\n\n//go:embed prompt.md\nvar a string\n\n//go:embed all:tpl\nvar b string\n\n//go:embed docs/*.md \"quoted/q.md\"\nvar c string\n",
		"assets/prompt.md":        "p\n",
		"assets/tpl/.hid/h.md":    "h\n",
		"assets/tpl/sub/s.md":     "s\n",
		"assets/docs/d.md":        "d\n",
		"assets/docs/deep/e.md":   "e\n",
		"assets/quoted/q.md":      "q\n",
		"assets/other.md":         "o\n",
		"scripts/run.sh":          "cat ../assets/other.md\nsee other.md or a.mdx\n",
		"scripts/a.md":            "a\n",
		"vendor/lib/lib.go":       "// docs/free.md\n",
		"docs/free.md":            "f\n",
		"assets/prompt.md.bak.md": "b\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	cited := map[string]bool{
		"assets/prompt.md":      true,
		"assets/tpl/.hid/h.md":  true,
		"assets/tpl/sub/s.md":   true,
		"assets/docs/d.md":      true,
		"assets/docs/deep/e.md": false,
		"assets/quoted/q.md":    true,
		"assets/other.md":       true,  // the base name "other.md", with and without a folder
		"scripts/a.md":          false, // "a.mdx" is another name
		"docs/free.md":          false, // only vendored code names it
	}
	for p, want := range cited {
		if got := len(st.Files[p].CitedBy) > 0; got != want {
			t.Errorf("%s: cited_by %v, want cited %v", p, st.Files[p].CitedBy, want)
		}
	}
	if got := st.Files["assets/prompt.md"].CitedBy; len(got) != 1 || got[0] != "assets/embed.go:3" {
		t.Errorf("prompt cited_by = %v", got)
	}
}

func TestRun_ChangedFlagKindChangeAndSkippedFile(t *testing.T) {
	dir := repo(t, map[string]string{"a.md": "a\n", "b.md": "b\n", "Makefile": "x\n"})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	// b.md gets a disposition and a note. a.md has none.
	f := filepath.Join(dir, filepath.FromSlash(survey.File))
	data, _ := os.ReadFile(f)
	text := strings.Replace(string(data), "  b.md:\n", "  b.md:\n    disposition: stay\n    note: keep me\n", 1)
	if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	put(t, dir, map[string]string{"a.md": "a2\n", "b.md": "b2\n", "Makefile": "cat a.md\n"})
	res, err := Run(Options{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	if st.Files["a.md"].Changed || !st.Files["b.md"].Changed {
		t.Errorf("changed flags: a %v, b %v", st.Files["a.md"].Changed, st.Files["b.md"].Changed)
	}
	if len(res.Changed) != 2 {
		t.Errorf("changed = %v", res.Changed)
	}
	if len(res.KindChanged) != 1 || res.KindChanged[0].Path != "a.md" || res.KindChanged[0].From != survey.KindDoc || res.KindChanged[0].To != survey.KindCited {
		t.Errorf("kind changes = %v", res.KindChanged)
	}

	// b.md becomes a symbolic link: the old entry stays, and it is not deleted.
	if err := os.Remove(filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.md", filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	res, err = Run(Options{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Deleted) != 0 {
		t.Errorf("deleted = %v", res.Deleted)
	}
	if it := load(t, dir).Files["b.md"]; it.Disposition != survey.DispStay || it.Note != "keep me" {
		t.Errorf("b.md entry = %+v", it)
	}
}

func TestRun_TrackUserBeforeInit(t *testing.T) {
	dir := repo(t, map[string]string{"a.md": "a\n"})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, filepath.FromSlash(survey.File))
	data, _ := os.ReadFile(f)
	text := strings.Replace(string(data), "  a.md:\n", "  a.md:\n    disposition: move-other\n    track: user\n", 1)
	if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatalf("track user before init: %v", err)
	}
	put(t, dir, map[string]string{".lds/config.yaml": strings.Replace(layersConfig, "  user: docs\n", "", 1)})
	if _, err := Run(Options{Cwd: dir}); err == nil || !strings.Contains(err.Error(), "needs a user track") {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestRun_ProjectRootErrorNamesFlag(t *testing.T) {
	_, err := Run(Options{Cwd: t.TempDir(), ProjectRoot: "/nonexistent/x"})
	if err == nil || !strings.HasPrefix(err.Error(), "--project-root /nonexistent/x") {
		t.Fatalf("err = %v", err)
	}
}

func TestRun_HeadAloneDoesNotRewriteState(t *testing.T) {
	dir := repo(t, map[string]string{"a.md": "a\n"})
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "one")
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, filepath.FromSlash(survey.File))
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// A new commit moves HEAD, and no Markdown file changes.
	put(t, dir, map[string]string{"code.go": "package x\n"})
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "two")
	res, err := Run(Options{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != StateUnchanged || string(before) != string(after) {
		t.Fatalf("state = %s; the file changed:\n%s\n%s", res.State, before, after)
	}
	// A real change still rewrites the file, with the new head.
	put(t, dir, map[string]string{"a.md": "changed\n"})
	if res, err = Run(Options{Cwd: dir}); err != nil || res.State != StateUpdated {
		t.Fatalf("after a change: %v %+v", err, res)
	}
	if load(t, dir).Head != res.Head {
		t.Error("the head was not updated with the files")
	}
}

func TestRun_BaseNameFolderAndMarkdownCitations(t *testing.T) {
	dir := repo(t, map[string]string{
		"docs/log/DECISIONS.md":   "d\n",
		"docs/log/README.md":      "r\n",
		"docs/guides/README.md":   "r2\n",
		"docs/guides/start.md":    "s\n",
		"docs/guides/deep/one.md": "o\n",
		"docs/rules.md":           "x\n",
		"notes/PLAN.md":           "p\n",
		"src/app.go":              "// see DECISIONS.md D12, and the README.md\n// docs/log/ has the rest\n",
		"src/app_test.go":         "// writes PLAN.md\n",
		"ci/job.yml":              "paths: docs/guides/**\nfile: docs/rules.md.bak\n",
		"scripts/x.sh":            "cat docs/rules.md\n",
		"RULES.md":                "Keep notes/ in sync; see src/ and docs/guides/start.md\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	// The first run has no dispositions: RULES.md is cited by nothing, so
	// it does not cite yet. Mark it stay, and run again.
	st := load(t, dir)
	it := st.Files["RULES.md"]
	it.Disposition = survey.DispStay
	st.Files["RULES.md"] = it
	data, err := st.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(survey.File)), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st = load(t, dir)
	has := func(p, cite string) bool {
		for _, c := range st.Files[p].CitedBy {
			if c == cite {
				return true
			}
		}
		return false
	}
	cases := []struct {
		file, cite string
		want       bool
	}{
		{"docs/log/DECISIONS.md", "src/app.go:1", true},   // base name
		{"docs/log/README.md", "src/app.go:1", false},     // a generic base name
		{"docs/log/README.md", "src/app.go:2", true},      // a folder path
		{"docs/log/DECISIONS.md", "src/app.go:2", false},  // a weak citation records the first line only
		{"notes/PLAN.md", "src/app_test.go:1", false},     // a base name in a test file
		{"docs/guides/start.md", "ci/job.yml:1", true},    // docs/guides/**
		{"docs/guides/deep/one.md", "ci/job.yml:1", true}, // below the folder
		{"docs/guides/README.md", "ci/job.yml:1", true},   // a README below the folder
		{"docs/rules.md", "ci/job.yml:2", false},          // "rules.md.bak" is another name
		{"docs/rules.md", "scripts/x.sh:1", true},         // a full path
		{"notes/PLAN.md", "RULES.md:1", true},             // a stay Markdown file cites a folder
		{"docs/guides/start.md", "RULES.md:1", true},      // and a path
		{"RULES.md", "RULES.md:1", false},                 // never itself
		{"docs/log/DECISIONS.md", "ci/job.yml:1", false},  // another folder
	}
	for _, c := range cases {
		if got := has(c.file, c.cite); got != c.want {
			t.Errorf("%s cited by %s = %v, want %v (cited_by %v)", c.file, c.cite, got, c.want, st.Files[c.file].CitedBy)
		}
	}
}

func TestRun_FolderMentionNeedsADocsFolder(t *testing.T) {
	dir := repo(t, map[string]string{
		"docs/a.md":     "a\n",
		"mixed/b.md":    "b\n",
		"mixed/code.go": "package x\n",
		"src/app.go":    "// docs/ and mixed/ and docs/*.md\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	if len(st.Files["docs/a.md"].CitedBy) != 1 {
		t.Errorf("docs/a.md cited_by = %v", st.Files["docs/a.md"].CitedBy)
	}
	if got := st.Files["mixed/b.md"].CitedBy; len(got) != 0 {
		t.Errorf("a folder with code cites nothing: %v", got)
	}
}

func TestRun_LargeTreeKeepsTheStateSmall(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 400; i++ {
		files[fmt.Sprintf("docs/guides/g%03d.md", i)] = "g\n"
	}
	for i := 0; i < 600; i++ {
		files[fmt.Sprintf("src/f%03d.go", i)] = "// See docs/guides/ for the design, and docs/guides/ again.\n"
	}
	dir := repo(t, files)
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(survey.File)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= scaffold.MaxStateBytes {
		t.Fatalf("state is %d bytes", info.Size())
	}
	it := load(t, dir).Files["docs/guides/g000.md"]
	if len(it.CitedBy) != MaxCitedBy || it.CitedMore != 600-MaxCitedBy {
		t.Errorf("cited_by %d, cited_more %d", len(it.CitedBy), it.CitedMore)
	}
	// The run reads the capped state again.
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
}

func TestRun_ImagesAndPlaceholdersDoNotMakeAFolderMixed(t *testing.T) {
	dir := repo(t, map[string]string{
		"docs/guides/a.md":         "a\n",
		"docs/guides/img/shot.PNG": "x\n",
		"keep/b.md":                "b\n",
		"keep/.gitkeep":            "",
		"untr/c.md":                "c\n",
		"src/app.go":               "// docs/guides/ and keep/ and untr/\n",
	})
	put(t, dir, nil)
	if err := os.WriteFile(filepath.Join(dir, "untr", "code.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Cwd: dir, Untracked: true}); err != nil {
		t.Fatal(err)
	}
	st := load(t, dir)
	for p, want := range map[string]bool{"docs/guides/a.md": true, "keep/b.md": true, "untr/c.md": false} {
		if got := len(st.Files[p].CitedBy) > 0; got != want {
			t.Errorf("%s: cited_by %v, want cited %v", p, st.Files[p].CitedBy, want)
		}
	}
}
