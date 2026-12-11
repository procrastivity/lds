package cli_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/templateupdate"
)

const (
	updateFirst  = "engineering/specs/first.md"
	updateSecond = "docs/guides/second.md"
	updateOld    = "# {{title}}\nDate: {{date}}\nOld template.\n"
	updateNew    = "# {{title}}\nDate: {{date}}\nNew template.\n"
)

// updateProject creates pages through the public CLI, with distinct kinds
// and titles so batch and template-selection mistakes cannot hide.
func updateProject(t *testing.T, scope string) (root, overrides string, env []string) {
	t.Helper()
	xdg := t.TempDir()
	env = assetEnv(xdg)
	root = newProject(t, env)
	overrides = filepath.Join(root, ".lds/assets")
	if scope == "user" {
		overrides = filepath.Join(xdg, "lds")
	}
	for _, asset := range []string{"templates/spec-feature.md", "templates/user-guide.md"} {
		initWrite(t, overrides, asset, updateOld)
	}
	for _, args := range [][]string{
		{"new", "spec", "First", "--date", "2025-03-17"},
		{"new", "guide", "Second", "--date", "2024-08-29"},
	} {
		if r := runFrom(t, root, env, args...); r.exitCode != 0 {
			t.Fatalf("create fixture: %+v", r)
		}
	}
	for _, asset := range []string{"templates/spec-feature.md", "templates/user-guide.md"} {
		initWrite(t, overrides, asset, updateNew)
	}
	return root, overrides, env
}

