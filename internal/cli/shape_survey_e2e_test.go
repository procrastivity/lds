package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// shapeProject makes a git repository, runs lds init in it, and writes
// the files. It returns the root.
func shapeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if r := runFrom(t, dir, nil, "init"); r.exitCode != 0 {
		t.Fatalf("lds init: exit %d\n%s", r.exitCode, r.stderr)
	}
	writeFiles(t, dir, files)
	return dir
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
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
	if out, err := exec.Command("git", "-C", dir, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
}

// nextStep runs lds survey and returns next.step and next.message.
func nextStep(t *testing.T, dir string) (string, string) {
	t.Helper()
	r := runFrom(t, dir, nil, "survey", "--json")
	if r.exitCode != 0 {
		t.Fatalf("lds survey: exit %d\n%s", r.exitCode, r.stderr)
	}
	var p struct {
		Next struct {
			Step    string `json:"step"`
			Message string `json:"message"`
		} `json:"next"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
	}
	return p.Next.Step, p.Next.Message
}

// mustRun runs lds in dir and fails the test on a non-zero exit.
func mustRun(t *testing.T, dir string, args ...string) result {
	t.Helper()
	r := runFrom(t, dir, nil, args...)
	if r.exitCode != 0 {
		t.Fatalf("lds %v: exit %d\n%s\n%s", args, r.exitCode, r.stdout, r.stderr)
	}
	return r
}

// TestShapeScan_FromSurvey runs lds survey, gives one file move-other and
// one file shape, and runs lds shape scan with no path. The manifest holds
// both sources and the whole-file entry of the move-other file. The next
// steps of the survey follow the shape route.
func TestShapeScan_FromSurvey(t *testing.T) {
	dir := shapeProject(t, map[string]string{
		"docs/handoffs/2026-11.md": "# Handoff\n\nNotes.\n",
		"notes/decisions.md":       "# Decisions\n\nWe use SQLite.\n",
	})
	if step, _ := nextStep(t, dir); step != "decide" {
		t.Fatalf("first step = %s, want decide", step)
	}
	statePath := filepath.Join(dir, ".lds", "survey", "manifest.yaml")
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := yaml.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	files := st["files"].(map[string]any)
	files["docs/handoffs/2026-11.md"].(map[string]any)["disposition"] = "move-other"
	files["docs/handoffs/2026-11.md"].(map[string]any)["track"] = "user"
	files["notes/decisions.md"].(map[string]any)["disposition"] = "shape"
	out, err := yaml.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, out, 0o644); err != nil {
		t.Fatal(err)
	}
	if step, _ := nextStep(t, dir); step != "shape-scan" {
		t.Fatalf("step after the dispositions = %s, want shape-scan", step)
	}

	mustRun(t, dir, "shape", "scan")
	raw, err := os.ReadFile(filepath.Join(dir, ".lds", "shape", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Sources map[string]any `yaml:"sources"`
		Entries []struct {
			ID   string `yaml:"id"`
			From []struct {
				File  string `yaml:"file"`
				Lines string `yaml:"lines"`
			} `yaml:"from"`
			To         string `yaml:"to"`
			Confidence string `yaml:"confidence"`
		} `yaml:"entries"`
	}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Sources) != 2 {
		t.Errorf("sources = %v", m.Sources)
	}
	if len(m.Entries) != 1 {
		t.Fatalf("entries = %+v\n%s", m.Entries, raw)
	}
	e := m.Entries[0]
	if e.To != "docs/other/handoffs/2026-11.md" || e.From[0].File != "docs/handoffs/2026-11.md" || e.From[0].Lines != "1-3" || e.Confidence != "high" {
		t.Errorf("entry = %+v", e)
	}

	// The shape file has gaps, so the next step is validate.
	if step, msg := nextStep(t, dir); step != "shape-next" || !strings.Contains(msg, "lds shape validate") {
		t.Errorf("step = %s (%s), want shape-next with validate", step, msg)
	}
}

// TestShapeExtract_FormerIDs extracts an entry with aliases. The run
// writes the former-ID table with one row, and indexes the page in the
// reference README.
func TestShapeExtract_FormerIDs(t *testing.T) {
	dir := shapeProject(t, map[string]string{
		"notes/decisions.md": "We use SQLite.\n",
	})
	mustRun(t, dir, "shape", "scan", "notes/decisions.md")
	manifest := filepath.Join(dir, ".lds", "shape", "manifest.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), "entries: []", `entries:
  - id: use-sqlite
    from: [{file: notes/decisions.md, lines: 1}]
    to: engineering/specs/sqlite.md
    confidence: high
    reason: chooses between alternatives
    aliases: [D12]
`, 1)
	if err := os.WriteFile(manifest, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, dir, "shape", "validate")
	mustRun(t, dir, "shape", "extract")

	page, err := os.ReadFile(filepath.Join(dir, "engineering", "reference", "former-ids.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, line := range strings.Split(string(page), "\n") {
		if strings.HasPrefix(line, "| `D12` ") {
			rows++
			if !strings.Contains(line, "notes/decisions.md") || !strings.Contains(line, "(../specs/sqlite.md)") {
				t.Errorf("row = %q", line)
			}
		}
	}
	if rows != 1 || !strings.HasPrefix(string(page), "# Former IDs\n") {
		t.Errorf("page:\n%s", page)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "engineering", "reference", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "(former-ids.md)") {
		t.Errorf("the reference README does not link the page:\n%s", readme)
	}
	if r := runFrom(t, dir, nil, "check"); r.exitCode != 0 {
		t.Errorf("lds check: exit %d\n%s", r.exitCode, r.stdout)
	}
	// A second run writes the same bytes.
	if r := mustRun(t, dir, "shape", "extract"); !strings.Contains(r.stdout, "already current") {
		t.Errorf("second extract: %s", r.stdout)
	}
}
