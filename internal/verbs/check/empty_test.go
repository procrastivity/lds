package check

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

const emptyReadme = "# Guides\n\nNo pages yet.\n"

// emptyTypeProject writes files below a new project root, and a manifest
// that records each path in recorded with the given index var and bytes.
func emptyTypeProject(t *testing.T, files map[string]string, recorded map[string]string, index string) (*safefs.Root, *project.Config) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, data string) {
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for rel, data := range files {
		write(rel, data)
	}
	m := &project.Manifest{Version: project.ManifestVersion}
	for rel, data := range recorded {
		m.Files = append(m.Files, project.Entry{
			Path: rel, Asset: "templates/readme-user-type.md", Source: "embedded",
			Template: project.HashPrefix + templates.Hash([]byte("t")),
			Vars:     map[string]string{templates.VarIndex: index, templates.VarTitle: "Guides"},
			Rendered: project.HashPrefix + templates.Hash([]byte(data)),
		})
	}
	enc, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	write(project.ManifestFile, string(enc))
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root, &project.Config{Tracks: project.Tracks{Engineering: "engineering", User: "docs"}}
}

func TestCheckEmptyTypes(t *testing.T) {
	const readme = "docs/guides/README.md"
	tests := []struct {
		name     string
		files    map[string]string
		recorded map[string]string
		index    string
		cfgUser  string
		want     []Finding // code, path and fixable only
	}{
		{
			"recorded unedited",
			map[string]string{readme: emptyReadme},
			map[string]string{readme: emptyReadme},
			templates.EmptyIndex, "docs",
			[]Finding{{Path: "docs/guides", fixable: true}},
		},
		{
			"edited README",
			map[string]string{readme: emptyReadme + "Notes.\n"},
			map[string]string{readme: emptyReadme},
			templates.EmptyIndex, "docs",
			[]Finding{{Path: "docs/guides"}},
		},
		{
			"unrecorded README",
			map[string]string{readme: emptyReadme},
			nil, templates.EmptyIndex, "docs",
			[]Finding{{Path: "docs/guides"}},
		},
		{
			"recorded with a listed index",
			map[string]string{readme: emptyReadme},
			map[string]string{readme: emptyReadme},
			"- [A](a.md)", "docs",
			[]Finding{{Path: "docs/guides"}},
		},
		{"README and a png", map[string]string{readme: emptyReadme, "docs/guides/a.png": "x"}, map[string]string{readme: emptyReadme}, templates.EmptyIndex, "docs", nil},
		{"README and a hidden file", map[string]string{readme: emptyReadme, "docs/guides/.keep": ""}, map[string]string{readme: emptyReadme}, templates.EmptyIndex, "docs", nil},
		{"README and a subfolder", map[string]string{readme: emptyReadme, "docs/guides/sub/a.md": "# A\n"}, map[string]string{readme: emptyReadme}, templates.EmptyIndex, "docs", nil},
		{"README and a page", map[string]string{readme: emptyReadme, "docs/guides/a.md": "# A\n"}, map[string]string{readme: emptyReadme}, templates.EmptyIndex, "docs", nil},
		{"no README", map[string]string{"docs/guides/.keep": ""}, nil, templates.EmptyIndex, "docs", nil},
		{"no user track", map[string]string{readme: emptyReadme}, map[string]string{readme: emptyReadme}, templates.EmptyIndex, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, cfg := emptyTypeProject(t, tt.files, tt.recorded, tt.index)
			cfg.Tracks.User = tt.cfgUser
			r := NewReport(root.Path())
			if err := checkEmptyTypes(r, root, cfg); err != nil {
				t.Fatal(err)
			}
			if len(r.Findings) != len(tt.want) {
				t.Fatalf("findings = %+v, want %d", r.Findings, len(tt.want))
			}
			for i, f := range r.Findings {
				w := tt.want[i]
				if f.Code != codeLayoutEmptyType || f.Severity != Advisory || f.Path != w.Path || f.fixable != w.fixable {
					t.Fatalf("finding = %+v, want path %s fixable %v", f, w.Path, w.fixable)
				}
			}
		})
	}
}

