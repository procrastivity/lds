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
	found := map[string]bool{}
	for _, v := range m.Verbs {
		switch v.Name {
		case "shape":
			t.Fatal("the manifest lists the parent command shape")
		case "shape scan":
			found[v.Name] = true
			if v.Kind != "plumbing" || v.Usage != "[<path>...]" {
				t.Fatalf("shape scan = %+v", v)
			}
		case "shape validate", "shape extract", "shape close":
			found[v.Name] = true
			if v.Kind != "plumbing" {
				t.Fatalf("%s = %+v", v.Name, v)
			}
		}
	}
	if !found["shape scan"] || !found["shape validate"] || !found["shape extract"] || !found["shape close"] {
		t.Fatalf("the manifest lists %v, want shape scan, shape validate, shape extract and shape close", found)
	}

	// The parent alone prints its help and exits 0.
	if h := run(t, nil, "shape"); h.exitCode != 0 || !strings.Contains(h.stdout, "lds shape scan records the source files") {
		t.Fatalf("shape: exit=%d stdout=%q stderr=%q", h.exitCode, h.stdout, h.stderr)
	}
}

type shapeValidatePayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Manifest      string `json:"manifest"`
	Findings      []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Path     string `json:"path"`
		Line     int    `json:"line"`
		Message  string `json:"message"`
	} `json:"findings"`
	Sources []struct {
		Path     string `json:"path"`
		Lines    int    `json:"lines"`
		Placed   int    `json:"placed"`
		Excluded int    `json:"excluded"`
		Blank    int    `json:"blank"`
		Status   string `json:"status"`
	} `json:"sources"`
	Targets []struct {
		ID    string `json:"id"`
		To    string `json:"to"`
		State string `json:"state"`
		Lines int    `json:"lines"`
	} `json:"targets"`
}

