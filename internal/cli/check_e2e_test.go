package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// checkFixture returns the absolute, symlink-free path of a check fixture.
func checkFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "verbs", "check", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type checkPayload struct {
	SchemaVersion int               `json:"schemaVersion"`
	Root          string            `json:"root"`
	Findings      []json.RawMessage `json:"findings"`
	Skipped       []json.RawMessage `json:"skipped"`
	Summary       struct {
		Errors     int `json:"errors"`
		Advisories int `json:"advisories"`
	} `json:"summary"`
}

func TestCheck_CleanProject(t *testing.T) {
	root := checkFixture(t, "clean")

	text := runFrom(t, filepath.Join(root, "engineering", "decisions"), nil, "check")
	if text.exitCode != 0 || text.stdout != "" || text.stderr != "" {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q; want 0 and no output", text.exitCode, text.stdout, text.stderr)
	}

	r := runFrom(t, filepath.Join(root, "engineering"), nil, "check", "--json")
	if r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("check --json: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var p checkPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, r.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Findings == nil || p.Skipped == nil || len(p.Findings) != 0 {
		t.Fatalf("payload = %+v; want schema 1, root %q, empty findings and skipped arrays", p, root)
	}

	verbose := runFrom(t, root, nil, "check", "-v")
	if verbose.exitCode != 0 || !strings.Contains(verbose.stderr, "check: project root "+root) {
		t.Fatalf("check -v: exit=%d stderr=%q", verbose.exitCode, verbose.stderr)
	}
}

func TestCheck_ProjectRootOverride(t *testing.T) {
	root := checkFixture(t, "clean")
	r := runFrom(t, t.TempDir(), nil, "--project-root", root, "check", "--json")
	if r.exitCode != 0 {
		t.Fatalf("exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var p checkPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil || p.Root != root {
		t.Fatalf("payload root = %q (%v), want %q", p.Root, err, root)
	}
}

func TestCheck_Refusals(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		args []string
		code string
		msg  string
	}{
		{name: "no project", dir: t.TempDir(), args: []string{"check"}, code: "not-found.project-root", msg: "no .lds/ folder in "},
		{name: "override without .lds", dir: checkFixture(t, "clean"), args: []string{"--project-root", t.TempDir(), "check"}, code: "not-found.project-root", msg: "--project-root "},
		{name: "bad config", dir: checkFixture(t, "bad-config"), args: []string{"check"}, code: "validation.config", msg: filepath.Join(checkFixture(t, "bad-config"), ".lds", "config.yaml") + ":5: layers.decisions must be skip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := runFrom(t, tt.dir, nil, tt.args...)
			if text.exitCode != 1 || text.stdout != "" || !strings.HasPrefix(text.stderr, "lds: check: ") || !strings.Contains(text.stderr, tt.msg) {
				t.Fatalf("text: exit=%d stdout=%q stderr=%q; want 1, empty stdout, a message with %q", text.exitCode, text.stdout, text.stderr, tt.msg)
			}
			j := runFrom(t, tt.dir, nil, append(tt.args, "--json")...)
			if j.exitCode != 1 || j.stdout != "" {
				t.Fatalf("json: exit=%d stdout=%q", j.exitCode, j.stdout)
			}
			if env := parseErrorEnvelope(t, j.stderr); env.Error.Code != tt.code {
				t.Fatalf("json code = %q, want %q", env.Error.Code, tt.code)
			}
		})
	}
}