func updateRead(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func updateManifest(t *testing.T, root, rel string) *project.Manifest {
	t.Helper()
	m, err := project.ParseManifest(rel, []byte(updateRead(t, root, rel)))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Include directories, permissions and symlinks: a preview that creates
// even an empty state directory is not a no-write preview.
func updateSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		value := fmt.Sprint(info.Mode())
		switch {
		case d.Type()&os.ModeSymlink != 0:
			link, err := os.Readlink(file)
			if err != nil {
				return err
			}
			value += link
		case !d.IsDir():
			b, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			value += string(b)
		}
		out[rel] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTemplateUpdate_PreviewApplyAndRecovery(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			root, overrides, env := updateProject(t, scope)
			// Config now selects another template. Update must still use the
			// recorded spec-feature identity, not the new config selection.
			cfg := updateRead(t, root, ".lds/config.yaml")
			initWrite(t, root, ".lds/config.yaml", strings.ReplaceAll(cfg, "spec-feature", "spec-rfc"))
			before := updateSnapshot(t, root)
			oldManifest := updateManifest(t, root, project.ManifestFile)
			preview := runFrom(t, root, env, "template", "update", updateFirst, updateSecond, "--dry-run", "--json")
			var p templateupdate.Result
			if err := json.Unmarshal([]byte(preview.stdout), &p); err != nil || preview.exitCode != 0 || preview.stderr != "" {
				t.Fatalf("preview: %+v, %v", preview, err)
			}
			if !p.DryRun || len(p.Pages) != 2 || p.Pages[0].Status != "would-update" ||
				!strings.Contains(p.Pages[0].Diff, "-Old template.\n+New template.") ||
				!reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatalf("preview changed files or gave wrong diff: %+v", p)
			}
			if err := os.Chmod(filepath.Join(root, updateFirst), 0o640); err != nil {
				t.Fatal(err)
			}
			// Relative paths follow cwd, even with explicit root. Duplicate
			// spellings of a target must not cause a second replacement.
			applied := runFrom(t, filepath.Join(root, "engineering"), env, "template", "update", "specs/first.md",
				filepath.Join(root, updateSecond), filepath.Join(root, updateFirst), "--project-root", root, "--json")
			if err := json.Unmarshal([]byte(applied.stdout), &p); err != nil || applied.exitCode != 0 || applied.stderr != "" {
				t.Fatalf("apply: %+v, %v", applied, err)
			}
			if p.DryRun || p.Manifest != "updated" || len(p.Pages) != 2 {
				t.Fatalf("apply result: %+v", p)
			}
			for i, page := range p.Pages {
				old := "# First\nDate: 2025-03-17\nOld template.\n"
				if i == 1 {
					old = "# Second\nDate: 2024-08-29\nOld template.\n"
				}
				want := strings.ReplaceAll(old, "Old template.", "New template.")
				if page.Status != "updated" || updateRead(t, root, page.Path) != want {
					t.Fatalf("wrong update: %+v", page)
				}
				for name, content := range map[string]string{"base.md": old, "ours.md": old, "theirs.md": want} {
					if got := updateRead(t, root, page.Recovery+"/"+name); got != content {
						t.Fatalf("recovery %s: %q, want %q", name, got, content)
					}
				}
				prior := updateManifest(t, root, page.Recovery+"/before.yaml").Files[0]
				next := updateManifest(t, root, page.Recovery+"/after.yaml").Files[0]
				if prior.Path != page.Path || next.Path != page.Path || next.Rendered != "sha256:"+templates.Hash([]byte(want)) ||
					next.Template != "sha256:"+templates.Hash([]byte(updateNew)) || !reflect.DeepEqual(prior.Vars, next.Vars) {
					t.Fatalf("wrong recovery provenance: %+v %+v", prior, next)
				}
			}
			info, err := os.Stat(filepath.Join(root, updateFirst))
			if err != nil || info.Mode().Perm() != 0o640 {
				t.Fatalf("page permissions not kept: %v, %v", info, err)
			}
			// Unnamed README/index entries and their bytes remain unchanged.
			for _, e := range updateManifest(t, root, project.ManifestFile).Files {
				if e.Path == updateFirst || e.Path == updateSecond {
					continue
				}
				for _, old := range oldManifest.Files {
					if old.Path == e.Path && !project.EqualEntry(old, e) {
						t.Fatalf("unrelated entry changed: %+v", e)
					}
				}
				if before[e.Path] != updateSnapshot(t, root)[e.Path] {
					t.Fatalf("unrelated file changed: %s", e.Path)
				}
			}
			// Current pages cause no writes, including no additional bundles.
			before = updateSnapshot(t, root)
			current := runFrom(t, root, env, "template", "update", updateFirst, updateSecond)
			if current.exitCode != 0 || !strings.Contains(current.stdout, updateFirst+": current") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatalf("current invocation wrote state: %+v", current)
			}
			// Both raw template versions survive live-override removal.
			if err := os.RemoveAll(overrides); err != nil {
				t.Fatal(err)
			}
			for _, raw := range []string{updateOld, updateNew} {
				if got := updateRead(t, root, ".lds/bases/"+templates.Hash([]byte(raw))); got != raw {
					t.Fatal("raw template recovery lost")
				}
			}
		})
	}
}

func TestTemplateUpdate_ModifiedBatchAndForce(t *testing.T) {
	root, _, env := updateProject(t, "project")
	edited := "# Second\nDate: 2024-08-29\nUncommitted edits, no final newline"
	initWrite(t, root, updateSecond, edited)
	before := updateSnapshot(t, root)
	for _, flags := range [][]string{nil, {"--dry-run"}, {"--json"}, {"--dry-run", "--json"}} {
		args := append([]string{"template", "update", updateFirst, updateSecond}, flags...)
		r := runFrom(t, root, env, args...)
		if r.exitCode != 3 || r.stdout != "" || !strings.Contains(r.stderr, "modified") || !strings.Contains(r.stderr, "Uncommitted edits") ||
			!strings.Contains(r.stderr, updateFirst) || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
			t.Fatalf("refused batch changed files or omitted findings: %+v", r)
		}
	}
	preview := runFrom(t, root, env, "template", "update", updateFirst, updateSecond, "--force", "--dry-run")
	if preview.exitCode != 0 || !strings.Contains(preview.stdout, "\\ No newline at end of file") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
		t.Fatalf("force preview: %+v", preview)
	}
	applied := runFrom(t, root, env, "template", "update", updateFirst, updateSecond, "--force", "--json")
	var p templateupdate.Result
	if err := json.Unmarshal([]byte(applied.stdout), &p); err != nil || applied.exitCode != 0 {
		t.Fatalf("force: %+v, %v", applied, err)
	}
	if got := updateRead(t, root, p.Pages[1].Recovery+"/ours.md"); got != edited {
		t.Fatalf("uncommitted edits were lost: %q", got)
	}
	if got := updateRead(t, root, updateSecond); got != "# Second\nDate: 2024-08-29\nNew template.\n" {
		t.Fatalf("force merged edits instead of replacing: %q", got)
	}
}

