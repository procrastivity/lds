package surveyverb

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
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
