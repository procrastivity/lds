package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/procrastivity/lds/internal/safefs"
)

func stateRepo(t *testing.T, gitInit bool, files map[string]string) *safefs.Root {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	for rel, data := range files {
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if gitInit {
		for _, args := range [][]string{{"init", "-q"}, {"add", "-f", "--", "."}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Skipf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCheckUpdatesState(t *testing.T) {
	const ignore = "updates/\n"
	tests := []struct {
		name  string
		git   bool
		files map[string]string
		want  []string
	}{
		{"no git work tree", false, map[string]string{".lds/config.yaml": ""}, nil},
		{"no ignore file", true, map[string]string{".lds/config.yaml": ""}, []string{codeStateUpdatesNotIgnored}},
		{"ignore file", true, map[string]string{".lds/.gitignore": ignore}, nil},
		{"root rule", true, map[string]string{".gitignore": "/.lds/updates/\n", ".lds/config.yaml": ""}, nil},
		{"tracked bundle", true, map[string]string{".lds/updates/1/ours.md": "x\n"}, []string{codeStateUpdatesNotIgnored, codeStateUpdatesTracked}},
		{"tracked bundle, ignored later", true, map[string]string{".lds/.gitignore": ignore, ".lds/updates/1/ours.md": "x\n"}, []string{codeStateUpdatesTracked}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := stateRepo(t, tt.git, tt.files)
			r := NewReport(root.Path())
			checkUpdatesState(r, root)
			r.Finish()
			var got []string
			for _, f := range r.Findings {
				if f.Severity != Advisory {
					t.Fatalf("finding %+v is not advisory", f)
				}
				got = append(got, f.Code)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("codes = %q, want %q; findings %+v", got, tt.want, r.Findings)
			}
		})
	}
}
