package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/survey"
)

func strayFixture(t *testing.T, files ...string) (*safefs.Root, *project.Config) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		full := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root, &project.Config{Tracks: project.Tracks{Engineering: "engineering", User: "docs"}}
}

func strayPaths(ss []Stray) []string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Path)
	}
	return out
}

func TestStrays(t *testing.T) {
	root, cfg := strayFixture(t,
		"docs/README.md", "docs/guides/a.md", "docs/other/n/b.md", "docs/.hidden/c.md",
		"docs/handoffs/d.md", "docs/handoffs/deep/e.md", "docs/notes.md",
		"docs/x.md/only.md", "docs/images/logo.png")
	got := Strays(root, cfg)
	if want := []string{"docs/handoffs", "docs/notes.md", "docs/x.md"}; !slices.Equal(strayPaths(got), want) {
		t.Fatalf("strays = %v, want %v", strayPaths(got), want)
	}
	if got[0].Files != 2 || got[0].File || !got[1].File || got[2].File {
		t.Fatalf("strays = %+v", got)
	}
	// A folder named x.md that holds one file is a folder.
	if m := got[2].Message(); !strings.HasPrefix(m, "folder docs/x.md holds 1 Markdown file(s)") || !strings.Contains(m, "lds survey") {
		t.Fatalf("message = %q", m)
	}
	if m := got[1].Message(); !strings.HasPrefix(m, "file docs/notes.md is Markdown") {
		t.Fatalf("message = %q", m)
	}
}

func TestStrays_UnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root, cfg := strayFixture(t, "docs/locked/a.md", "docs/open/b.md")
	locked := filepath.Join(root.Path(), "docs", "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if got := strayPaths(Strays(root, cfg)); !slices.Equal(got, []string{"docs/open"}) {
		t.Fatalf("strays = %v, want only docs/open", got)
	}
}

func TestStrays_InvalidSurveyDoesNotHideFiles(t *testing.T) {
	root, cfg := strayFixture(t, "docs/notes.md")
	st := &survey.State{Version: 1, Files: map[string]survey.Item{
		"docs/notes.md": {SHA256: strings.Repeat("0", 64), Kind: survey.KindDoc, Disposition: survey.DispStay},
	}}
	data, err := st.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll(survey.Dir); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		"files: [", // malformed YAML
		strings.Replace(string(data), "stay", "unknown", 1),
		strings.Replace(string(data), "disposition: stay", "disposition: move-other", 1), // missing track
		strings.Replace(string(data), "docs/notes.md", "../docs/notes.md", 1),
	} {
		if err := os.WriteFile(filepath.Join(root.Path(), survey.File), []byte(invalid), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := strayPaths(Strays(root, cfg)); !slices.Equal(got, []string{"docs/notes.md"}) {
			t.Fatalf("invalid survey hid files: %v\n%s", got, invalid)
		}
	}
}

func TestStrays_GitIgnoredFilesDoNotCount(t *testing.T) {
	root, cfg := strayFixture(t, "docs/handoffs/a.md", "docs/build/out.md", "docs/gone/g.md", ".gitignore")
	if err := os.WriteFile(filepath.Join(root.Path(), ".gitignore"), []byte("docs/build/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root.Path(), "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v\n%s", err, out)
	}
	if got := strayPaths(Strays(root, cfg)); !slices.Equal(got, []string{"docs/gone", "docs/handoffs"}) {
		t.Fatalf("strays = %v, want docs/gone and docs/handoffs (docs/build is ignored)", got)
	}
}
