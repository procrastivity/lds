package cli_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates"
)

const shippedAsset = "templates/readme-decisions.md"

// assetFixture returns the absolute, symlink-free path of an asset fixture.
func assetFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "verbs", "asset", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// assetEnv points the user layer at xdg, so that no run reads this host's
// ~/.config/lds. Pass t.TempDir() for an empty user layer.
func assetEnv(xdg string) []string {
	return []string{"XDG_CONFIG_HOME=" + xdg}
}

type assetPayload struct {
	SchemaVersion int    `json:"schemaVersion"`
	Path          string `json:"path"`
	Source        string `json:"source"`
	File          string `json:"file"`
	SHA256        string `json:"sha256"`
	Content       string `json:"content"`
}

func TestAsset_Sources(t *testing.T) {
	embedded, err := rootassets.FS.ReadFile(shippedAsset)
	if err != nil {
		t.Fatal(err)
	}
	proj := assetFixture(t, "project")
	projFile := filepath.Join(proj, ".lds", "assets", "templates", "readme-decisions.md")
	projBytes, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatal(err)
	}
	xdg := t.TempDir()
	xdgFile := filepath.Join(xdg, "lds", "templates", "readme-decisions.md")
	if err := os.MkdirAll(filepath.Dir(xdgFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(xdgFile, []byte("user copy, no newline"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		dir     string
		xdg     string
		args    []string
		content string
		stderr  string
	}{
		{name: "embedded, no project", dir: t.TempDir(), xdg: t.TempDir(), content: string(embedded), stderr: "asset: " + shippedAsset + ": embedded\n"},
		{name: "project override by walk-up", dir: filepath.Join(proj, ".lds", "assets", "templates"), xdg: xdg, content: string(projBytes), stderr: "asset: " + shippedAsset + ": project " + projFile + "\n"},
		{name: "project override by --project-root", dir: t.TempDir(), xdg: t.TempDir(), args: []string{"--project-root", proj}, content: string(projBytes), stderr: "asset: " + shippedAsset + ": project " + projFile + "\n"},
		{name: "user override", dir: t.TempDir(), xdg: xdg, content: "user copy, no newline", stderr: "asset: " + shippedAsset + ": override " + xdgFile + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{}, tt.args...), "asset", shippedAsset)
			r := runFrom(t, tt.dir, assetEnv(tt.xdg), args...)
			if r.exitCode != 0 || r.stdout != tt.content || r.stderr != tt.stderr {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want 0, %q, %q", r.exitCode, r.stdout, r.stderr, tt.content, tt.stderr)
			}

			j := runFrom(t, tt.dir, assetEnv(tt.xdg), append(args, "--json")...)
			if j.exitCode != 0 || j.stderr != "" {
				t.Fatalf("json: exit=%d stderr=%q; want 0 and no stderr", j.exitCode, j.stderr)
			}
			var p assetPayload
			if err := json.Unmarshal([]byte(j.stdout), &p); err != nil {
				t.Fatalf("stdout is not one JSON value: %v; %q", err, j.stdout)
			}
			fields := strings.SplitN(strings.TrimSuffix(strings.TrimPrefix(tt.stderr, "asset: "+shippedAsset+": "), "\n"), " ", 2)
			wantFile := ""
			if len(fields) == 2 {
				wantFile = fields[1]
			}
			sum := sha256.Sum256([]byte(tt.content))
			want := assetPayload{1, shippedAsset, fields[0], wantFile, hex.EncodeToString(sum[:]), tt.content}
			if p != want {
				t.Fatalf("payload = %+v, want %+v", p, want)
			}
		})
	}
}