func TestTemplateUpdate_InvalidTargetsRefuseWithoutWrites(t *testing.T) {
	for _, kind := range []string{"missing-base", "corrupt-base", "corrupt-proposed-base", "wrong-rendered-hash", "new-variable", "removed-variable", "symlink", "missing-page", "unmanaged", "outside", "raw-export"} {
		t.Run(kind, func(t *testing.T) {
			root, overrides, env := updateProject(t, "project")
			target := updateSecond
			base := filepath.Join(root, ".lds/bases", templates.Hash([]byte(updateOld)))
			switch kind {
			case "missing-base":
				if err := os.Remove(base); err != nil {
					t.Fatal(err)
				}
			case "corrupt-base":
				initWrite(t, root, ".lds/bases/"+templates.Hash([]byte(updateOld)), "corrupt")
				// Matching live bytes must not hide retained-base corruption.
				for _, asset := range []string{"templates/spec-feature.md", "templates/user-guide.md"} {
					initWrite(t, overrides, asset, updateOld)
				}
			case "corrupt-proposed-base":
				proposed := updateNew + "Different second template.\n"
				initWrite(t, overrides, "templates/user-guide.md", proposed)
				initWrite(t, root, ".lds/bases/"+templates.Hash([]byte(proposed)), "corrupt")
			case "wrong-rendered-hash":
				m := updateManifest(t, root, project.ManifestFile)
				for i := range m.Files {
					if m.Files[i].Path == target {
						m.Files[i].Rendered = "sha256:" + strings.Repeat("a", 64)
					}
				}
				b, err := m.Encode()
				if err != nil {
					t.Fatal(err)
				}
				initWrite(t, root, project.ManifestFile, string(b))
			case "new-variable":
				initWrite(t, overrides, "templates/user-guide.md", updateNew+"{{unknown}}\n")
			case "removed-variable":
				initWrite(t, overrides, "templates/user-guide.md", "# {{title}}\nNew template.\n")
			case "symlink", "missing-page":
				if err := os.Remove(filepath.Join(root, target)); err != nil {
					t.Fatal(err)
				}
				if kind == "symlink" {
					if err := os.Symlink(filepath.Join(root, updateFirst), filepath.Join(root, target)); err != nil {
						t.Fatal(err)
					}
				}
			case "unmanaged":
				target = "manual.md"
				initWrite(t, root, target, "Unmanaged content")
			case "outside":
				target = filepath.Join(t.TempDir(), "outside.md")
			case "raw-export":
				r := runFrom(t, root, env, "asset", "export", "templates/appendix.md")
				if r.exitCode != 0 {
					t.Fatalf("export fixture: %+v", r)
				}
				target = ".lds/assets/templates/appendix.md"
			}
			before := updateSnapshot(t, root)
			for _, preview := range []bool{false, true} {
				args := []string{"template", "update", updateFirst, target, "--force", "--json"}
				if preview {
					args = append(args, "--dry-run")
				}
				r := runFrom(t, root, env, args...)
				if r.exitCode != 3 || r.stdout != "" || parseErrorEnvelope(t, r.stderr).Error.Code != "refusal.template-update" ||
					!reflect.DeepEqual(before, updateSnapshot(t, root)) {
					t.Fatalf("unsafe batch did not refuse without writes: %+v", r)
				}
			}
		})
	}
}

