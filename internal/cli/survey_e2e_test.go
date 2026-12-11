package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestSurvey_KindsAndRerun runs lds survey in a git repository with one
// Markdown file of each kind. A second run, after one file changes,
// reports that file as changed.
func TestSurvey_KindsAndRerun(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".lds/config.yaml":      "version: 1\ntracks:\n  engineering: engineering\nlayers:\n  decisions: skip\n  product: skip\n  architecture: skip\n  specs: skip\n  reference: skip\n  behaviors: skip\n  implementation: skip\n",
		"engineering/README.md": "# Engineering\n",
		".github/NOTES.md":      "tool state\n",
		"vendor/lib/README.md":  "vendored\n",
		"LICENSE.md":            "legal\n",
		"docs/tooling.md":       "cited\n",
		"Makefile":              "all:\n\tcat docs/tooling.md\n",
		"README.md":             "# Project\n",
		"cmd/README.md":         "local\n",
		"cmd/main.go":           "package main\n",
		"docs/notes.md":         "doc\n",
	}
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	type payload struct {
		State   string `json:"state"`
		First   bool   `json:"first"`
		Changed []struct {
			Path string `json:"path"`
		} `json:"changed"`
		Next struct {
			Step string `json:"step"`
		} `json:"next"`
	}
	survey := func() payload {
		t.Helper()
		r := runFrom(t, dir, nil, "survey", "--json")
		if r.exitCode != 0 {
			t.Fatalf("lds survey: exit %d\n%s", r.exitCode, r.stderr)
		}
		var p payload
		if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
		}
		return p
	}

	first := survey()
	if !first.First || first.State != "created" || first.Next.Step != "decide" {
		t.Fatalf("first run: %+v", first)
	}
	state, err := os.ReadFile(filepath.Join(dir, ".lds", "survey", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Files map[string]struct {
			Kind string `yaml:"kind"`
		} `yaml:"files"`
	}
	if err := yaml.Unmarshal(state, &st); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"engineering/README.md": "lds-page",
		".github/NOTES.md":      "tool-state",
		"vendor/lib/README.md":  "vendored",
		"LICENSE.md":            "legal",
		"docs/tooling.md":       "cited",
		"README.md":             "root-readme",
		"cmd/README.md":         "local-readme",
		"docs/notes.md":         "doc",
	}
	if len(st.Files) != len(want) {
		t.Errorf("the state has %d files, want %d:\n%s", len(st.Files), len(want), state)
	}
	for p, kind := range want {
		if got := st.Files[p].Kind; got != kind {
			t.Errorf("%s: kind %q, want %q", p, got, kind)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "docs", "notes.md"), []byte("doc, changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := survey()
	if second.First || second.State != "updated" || len(second.Changed) != 1 || second.Changed[0].Path != "docs/notes.md" {
		t.Fatalf("second run: %+v", second)
	}
}