// shapeEntries replaces the empty entries and excluded of the shape
// manifest below root.
func shapeEntries(t *testing.T, root, entries, excluded string) {
	t.Helper()
	file := filepath.Join(root, ".lds", "shape", "manifest.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(data), "entries: []", entries, 1)
	s = strings.Replace(s, "excluded: []", excluded, 1)
	if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestShapeValidate(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "notes.md", "# Notes\n\n## Decision\nUse Go.\n\n## Plan\nStep one.\n")
	if r := runFrom(t, root, env, "shape", "scan", "notes.md"); r.exitCode != 0 {
		t.Fatalf("scan: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	shapeEntries(t, root, `entries:
  - id: use-go
    from:
      - {file: notes.md, lines: 3-4}
    to: engineering/decisions/0001-use-go.md
    title: Use Go
    confidence: high
    reason: chooses a language`, `excluded:
  - {file: notes.md, lines: 1, reason: the old title}
  - {file: notes.md, lines: 6-7, reason: plan steps that are done}`)

	// Clean.
	r := runFrom(t, root, env, "shape", "validate")
	want := "notes.md: 2 placed, 3 excluded, 2 blank free, 7 lines\npending engineering/decisions/0001-use-go.md\n"
	if r.exitCode != 0 || r.stdout != want || r.stderr != "" {
		t.Fatalf("validate: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	j := runFrom(t, root, env, "shape", "validate", "--json")
	var p shapeValidatePayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil || j.exitCode != 0 {
		t.Fatalf("validate --json: exit=%d err=%v stdout=%q", j.exitCode, err, j.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Manifest != ".lds/shape/manifest.yaml" || p.Findings == nil || len(p.Findings) != 0 ||
		len(p.Sources) != 1 || p.Sources[0].Status != "fresh" || p.Sources[0].Placed != 2 ||
		len(p.Targets) != 1 || p.Targets[0].State != "pending" || p.Targets[0].Lines != 4 {
		t.Fatalf("payload = %+v", p)
	}

	// A finding: an edit after scan.
	initWrite(t, root, "notes.md", "# Notes\n\n## Decision\nUse Go!\n\n## Plan\nStep one.\n")
	f := runFrom(t, root, env, "shape", "validate")
	if f.exitCode != 1 || !strings.Contains(f.stdout, ".lds/shape/manifest.yaml:3: error: shape.source-stale: source notes.md changed") ||
		!strings.Contains(f.stdout, "unknown engineering/decisions/0001-use-go.md\n") ||
		f.stderr != "lds: shape validate: 1 error finding(s) reported; see above\n" {
		t.Fatalf("stale: exit=%d stdout=%q stderr=%q", f.exitCode, f.stdout, f.stderr)
	}
	fj := runFrom(t, root, env, "shape", "validate", "--json")
	if fj.exitCode != 1 {
		t.Fatalf("stale --json: exit=%d", fj.exitCode)
	}
	if err := json.Unmarshal([]byte(fj.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, fj.stdout)
	}
	if len(p.Findings) != 1 || p.Findings[0].Code != "shape.source-stale" || p.Sources[0].Status != "stale" || p.Targets[0].State != "unknown" {
		t.Fatalf("payload = %+v", p)
	}
	if e := parseErrorEnvelope(t, fj.stderr); e.Error.Code != "shape.findings-present" {
		t.Fatalf("code = %q, want shape.findings-present", e.Error.Code)
	}
}

func TestShapeValidate_NoManifest(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	r := runFrom(t, root, env, "shape", "validate", "--json")
	if r.exitCode != 1 || r.stdout != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if e := parseErrorEnvelope(t, r.stderr); e.Error.Code != "not-found.shape-manifest" || !strings.Contains(e.Error.Message, "lds shape scan") {
		t.Fatalf("envelope = %+v", e)
	}
	h := runFrom(t, root, env, "shape", "validate")
	if h.exitCode != 1 || !strings.HasPrefix(h.stderr, "lds: shape validate: .lds/shape/manifest.yaml does not exist") {
		t.Fatalf("human: exit=%d stderr=%q", h.exitCode, h.stderr)
	}
}

type shapeExtractPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Targets       []struct {
		ID     string `json:"id"`
		To     string `json:"to"`
		State  string `json:"state"`
		SHA256 string `json:"sha256"`
		Lines  int    `json:"lines"`
	} `json:"targets"`
	Readmes []struct {
		Path    string   `json:"path"`
		Status  string   `json:"status"`
		Warning string   `json:"warning"`
		Pages   []string `json:"pages"`
	} `json:"readmes"`
	Manifest string `json:"manifest"`
}

func TestShapeExtract(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "notes.md", "# Notes\n\n## Decision\nUse Go.\n\n## Login\nA user logs in.\n")
	if r := runFrom(t, root, env, "shape", "scan", "notes.md"); r.exitCode != 0 {
		t.Fatalf("scan: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	shapeEntries(t, root, `entries:
  - id: use-go
    from:
      - {file: notes.md, lines: 3-4}
    to: engineering/decisions/0001-use-go.md
    title: Use Go
    confidence: high
    reason: chooses a language
  - id: login
    from:
      - {file: notes.md, lines: 6-7}
    to: engineering/specs/login.md
    title: Login
    confidence: medium
    reason: describes a feature`, `excluded:
  - {file: notes.md, lines: 1, reason: the old title}`)
	shapeManifest := filepath.Join(root, ".lds", "shape", "manifest.yaml")
	before, err := os.ReadFile(shapeManifest)
	if err != nil {
		t.Fatal(err)
	}

	r := runFrom(t, root, env, "shape", "extract")
	want := "created engineering/decisions/0001-use-go.md (4 lines)\ncreated engineering/specs/login.md (4 lines)\n" +
		"updated engineering/decisions/README.md\nupdated engineering/specs/README.md\n"
	if r.exitCode != 0 || r.stdout != want || r.stderr != "" {
		t.Fatalf("extract: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "engineering", "decisions", "0001-use-go.md")); string(data) != "# Use Go\n\n## Decision\nUse Go.\n" {
		t.Fatalf("ADR = %q", data)
	}
	if after, _ := os.ReadFile(shapeManifest); string(after) != string(before) {
		t.Fatal("extract changed the shape manifest")
	}
	if data, _ := os.ReadFile(filepath.Join(root, ".lds", "manifest.yaml")); strings.Contains(string(data), "path: engineering/decisions/0001-use-go.md") || strings.Contains(string(data), "path: engineering/specs/login.md") {
		t.Fatalf("the manifest has an entry for an extracted page:\n%s", data)
	}

	// check finds no index problem, and init is current.
	c := runFrom(t, root, env, "check")
	if strings.Contains(c.stdout, "index.") {
		t.Fatalf("check reports an index finding:\n%s", c.stdout)
	}
	if i := runFrom(t, root, env, "init"); i.exitCode != 0 || i.stdout != "lds init: already current\n" {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q", i.exitCode, i.stdout, i.stderr)
	}

	// A second run is current.
	again := runFrom(t, root, env, "shape", "extract")
	if again.exitCode != 0 || again.stdout != "lds shape extract: already current\n" || again.stderr != "" {
		t.Fatalf("extract again: exit=%d stdout=%q stderr=%q", again.exitCode, again.stdout, again.stderr)
	}
	j := runFrom(t, root, env, "shape", "extract", "--json")
	var p shapeExtractPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil || j.exitCode != 0 {
		t.Fatalf("extract --json: exit=%d err=%v stdout=%q", j.exitCode, err, j.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || len(p.Targets) != 2 || p.Targets[0].ID != "use-go" || p.Targets[0].State != "current" ||
		len(p.Targets[0].SHA256) != 64 || p.Targets[0].Lines != 4 || p.Readmes == nil || len(p.Readmes) != 0 || p.Manifest != "unchanged" {
		t.Fatalf("payload = %+v", p)
	}

	// A changed target: exit 3, and nothing changes.
	initWrite(t, root, "engineering/specs/login.md", "# Login\n\nReshaped.\n")
	x := runFrom(t, root, env, "shape", "extract")
	if x.exitCode != 3 || x.stdout != "" || !strings.HasPrefix(x.stderr, "lds: shape extract: engineering/specs/login.md exists with other bytes") {
		t.Fatalf("changed: exit=%d stdout=%q stderr=%q", x.exitCode, x.stdout, x.stderr)
	}
	xj := runFrom(t, root, env, "shape", "extract", "--json")
	if e := parseErrorEnvelope(t, xj.stderr); xj.exitCode != 3 || xj.stdout != "" || e.Error.Code != "refusal.target-exists" {
		t.Fatalf("changed --json: exit=%d stdout=%q error=%+v", xj.exitCode, xj.stdout, e.Error)
	}
}

func TestShapeExtract_Findings(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "notes.md", "# Notes\nUse Go.\n")
	if r := runFrom(t, root, env, "shape", "scan", "notes.md"); r.exitCode != 0 {
		t.Fatalf("scan: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	shapeEntries(t, root, `entries:
  - id: use-go
    from:
      - {file: notes.md, lines: 2}
    to: engineering/specs/use-go.md
    confidence: high
    reason: a test`, "excluded: []")

	// The same output as validate, and nothing written.
	v := runFrom(t, root, env, "shape", "validate")
	r := runFrom(t, root, env, "shape", "extract")
	if r.exitCode != 1 || v.exitCode != 1 || r.stdout != v.stdout || !strings.Contains(r.stdout, "shape.gap") ||
		r.stderr != "lds: shape extract: 1 error finding(s) reported; see above\n" {
		t.Fatalf("extract: exit=%d stdout=%q stderr=%q; validate stdout=%q", r.exitCode, r.stdout, r.stderr, v.stdout)
	}
	if _, err := os.Stat(filepath.Join(root, "engineering", "specs", "use-go.md")); !os.IsNotExist(err) {
		t.Fatalf("a run with a finding wrote the page: %v", err)
	}
	j := runFrom(t, root, env, "shape", "extract", "--json")
	var p shapeValidatePayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil || j.exitCode != 1 || len(p.Findings) != 1 || p.Findings[0].Code != "shape.gap" {
		t.Fatalf("extract --json: exit=%d err=%v stdout=%q", j.exitCode, err, j.stdout)
	}
	if e := parseErrorEnvelope(t, j.stderr); e.Error.Code != "shape.findings-present" {
		t.Fatalf("code = %q", e.Error.Code)
	}
}

type shapeClosePayload struct {
	SchemaVersion   int      `json:"schemaVersion"`
	Root            string   `json:"root"`
	Deleted         []string `json:"deleted"`
	ManifestEntries []string `json:"manifestEntries"`
	Readmes         []struct {
		Path   string   `json:"path"`
		Status string   `json:"status"`
		Pages  []string `json:"pages"`
	} `json:"readmes"`
	Workspace string `json:"workspace"`
	Links     []struct {
		Page   string `json:"page"`
		Line   int    `json:"line"`
		Source string `json:"source"`
	} `json:"links"`
}

// TestShapeClose walks the whole route: init, a source, scan, entries,
// extract, close and check.
func TestShapeClose(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "engineering/specs/notes.md", "# Notes\n\n## Decision\nUse Go.\n\n## Login\nA user logs in.\n")
	if r := runFrom(t, root, env, "shape", "scan", "engineering/specs/notes.md"); r.exitCode != 0 {
		t.Fatalf("scan: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	shapeEntries(t, root, `entries:
  - id: use-go
    from:
      - {file: engineering/specs/notes.md, lines: 3-4}
    to: engineering/decisions/0001-use-go.md
    title: Use Go
    confidence: high
    reason: chooses a language
  - id: login
    from:
      - {file: engineering/specs/notes.md, lines: 6-7}
    to: engineering/specs/login.md
    confidence: medium
    reason: describes a feature`, `excluded:
  - {file: engineering/specs/notes.md, lines: 1, reason: the old title}`)

	// close before extract: exit 3, nothing deleted.
	early := runFrom(t, root, env, "shape", "close")
	if early.exitCode != 3 || early.stdout != "" || !strings.Contains(early.stderr, "run lds shape extract first") {
		t.Fatalf("close before extract: exit=%d stdout=%q stderr=%q", early.exitCode, early.stdout, early.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "engineering", "specs", "notes.md")); err != nil {
		t.Fatalf("a refused close deleted the source: %v", err)
	}

	if r := runFrom(t, root, env, "shape", "extract"); r.exitCode != 0 {
		t.Fatalf("extract: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	// A reshaped page that links the source.
	initWrite(t, root, "engineering/decisions/0001-use-go.md", "# Use Go\n\nUse Go, as the [notes](../specs/notes.md) say.\n")
	if c := runFrom(t, root, env, "check"); strings.Contains(c.stdout, "link.broken") || strings.Contains(c.stdout, "index.") {
		t.Fatalf("check before close: exit=%d stdout=%q", c.exitCode, c.stdout)
	}

	r := runFrom(t, root, env, "shape", "close")
	want := "deleted engineering/specs/notes.md\nupdated engineering/specs/README.md\ndeleted .lds/shape/manifest.yaml\nremoved .lds/shape/\n"
	if r.exitCode != 0 || r.stdout != want ||
		r.stderr != "lds: shape close: engineering/decisions/0001-use-go.md:3: links to deleted engineering/specs/notes.md\n" {
		t.Fatalf("close: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	for _, rel := range []string{"engineering/specs/notes.md", ".lds/shape"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("%s is still there: %v", rel, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(root, "engineering", "specs", "README.md")); strings.Contains(string(data), "notes.md") {
		t.Fatalf("the README still links the source:\n%s", data)
	}

	// check reports the link to the deleted source, and no index problem.
	c := runFrom(t, root, env, "check")
	if c.exitCode != 1 || !strings.Contains(c.stdout, "engineering/decisions/0001-use-go.md:3: error: link.broken:") || strings.Contains(c.stdout, "index.") {
		t.Fatalf("check after close: exit=%d stdout=%q", c.exitCode, c.stdout)
	}
	if i := runFrom(t, root, env, "init"); i.exitCode != 0 || i.stdout != "lds init: already current\n" {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q", i.exitCode, i.stdout, i.stderr)
	}

	// A second close has no shape manifest.
	again := runFrom(t, root, env, "shape", "close", "--json")
	if e := parseErrorEnvelope(t, again.stderr); again.exitCode != 1 || again.stdout != "" || e.Error.Code != "not-found.shape-manifest" {
		t.Fatalf("close again: exit=%d stdout=%q error=%+v", again.exitCode, again.stdout, e.Error)
	}
}

// TestShapeClose_JSON checks the JSON payload, and a refusal on a
// finding.
func TestShapeClose_JSON(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	initWrite(t, root, "notes.md", "# Notes\nUse Go.\n")
	if r := runFrom(t, root, env, "shape", "scan", "notes.md"); r.exitCode != 0 {
		t.Fatalf("scan: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	shapeEntries(t, root, `entries:
  - id: use-go
    from:
      - {file: notes.md, lines: 1-2}
    to: engineering/specs/use-go.md
    confidence: high
    reason: a test`, "excluded: []")
	const page = "engineering/specs/use-go.md"
	initWrite(t, root, page, "# Notes\nUse No.\n")
	blocked := runFrom(t, root, env, "shape", "close", "--json")
	if blocked.exitCode != 3 || blocked.stdout != "" || parseErrorEnvelope(t, blocked.stderr).Error.Code != "refusal.shape-open" || !strings.Contains(blocked.stderr, page) {
		t.Fatalf("collision: %+v", blocked)
	}
	initWrite(t, root, page, "# Notes\nUse Go.\n")
	if r := runFrom(t, root, env, "shape", "extract"); r.exitCode != 0 {
		t.Fatalf("extract: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	initWrite(t, root, page, "# Notes\n\nUse Go.\n")
	if r := runFrom(t, root, env, "shape", "validate", "--json"); r.exitCode != 0 || !strings.Contains(r.stdout, `"baseline":"verified"`) {
		t.Fatalf("verify: %+v", r)
	}

	// A source edited after scan: the validate output, exit 3.
	initWrite(t, root, "notes.md", "# Notes\nUse Go.\nLate.\n")
	v := runFrom(t, root, env, "shape", "validate")
	f := runFrom(t, root, env, "shape", "close")
	if f.exitCode != 3 || f.stdout != v.stdout || !strings.Contains(f.stdout, "shape.source-stale") ||
		!strings.Contains(f.stderr, "notes.md changed after lds shape scan, and deleting it would lose its changes") {
		t.Fatalf("stale: exit=%d stdout=%q stderr=%q", f.exitCode, f.stdout, f.stderr)
	}
	fj := runFrom(t, root, env, "shape", "close", "--json")
	var vp shapeValidatePayload
	if err := json.Unmarshal([]byte(fj.stdout), &vp); err != nil || fj.exitCode != 3 || len(vp.Findings) != 1 {
		t.Fatalf("stale --json: exit=%d err=%v stdout=%q", fj.exitCode, err, fj.stdout)
	}
	if e := parseErrorEnvelope(t, fj.stderr); e.Error.Code != "refusal.shape-open" {
		t.Fatalf("code = %q", e.Error.Code)
	}

	initWrite(t, root, "notes.md", "# Notes\nUse Go.\n")
	j := runFrom(t, root, env, "shape", "close", "--json")
	var p shapeClosePayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil || j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("close --json: exit=%d err=%v stdout=%q stderr=%q", j.exitCode, err, j.stdout, j.stderr)
	}
	if p.SchemaVersion != 1 || p.Root != root || len(p.Deleted) != 1 || p.Deleted[0] != "notes.md" ||
		p.ManifestEntries == nil || len(p.ManifestEntries) != 0 || len(p.Readmes) != 1 || p.Readmes[0].Status != "none" ||
		p.Workspace != "removed" || p.Links == nil || len(p.Links) != 0 {
		t.Fatalf("payload = %+v", p)
	}
}
