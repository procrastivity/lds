package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/survey"
	"github.com/procrastivity/lds/internal/templates"
)

func TestSurvey_DecisionsInInitAndCheck(t *testing.T) {
	root, env := initRoot(t), initEnv(t)
	files := map[string]string{
		"docs/keep me.md": "# Kept page\n", "docs/pending.md": "# Pending\n",
		"docs/shape.md": "# Shape\n", "docs/move.md": "# Move\n",
		"docs/mixed/decided.md": "# Decided\n", "docs/mixed/pending.md": "# Pending\n",
		"docs/decided/ignored.md": "# Ignored\n", "docs/decided/stay.md": "# Stay\n",
		"docs/guides/not-yet-shaped.md": "# Source\n",
	}
	st := &survey.State{Version: 1, Files: map[string]survey.Item{}}
	for p, data := range files {
		initWrite(t, root, p, data)
		st.Files[p] = survey.Item{SHA256: strings.Repeat("0", 64), Kind: survey.KindDoc}
	}
	// Init must not read an undecided page just to build the stay index.
	if err := os.Chmod(filepath.Join(root, "docs", "pending.md"), 0); err != nil {
		t.Fatal(err)
	}
	for p, disposition := range map[string]string{
		"docs/keep me.md": survey.DispStay, "docs/shape.md": survey.DispShape,
		"docs/move.md": survey.DispMoveOther, "docs/mixed/decided.md": survey.DispIgnore,
		"docs/decided/ignored.md": survey.DispIgnore, "docs/decided/stay.md": survey.DispStay,
		"docs/guides/not-yet-shaped.md": survey.DispShape,
	} {
		it := st.Files[p]
		it.Disposition = disposition
		if disposition == survey.DispMoveOther {
			it.Track = survey.TrackUser
		}
		st.Files[p] = it
	}
	data, err := st.Encode()
	if err != nil {
		t.Fatal(err)
	}
	initWrite(t, root, survey.File, string(data))
	first := runFrom(t, root, env, "init", "--json")
	var initialized struct{ Warnings []string }
	if first.exitCode != 0 || json.Unmarshal([]byte(first.stdout), &initialized) != nil {
		t.Fatalf("init: %+v", first)
	}
	if len(initialized.Warnings) != 2 || !strings.Contains(strings.Join(initialized.Warnings, "\n"), "folder docs/mixed holds 1 Markdown") {
		t.Errorf("warnings = %v, want pending.md and one undecided file in mixed/", initialized.Warnings)
	}
	readmePath := filepath.Join(root, "docs", "README.md")
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "## Files kept in place\n\n- [Kept page](<keep me.md>)") || strings.Contains(string(readme), "decided/stay.md") {
		t.Errorf("stay index: %s", readme)
	}
	if err := os.Chmod(filepath.Join(root, "docs", "pending.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	checked := runFrom(t, root, env, "check", "--json")
	var report struct{ Findings []struct{ Code, Path string } }
	if checked.exitCode != 1 || json.Unmarshal([]byte(checked.stdout), &report) != nil {
		t.Fatalf("check: %+v", checked)
	}
	var unlinked, unsorted []string
	for _, f := range report.Findings {
		switch f.Code {
		case "index.page-unlinked":
			unlinked = append(unlinked, f.Path)
		case "layout.user-unsorted":
			unsorted = append(unsorted, f.Path)
		case "index.readme-drift":
			t.Fatalf("generated stay link caused drift: %+v", f)
		}
	}
	if !slices.Equal(unlinked, []string{"docs/pending.md"}) {
		t.Fatalf("unlinked = %v, want only undecided page", unlinked)
	}
	if !slices.Equal(unsorted, []string{"docs/mixed"}) {
		t.Fatalf("unsorted = %v, want only the mixed folder", unsorted)
	}
	if r := runFrom(t, root, env, "new", "guide", "Write logs"); r.exitCode != 0 {
		t.Fatalf("new: %+v", r)
	}
	readme, err = os.ReadFile(readmePath)
	if err != nil || !strings.Contains(string(readme), "[Write logs](guides/write-logs.md)") || !strings.Contains(string(readme), "[Kept page](<keep me.md>)") {
		t.Fatalf("new lost an index: %v\n%s", err, readme)
	}
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 || r.stdout != "lds init: already current\n" {
		t.Fatalf("repeat init: %+v", r)
	}
	// A real hand edit remains protected even with a stay index.
	initWrite(t, root, "docs/README.md", string(readme)+"\nA hand edit.\n")
	if r := runFrom(t, root, env, "new", "guide", "Read logs"); r.exitCode != 0 || !strings.Contains(r.stderr, "differs from its manifest entry") {
		t.Fatalf("hand-edited index: %+v", r)
	}
	after, err := os.ReadFile(readmePath)
	if err != nil || string(after) != string(readme)+"\nA hand edit.\n" {
		t.Fatalf("hand edit changed: %v\n%s", err, after)
	}
	// Invalid state restores the ordinary findings instead of trusting
	// partially parsed decisions.
	initWrite(t, root, survey.File, "files: [")
	invalid := runFrom(t, root, env, "check")
	for _, want := range []string{"docs/shape.md: error: index.page-unlinked", "docs/move.md: error: index.page-unlinked", "docs/keep me.md: advisory: layout.user-unsorted"} {
		if !strings.Contains(invalid.stdout, want) {
			t.Errorf("invalid state hid %q:\n%s", want, invalid.stdout)
		}
	}
}

func TestSurvey_StayIndexRetiredTemplate(t *testing.T) {
	root, env := initRoot(t), initEnv(t)
	const oldHash = "e6fbe7cd109fe4d11d6dda8c31532798da834732cb9a02e5258d80e6ec9aa225"
	old, ok := templates.ByHash(oldHash)
	if !ok {
		t.Fatal("missing retired user README template")
	}
	const override = ".lds/assets/templates/readme-user.md"
	initWrite(t, root, override, string(old))
	initWrite(t, root, "manuals/keep.md", "# Kept manual\n")
	st := &survey.State{Version: 1, Files: map[string]survey.Item{
		"manuals/keep.md": {SHA256: strings.Repeat("0", 64), Kind: survey.KindDoc, Disposition: survey.DispStay},
	}}
	data, err := st.Encode()
	if err != nil {
		t.Fatal(err)
	}
	initWrite(t, root, survey.File, string(data))
	if r := runFrom(t, root, env, "init", "--user", "manuals"); r.exitCode != 0 {
		t.Fatalf("init: %+v", r)
	}
	if err := os.Remove(filepath.Join(root, override)); err != nil {
		t.Fatal(err)
	}
	if r := runFrom(t, root, env, "new", "guide", "Old template guide"); r.exitCode != 0 {
		t.Fatalf("new: %+v", r)
	}
	before := updateRead(t, root, "manuals/README.md")
	if !strings.Contains(before, "[Old template guide](guides/old-template-guide.md)") || strings.Contains(before, "[Kept manual]") {
		t.Fatalf("new changed the recorded template: %s", before)
	}
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 || updateRead(t, root, "manuals/README.md") != before {
		t.Fatalf("init changed the existing README: %+v", r)
	}
	if r := runFrom(t, root, env, "template", "update", "manuals/README.md"); r.exitCode != 0 {
		t.Fatalf("explicit template update: %+v", r)
	}
	after := updateRead(t, root, "manuals/README.md")
	if !strings.Contains(after, "[Kept manual](keep.md)") || !strings.Contains(after, "[Old template guide](guides/old-template-guide.md)") {
		t.Fatalf("updated README lost links: %s", after)
	}
	initWrite(t, root, "manuals/guides/old-template-guide.md", "# Old template guide\n")
	if r := runFrom(t, root, env, "check"); r.exitCode != 0 || strings.Contains(r.stdout, "index.") || strings.Contains(r.stdout, "layout.user-unsorted") {
		t.Fatalf("check after opt-in: %+v", r)
	}
}

// TestSurvey_KindsAndRerun runs lds survey in a git repository with one
// Markdown file of each kind. A second run, after one file changes,
// reports that file as changed.
func TestSurvey_KindsAndRerun(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".lds/config.yaml":         "version: 1\ntracks:\n  engineering: engineering\nlayers:\n  decisions: skip\n  product: skip\n  architecture: skip\n  specs: skip\n  reference: skip\n  behaviors: skip\n  implementation: skip\n",
		"engineering/README.md":    "# Engineering\n",
		".github/NOTES.md":         "tool state\n",
		"vendor/lib/README.md":     "vendored\n",
		"LICENSE.md":               "legal\n",
		"internal/x/testdata/a.md": "fixture\n",
		"docs/tooling.md":          "cited\n",
		"Makefile":                 "all:\n\tcat docs/tooling.md\n",
		"README.md":                "# Project\n",
		"cmd/README.md":            "local\n",
		"cmd/main.go":              "package main\n",
		"docs/notes.md":            "doc\n",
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
		"engineering/README.md":    "lds-page",
		".github/NOTES.md":         "tool-state",
		"vendor/lib/README.md":     "vendored",
		"LICENSE.md":               "legal",
		"internal/x/testdata/a.md": "fixture",
		"docs/tooling.md":          "cited",
		"README.md":                "root-readme",
		"cmd/README.md":            "local-readme",
		"docs/notes.md":            "doc",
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
