package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type shapeScanPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Manifest      string `json:"manifest"`
	Sources       []struct {
		Path   string `json:"path"`
		Status string `json:"status"`
		SHA256 string `json:"sha256"`
		Lines  int    `json:"lines"`
	} `json:"sources"`
	Skipped []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

func TestShapeScan(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "notes/brief.md", "# Brief\n\nOne.\n")
	initWrite(t, root, "notes/.draft.md", "draft\n")
	initWrite(t, root, "plan.txt", "a\nb")

	// Create, from a folder below the root.
	r := runFrom(t, filepath.Join(root, "notes"), env, "shape", "scan", ".", "../plan.txt")
	wantOut := "added notes/brief.md (3 lines)\nadded plan.txt (2 lines)\ncreated .lds/shape/manifest.yaml\n"
	if r.exitCode != 0 || r.stdout != wantOut || r.stderr != "lds: shape scan: skipped notes/.draft.md: it is hidden\n" {
		t.Fatalf("scan: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	manifest := filepath.Join(root, ".lds", "shape", "manifest.yaml")
	if data, err := os.ReadFile(manifest); err != nil || !strings.Contains(string(data), "notes/brief.md: {sha256: ") {
		t.Fatalf("manifest: %v\n%s", err, data)
	}

	// Keep an entry through the refreshes.
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	withEntry := strings.Replace(string(data), "entries: []", "entries:\n  # Kept.\n  - id: brief\n    from:\n      - {file: notes/brief.md, lines: 1-3}\n    to: engineering/specs/brief.md\n    confidence: high\n    reason: the whole brief", 1)
	if err := os.WriteFile(manifest, []byte(withEntry), 0o644); err != nil {
		t.Fatal(err)
	}

	// Refresh after an edit.
	initWrite(t, root, "notes/brief.md", "# Brief\n\nOne.\nTwo.\n")
	j := runFrom(t, root, env, "shape", "scan", "--json")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("scan --json: exit=%d stderr=%q", j.exitCode, j.stderr)
	}
	var p shapeScanPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Manifest != "updated" || len(p.Sources) != 2 || p.Skipped == nil || len(p.Skipped) != 0 ||
		p.Sources[0].Path != "notes/brief.md" || p.Sources[0].Status != "changed" || p.Sources[0].Lines != 4 || len(p.Sources[0].SHA256) != 64 ||
		p.Sources[1].Path != "plan.txt" || p.Sources[1].Status != "unchanged" {
		t.Fatalf("payload = %+v", p)
	}
	if data, _ := os.ReadFile(manifest); !strings.Contains(string(data), "# Kept.") || !strings.Contains(string(data), "reason: the whole brief") {
		t.Fatalf("the refresh lost the entry:\n%s", data)
	}

	// No change: no write.
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	u := runFrom(t, root, env, "shape", "scan")
	if u.exitCode != 0 || u.stdout != "unchanged notes/brief.md (4 lines)\nunchanged plan.txt (2 lines)\nunchanged .lds/shape/manifest.yaml\n" {
		t.Fatalf("scan again: exit=%d stdout=%q stderr=%q", u.exitCode, u.stdout, u.stderr)
	}
	if after, _ := os.ReadFile(manifest); string(after) != string(before) {
		t.Fatal("an unchanged scan rewrote the manifest")
	}

	// --remove.
	rm := runFrom(t, root, env, "shape", "scan", "--remove", "plan.txt")
	if rm.exitCode != 0 || rm.stdout != "removed plan.txt (2 lines)\nupdated .lds/shape/manifest.yaml\n" {
		t.Fatalf("scan --remove: exit=%d stdout=%q stderr=%q", rm.exitCode, rm.stdout, rm.stderr)
	}
	if data, _ := os.ReadFile(manifest); strings.Contains(string(data), "plan.txt") || !strings.Contains(string(data), "# Kept.") {
		t.Fatalf("manifest after --remove:\n%s", data)
	}
}

func TestShapeScan_Failures(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "bad.md", "a\xffb\n")
	initWrite(t, root, "ok.md", "ok\n")

	tests := []struct {
		name string
		args []string
		exit int
		code string
	}{
		{name: "invalid UTF-8", args: []string{"shape", "scan", "ok.md", "bad.md"}, exit: 3, code: "refusal.shape-source"},
		{name: "outside the root", args: []string{"shape", "scan", ".."}, exit: 3, code: "refusal.shape-source"},
		{name: "under .lds", args: []string{"shape", "scan", ".lds/config.yaml"}, exit: 3, code: "refusal.shape-source"},
		{name: "not found", args: []string{"shape", "scan", "nope.md"}, exit: 1, code: "not-found.path"},
		{name: "remove not recorded", args: []string{"shape", "scan", "--remove", "ok.md"}, exit: 1, code: "validation.shape-remove"},
		{name: "unknown subcommand", args: []string{"shape", "bogus"}, exit: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runFrom(t, root, env, append(tt.args, "--json")...)
			if r.exitCode != tt.exit || r.stdout != "" {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit %d and empty stdout", r.exitCode, r.stdout, r.stderr, tt.exit)
			}
			if tt.code != "" {
				if e := parseErrorEnvelope(t, r.stderr); e.Error.Code != tt.code {
					t.Fatalf("code = %q, want %q; message %q", e.Error.Code, tt.code, e.Error.Message)
				}
			}
			if _, err := os.Stat(filepath.Join(root, ".lds", "shape")); !os.IsNotExist(err) {
				t.Fatalf("a failed run made .lds/shape: %v", err)
			}
		})
	}

	// Human mode names the verb and the file.
	h := runFrom(t, root, env, "shape", "scan", "bad.md")
	if h.exitCode != 3 || h.stderr != "lds: shape scan: bad.md is not valid UTF-8; a source is UTF-8 text\n" {
		t.Fatalf("human refusal: exit=%d stderr=%q", h.exitCode, h.stderr)
	}

	// A manifest that does not parse.
	initWrite(t, root, ".lds/shape/manifest.yaml", "version: 2\nsources: {}\n")
	m := runFrom(t, root, env, "shape", "scan", "ok.md", "--json")
	if e := parseErrorEnvelope(t, m.stderr); m.exitCode != 1 || e.Error.Code != "validation.shape-manifest" {
		t.Fatalf("bad manifest: exit=%d stderr=%q", m.exitCode, m.stderr)
	}
}

// TestShape_ManifestListsScan checks that the manifest walk lists the
// leaf by its full path, as plumbing, and not the parent.
func TestShape_ManifestListsScan(t *testing.T) {
	r := run(t, nil, "manifest", "--json")
	if r.exitCode != 0 {
		t.Fatalf("manifest: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var m struct {
		Verbs []struct {
			Name  string `json:"name"`
			Kind  string `json:"kind"`
			Usage string `json:"usage"`
		} `json:"verbs"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &m); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range m.Verbs {
		switch v.Name {
		case "shape":
			t.Fatal("the manifest lists the parent command shape")
		case "shape scan":
			found = true
			if v.Kind != "plumbing" || v.Usage != "[<path>...]" {
				t.Fatalf("shape scan = %+v", v)
			}
		}
	}
	if !found {
		t.Fatal("the manifest does not list shape scan")
	}

	// The parent alone prints its help and exits 0.
	if h := run(t, nil, "shape"); h.exitCode != 0 || !strings.Contains(h.stdout, "lds shape scan records the source files") {
		t.Fatalf("shape: exit=%d stdout=%q stderr=%q", h.exitCode, h.stdout, h.stderr)
	}
}
