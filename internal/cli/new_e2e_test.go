package cli_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type newPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Kind          string `json:"kind"`
	Template      string `json:"template"`
	Source        string `json:"source"`
	Created       struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"created"`
	Readme struct {
		Path    string  `json:"path"`
		Status  string  `json:"status"`
		Warning *string `json:"warning"`
	} `json:"readme"`
	Parent *struct {
		Path   string `json:"path"`
		Status string `json:"status"`
	} `json:"parent"`
	Manifest string `json:"manifest"`
}

// newProject runs `lds init` in a new folder and returns the folder.
func newProject(t *testing.T, env []string) string {
	t.Helper()
	root := initRoot(t)
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
		t.Fatalf("setup init: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	return root
}

func TestNew_Created(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Human mode, from a folder below the root: new finds the root.
	r := runFrom(t, filepath.Join(root, "sub"), env, "new", "decision", "Use SQLite", "--date", "2026-12-10")
	if r.exitCode != 0 || r.stdout != "created engineering/decisions/0001-use-sqlite.md\nupdated engineering/decisions/README.md\n" || r.stderr != "" {
		t.Fatalf("new: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	page, err := os.ReadFile(filepath.Join(root, "engineering", "decisions", "0001-use-sqlite.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(page), "# ADR-0001: Use SQLite\n\n**Status**: proposed\n\n**Date**: 2026-12-10\n") {
		t.Fatalf("page:\n%s", page)
	}

	// --json.
	j := runFrom(t, root, env, "new", "spec", "Login", "--template", "spec-rfc", "--json")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("new --json: exit=%d stderr=%q", j.exitCode, j.stderr)
	}
	var p newPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	data, err := os.ReadFile(filepath.Join(root, "engineering", "specs", "login.md"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if p.SchemaVersion != 1 || p.Root != root || p.Kind != "spec" || p.Template != "spec-rfc" || p.Source != "embedded" ||
		p.Created.Path != "engineering/specs/login.md" || p.Created.SHA256 != hex.EncodeToString(sum[:]) ||
		p.Readme.Path != "engineering/specs/README.md" || p.Readme.Status != "updated" || p.Readme.Warning != nil || p.Parent != nil || p.Manifest != "updated" ||
		strings.Contains(j.stdout, `"readmes"`) {
		t.Fatalf("payload = %+v", p)
	}

	// -v names the root on stderr.
	v := runFrom(t, root, env, "new", "guide", "Send logs to a file", "-v")
	if v.exitCode != 0 || v.stdout != "created docs/guides/send-logs-to-a-file.md\nupdated docs/README.md\ncreated docs/guides/README.md\n" || v.stderr != "new: project root "+root+"\n" {
		t.Fatalf("new -v: exit=%d stdout=%q stderr=%q", v.exitCode, v.stdout, v.stderr)
	}

	// The root README is in no index.
	rd := runFrom(t, root, env, "new", "readme", "Demo", "--json")
	var rp newPayload
	if err := json.Unmarshal([]byte(rd.stdout), &rp); err != nil || rd.exitCode != 0 {
		t.Fatalf("new readme: exit=%d stdout=%q stderr=%q", rd.exitCode, rd.stdout, rd.stderr)
	}
	if rp.Readme.Path != "" || rp.Readme.Status != "none" || rp.Readme.Warning != nil {
		t.Fatalf("readme = %+v", rp.Readme)
	}
}

func TestNew_UserIndexProtection(t *testing.T) {
	for _, edited := range [][]string{{"docs/README.md"}, {"docs/guides/README.md"}, {"docs/README.md", "docs/guides/README.md"}} {
		t.Run(strings.Join(edited, "+"), func(t *testing.T) {
			env := initEnv(t)
			root := initRoot(t)
			initWrite(t, root, ".lds/assets/templates/readme-user-type.md", "# Our index\n\n{{index}}\n")
			if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
				t.Fatalf("init: %s", r.stderr)
			}
			// The first guide creates docs/guides/README.md, so that it has
			// a manifest entry before the test edits it.
			if r := runFrom(t, root, env, "new", "guide", "Seed"); r.exitCode != 0 {
				t.Fatalf("seed: %s", r.stderr)
			}
			for _, rel := range edited {
				initWrite(t, root, rel, "# Kept\n\nA local note.\n")
			}
			r := runFrom(t, root, env, "new", "guide", "Save logs", "--json")
			if r.exitCode != 0 {
				t.Fatalf("new: %s", r.stderr)
			}
			var p struct {
				SchemaVersion int
				Readme        struct{ Path, Status string }
				Readmes       []struct{ Path, Status, Warning string }
			}
			if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
				t.Fatal(err)
			}
			if p.SchemaVersion != 1 || p.Readme.Path != "docs/README.md" || len(p.Readmes) != 2 {
				t.Fatalf("payload = %+v", p)
			}
			for _, idx := range p.Readmes {
				data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(idx.Path)))
				if err != nil {
					t.Fatal(err)
				}
				kept := false
				for _, rel := range edited {
					kept = kept || rel == idx.Path
				}
				if kept {
					if idx.Status != "kept-modified" || idx.Warning == "" || string(data) != "# Kept\n\nA local note.\n" {
						t.Fatalf("modified index changed: %+v, %s", idx, data)
					}
				} else if idx.Status != "updated" || !strings.Contains(string(data), "save-logs.md") {
					t.Fatalf("managed index not updated: %+v, %s", idx, data)
				}
			}
			// Text output must surface every kept index, not only the root.
			text := runFrom(t, root, env, "new", "guide", "More logs")
			if text.exitCode != 0 {
				t.Fatalf("new: %s", text.stderr)
			}
			for _, rel := range edited {
				if !strings.Contains(text.stderr, "lds: new: kept "+rel+":") {
					t.Fatalf("missing warning for %s: %s", rel, text.stderr)
				}
			}
		})
	}
}

// TestNew_KeptReadme checks a hand-edited README: new creates the page,
// keeps the README, warns on stderr, and exits 0.
func TestNew_KeptReadme(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	readme := filepath.Join(root, "engineering", "specs", "README.md")
	f, err := os.OpenFile(readme, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\nA person's note.\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}

	r := runFrom(t, root, env, "new", "spec", "Login")
	warning := "kept engineering/specs/README.md: it differs from its manifest entry; link engineering/specs/login.md by hand"
	if r.exitCode != 0 || r.stdout != "created engineering/specs/login.md\n" || r.stderr != "lds: new: "+warning+"\n" {
		t.Fatalf("new: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	after, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("the README changed")
	}

	j := runFrom(t, root, env, "new", "spec", "Logout", "--json")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("new --json: exit=%d stderr=%q", j.exitCode, j.stderr)
	}
	var p newPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	wantWarning := "kept engineering/specs/README.md: it differs from its manifest entry; link engineering/specs/logout.md by hand"
	if p.Readme.Path != "engineering/specs/README.md" || p.Readme.Status != "kept-modified" || p.Readme.Warning == nil || *p.Readme.Warning != wantWarning {
		t.Fatalf("readme = %+v", p.Readme)
	}
}

func TestNew_Failures(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	if r := runFrom(t, root, env, "new", "spec", "Login"); r.exitCode != 0 {
		t.Fatalf("setup new: exit=%d stderr=%q", r.exitCode, r.stderr)
	}

	tests := []struct {
		name string
		args []string
		exit int
		code string
		msg  string
	}{
		{
			name: "unknown kind", args: []string{"new", "adr", "X"}, exit: 1, code: "validation.kind",
			msg: `lds: new: unknown kind "adr"; choose one of: decision,`,
		},
		{
			name: "appendix of a missing page", args: []string{"new", "appendix", "engineering/specs/nope.md", "Detail"}, exit: 1, code: "not-found.page",
			msg: "lds: new: engineering/specs/nope.md does not exist",
		},
		{
			name: "appendix of a README", args: []string{"new", "appendix", "engineering/specs/README.md", "Detail"}, exit: 3, code: "refusal.appendix-parent",
			msg: "lds: new: engineering/specs/README.md is a folder's README index",
		},
		{
			name: "appendix --template", args: []string{"new", "appendix", "engineering/specs/login.md", "Detail", "--template", "appendix"}, exit: 1,
			code: "validation.selection", msg: "lds: new: --template does not apply to kind appendix: its one template is appendix",
		},
		{name: "appendix with two arguments", args: []string{"new", "appendix", "Detail"}, exit: 2},
		{
			name: "bad title", args: []string{"new", "spec", "a\nb"}, exit: 1, code: "validation.title",
			msg: `lds: new: title "a\nb" holds the control character U+000A; a title is one line`,
		},
		{
			name: "bad --date", args: []string{"new", "spec", "Logout", "--date", "tomorrow"}, exit: 1, code: "validation.date",
			msg: `lds: new: --date "tomorrow" is not a date in the form YYYY-MM-DD`,
		},
		{
			name: "bad --template", args: []string{"new", "spec", "Logout", "--template", "nope"}, exit: 1, code: "validation.selection",
			msg: `lds: new: --template "nope" is not a template for layer specs; choose one of: spec-feature, spec-rfc`,
		},
		{
			name: "page exists", args: []string{"new", "spec", "Login"}, exit: 3, code: "refusal.page-exists",
			msg: "lds: new: engineering/specs/login.md exists; lds new never changes a page that exists",
		},
		{
			name: "skipped layer", args: []string{"new", "behavior", "Login"}, exit: 3, code: "refusal.layer-skipped",
			msg: "lds: new: layer behaviors is skip in .lds/config.yaml",
		},
		{name: "one argument", args: []string{"new", "spec"}, exit: 2},
		{name: "three arguments", args: []string{"new", "spec", "a", "b"}, exit: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := runFrom(t, root, env, tt.args...)
			if text.exitCode != tt.exit || text.stdout != "" || !strings.HasPrefix(text.stderr, "lds: ") || !strings.Contains(text.stderr, tt.msg) {
				t.Fatalf("text: exit=%d stdout=%q stderr=%q; want %d, empty stdout, %q", text.exitCode, text.stdout, text.stderr, tt.exit, tt.msg)
			}
			if tt.code == "" {
				return
			}
			j := runFrom(t, root, env, append(tt.args, "--json")...)
			if j.exitCode != tt.exit || j.stdout != "" {
				t.Fatalf("json: exit=%d stdout=%q", j.exitCode, j.stdout)
			}
			e := parseErrorEnvelope(t, j.stderr)
			if e.Error.Code != tt.code || !strings.Contains("lds: new: "+e.Error.Message, tt.msg) {
				t.Fatalf("json error = %+v, want %s with %q", e.Error, tt.code, tt.msg)
			}
		})
	}
}

// TestNew_Appendix makes two appendices, from subfolders with relative
// page paths, and refuses an ADR as a parent.
func TestNew_Appendix(t *testing.T) {
	env := initEnv(t)
	root := newProject(t, env)
	for _, args := range [][]string{{"new", "reference", "CLI"}, {"new", "spec", "Login"}, {"new", "decision", "Use Go"}} {
		if r := runFrom(t, root, env, args...); r.exitCode != 0 {
			t.Fatalf("setup %v: exit=%d stderr=%q", args, r.exitCode, r.stderr)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Human mode, from the parent's folder.
	r := runFrom(t, filepath.Join(root, "engineering", "reference"), env, "new", "appendix", "cli.md", "Error catalog", "--date", "2026-12-10")
	if r.exitCode != 0 || r.stderr != "" ||
		r.stdout != "created engineering/reference/appendices/cli/error-catalog.md\nupdated engineering/reference/cli.md\n" {
		t.Fatalf("new appendix: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	page, err := os.ReadFile(filepath.Join(root, "engineering", "reference", "appendices", "cli", "error-catalog.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(page), "# Error catalog\n\n> **Parent**: [CLI](../../cli.md)\n\n**Date**: 2026-12-10\n") {
		t.Fatalf("appendix:\n%s", page)
	}
	parent, err := os.ReadFile(filepath.Join(root, "engineering", "reference", "cli.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(parent), "## Appendices\n\n- [Error catalog](appendices/cli/error-catalog.md)\n\n<!-- lds: ") {
		t.Fatalf("parent:\n%s", parent)
	}

	// --json, from another folder below the root.
	j := runFrom(t, filepath.Join(root, "sub"), env, "new", "appendix", "../engineering/specs/login.md", "Examples", "--json")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("new appendix --json: exit=%d stdout=%q stderr=%q", j.exitCode, j.stdout, j.stderr)
	}
	var p newPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	data, err := os.ReadFile(filepath.Join(root, "engineering", "specs", "appendices", "login", "examples.md"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if p.SchemaVersion != 1 || p.Root != root || p.Kind != "appendix" || p.Template != "appendix" || p.Source != "embedded" ||
		p.Created.Path != "engineering/specs/appendices/login/examples.md" || p.Created.SHA256 != hex.EncodeToString(sum[:]) ||
		p.Readme.Path != "" || p.Readme.Status != "none" || p.Readme.Warning != nil ||
		p.Parent == nil || p.Parent.Path != "engineering/specs/login.md" || p.Parent.Status != "updated" || p.Manifest != "updated" {
		t.Fatalf("payload = %+v, parent %+v", p, p.Parent)
	}

	// check finds no appendix, link or index problem.
	c := runFrom(t, root, env, "check")
	if !strings.Contains(c.stdout, "engineering/specs/appendices/login/examples.md:7: error: content.guidance") {
		t.Fatalf("check does not report the appendix's guidance:\n%s", c.stdout)
	}
	for _, code := range []string{"appendix.", "link.", "index."} {
		if strings.Contains(c.stdout, code) {
			t.Fatalf("check reports %s:\n%s", code, c.stdout)
		}
	}

	// An ADR takes no appendices: exit 3, and nothing changes.
	text := runFrom(t, root, env, "new", "appendix", "engineering/decisions/0001-use-go.md", "Detail")
	if text.exitCode != 3 || text.stdout != "" ||
		text.stderr != "lds: new: engineering/decisions/0001-use-go.md is an ADR, and ADRs never take appendices; put the detail in the ADR, or in a page of another layer\n" {
		t.Fatalf("ADR parent: exit=%d stdout=%q stderr=%q", text.exitCode, text.stdout, text.stderr)
	}
	js := runFrom(t, root, env, "new", "appendix", "engineering/decisions/0001-use-go.md", "Detail", "--json")
	if e := parseErrorEnvelope(t, js.stderr); js.exitCode != 3 || js.stdout != "" || e.Error.Code != "refusal.appendix-parent" {
		t.Fatalf("ADR parent --json: exit=%d stdout=%q error=%+v", js.exitCode, js.stdout, e.Error)
	}
	if _, err := os.Stat(filepath.Join(root, "engineering", "decisions", "appendices")); !os.IsNotExist(err) {
		t.Fatalf("the refused run made a folder: %v", err)
	}
}
