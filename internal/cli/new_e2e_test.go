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
		Path   string `json:"path"`
		Status string `json:"status"`
	} `json:"readme"`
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
	if r.exitCode != 0 || r.stdout != "created engineering/decisions/0001-use-sqlite.md\n" || r.stderr != "" {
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
		p.Readme.Path != "" || p.Readme.Status != "none" || p.Manifest != "updated" {
		t.Fatalf("payload = %+v", p)
	}

	// -v names the root on stderr.
	v := runFrom(t, root, env, "new", "guide", "Send logs to a file", "-v")
	if v.exitCode != 0 || v.stdout != "created docs/guides/send-logs-to-a-file.md\n" || v.stderr != "new: project root "+root+"\n" {
		t.Fatalf("new -v: exit=%d stdout=%q stderr=%q", v.exitCode, v.stdout, v.stderr)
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
			name: "appendix", args: []string{"new", "appendix", "login", "Detail"}, exit: 1, code: "validation.kind",
			msg: "lds: new: lds new does not make the appendix kind yet",
		},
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
