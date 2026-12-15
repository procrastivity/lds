package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/assetupdate"
)

const rawAsset = "templates/user-guide.md"

// The installed share tree belongs to TestMain's binary, not the host.
func rawShare(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(filepath.Dir(filepath.Dir(binPath)), "share/lds/assets")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func rawFixture(t *testing.T, scope string) (cwd, root, share, manifest, prefix string, env []string) {
	t.Helper()
	env = assetEnv(t.TempDir())
	cwd = t.TempDir()
	root, manifest = cwd, project.ManifestFile
	prefix = ".lds/assets/"
	if scope == "project" {
		if err := os.MkdirAll(filepath.Join(root, ".lds"), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		// Do not depend on the ordering of assetEnv's other variables.
		for _, v := range env {
			if strings.HasPrefix(v, "XDG_CONFIG_HOME=") {
				root = filepath.Join(strings.TrimPrefix(v, "XDG_CONFIG_HOME="), "lds")
			}
		}
		manifest, prefix = "manifest.yaml", ""
	}
	share = rawShare(t)
	for name, content := range map[string]string{rawAsset: "Old {{title}}\r\n", "guide/create.md": "Old guide\n"} {
		initWrite(t, share, name, content)
		r := runFrom(t, cwd, env, "asset", "export", name, "--scope", scope)
		if r.exitCode != 0 {
			t.Fatalf("export fixture: %+v", r)
		}
	}
	return cwd, root, share, manifest, prefix, env
}

func rawResult(t *testing.T, r result) assetupdate.Result {
	t.Helper()
	var got assetupdate.Result
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("asset update: %+v, %v", r, err)
	}
	return got
}

func TestAssetUpdate_RawScopesPreviewRecoveryAndNoOp(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			cwd, root, share, manifest, prefix, env := rawFixture(t, scope)
			const next = "New {{title}}\r\nNo substitution: {{unknown}}"
			initWrite(t, share, rawAsset, next)
			if scope == "project" {
				// A user override must never supply replacement bytes.
				for _, v := range env {
					if strings.HasPrefix(v, "XDG_CONFIG_HOME=") {
						initWrite(t, filepath.Join(strings.TrimPrefix(v, "XDG_CONFIG_HOME="), "lds"), rawAsset, "wrong user override")
					}
				}
			}
			file := prefix + rawAsset
			if err := os.Chmod(filepath.Join(root, file), 0o640); err != nil {
				t.Fatal(err)
			}
			before := updateSnapshot(t, root)
			args := []string{"asset", "update", rawAsset, rawAsset, "guide/create.md", "--scope", scope}
			p := rawResult(t, runFrom(t, cwd, env, append(args, "--dry-run", "--json")...))
			if !p.DryRun || p.Scope != scope || p.Root != root || len(p.Targets) != 2 ||
				p.Targets[0].Status != "would-update" || p.Targets[1].Status != "current" ||
				!strings.Contains(p.Targets[0].Diff, "+New {{title}}\r\n") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatalf("preview or dedup: %+v", p)
			}
			p = rawResult(t, runFrom(t, cwd, env, append(args, "--json")...))
			if p.Targets[0].Status != "updated" || updateRead(t, root, file) != next || p.Targets[0].Modified {
				t.Fatalf("raw bytes or result: %+v", p)
			}
			bundle := p.Targets[0].Recovery
			if !filepath.IsAbs(bundle) || !strings.HasPrefix(bundle, filepath.Join(root, strings.TrimSuffix(prefix, "assets/"), "updates")+string(os.PathSeparator)) {
				t.Fatalf("wrong recovery scope: %s", bundle)
			}
			checkRawBundle(t, bundle, scope, file, "Old {{title}}\r\n", "Old {{title}}\r\n", next, 0o640)
			for _, raw := range []string{"Old {{title}}\r\n", next} {
				bases := "bases/"
				if scope == "project" {
					bases = ".lds/" + bases
				}
				if got := updateRead(t, root, bases+templates.Hash([]byte(raw))); got != raw {
					t.Fatalf("lost raw base: %q", got)
				}
			}
			for _, e := range updateManifest(t, root, manifest).Files {
				if e.Path == file && (e.Source != "default" || e.Template != "sha256:"+templates.Hash([]byte(next)) || e.Template != e.Rendered || len(e.Vars) != 0) {
					t.Fatalf("wrong raw provenance: %+v", e)
				}
			}
			info, err := os.Stat(filepath.Join(root, file))
			if err != nil || info.Mode().Perm() != 0o640 {
				t.Fatalf("lost mode: %v, %v", info, err)
			}
			// Unselected exports and their entries stay byte-identical.
			if updateRead(t, root, prefix+"guide/create.md") != "Old guide\n" {
				t.Fatal("changed unselected bytes")
			}
			before = updateSnapshot(t, root)
			r := runFrom(t, cwd, env, args...)
			if r.exitCode != 0 || !strings.Contains(r.stdout, ": current") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatalf("repeat wrote files: %+v", r)
			}
		})
	}
}

