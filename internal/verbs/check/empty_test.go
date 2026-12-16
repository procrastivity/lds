package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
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
