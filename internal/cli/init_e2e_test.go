package cli_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type initPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Status        string `json:"status"`
	Config        string `json:"config"`
	Ignore        string `json:"ignore"`
	Created       []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"created"`
	Kept     []string `json:"kept"`
	Manifest string   `json:"manifest"`
}

// initRoot returns a new, empty, symlink-free folder.
func initRoot(t *testing.T) string {
	t.Helper()
	return canonicalPath(t, t.TempDir())
}

// initEnv points the user asset layer at an empty folder.
func initEnv(t *testing.T) []string {
	t.Helper()
	return []string{"XDG_CONFIG_HOME=" + t.TempDir()}
}

func initWrite(t *testing.T, root, rel, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

var initFresh = []string{
	".lds/config.yaml",
	".lds/.gitignore",
	"docs/README.md",
	"engineering/README.md",
	"engineering/architecture/README.md",
	"engineering/decisions/README.md",
	"engineering/implementation/README.md",
	"engineering/product/README.md",
	"engineering/reference/README.md",
	"engineering/specs/README.md",
	".lds/manifest.yaml",
}

func TestInit_CreatedThenCurrent(t *testing.T) {
	root := initRoot(t)
	env := initEnv(t)

	r := runFrom(t, root, env, "init")
	var want strings.Builder
	for _, p := range initFresh {
		want.WriteString("created " + p + "\n")
	}
	if r.exitCode != 0 || r.stdout != want.String() || r.stderr != "" {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q; want 0 and\n%s", r.exitCode, r.stdout, r.stderr, want.String())
	}

	// A fresh init passes check with no finding.
	c := runFrom(t, root, env, "check")
	if c.exitCode != 0 || c.stdout != "" {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q", c.exitCode, c.stdout, c.stderr)
	}

	again := runFrom(t, root, env, "init")
	if again.exitCode != 0 || again.stdout != "lds init: already current\n" || again.stderr != "" {
		t.Fatalf("rerun: exit=%d stdout=%q stderr=%q", again.exitCode, again.stdout, again.stderr)
	}

	v := runFrom(t, root, env, "init", "-v")
	wantErr := "init: project root " + root + "\n"
	// The kept READMEs: initFresh less the config, the ignore file and
	// the manifest.
	for _, p := range initFresh[2 : len(initFresh)-1] {
		wantErr += "kept " + p + "\n"
	}
	if v.exitCode != 0 || v.stdout != "lds init: already current\n" || v.stderr != wantErr {
		t.Fatalf("rerun -v: exit=%d stdout=%q stderr=%q; want stderr %q", v.exitCode, v.stdout, v.stderr, wantErr)
	}

	j := runFrom(t, root, env, "init", "--json", "-v")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("rerun --json: exit=%d stderr=%q", j.exitCode, j.stderr)
	}
	var p initPayload
	if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Status != "current" || p.Config != "current" || p.Ignore != "current" || p.Manifest != "current" ||
		p.Created == nil || len(p.Created) != 0 || !slices.Equal(p.Kept, initFresh[2:len(initFresh)-1]) {
		t.Fatalf("payload = %+v", p)
	}
}

func TestInit_JSONCreated(t *testing.T) {
	root := initRoot(t)
	r := runFrom(t, t.TempDir(), initEnv(t), "--project-root", root, "init", "--json", "--no-user-track")
	if r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	var p initPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("stdout is not one JSON value: %v; %q", err, r.stdout)
	}
	if p.SchemaVersion != 1 || p.Root != root || p.Status != "created" || p.Config != "created" || p.Manifest != "created" || p.Kept == nil || len(p.Kept) != 0 {
		t.Fatalf("payload = %+v", p)
	}
	var paths []string
	for _, c := range p.Created {
		paths = append(paths, c.Path)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(c.Path)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if c.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: sha256 %s does not match the file", c.Path, c.SHA256)
		}
	}
	want := slices.DeleteFunc(slices.Clone(initFresh), func(s string) bool { return strings.HasPrefix(s, "docs/") })
	if !slices.Equal(paths, want) {
		t.Fatalf("created %q, want %q", paths, want)
	}
	if _, err := os.Stat(filepath.Join(root, "docs")); !os.IsNotExist(err) {
		t.Fatalf("docs/ exists with --no-user-track: %v", err)
	}
}

func TestInit_Failures(t *testing.T) {
	// A project with a config, for the refusals that need one.
	project := initRoot(t)
	if r := runFrom(t, project, initEnv(t), "init"); r.exitCode != 0 {
		t.Fatalf("setup init: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	configFile := filepath.Join(project, ".lds", "config.yaml")
	if err := os.MkdirAll(filepath.Join(project, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	badConfig := initRoot(t)
	initWrite(t, badConfig, ".lds/config.yaml", "version: 1\n")
	badManifest := initRoot(t)
	initWrite(t, badManifest, ".lds/manifest.yaml", "nope: 1\n")
	badTemplate := initRoot(t)
	initWrite(t, badTemplate, ".lds/assets/templates/readme-specs.md", "# Specs\n\n{{owner}}\n")
	linked := initRoot(t)
	symlinks := os.Symlink(t.TempDir(), filepath.Join(linked, "engineering")) == nil

	tests := []struct {
		name string
		dir  string
		args []string
		exit int
		code string
		msg  string
		skip bool
	}{
		{
			name: "malformed --layer", dir: initRoot(t), args: []string{"init", "--layer", "specs"}, exit: 1, code: "validation.selection",
			msg: `lds: init: --layer "specs": want <layer>=<template> or <layer>=skip`,
		},
		{
			name: "unknown template", dir: initRoot(t), args: []string{"init", "--layer", "specs=nope"}, exit: 1, code: "validation.selection",
			msg: `lds: init: --layer "specs=nope": "nope" is not a template for layer specs; choose one of: spec-feature, spec-rfc, or skip`,
		},
		{
			name: "--user with --no-user-track", dir: initRoot(t), args: []string{"init", "--user", "site", "--no-user-track"}, exit: 1, code: "validation.selection",
			msg: "lds: init: --user and --no-user-track do not go together",
		},
		{
			name: "invalid config", dir: badConfig, args: []string{"init"}, exit: 1, code: "validation.config",
			msg: "lds: init: " + filepath.Join(badConfig, ".lds", "config.yaml") + `: missing key "tracks"`,
		},
		{
			name: "invalid manifest", dir: badManifest, args: []string{"init"}, exit: 1, code: "validation.manifest",
			msg: "lds: init: " + filepath.Join(badManifest, ".lds", "manifest.yaml") + ": not a valid manifest",
		},
		{
			name: "override template with an unknown placeholder", dir: badTemplate, args: []string{"init"}, exit: 1, code: "validation.template",
			msg: "lds: init: templates/readme-specs.md (" + filepath.Join(badTemplate, ".lds", "assets", "templates", "readme-specs.md") + "): lds init has no value for {{owner}}; this README takes {{index}}",
		},
		{
			name: "missing --project-root", dir: initRoot(t), args: []string{"--project-root", filepath.Join(project, "nope"), "init"}, exit: 1, code: "not-found.project-root",
			msg: "lds: init: --project-root " + filepath.Join(project, "nope") + ": no such folder",
		},
		{
			name: "config differs on a layer", dir: project, args: []string{"init", "--layer", "specs=spec-rfc"}, exit: 3, code: "refusal.config-differs",
			msg: "lds: init: " + configFile + `: layers.specs is "spec-feature", but --layer gives "spec-rfc"; lds init never changes the config: edit the file, or drop the flag`,
		},
		{
			name: "config differs on a track", dir: project, args: []string{"init", "--engineering", "eng"}, exit: 3, code: "refusal.config-differs",
			msg: "lds: init: " + configFile + `: tracks.engineering is "engineering", but --engineering gives "eng"`,
		},
		{
			name: "nested project", dir: filepath.Join(project, "sub"), args: []string{"init"}, exit: 3, code: "refusal.nested-project",
			msg: "lds: init: " + filepath.Join(project, "sub") + " is inside the LDS project at " + project,
		},
		{
			name: "symlinked track root", dir: linked, args: []string{"init"}, exit: 3, code: "refusal.unsafe-path",
			msg: "lds: init: engineering is a symlink; lds init does not follow a symlink on a path that it writes", skip: !symlinks,
		},
		{name: "extra argument", dir: initRoot(t), args: []string{"init", "extra"}, exit: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skip {
				t.Skip("symlinks unavailable")
			}
			text := runFrom(t, tt.dir, initEnv(t), tt.args...)
			if text.exitCode != tt.exit || text.stdout != "" || !strings.HasPrefix(text.stderr, "lds: ") || !strings.Contains(text.stderr, tt.msg) {
				t.Fatalf("text: exit=%d stdout=%q stderr=%q; want %d, empty stdout, %q", text.exitCode, text.stdout, text.stderr, tt.exit, tt.msg)
			}
			if tt.code == "" {
				return
			}
			j := runFrom(t, tt.dir, initEnv(t), append(tt.args, "--json")...)
			if j.exitCode != tt.exit || j.stdout != "" {
				t.Fatalf("json: exit=%d stdout=%q", j.exitCode, j.stdout)
			}
			env := parseErrorEnvelope(t, j.stderr)
			if env.Error.Code != tt.code || !strings.Contains("lds: init: "+env.Error.Message, tt.msg) {
				t.Fatalf("json error = %+v, want %s with %q", env.Error, tt.code, tt.msg)
			}
		})
	}
}

// TestInit_PartialFailure checks the exit path of a write that fails
// partway: stdout stays empty, and the error names what was created.
func TestInit_PartialFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	root := initRoot(t)
	product := filepath.Join(root, "engineering", "product")
	if err := os.MkdirAll(product, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(product, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(product, 0o755) })

	r := runFrom(t, root, initEnv(t), "init", "--json")
	if r.exitCode != 4 || r.stdout != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q; want internal 4 and empty stdout", r.exitCode, r.stdout, r.stderr)
	}
	env := parseErrorEnvelope(t, r.stderr)
	if !strings.Contains(env.Error.Message, "permission denied") ||
		!strings.HasSuffix(env.Error.Message, "created before the failure: .lds/config.yaml, .lds/.gitignore, docs/README.md, engineering/README.md, engineering/architecture/README.md, engineering/decisions/README.md, engineering/implementation/README.md, .lds/manifest.yaml") {
		t.Fatalf("error = %+v", env.Error)
	}
}

// TestInit_NoTypeReadmeWithoutPages checks that a fresh init creates no
// README in an empty user type folder, and that new creates the type
// README with the first page and updates the user root README.
func TestInit_NoTypeReadmeWithoutPages(t *testing.T) {
	root := initRoot(t)
	env := initEnv(t)
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
		t.Fatalf("init: %s", r.stderr)
	}
	for _, f := range []string{"getting-started", "guides", "reference", "explanation"} {
		if _, err := os.Stat(filepath.Join(root, "docs", f, "README.md")); !os.IsNotExist(err) {
			t.Fatalf("docs/%s/README.md after a fresh init: err=%v", f, err)
		}
	}
	root1, err := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if err != nil || !strings.Contains(string(root1), "No pages yet.") {
		t.Fatalf("docs/README.md: err=%v\n%s", err, root1)
	}

	r := runFrom(t, root, env, "new", "guide", "Save logs")
	if r.exitCode != 0 || r.stdout != "created docs/guides/save-logs.md\nupdated docs/README.md\ncreated docs/guides/README.md\n" {
		t.Fatalf("new: exit=%d stdout=%q stderr=%q", r.exitCode, r.stdout, r.stderr)
	}
	typeIdx, err := os.ReadFile(filepath.Join(root, "docs", "guides", "README.md"))
	if err != nil || !strings.Contains(string(typeIdx), "(save-logs.md)") {
		t.Fatalf("docs/guides/README.md: err=%v\n%s", err, typeIdx)
	}
	rootIdx, err := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if err != nil || !strings.Contains(string(rootIdx), "guides/save-logs.md") {
		t.Fatalf("docs/README.md: err=%v\n%s", err, rootIdx)
	}
	if c := runFrom(t, root, env, "check"); strings.Contains(c.stdout, "index.") {
		t.Fatalf("check reports an index finding: %q", c.stdout)
	}
	if a := runFrom(t, root, env, "init"); a.stdout != "lds init: already current\n" {
		t.Fatalf("rerun: exit=%d stdout=%q", a.exitCode, a.stdout)
	}
}

// A type folder with only a subfolder gets its README from init, because
// lds check asks for one in that case (index.readme-missing).
func TestInit_TypeReadmeForSubfolder(t *testing.T) {
	env := initEnv(t)
	root := initRoot(t)
	initWrite(t, root, "docs/guides/images/a.png", "x")
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
		t.Fatalf("init: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "guides", "README.md")); err != nil {
		t.Fatalf("guides README: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "reference", "README.md")); !os.IsNotExist(err) {
		t.Fatalf("reference README: %v", err)
	}
	r := runFrom(t, root, env, "check")
	if strings.Contains(r.stdout, "index.readme-missing") {
		t.Fatalf("check: %q", r.stdout)
	}
}