// Read the public recovery format independently of the writer's Go types.
func checkRawBundle(t *testing.T, dir, scope, file, base, ours, theirs string, mode uint32) {
	t.Helper()
	for name, want := range map[string]string{"base.md": base, "ours.md": ours, "theirs.md": theirs} {
		if got := updateRead(t, dir, name); got != want {
			t.Fatalf("%s: %q, want %q", name, got, want)
		}
	}
	batch := filepath.Dir(dir)
	indexBytes := updateRead(t, batch, "operation.yaml")
	if updateRead(t, batch, "complete") != templates.Hash([]byte(indexBytes)) {
		t.Fatal("invalid completion marker")
	}
	var index struct {
		Version          int
		Scope, Operation string
		Targets          []struct {
			Path, Directory, Kind string
			Before, After         struct {
				File, Entry struct {
					Present          bool
					Snapshot, SHA256 string
					Permissions      *uint32
				}
			}
		}
		Files map[string]string
	}
	if err := yaml.Unmarshal([]byte(indexBytes), &index); err != nil {
		t.Fatal(err)
	}
	if index.Version != 1 || index.Scope != scope || index.Operation != "asset-update" || len(index.Targets) == 0 {
		t.Fatalf("invalid operation: %+v", index)
	}
	for name, hash := range index.Files {
		if got := templates.Hash([]byte(updateRead(t, batch, name))); hash != got {
			t.Fatalf("invalid payload hash: %s", name)
		}
	}
	if len(index.Files) != len(index.Targets)*5 {
		t.Fatal("not every payload is indexed")
	}
	for _, target := range index.Targets {
		if target.Path != file {
			continue
		}
		if target.Kind != "export" || target.Directory != filepath.Base(dir) {
			t.Fatalf("invalid export target: %+v", target)
		}
		for _, state := range []struct {
			name  string
			after bool
		}{{"before.yaml", false}, {"after.yaml", true}} {
			components := target.Before
			if state.after {
				components = target.After
			}
			if !components.File.Present || !components.Entry.Present || components.File.Permissions == nil || *components.File.Permissions != mode ||
				components.File.SHA256 != index.Files[components.File.Snapshot] || components.Entry.SHA256 != index.Files[components.Entry.Snapshot] {
				t.Fatalf("invalid snapshot references: %+v", components)
			}
			m := updateManifest(t, dir, state.name)
			want := base
			if state.after {
				want = theirs
			}
			if len(m.Files) != 1 || m.Files[0].Path != file || m.Files[0].Template != "sha256:"+templates.Hash([]byte(want)) ||
				m.Files[0].Template != m.Files[0].Rendered || len(m.Files[0].Vars) != 0 {
				t.Fatalf("invalid raw entry snapshot: %+v", m)
			}
		}
		return
	}
	t.Fatal("target missing from index")
}

