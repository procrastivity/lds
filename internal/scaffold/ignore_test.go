package scaffold

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

func ignoreRoot(t *testing.T, content *string) (*safefs.Root, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if content != nil {
		if err := os.MkdirAll(filepath.Join(dir, project.MarkerDir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(project.IgnoreFile)), []byte(*content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(dir, filepath.FromSlash(project.IgnoreFile))
}

func TestEnsureIgnore(t *testing.T) {
	ptr := func(s string) *string { return &s }
	tests := []struct {
		name   string
		before *string
		status string
		after  string
	}{
		{"missing", nil, StatusCreated, IgnoreContent},
		{"current", ptr(IgnoreContent), StatusCurrent, IgnoreContent},
		{"rooted pattern", ptr("/updates\n"), StatusCurrent, "/updates\n"},
		{"indented pattern", ptr("bases/\n  updates/  \n"), StatusCurrent, "bases/\n  updates/  \n"},
		{"empty", ptr(""), StatusUpdated, "updates/\n"},
		{"other lines kept", ptr("# mine\nscratch/\n"), StatusUpdated, "# mine\nscratch/\nupdates/\n"},
		{"no final newline", ptr("scratch/"), StatusUpdated, "scratch/\nupdates/\n"},
		{"negated pattern", ptr("!updates/\n"), StatusUpdated, "!updates/\nupdates/\n"},
		{"sub-folder pattern", ptr("updates/x\n"), StatusUpdated, "updates/x\nupdates/\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, file := ignoreRoot(t, tt.before)
			status, err := EnsureIgnore(root, "test")
			if err != nil {
				t.Fatal(err)
			}
			if status != tt.status {
				t.Fatalf("status = %q, want %q", status, tt.status)
			}
			got, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.after {
				t.Fatalf("file = %q, want %q", got, tt.after)
			}
			if tt.before != nil {
				info, err := os.Stat(file)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0o600 {
					t.Fatalf("mode = %v, want the old mode 0600", info.Mode().Perm())
				}
			}
			again, err := EnsureIgnore(root, "test")
			if err != nil || again != StatusCurrent {
				t.Fatalf("second run = %q, %v; want current", again, err)
			}
		})
	}
}

func TestEnsureIgnore_Symlink(t *testing.T) {
	root, file := ignoreRoot(t, nil)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(target, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, file); err != nil {
		t.Fatal(err)
	}
	_, err := EnsureIgnore(root, "test")
	var lerr *ldserr.Error
	if !errors.As(err, &lerr) || lerr.Code != CodeUnsafePath {
		t.Fatalf("err = %v, want %s", err, CodeUnsafePath)
	}
	if got, _ := os.ReadFile(target); string(got) != "x\n" {
		t.Fatalf("the symlink target changed: %q", got)
	}
}