func TestAsset_Verbose(t *testing.T) {
	proj := assetFixture(t, "project")
	r := runFrom(t, proj, assetEnv(t.TempDir()), "asset", shippedAsset, "-v")
	if r.exitCode != 0 || !strings.HasPrefix(r.stderr, "asset: project root "+proj+"\n") {
		t.Fatalf("exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	r = runFrom(t, t.TempDir(), assetEnv(t.TempDir()), "asset", shippedAsset, "-v")
	if r.exitCode != 0 || r.stderr != "asset: no project root; the project copy is skipped\nasset: "+shippedAsset+": embedded\n" {
		t.Fatalf("exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	j := runFrom(t, proj, assetEnv(t.TempDir()), "asset", shippedAsset, "-v", "--json")
	if j.exitCode != 0 || j.stderr != "" {
		t.Fatalf("json -v: exit=%d stderr=%q; want no stderr", j.exitCode, j.stderr)
	}
}

func TestAsset_Failures(t *testing.T) {
	// A project whose override is a symlink: C5.5 refuses it.
	linked := t.TempDir()
	target := filepath.Join(linked, "elsewhere.md")
	if err := os.WriteFile(target, []byte("elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linked, ".lds", "assets", "templates", "readme-decisions.md")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	symlinks := os.Symlink(target, link) == nil

	tests := []struct {
		name string
		dir  string
		args []string
		exit int
		code string
		msg  string
		skip bool
	}{
		{name: "unknown name", dir: t.TempDir(), args: []string{"asset", "nope.md"}, exit: 1, code: "not-found.asset", msg: `no shipped asset named "nope.md"`},
		{name: "unknown name in a project", dir: assetFixture(t, "project"), args: []string{"asset", "nope.md"}, exit: 1, code: "not-found.asset", msg: `no shipped asset named "nope.md"`},
		{name: "parent name", dir: t.TempDir(), args: []string{"asset", "../x"}, exit: 3, code: "refusal.unsafe-asset", msg: `refusing asset "../x": invalid relative name "../x"`},
		{name: "symlinked project file", dir: linked, args: []string{"asset", shippedAsset}, exit: 3, code: "refusal.unsafe-asset", msg: `refusing asset "` + shippedAsset + `": project path "` + filepath.Join(canonicalPath(t, linked), ".lds", "assets", "templates", "readme-decisions.md") + `" is a symlink`, skip: !symlinks},
		{name: "--project-root without .lds", dir: assetFixture(t, "project"), args: []string{"--project-root", t.TempDir(), "asset", shippedAsset}, exit: 1, code: "not-found.project-root", msg: "--project-root "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skip {
				t.Skip("symlinks unavailable")
			}
			env := assetEnv(t.TempDir())
			text := runFrom(t, tt.dir, env, tt.args...)
			if text.exitCode != tt.exit || text.stdout != "" || !strings.HasPrefix(text.stderr, "lds: asset: ") || !strings.Contains(text.stderr, tt.msg) {
				t.Fatalf("text: exit=%d stdout=%q stderr=%q; want %d, empty stdout, a message with %q", text.exitCode, text.stdout, text.stderr, tt.exit, tt.msg)
			}
			j := runFrom(t, tt.dir, env, append(tt.args, "--json")...)
			if j.exitCode != tt.exit || j.stdout != "" {
				t.Fatalf("json: exit=%d stdout=%q", j.exitCode, j.stdout)
			}
			if got := parseErrorEnvelope(t, j.stderr); got.Error.Code != tt.code {
				t.Fatalf("json code = %q, want %q", got.Error.Code, tt.code)
			}
		})
	}
}

func TestAsset_Usage(t *testing.T) {
	for _, args := range [][]string{{"asset"}, {"asset", shippedAsset, "extra"}} {
		r := run(t, assetEnv(t.TempDir()), args...)
		if r.exitCode != 2 || r.stdout != "" {
			t.Fatalf("%v: exit=%d stdout=%q; want usage 2", args, r.exitCode, r.stdout)
		}
	}
}

// TestAsset_Guides pins the skill's mode guides: `lds asset guide/<mode>.md`
// prints the embedded guide (brief, decision 6).
func TestAsset_Guides(t *testing.T) {
	for _, name := range []string{"guide/create.md", "guide/shape.md", "guide/setup.md"} {
		embedded, err := rootassets.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		r := runFrom(t, t.TempDir(), assetEnv(t.TempDir()), "asset", name)
		if r.exitCode != 0 || r.stdout != string(embedded) || r.stderr != "asset: "+name+": embedded\n" {
			t.Fatalf("%s: exit=%d stdout=%q stderr=%q", name, r.exitCode, r.stdout, r.stderr)
		}
		if !strings.HasPrefix(r.stdout, "# lds guide: ") {
			t.Fatalf("%s: stdout does not start with the guide title: %q", name, r.stdout)
		}
	}
}

func canonicalPath(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAssetExport_RawDefaultsAndCreateOnly(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			root, xdg := initRoot(t), t.TempDir()
			env := assetEnv(xdg)
			if scope == "project" {
				initWrite(t, root, ".lds/assets/guide/create.md", "project override")
			}
			// A user override must not become a project export's source.
			if scope == "project" {
				initWrite(t, xdg, "lds/"+shippedAsset, "user override")
			}
			dest := filepath.Join(root, ".lds/assets", shippedAsset)
			manifest := filepath.Join(root, project.ManifestFile)
			if scope == "user" {
				dest = filepath.Join(xdg, "lds", shippedAsset)
				manifest = filepath.Join(xdg, "lds/manifest.yaml")
			}
			args := []string{"asset", "export", shippedAsset, "--scope", scope, "--json"}
			r := runFrom(t, root, env, args...)
			if r.exitCode != 0 || r.stderr != "" {
				t.Fatalf("export: %+v", r)
			}
			raw, err := rootassets.FS.ReadFile(shippedAsset)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(dest)
			if err != nil || string(got) != string(raw) || !strings.Contains(string(got), "{{index}}") {
				t.Fatalf("export substituted or used an override: %q, %v", got, err)
			}
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			m, err := project.ParseManifest(manifest, before)
			if err != nil || len(m.Files) != 1 {
				t.Fatalf("manifest: %+v, %v", m, err)
			}
			e := m.Files[0]
			sum := sha256.Sum256(raw)
			if e.Asset != shippedAsset || e.Template != "sha256:"+hex.EncodeToString(sum[:]) || e.Rendered != e.Template || len(e.Vars) != 0 {
				t.Fatalf("raw export entry: %+v", e)
			}
			// Both an identical file and a hand-edited one must refuse.
			for _, content := range []string{string(raw), "my custom template\n"} {
				if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
				r := runFrom(t, root, env, args...)
				if r.exitCode != 3 || parseErrorEnvelope(t, r.stderr).Error.Code != "refusal.export-exists" {
					t.Fatalf("repeat export: %+v", r)
				}
				after, err := os.ReadFile(dest)
				if err != nil || string(after) != content {
					t.Fatalf("existing export changed: %q, %v", after, err)
				}
				after, err = os.ReadFile(manifest)
				if err != nil || string(after) != string(before) {
					t.Fatalf("refused export changed manifest: %q, %v", after, err)
				}
			}
		})
	}
}

func TestAssetExport_RefusesUnsafeNamesAndDestinations(t *testing.T) {
	for _, test := range []struct {
		name, code string
		exit       int
	}{
		{"../outside", "refusal.unsafe-asset", 3},
		{"templates/../outside", "refusal.unsafe-asset", 3},
		{"missing.md", "not-found.asset", 1},
		{shippedAsset, "refusal.unsafe-path", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := initRoot(t)
			outside := t.TempDir()
			initWrite(t, root, ".lds/marker", "marker")
			if err := os.Symlink(outside, filepath.Join(root, ".lds/assets")); err != nil {
				t.Fatal(err)
			}
			r := runFrom(t, root, assetEnv(t.TempDir()), "asset", "export", test.name, "--json")
			if r.exitCode != test.exit || r.stdout != "" || parseErrorEnvelope(t, r.stderr).Error.Code != test.code {
				t.Fatalf("unsafe export: %+v", r)
			}
			files, err := os.ReadDir(outside)
			if err != nil || len(files) != 0 {
				t.Fatalf("export wrote outside root: %v, %v", files, err)
			}
		})
	}
}

func TestAssetExport_EditRenderAndRecoverBase(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			root, xdg := initRoot(t), t.TempDir()
			env := assetEnv(xdg)
			initWrite(t, root, ".lds/marker", "marker")
			overrides := filepath.Join(root, ".lds/assets")
			if scope == "user" {
				overrides = filepath.Join(xdg, "lds")
			}
			pageTemplate := "# {{title}}\n\nRecorded date: {{date}}\n\nMy original guide.\n"
			readmeTemplate := "# Decisions\n\nMy original index.\n\n{{index}}\n"
			for name, raw := range map[string]string{
				"templates/user-guide.md": pageTemplate,
				shippedAsset:              readmeTemplate,
			} {
				r := runFrom(t, root, env, "asset", "export", name, "--scope", scope)
				if r.exitCode != 0 {
					t.Fatalf("export %s: %+v", name, r)
				}
				initWrite(t, overrides, name, raw)
			}
			if r := runFrom(t, root, env, "init"); r.exitCode != 0 || r.stderr != "" {
				t.Fatalf("init with exported override: %+v", r)
			}
			if r := runFrom(t, root, env, "new", "guide", "First guide", "--date", "2026-12-11"); r.exitCode != 0 || r.stderr != "" {
				t.Fatalf("render with exported override: %+v", r)
			}
			wantPage := "# First guide\n\nRecorded date: 2026-12-11\n\nMy original guide.\n"
			got, err := os.ReadFile(filepath.Join(root, "docs/guides/first-guide.md"))
			if err != nil || string(got) != wantPage {
				t.Fatalf("rendered guide: %q, %v", got, err)
			}
			// Neither later edits nor disappearance of the live overrides may
			// destroy the base. User bytes must have been retained in the project.
			for _, name := range []string{"templates/user-guide.md", shippedAsset} {
				initWrite(t, overrides, name, "replacement template\n")
				if err := os.Remove(filepath.Join(overrides, name)); err != nil {
					t.Fatal(err)
				}
			}
			data, err := os.ReadFile(filepath.Join(root, project.ManifestFile))
			if err != nil {
				t.Fatal(err)
			}
			m, err := project.ParseManifest(project.ManifestFile, data)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, e := range m.Files {
				if e.Path != "docs/guides/first-guide.md" {
					continue
				}
				found = true
				safe, err := safefs.New(root)
				if err != nil {
					t.Fatal(err)
				}
				base, ok, err := templates.LoadBase(safe, ".lds/bases", strings.TrimPrefix(e.Template, "sha256:"))
				if err != nil || !ok || string(base) != pageTemplate {
					t.Fatalf("recover guide template: %q, %v, %v", base, ok, err)
				}
				rebuilt, err := templates.Render(base, e.Vars)
				if err != nil || string(rebuilt) != wantPage {
					t.Fatalf("recovered page base: %q, %v", rebuilt, err)
				}
			}
			if !found {
				t.Fatal("new guide has no manifest entry")
			}
			// A real command must use the retained README template, rather
			// than the now-resolved embedded version or an unknown-base warning.
			if r := runFrom(t, root, env, "new", "decision", "Keep local bases", "--date", "2026-12-11"); r.exitCode != 0 || r.stderr != "" {
				t.Fatalf("index with retained base: %+v", r)
			}
			index, err := os.ReadFile(filepath.Join(root, "engineering/decisions/README.md"))
			wantIndex := "# Decisions\n\nMy original index.\n\n- [ADR-0001: Keep local bases](0001-keep-local-bases.md)\n"
			if err != nil || string(index) != wantIndex {
				t.Fatalf("retained index template was not used: %q, %v", index, err)
			}
		})
	}
}