func TestTemplateUpdate_WriteFailuresKeepRecovery(t *testing.T) {
	for _, boundary := range []string{"recovery", "page", "manifest"} {
		t.Run(boundary, func(t *testing.T) {
			if boundary != "recovery" && os.Geteuid() == 0 {
				t.Skip("root bypasses directory permission failures")
			}
			root, _, env := updateProject(t, "project")
			originalManifest := updateRead(t, root, project.ManifestFile)
			originalPage := updateRead(t, root, updateFirst)
			switch boundary {
			case "recovery":
				initWrite(t, root, ".lds/updates", "not a directory")
			case "page":
				dir := filepath.Join(root, "docs/guides")
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			case "manifest":
				if err := os.MkdirAll(filepath.Join(root, ".lds/updates"), 0o755); err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(root, ".lds")
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			}
			r := runFrom(t, root, env, "template", "update", updateFirst, updateSecond, "--json")
			if r.exitCode != 4 || r.stdout != "" {
				t.Fatalf("write failure: %+v", r)
			}
			code := parseErrorEnvelope(t, r.stderr).Error.Code
			if boundary == "recovery" {
				if code != "internal.update-recovery" || updateRead(t, root, updateFirst) != originalPage || updateRead(t, root, project.ManifestFile) != originalManifest {
					t.Fatalf("failed recovery retention changed pages: %+v", r)
				}
				return
			}
			if code != "internal.update-incomplete" || !strings.Contains(r.stderr, "do not retry blindly") || !strings.Contains(r.stderr, "matches-proposed") {
				t.Fatalf("missing partial state: %+v", r)
			}
			bundles, err := filepath.Glob(filepath.Join(root, ".lds/updates/*/*/ours.md"))
			if err != nil || len(bundles) != 2 {
				t.Fatalf("all bundles must precede first replacement: %v, %v", bundles, err)
			}
			if got := updateRead(t, root, updateFirst); got != "# First\nDate: 2025-03-17\nNew template.\n" {
				t.Fatalf("first page state: %q", got)
			}
			if boundary == "manifest" {
				if updateRead(t, root, project.ManifestFile) != originalManifest || !strings.Contains(r.stderr, "manifest entry: matches-original") {
					t.Fatalf("failed manifest replacement state was not reconciled: %+v", r)
				}
			}
			if boundary == "page" {
				if !strings.Contains(r.stderr, "matches-original") || updateRead(t, root, updateSecond) != "# Second\nDate: 2024-08-29\nOld template.\n" {
					t.Fatalf("failed second page: %+v", r)
				}
				for _, entry := range updateManifest(t, root, project.ManifestFile).Files {
					if entry.Path == updateFirst && entry.Rendered != "sha256:"+templates.Hash([]byte("# First\nDate: 2025-03-17\nNew template.\n")) {
						t.Fatal("manifest did not retain successful first update")
					}
				}
			}
		})
	}
}

func TestTemplateUpdate_LegacyMatchingBase(t *testing.T) {
	root, overrides, env := updateProject(t, "project")
	initWrite(t, overrides, "templates/spec-feature.md", updateOld)
	base := ".lds/bases/" + templates.Hash([]byte(updateOld))
	if err := os.Remove(filepath.Join(root, base)); err != nil {
		t.Fatal(err)
	}
	// Force a real replacement using legacy live-base recovery. The raw
	// template must become project-local before the edited page is replaced.
	initWrite(t, root, updateFirst, "Legacy edits outside Git")
	r := runFrom(t, root, env, "template", "update", updateFirst, "--force")
	if r.exitCode != 0 || updateRead(t, root, base) != updateOld ||
		updateRead(t, root, updateFirst) != "# First\nDate: 2025-03-17\nOld template.\n" {
		t.Fatalf("legacy matching base: %+v", r)
	}
}