func TestAssetUpdate_ForceAndEntryOnlyChanges(t *testing.T) {
	for _, equalNew := range []bool{false, true} {
		t.Run(map[bool]string{false: "replace-edits", true: "entry-only"}[equalNew], func(t *testing.T) {
			cwd, root, share, _, prefix, env := rawFixture(t, "project")
			const next = "New {{literal}}\n"
			ours := "Local unpublished edits\n"
			if equalNew {
				ours = next
			}
			initWrite(t, share, rawAsset, next)
			initWrite(t, root, prefix+rawAsset, ours)
			info, err := os.Stat(filepath.Join(root, prefix+rawAsset))
			if err != nil {
				t.Fatal(err)
			}
			before := updateSnapshot(t, root)
			for _, flags := range [][]string{nil, {"--dry-run"}} {
				r := runFrom(t, cwd, env, append([]string{"asset", "update", rawAsset, "--json"}, flags...)...)
				if r.exitCode != 3 || r.stdout != "" || !strings.Contains(r.stderr, "modified") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
					t.Fatalf("edited export must refuse: %+v", r)
				}
			}
			p := rawResult(t, runFrom(t, cwd, env, "asset", "update", rawAsset, "--force", "--dry-run", "--json"))
			if !p.Targets[0].Modified || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatal("forced preview wrote")
			}
			p = rawResult(t, runFrom(t, cwd, env, "asset", "update", rawAsset, "--force", "--json"))
			checkRawBundle(t, p.Targets[0].Recovery, "project", prefix+rawAsset, "Old {{title}}\r\n", ours, next, 0o644)
			if equalNew {
				after, err := os.Stat(filepath.Join(root, prefix+rawAsset))
				if err != nil || !os.SameFile(info, after) {
					t.Fatal("entry-only update rewrote the export")
				}
			}
		})
	}
}

func TestAssetUpdate_RefusalIsWriteFree(t *testing.T) {
	for _, fault := range []string{"unrecorded", "missing", "corrupt-base", "missing-base", "unsafe", "manifest", "recovery-link", "page", "unavailable"} {
		t.Run(fault, func(t *testing.T) {
			cwd, root, share, manifest, prefix, env := rawFixture(t, "project")
			initWrite(t, share, rawAsset, "New default\n")
			target := "guide/create.md"
			wantExit := 3
			switch fault {
			case "unrecorded":
				target = "guide/setup.md"
				initWrite(t, root, prefix+target, "Still a valid normal override")
				if r := runFrom(t, cwd, env, "asset", target); r.exitCode != 0 {
					t.Fatalf("override invalid: %+v", r)
				}
			case "missing":
				if err := os.Remove(filepath.Join(root, prefix+target)); err != nil {
					t.Fatal(err)
				}
			case "corrupt-base", "missing-base":
				base := filepath.Join(root, ".lds/bases", templates.Hash([]byte("Old guide\n")))
				if err := os.Remove(base); err != nil {
					t.Fatal(err)
				}
				initWrite(t, root, prefix+target, "Changed override cannot supply original base")
				if fault == "corrupt-base" {
					initWrite(t, filepath.Dir(base), filepath.Base(base), "wrong bytes")
				}
			case "unsafe":
				target = "../guide/create.md"
			case "manifest":
				initWrite(t, root, manifest, "version: 99\nfiles: []\n")
			case "recovery-link":
				if err := os.Symlink(t.TempDir(), filepath.Join(root, ".lds/updates")); err != nil {
					t.Fatal(err)
				}
			case "page":
				target = "docs/guides/first.md"
			case "unavailable":
				target = "guide/installed-only.md"
				initWrite(t, share, target, "Old installed-only guide")
				if r := runFrom(t, cwd, env, "asset", "export", target); r.exitCode != 0 {
					t.Fatalf("export: %+v", r)
				}
				if err := os.Remove(filepath.Join(share, target)); err != nil {
					t.Fatal(err)
				}
				wantExit = 1
			}
			before := updateSnapshot(t, root)
			r := runFrom(t, cwd, env, "asset", "update", rawAsset, target, "--force", "--json")
			if r.exitCode != wantExit || r.stdout != "" || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
				t.Fatalf("fault %s wrote or misreported: %+v", fault, r)
			}
		})
	}
}