func TestFix_EmptyTypes(t *testing.T) {
	const readme = "docs/guides/README.md"
	const edited = "docs/reference/README.md"
	root, cfg := emptyTypeProject(t,
		map[string]string{readme: emptyReadme, edited: emptyReadme + "Mine.\n"},
		map[string]string{readme: emptyReadme, edited: emptyReadme}, templates.EmptyIndex)
	proj := &project.Project{Root: root.Path(), Config: cfg}
	rep, err := Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := Fix(proj, rep)
	if err != nil {
		t.Fatal(err)
	}
	want := []Fixed{
		{codeLayoutEmptyType, "removed", "file", readme},
		{codeLayoutEmptyType, "removed", "folder", "docs/guides"},
	}
	if len(fixed) != 2 || fixed[0] != want[0] || fixed[1] != want[1] {
		t.Fatalf("fixed = %+v, want %+v", fixed, want)
	}
	if _, err := os.Stat(filepath.Join(root.Path(), "docs", "guides")); !os.IsNotExist(err) {
		t.Fatalf("docs/guides remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root.Path(), edited)); err != nil {
		t.Fatalf("edited README removed: %v", err)
	}
	m, err := os.ReadFile(filepath.Join(root.Path(), project.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m); !strings.Contains(got, edited) || strings.Contains(got, readme) {
		t.Fatalf("manifest = %s", got)
	}
	// Nothing left to fix.
	rep, err = Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Fix(proj, rep); err != nil || len(again) != 0 {
		t.Fatalf("second fix = %+v, %v", again, err)
	}
}

func TestFix_MissingTypeReadme(t *testing.T) {
	const readme = "docs/guides/README.md"
	const other = "docs/reference/README.md"
	tests := []struct {
		name  string
		files map[string]string
		fix   bool
	}{
		{"folder gone", nil, true},
		{"empty folder", map[string]string{"docs/guides/.keep": ""}, false}, // hidden file is content
		{"folder with a page", map[string]string{"docs/guides/a.md": "# A\n"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, cfg := emptyTypeProject(t, tt.files, map[string]string{readme: emptyReadme, other: emptyReadme}, templates.EmptyIndex)
			// The reference README is missing too, but its folder has a page.
			if err := os.MkdirAll(filepath.Join(root.Path(), "docs", "reference"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root.Path(), "docs", "reference", "x.md"), []byte("# X\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			proj := &project.Project{Root: root.Path(), Config: cfg}
			rep, err := Run(proj)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range rep.Findings {
				if f.Code == codeIndexReadmeMissing && f.Path == readme && f.fixable != tt.fix {
					t.Fatalf("finding %+v fixable = %v, want %v", f, f.fixable, tt.fix)
				}
				if f.Path == other && f.Code == codeIndexReadmeMissing && f.fixable {
					t.Fatalf("finding for a folder with a page is fixable: %+v", f)
				}
			}
			fixed, err := Fix(proj, rep)
			if err != nil {
				t.Fatal(err)
			}
			m, _ := os.ReadFile(filepath.Join(root.Path(), project.ManifestFile))
			if tt.fix {
				if len(fixed) != 1 || fixed[0].Kind != "manifest-entry" || fixed[0].Path != readme {
					t.Fatalf("fixed = %+v", fixed)
				}
				if strings.Contains(string(m), readme) {
					t.Fatalf("manifest still lists %s", readme)
				}
			} else if len(fixed) != 0 || !strings.Contains(string(m), readme) {
				t.Fatalf("fixed = %+v, manifest %s", fixed, m)
			}
			if !strings.Contains(string(m), other) {
				t.Fatalf("manifest lost %s", other)
			}
		})
	}
}

func TestFix_MissingTypeReadmeRemovesEmptyFolder(t *testing.T) {
	const readme = "docs/guides/README.md"
	root, cfg := emptyTypeProject(t, nil, map[string]string{readme: emptyReadme}, templates.EmptyIndex)
	if err := os.MkdirAll(filepath.Join(root.Path(), "docs", "guides"), 0o755); err != nil {
		t.Fatal(err)
	}
	proj := &project.Project{Root: root.Path(), Config: cfg}
	rep, err := Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := Fix(proj, rep)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed) != 2 || fixed[1].Kind != "folder" {
		t.Fatalf("fixed = %+v", fixed)
	}
	if _, err := os.Stat(filepath.Join(root.Path(), "docs", "guides")); !os.IsNotExist(err) {
		t.Fatalf("folder remains: %v", err)
	}
}

func TestCheckEmptyTypes_Messages(t *testing.T) {
	const readme = "docs/guides/README.md"
	tests := []struct {
		name     string
		files    map[string]string
		recorded map[string]string
		index    string
		want     string
	}{
		{
			"fixable",
			map[string]string{readme: emptyReadme},
			map[string]string{readme: emptyReadme},
			templates.EmptyIndex,
			"type folder has no page; run lds check --fix to remove it",
		},
		{
			"edited",
			map[string]string{readme: emptyReadme + "Notes.\n"},
			map[string]string{readme: emptyReadme},
			templates.EmptyIndex,
			"type folder has no page, and its README has edits; move its text to a page or remove the folder",
		},
		{
			"unrecorded",
			map[string]string{readme: emptyReadme},
			nil, templates.EmptyIndex,
			"type folder has no page, and its README has no manifest entry; move its text to a page or remove the folder",
		},
		{
			"stale index",
			map[string]string{readme: emptyReadme},
			map[string]string{readme: emptyReadme},
			"- [A](a.md)",
			"type folder has no page, but its README index still lists a page; run lds template update " + readme + " docs/README.md, then lds check --fix",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, cfg := emptyTypeProject(t, tt.files, tt.recorded, tt.index)
			r := NewReport(root.Path())
			if err := checkEmptyTypes(r, root, cfg); err != nil {
				t.Fatal(err)
			}
			if len(r.Findings) != 1 || r.Findings[0].Message != tt.want {
				t.Fatalf("findings = %+v, want message %q", r.Findings, tt.want)
			}
		})
	}
}

func TestFix_SkipsReadmeEditedAfterScan(t *testing.T) {
	const readme = "docs/guides/README.md"
	root, cfg := emptyTypeProject(t, map[string]string{readme: emptyReadme}, map[string]string{readme: emptyReadme}, templates.EmptyIndex)
	empty, err := findEmptyTypes(root, cfg)
	if err != nil || len(empty) != 1 || !empty[0].Fixable() {
		t.Fatalf("empty = %+v, %v", empty, err)
	}
	// The user edits the README after the scan.
	file := filepath.Join(root.Path(), filepath.FromSlash(readme))
	if err := os.WriteFile(file, []byte(emptyReadme+"Late edit.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _, err := scaffold.LoadManifest(root, "check")
	if err != nil {
		t.Fatal(err)
	}
	w := &scaffold.Writer{Root: root, Verb: "check", Manifest: m, ManifestPresent: true}
	fixed, dirs, err := removeEmptyTypes(w, root, empty)
	if err != nil || len(fixed) != 0 || len(dirs) != 0 {
		t.Fatalf("fixed = %+v, dirs = %+v, err = %v", fixed, dirs, err)
	}
	if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "Late edit.") {
		t.Fatalf("README = %q, %v", data, err)
	}
	if _, ok := manifestEntry(m, readme); !ok {
		t.Fatal("manifest entry was removed")
	}
}

func manifestEntry(m *project.Manifest, rel string) (project.Entry, bool) {
	for _, e := range m.Files {
		if e.Path == rel {
			return e, true
		}
	}
	return project.Entry{}, false
}

func TestEmptyTypes_Symlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	const readme = "docs/guides/README.md"
	tests := []struct {
		name  string
		setup func(t *testing.T, dir string) (target string)
	}{
		{"symlinked README", func(t *testing.T, dir string) string {
			target := filepath.Join(dir, "real.md")
			if err := os.WriteFile(target, []byte(emptyReadme), 0o644); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "docs", "guides", "README.md")
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, file); err != nil {
				t.Skip("symlinks are not supported:", err)
			}
			return target
		}},
		{"symlinked folder", func(t *testing.T, dir string) string {
			target := filepath.Join(dir, "elsewhere")
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(target, "README.md"), []byte(emptyReadme), 0o644); err != nil {
				t.Fatal(err)
			}
			folder := filepath.Join(dir, "docs", "guides")
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, folder); err != nil {
				t.Skip("symlinks are not supported:", err)
			}
			return target
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, cfg := emptyTypeProject(t, map[string]string{readme: emptyReadme}, map[string]string{readme: emptyReadme}, templates.EmptyIndex)
			target := tt.setup(t, root.Path())
			proj := &project.Project{Root: root.Path(), Config: cfg}
			rep, err := Run(proj)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range rep.Findings {
				if f.Code == codeLayoutEmptyType && f.fixable {
					t.Fatalf("fixable finding: %+v", f)
				}
			}
			if _, err := Fix(proj, rep); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(root.Path(), "docs", "guides")); err != nil {
				t.Fatalf("docs/guides gone: %v", err)
			}
			if tt.name == "symlinked README" {
				if _, err := os.Lstat(filepath.Join(root.Path(), filepath.FromSlash(readme))); err != nil {
					t.Fatalf("README link gone: %v", err)
				}
				if _, err := os.Stat(target); err != nil {
					t.Fatalf("target gone: %v", err)
				}
			} else if _, err := os.Stat(filepath.Join(target, "README.md")); err != nil {
				t.Fatalf("target README gone: %v", err)
			}
		})
	}
}
