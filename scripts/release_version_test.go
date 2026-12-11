package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseVersions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		baseTag string
		wantTag string
	}{
		{name: "no tags", wantTag: "v0.0.1"},
		{name: "only non-release tags", baseTag: "phase-1", wantTag: "v0.0.1"},
		{name: "zero release", baseTag: "v0.0.0", wantTag: "v0.0.1"},
		{name: "release before prerelease", baseTag: "v1.2.3", wantTag: "v1.2.4"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"Makefile", "contrib/release"} {
				data, err := os.ReadFile(filepath.Join("..", name))
				if err != nil {
					t.Fatal(err)
				}
				dst := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(dst, data, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			run := func(name string, args ...string) string {
				t.Helper()
				cmd := exec.Command(name, args...)
				cmd.Dir = root
				cmd.Env = withoutMakeState(os.Environ())
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %v: %v\n%s", name, args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			run("git", "init", "-q", "-b", "main")
			run("git", "add", ".")
			commit := func() {
				t.Helper()
				run("git", "-c", "user.name=Release test", "-c", "user.email=release@example.invalid",
					"-c", "commit.gpgsign=false", "commit", "--no-verify", "--allow-empty", "-qm", "fixture")
			}
			commit()
			if tt.baseTag != "" {
				run("git", "tag", tt.baseTag)
				commit()
				for _, tag := range []string{"v9.8.7-rc1", "v9.8", "bin-v9.8.7"} {
					run("git", "tag", tag)
				}
			}
			wantVersion := "dev"
			if strings.HasPrefix(tt.baseTag, "v") {
				wantVersion = tt.baseTag + "-1-g" + run("git", "rev-parse", "--short", "HEAD")
			}
			if out := run("make", "-n", "build"); !strings.Contains(out, "-X main.version="+wantVersion+" ") {
				t.Fatalf("build stamp lacks %q: %s", wantVersion, out)
			}

			// The script reaches its gate against a local empty origin. Stop
			// there, before notes, tags or pushes, to observe its bump choice.
			origin := filepath.Join(t.TempDir(), "origin.git")
			run("git", "init", "-q", "--bare", origin)
			run("git", "remote", "add", "origin", origin)
			bin := filepath.Join(t.TempDir(), "bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, tool := range []string{"pre-commit", "git-cliff", "go", "golangci-lint", "shellcheck", "curl", "nix"} {
				writeExecutable(t, filepath.Join(bin, tool), "#!/bin/sh\nexit 1\n")
			}
			cmd := exec.Command("bash", "contrib/release", "--patch")
			cmd.Dir = root
			cmd.Env = append(withoutMakeState(os.Environ()), "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), " -> "+tt.wantTag+" on branch main") {
				t.Fatalf("release bump: err=%v output=%s", err, out)
			}
			if tags := run("git", "tag", "-l", tt.wantTag); tags != "" {
				t.Fatalf("gate refusal created tag %s", tags)
			}
		})
	}
}

// withoutMakeState drops the variables an outer make exports to its
// children. When `make test` runs with VERSION=... on its command line,
// MAKEFLAGS carries that VERSION into the fixture's make and overrides the
// stamp under test.
func withoutMakeState(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "MAKEFLAGS", "MFLAGS", "MAKELEVEL", "MAKEOVERRIDES":
			continue
		}
		out = append(out, kv)
	}
	return out
}