func TestAssetUpdate_InstalledOnlyAndLegacyBases(t *testing.T) {
	cwd, root, share, _, prefix, env := rawFixture(t, "project")
	const name = "guide/installed-only.md"
	initWrite(t, share, name, "Legacy raw guide\n")
	if r := runFrom(t, cwd, env, "asset", "export", name); r.exitCode != 0 {
		t.Fatalf("export: %+v", r)
	}
	if err := os.Remove(filepath.Join(root, ".lds/bases", templates.Hash([]byte("Legacy raw guide\n")))); err != nil {
		t.Fatal(err)
	}
	initWrite(t, share, name, "New installed-only guide\n")
	p := rawResult(t, runFrom(t, cwd, env, "asset", "update", name, "--json"))
	checkRawBundle(t, p.Targets[0].Recovery, "project", prefix+name, "Legacy raw guide\n", "Legacy raw guide\n", "New installed-only guide\n", 0o644)
	if updateRead(t, root, ".lds/bases/"+templates.Hash([]byte("Legacy raw guide\n"))) != "Legacy raw guide\n" {
		t.Fatal("lost legacy base")
	}
}

func TestAssetUpdate_EmbeddedFallbackAndSourceOnly(t *testing.T) {
	cwd, root, share, _, prefix, env := rawFixture(t, "project")
	// Export bytes identical to the embedded default, but with share provenance.
	if err := os.Remove(filepath.Join(share, rawAsset)); err != nil {
		t.Fatal(err)
	}
	// Normal resolution sees the project copy. Read embedded via a clean cwd.
	r := runFrom(t, t.TempDir(), env, "asset", rawAsset, "--json")
	var embedded struct{ Content string }
	if err := json.Unmarshal([]byte(r.stdout), &embedded); err != nil || r.exitCode != 0 {
		t.Fatalf("embedded: %+v", r)
	}
	initWrite(t, share, rawAsset, embedded.Content)
	if err := os.Remove(filepath.Join(root, prefix+rawAsset)); err != nil {
		t.Fatal(err)
	}
	if r := runFrom(t, cwd, env, "asset", "export", rawAsset); r.exitCode != 0 {
		t.Fatalf("export: %+v", r)
	}
	if err := os.Remove(filepath.Join(share, rawAsset)); err != nil {
		t.Fatal(err)
	}
	p := rawResult(t, runFrom(t, cwd, env, "asset", "update", rawAsset, "--json"))
	if p.Targets[0].Before.Source != "default" || p.Targets[0].After.Source != "embedded" || p.Targets[0].Diff != "" || p.Targets[0].Status != "updated" {
		t.Fatalf("source-only change: %+v", p)
	}
	checkRawBundle(t, p.Targets[0].Recovery, "project", prefix+rawAsset, embedded.Content, embedded.Content, embedded.Content, 0o644)
}

func TestAssetUpdate_Usage(t *testing.T) {
	for _, args := range [][]string{nil, {rawAsset, "--scope", "invalid"}, {rawAsset, "--scope", "user", "--project-root", "."}} {
		r := runFrom(t, t.TempDir(), assetEnv(t.TempDir()), append([]string{"asset", "update", "--json"}, args...)...)
		if r.exitCode != 2 || r.stdout != "" {
			t.Fatalf("usage: %+v", r)
		}
	}
}

func TestAssetUpdate_WriteFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permission failures")
	}
	for _, boundary := range []string{"recovery", "second-file", "manifest"} {
		t.Run(boundary, func(t *testing.T) {
			cwd, root, share, manifest, prefix, env := rawFixture(t, "project")
			initWrite(t, share, rawAsset, "New template\n")
			initWrite(t, share, "guide/create.md", "New guide\n")
			// Pre-retain bases so a read-only metadata directory can still
			// reach the manifest replacement boundary after saving bundles.
			for _, raw := range []string{"New template\n", "New guide\n"} {
				initWrite(t, root, ".lds/bases/"+templates.Hash([]byte(raw)), raw)
			}
			// The ignore file exists too, so the run does not write .lds/.
			initWrite(t, root, ".lds/.gitignore", "updates/\n")
			if err := os.MkdirAll(filepath.Join(root, ".lds/updates"), 0o755); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, ".lds/updates")
			if boundary == "second-file" {
				dir = filepath.Join(root, prefix+"guide")
			}
			if boundary == "manifest" {
				dir = filepath.Join(root, ".lds")
			}
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			before := updateRead(t, root, manifest)
			r := runFrom(t, cwd, env, "asset", "update", rawAsset, "guide/create.md", "--json")
			if r.exitCode != 4 || r.stdout != "" {
				t.Fatalf("write failure: %+v", r)
			}
			if boundary == "recovery" {
				if parseErrorEnvelope(t, r.stderr).Error.Code != "internal.update-recovery" || updateRead(t, root, manifest) != before || updateRead(t, root, prefix+rawAsset) != "Old {{title}}\r\n" {
					t.Fatalf("retention failure changed exports: %+v", r)
				}
				return
			}
			if parseErrorEnvelope(t, r.stderr).Error.Code != "internal.update-incomplete" || !strings.Contains(r.stderr, "do not retry blindly") || updateRead(t, root, prefix+rawAsset) != "New template\n" {
				t.Fatalf("partial failure report: %+v", r)
			}
			bundles, err := filepath.Glob(filepath.Join(root, ".lds/updates/*/*/ours.md"))
			if err != nil || len(bundles) != 2 {
				t.Fatalf("incomplete recovery before replacement: %v, %v", bundles, err)
			}
			for _, bundle := range bundles {
				name, old, next := prefix+rawAsset, "Old {{title}}\r\n", "New template\n"
				if filepath.Base(filepath.Dir(bundle)) == "2" {
					name, old, next = prefix+"guide/create.md", "Old guide\n", "New guide\n"
				}
				checkRawBundle(t, filepath.Dir(bundle), "project", name, old, old, next, 0o644)
			}
			if boundary == "manifest" {
				if updateRead(t, root, manifest) != before || !strings.Contains(r.stderr, "file: proposed; entry: original") || !strings.Contains(r.stderr, "unattempted") {
					t.Fatalf("manifest partial state: %+v", r)
				}
			} else {
				if updateRead(t, root, prefix+"guide/create.md") != "Old guide\n" || !strings.Contains(r.stderr, "file: original; entry: original") || updateRead(t, root, manifest) == before {
					t.Fatalf("second-file partial state: %+v", r)
				}
			}
		})
	}
}

func TestAssetUpdate_DefaultUserRootAndRenderedPageIsolation(t *testing.T) {
	share := rawShare(t)
	env := []string{"HOME=" + t.TempDir(), "XDG_CONFIG_HOME="}
	root := newProject(t, env)
	initWrite(t, share, rawAsset, "# {{title}}\n{{date}}\nOld raw template\n")
	for _, args := range [][]string{{"asset", "export", rawAsset}, {"asset", "export", "guide/create.md", "--scope", "user"}, {"new", "guide", "First"}} {
		if r := runFrom(t, root, env, args...); r.exitCode != 0 {
			t.Fatalf("fixture: %+v", r)
		}
	}
	before := updateSnapshot(t, root)
	initWrite(t, share, "guide/create.md", "Updated raw guide\n")
	p := rawResult(t, runFrom(t, t.TempDir(), env, "asset", "update", "guide/create.md", "--scope", "user", "--json"))
	if p.Root != filepath.Join(strings.TrimPrefix(env[0], "HOME="), ".config/lds") || !reflect.DeepEqual(before, updateSnapshot(t, root)) {
		t.Fatal("default user scope touched the project")
	}
	initWrite(t, share, rawAsset, "# {{title}}\n{{date}}\nNew raw template\n")
	rawResult(t, runFrom(t, filepath.Join(root, "docs"), env, "asset", "update", rawAsset, "--project-root", root, "--json"))
	after := updateSnapshot(t, root)
	for rel, value := range before {
		if rel == ".lds/manifest.yaml" || rel == ".lds/assets/"+rawAsset {
			continue
		}
		if after[rel] != value {
			t.Fatalf("asset update changed neighboring file %s", rel)
		}
	}
	if r := runFrom(t, root, env, "asset", "export", rawAsset); r.exitCode != 3 {
		t.Fatalf("export lost create-only behavior: %+v", r)
	}
}
