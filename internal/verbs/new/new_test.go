package newverb

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
)

// isolate points the user asset layer at an empty folder, so that no test
// reads this host's ~/.config/lds.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func codeOf(err error) string {
	var lerr *ldserr.Error
	if errors.As(err, &lerr) {
		return lerr.Code
	}
	return ""
}

// fixedNow is the test clock: 2026-12-10 in local time.
func fixedNow() time.Time {
	return time.Date(2026, 12, 10, 23, 30, 0, 0, time.Local)
}

const today = "2026-12-10"

// withGherkin is the init option that uses the behaviors layer, which
// init skips by default.
var withGherkin = initverb.Options{Layers: []string{"behaviors=behavior-gherkin"}}

// newProject runs init in a new, canonical folder with opts, as `lds init`
// does, and opens the project.
func newProject(t *testing.T, opts initverb.Options) *project.Project {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return initProject(t, root, opts)
}

// initProject runs init in root with opts and opens the project.
func initProject(t *testing.T, root string, opts initverb.Options) *project.Project {
	t.Helper()
	if _, err := initverb.Run(root, opts); err != nil {
		t.Fatal(err)
	}
	return open(t, root)
}

func open(t *testing.T, root string) *project.Project {
	t.Helper()
	proj, err := project.Open(root, root)
	if err != nil {
		t.Fatal(err)
	}
	return proj
}

func opts(kind, title string) Options {
	return Options{Kind: kind, Title: title, Now: fixedNow}
}

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tree maps every file and symlink below root to its bytes, or to its
// link target.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(p)
			out[rel] = "-> " + target
		case d.Type().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[rel] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func loadManifest(t *testing.T, root string) *project.Manifest {
	t.Helper()
	m, err := project.ParseManifest(project.ManifestFile, []byte(read(t, root, project.ManifestFile)))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func entry(t *testing.T, m *project.Manifest, rel string) project.Entry {
	t.Helper()
	for _, e := range m.Files {
		if e.Path == rel {
			return e
		}
	}
	t.Fatalf("the manifest has no entry for %s", rel)
	return project.Entry{}
}

// checkRebuild checks that the manifest entry of rel rebuilds the page:
// render(template by hash, vars) gives the file's bytes, and the rendered
// hash is the file's hash.
func checkRebuild(t *testing.T, root, rel string) project.Entry {
	t.Helper()
	e := entry(t, loadManifest(t, root), rel)
	page := read(t, root, rel)
	if e.Rendered != project.HashPrefix+templates.Hash([]byte(page)) {
		t.Errorf("%s: rendered %s is not the file's hash", rel, e.Rendered)
	}
	tmpl, ok := templates.ByHash(strings.TrimPrefix(e.Template, project.HashPrefix))
	if !ok {
		t.Fatalf("%s: no template with hash %s", rel, e.Template)
	}
	out, err := templates.Render(tmpl, e.Vars)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != page {
		t.Errorf("%s: render(template, vars) does not rebuild the page", rel)
	}
	return e
}

// TestRun_EveryKind renders every template of every kind into a project
// that init set up, and runs check on it. The page gets only the findings
// that a writer clears: its folder's README index links it.
func TestRun_EveryKind(t *testing.T) {
	isolate(t)
	for _, kind := range Kinds() {
		k, _ := templates.Kind(kind)
		for _, tmpl := range templates.ForKind(kind) {
			t.Run(kind+"/"+tmpl, func(t *testing.T) {
				proj := newProject(t, withGherkin)
				o := opts(kind, "Use SQLite")
				if k.Template == "" {
					o.Template, o.TemplateSet = tmpl, true
				}
				res, err := Run(proj, o)
				if err != nil {
					t.Fatal(err)
				}

				var want string
				wantReadme := Readme{Status: ReadmeNone}
				switch k.Place {
				case templates.PlaceLayer:
					l, _ := proj.Config.Layer(k.Folder)
					file := "use-sqlite" + k.Ext
					if k.Naming == templates.NamingNumber {
						file = "0001-" + file
					}
					want = path.Join(proj.Config.LayerDir(l), file)
					wantReadme = Readme{Path: path.Join(proj.Config.LayerDir(l), "README.md"), Status: ReadmeUpdated}
				case templates.PlaceUser:
					want = path.Join("docs", k.Folder, "use-sqlite.md")
					wantReadme = Readme{Path: "docs/README.md", Status: ReadmeUpdated}
				case templates.PlaceRoot:
					want = "README.md"
				}
				if res.Created.Path != want || res.Created.SHA256 != templates.Hash([]byte(read(t, proj.Root, want))) {
					t.Fatalf("created %+v, want %s with its hash", res.Created, want)
				}
				if res.SchemaVersion != 1 || res.Root != proj.Root || res.Kind != kind || res.Template != tmpl ||
					res.Source != "embedded" || res.Readme != wantReadme || res.Manifest != scaffold.StatusUpdated {
					t.Fatalf("result = %+v", res)
				}

				e := checkRebuild(t, proj.Root, want)
				wantVars := map[string]string{templates.VarTitle: "Use SQLite"}
				switch k.Naming {
				case templates.NamingReadme:
					wantVars[templates.VarDocumentation] = "- [User documentation](docs/)\n- [Engineering documentation](engineering/)"
				case templates.NamingNumber:
					wantVars[templates.VarNumber] = "0001"
					wantVars[templates.VarDate] = today
				default:
					wantVars[templates.VarDate] = today
				}
				if e.Asset != templates.Asset(tmpl) || e.Source != "embedded" || !maps.Equal(e.Vars, wantVars) {
					t.Fatalf("entry = %+v, want asset %s and vars %v", e, templates.Asset(tmpl), wantVars)
				}

				if wantReadme.Path != "" {
					checkRebuild(t, proj.Root, wantReadme.Path)
					if !strings.Contains(read(t, proj.Root, wantReadme.Path), "](") {
						t.Fatalf("%s links nothing", wantReadme.Path)
					}
				}
				checkPage(t, proj, kind, want)
			})
		}
	}
}

// checkPage runs check on proj and allows only the findings that a
// writer clears on the page rel. No page is unlinked: new adds each page
// to its folder's README index. check reads .md files only, so a
// .feature page gets no finding.
func checkPage(t *testing.T, proj *project.Project, kind, rel string) {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	allowed := []string{"content.guidance", "content.todo"}
	if kind == "user-reference" {
		allowed = append(allowed, "user-reference.no-engineering-link")
	}
	for _, f := range report.Findings {
		if f.Path != rel || !slices.Contains(allowed, f.Code) {
			t.Errorf("%s:%d: %s: %s: %s", f.Path, f.Line, f.Severity, f.Code, f.Message)
		}
	}
	for _, s := range report.Skipped {
		if s.Path != rel || s.Code != "link.external" {
			t.Errorf("skipped: %s:%d: %s: %s", s.Path, s.Line, s.Code, s.Reason)
		}
	}
}

func TestRun_DefaultTemplateAndDate(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	res, err := Run(proj, opts("spec", "Login"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Template != "spec-feature" || res.Created.Path != "engineering/specs/login.md" {
		t.Fatalf("result = %+v", res)
	}
	if got := checkRebuild(t, proj.Root, res.Created.Path).Vars[templates.VarDate]; got != today {
		t.Fatalf("date = %q, want %q", got, today)
	}

	o := opts("spec", "Logout")
	o.Date, o.DateSet = "2024-02-29", true
	res, err = Run(proj, o)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkRebuild(t, proj.Root, res.Created.Path).Vars[templates.VarDate]; got != "2024-02-29" {
		t.Fatalf("date = %q, want 2024-02-29", got)
	}
}

func TestRun_TemplateFlag(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	o := opts("spec", "Login")
	o.Template, o.TemplateSet = "spec-rfc", true
	res, err := Run(proj, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Template != "spec-rfc" {
		t.Fatalf("template = %s", res.Template)
	}
	if e := checkRebuild(t, proj.Root, res.Created.Path); e.Asset != "templates/spec-rfc.md" {
		t.Fatalf("asset = %s", e.Asset)
	}
}

// movedConfig is the default config with the decisions and specs layers
// moved out of the engineering root.
const movedConfig = `version: 1
tracks:
  engineering: engineering
  user: docs
layers:
  decisions:      {template: adr-madr-minimal, path: adr}
  product:        {template: prd-lean}
  architecture:   {template: architecture-c4-lite}
  specs:          {template: spec-feature, path: specs}
  reference:      {template: reference-cli}
  behaviors:      skip
  implementation: {template: implementation-tech-stack}
`

func TestRun_MovedLayer(t *testing.T) {
	isolate(t)
	for _, tt := range []struct{ kind, want string }{
		{"spec", "specs/login.md"},
		{"decision", "adr/0001-login.md"},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, project.ConfigFile, movedConfig)
			proj := initProject(t, root, initverb.Options{})
			res, err := Run(proj, opts(tt.kind, "Login"))
			if err != nil {
				t.Fatal(err)
			}
			if res.Created.Path != tt.want {
				t.Fatalf("created %s, want %s", res.Created.Path, tt.want)
			}
			checkPage(t, proj, tt.kind, tt.want)
		})
	}
}

func TestRun_ADRNumber(t *testing.T) {
	isolate(t)
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{"empty folder", nil, "0001"},
		{"only 0000", []string{"0000-template.md"}, "0001"},
		{"gaps are not filled", []string{"0001-a.md", "0002-b.md", "0005-e.md"}, "0006"},
		{
			"other names are ignored",
			[]string{"0003-c.md", "notes.md", "12345-x.md", "abcd-x.md", "0009x.md", "9.md", "+123-x.md", "0004"},
			"0004",
		},
		{"any entry counts", []string{"0002-b.md", "0007-old.txt"}, "0008"},
		{"a folder counts", []string{"0002-b.md", "0004-notes/x.md"}, "0005"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t, initverb.Options{})
			for _, f := range tt.files {
				write(t, proj.Root, "engineering/decisions/"+f, "# X\n\n**Status**: accepted\n")
			}
			res, err := Run(proj, opts("decision", "Use SQLite"))
			if err != nil {
				t.Fatal(err)
			}
			want := "engineering/decisions/" + tt.want + "-use-sqlite.md"
			if res.Created.Path != want {
				t.Fatalf("created %s, want %s", res.Created.Path, want)
			}
			if got := checkRebuild(t, proj.Root, want).Vars[templates.VarNumber]; got != tt.want {
				t.Fatalf("number var = %q, want %q", got, tt.want)
			}
			if !strings.HasPrefix(read(t, proj.Root, want), "# ADR-"+tt.want+": Use SQLite\n") {
				t.Fatalf("page H1:\n%s", read(t, proj.Root, want))
			}
		})
	}

	t.Run("missing folder", func(t *testing.T) {
		proj := newProject(t, initverb.Options{})
		if err := os.RemoveAll(filepath.Join(proj.Root, "engineering", "decisions")); err != nil {
			t.Fatal(err)
		}
		res, err := Run(proj, opts("decision", "Use SQLite"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Created.Path != "engineering/decisions/0001-use-sqlite.md" {
			t.Fatalf("created %s", res.Created.Path)
		}
	})
}

func TestSlug(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Use SQLite", "use-sqlite"},
		{"Send logs to a file", "send-logs-to-a-file"},
		{"  --Hello, World!--  ", "hello-world"},
		{"C++ & Go: v1.2", "c-go-v1-2"},
		{"ÄÖÜ café", "caf"},
		{"日本語", ""},
		{"İstanbul", "stanbul"},
		{"K-Kelvin", "kelvin"},
		{"!!!", ""},
		{"a__b", "a-b"},
		{"2026 plan", "2026-plan"},
	}
	for _, tt := range tests {
		if got := Slug(tt.title); got != tt.want {
			t.Errorf("Slug(%q) = %q, want %q", tt.title, got, tt.want)
		}
		if got := Slug(tt.title); got != "" && !ValidSlug(got) {
			t.Errorf("Slug(%q) = %q is not a valid slug", tt.title, got)
		}
	}
}

func TestValidSlug(t *testing.T) {
	for _, s := range []string{"a", "use-sqlite", "v2", "0001-x"} {
		if !ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = false", s)
		}
	}
	for _, s := range []string{"", "-a", "a-", "a--b", "A", "a_b", "a b", "é", "a/b", "../a", ".a"} {
		if ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = true", s)
		}
	}
}

func TestCheckTitle(t *testing.T) {
	for _, s := range []string{"Use SQLite", "C++ & Go", "日本語", "a { b } c", "x -> y"} {
		if err := CheckTitle(s); err != nil {
			t.Errorf("CheckTitle(%q) = %v", s, err)
		}
	}
	for _, s := range []string{"", " ", "\t", "a\nb", "a\tb", "a\rb", "a\x7fb", "a\u0085b", "a b", "{{title}}", "a <!-- b", " a", "a ", "\xff"} {
		if err := CheckTitle(s); codeOf(err) != CodeTitle {
			t.Errorf("CheckTitle(%q) = %v, want %s", s, err, CodeTitle)
		}
	}
}

func TestRun_SlugFlag(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	o := opts("guide", "日本語")
	o.Slug, o.SlugSet = "japanese", true
	res, err := Run(proj, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created.Path != "docs/guides/japanese.md" {
		t.Fatalf("created %s", res.Created.Path)
	}
	if !strings.HasPrefix(read(t, proj.Root, res.Created.Path), "# 日本語\n") {
		t.Fatal("the page H1 is not the title")
	}
}

func TestRun_Readme(t *testing.T) {
	isolate(t)
	t.Run("no user track", func(t *testing.T) {
		proj := newProject(t, initverb.Options{NoUserTrack: true})
		res, err := Run(proj, opts("readme", "Demo"))
		if err != nil {
			t.Fatal(err)
		}
		e := checkRebuild(t, proj.Root, res.Created.Path)
		if got := e.Vars[templates.VarDocumentation]; got != "- [Engineering documentation](engineering/)" {
			t.Fatalf("documentation = %q", got)
		}
		checkPage(t, proj, "readme", "README.md")
	})
	t.Run("track paths with a space", func(t *testing.T) {
		proj := newProject(t, initverb.Options{
			Engineering: "eng docs", EngineeringSet: true, User: "user docs", UserSet: true,
		})
		res, err := Run(proj, opts("readme", "Demo"))
		if err != nil {
			t.Fatal(err)
		}
		e := checkRebuild(t, proj.Root, res.Created.Path)
		if got := e.Vars[templates.VarDocumentation]; got != "- [User documentation](<user docs/>)\n- [Engineering documentation](<eng docs/>)" {
			t.Fatalf("documentation = %q", got)
		}
		checkPage(t, proj, "readme", "README.md")
	})
}

func TestRun_Manifest(t *testing.T) {
	isolate(t)
	t.Run("updated, other entries kept", func(t *testing.T) {
		proj := newProject(t, initverb.Options{})
		before := loadManifest(t, proj.Root)
		res, err := Run(proj, opts("spec", "Login"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Manifest != scaffold.StatusUpdated {
			t.Fatalf("manifest = %s", res.Manifest)
		}
		after := loadManifest(t, proj.Root)
		if len(after.Files) != len(before.Files)+1 {
			t.Fatalf("%d entries, want %d", len(after.Files), len(before.Files)+1)
		}
		for _, e := range before.Files {
			if e.Path == "engineering/specs/README.md" {
				continue
			}
			if !project.EqualEntry(entry(t, after, e.Path), e) {
				t.Errorf("entry %s changed", e.Path)
			}
		}
		if res.Readme.Status != ReadmeUpdated {
			t.Fatalf("readme = %+v", res.Readme)
		}
		checkRebuild(t, proj.Root, "engineering/specs/README.md")
		e := checkRebuild(t, proj.Root, "engineering/specs/login.md")
		want := project.Entry{
			Path: "engineering/specs/login.md", Asset: "templates/spec-feature.md", Source: "embedded",
			Template: e.Template, Rendered: e.Rendered,
			Vars: map[string]string{templates.VarTitle: "Login", templates.VarDate: today},
		}
		if !project.EqualEntry(e, want) {
			t.Fatalf("entry = %+v, want %+v", e, want)
		}
	})
	t.Run("created", func(t *testing.T) {
		proj := newProject(t, initverb.Options{})
		if err := os.Remove(filepath.Join(proj.Root, filepath.FromSlash(project.ManifestFile))); err != nil {
			t.Fatal(err)
		}
		res, err := Run(proj, opts("spec", "Login"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Manifest != scaffold.StatusCreated {
			t.Fatalf("manifest = %s", res.Manifest)
		}
		if m := loadManifest(t, proj.Root); len(m.Files) != 1 {
			t.Fatalf("%d entries, want 1", len(m.Files))
		}
		checkRebuild(t, proj.Root, res.Created.Path)
	})
}

func TestRun_ProjectOverride(t *testing.T) {
	isolate(t)
	proj := newProject(t, initverb.Options{})
	override := "# {{title}}\n\n**Status**: draft\n\n**Date**: {{date}}\n\nThe team's own spec outline.\n"
	write(t, proj.Root, ".lds/assets/templates/spec-feature.md", override)
	res, err := Run(proj, opts("spec", "Login"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "project" {
		t.Fatalf("source = %s", res.Source)
	}
	want := "# Login\n\n**Status**: draft\n\n**Date**: " + today + "\n\nThe team's own spec outline.\n"
	if got := read(t, proj.Root, res.Created.Path); got != want {
		t.Fatalf("page = %q, want %q", got, want)
	}
	e := entry(t, loadManifest(t, proj.Root), res.Created.Path)
	if e.Source != "project" || e.Template != project.HashPrefix+templates.Hash([]byte(override)) ||
		e.Rendered != project.HashPrefix+templates.Hash([]byte(want)) {
		t.Fatalf("entry = %+v", e)
	}
}

// TestRun_Failures checks every failure code. Each failure leaves the
// project as it was: no page, and the manifest unchanged.
func TestRun_Failures(t *testing.T) {
	isolate(t)
	symlinks := func(t *testing.T) {
		t.Helper()
		if err := os.Symlink(t.TempDir(), filepath.Join(t.TempDir(), "probe")); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	tests := []struct {
		name  string
		init  initverb.Options
		setup func(t *testing.T, root string)
		opts  Options
		code  string
		msg   string
	}{
		{
			name: "unknown kind", opts: opts("adr", "X"), code: CodeKind,
			msg: `unknown kind "adr"; choose one of: decision, product, comparison, roadmap, architecture, spec, reference, behavior, implementation, getting-started, guide, explanation, user-reference, readme`,
		},
		{
			name: "appendix", opts: opts("appendix", "X"), code: CodeKind,
			msg: "lds new does not make the appendix kind yet; it will take <page> <title>; choose one of: decision,",
		},
		{name: "empty title", opts: opts("spec", ""), code: CodeTitle, msg: `title "" is empty`},
		{name: "blank title", opts: opts("spec", "  "), code: CodeTitle, msg: `title "  " is empty`},
		{name: "newline in title", opts: opts("spec", "a\nb"), code: CodeTitle, msg: "holds the control character U+000A; a title is one line"},
		{name: "tab in title", opts: opts("spec", "a\tb"), code: CodeTitle, msg: "U+0009"},
		{name: "placeholder in title", opts: opts("spec", "a {{b}}"), code: CodeTitle, msg: `holds "{{"`},
		{name: "comment in title", opts: opts("spec", "a <!-- b"), code: CodeTitle, msg: `holds "<!--"`},
		{name: "space at the end", opts: opts("spec", "Login "), code: CodeTitle, msg: "starts or ends with space"},
		{
			name: "no slug", opts: opts("spec", "日本語"), code: CodeTitle,
			msg: `title "日本語" gives an empty slug: it has no a-z, A-Z or 0-9; pass --slug`,
		},
		{
			name: "invalid --slug", opts: with(opts("spec", "Login"), func(o *Options) { o.Slug, o.SlugSet = "Log_in", true }), code: CodeTitle,
			msg: `--slug "Log_in" is not a slug`,
		},
		{
			name: "empty --slug", opts: with(opts("spec", "Login"), func(o *Options) { o.Slug, o.SlugSet = "", true }), code: CodeTitle,
			msg: `--slug "" is not a slug`,
		},
		{
			name: "file name too long", opts: opts("spec", strings.Repeat("a", 300)), code: CodeTitle,
			msg: "bytes, over the limit of 255; pass a shorter --slug",
		},
		{
			name: "bad --date", opts: with(opts("spec", "Login"), func(o *Options) { o.Date, o.DateSet = "2026-2-3", true }), code: CodeDate,
			msg: `--date "2026-2-3" is not a date in the form YYYY-MM-DD`,
		},
		{
			name: "no such day", opts: with(opts("spec", "Login"), func(o *Options) { o.Date, o.DateSet = "2026-02-30", true }), code: CodeDate,
			msg: `--date "2026-02-30"`,
		},
		{
			name: "date with time", opts: with(opts("spec", "Login"), func(o *Options) { o.Date, o.DateSet = "2026-02-03T00:00:00Z", true }), code: CodeDate,
			msg: `--date "2026-02-03T00:00:00Z"`,
		},
		{
			name: "--template not in the layer", opts: with(opts("spec", "Login"), func(o *Options) { o.Template, o.TemplateSet = "prd-lean", true }),
			code: CodeSelection, msg: `--template "prd-lean" is not a template for layer specs; choose one of: spec-feature, spec-rfc`,
		},
		{
			name: "--template on a fixed kind", opts: with(opts("guide", "Login"), func(o *Options) { o.Template, o.TemplateSet = "user-guide", true }),
			code: CodeSelection, msg: "--template does not apply to kind guide: its one template is user-guide",
		},
		{
			name: "--slug on readme", opts: with(opts("readme", "Demo"), func(o *Options) { o.Slug, o.SlugSet = "demo", true }),
			code: CodeSelection, msg: "--slug does not apply to kind readme: its file is always README.md",
		},
		{
			name: "--date on readme", opts: with(opts("readme", "Demo"), func(o *Options) { o.Date, o.DateSet = today, true }),
			code: CodeSelection, msg: "--date does not apply to kind readme: its template has no date",
		},
		{
			name: "skipped layer", opts: opts("behavior", "Login"), code: CodeLayerSkipped,
			msg: "layer behaviors is skip in .lds/config.yaml, so the project has no behaviors folder",
		},
		{
			name: "no user track", init: initverb.Options{NoUserTrack: true}, opts: opts("guide", "Login"), code: CodeNoUserTrack,
			msg: "the project has no user track (.lds/config.yaml sets no tracks.user), and a guide page goes in the user track",
		},
		{
			name: "page exists", opts: opts("spec", "Login"), code: CodePageExists,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/specs/login.md", "# Login\n") },
			msg:   "engineering/specs/login.md exists; lds new never changes a page that exists: choose another title, or pass --slug",
		},
		{
			name: "README exists", opts: opts("readme", "Demo"), code: CodePageExists,
			setup: func(t *testing.T, root string) { write(t, root, "README.md", "# Demo\n") },
			msg:   "README.md exists; lds new never changes a page that exists",
		},
		{
			name: "symlinked layer folder", opts: opts("spec", "Login"), code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				symlinks(t)
				dir := filepath.Join(root, "engineering", "specs")
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), dir); err != nil {
					t.Fatal(err)
				}
			},
			msg: "engineering/specs is a symlink; lds new does not follow a symlink on a path that it writes",
		},
		{
			name: "symlinked decisions folder", opts: opts("decision", "Use SQLite"), code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				symlinks(t)
				dir := filepath.Join(root, "engineering", "decisions")
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), dir); err != nil {
					t.Fatal(err)
				}
			},
			msg: "engineering/decisions is a symlink; lds new does not follow a symlink on a path that it writes",
		},
		{
			name: "decisions folder is a file", opts: opts("decision", "Use SQLite"), code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				dir := filepath.Join(root, "engineering", "decisions")
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				write(t, root, "engineering/decisions", "x")
			},
			msg: "engineering/decisions is not a folder; lds new needs a folder there",
		},
		{
			name: "ADR 9999", opts: opts("decision", "Use SQLite"), code: CodeNumberLimit,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/decisions/9999-last.md", "# Last\n") },
			msg:   "engineering/decisions holds ADR 9999, and an ADR number has four digits",
		},
		{
			name: "override with an unknown placeholder", opts: opts("spec", "Login"), code: scaffold.CodeTemplateInvalid,
			setup: func(t *testing.T, root string) {
				write(t, root, ".lds/assets/templates/spec-feature.md", "# {{title}}\n\n**Date**: {{date}}\n\n{{owner}}\n")
			},
			msg: "/.lds/assets/templates/spec-feature.md): lds new has no value for {{owner}}; a spec page takes exactly {{date}}, {{title}}",
		},
		{
			name: "override with a missing placeholder", opts: opts("spec", "Login"), code: scaffold.CodeTemplateInvalid,
			setup: func(t *testing.T, root string) {
				write(t, root, ".lds/assets/templates/spec-feature.md", "# {{title}}\n")
			},
			msg: "): the template does not use {{date}}; a spec page takes exactly {{date}}, {{title}}",
		},
		{
			name: "override with an invalid placeholder", opts: opts("spec", "Login"), code: scaffold.CodeTemplateInvalid,
			setup: func(t *testing.T, root string) {
				write(t, root, ".lds/assets/templates/spec-feature.md", "# {{title}} {{date}} {{a.b}}\n")
			},
			msg: `invalid placeholder name(s) "a.b"`,
		},
		{
			name: "invalid manifest", opts: opts("spec", "Login"), code: project.CodeManifestInvalid,
			setup: func(t *testing.T, root string) { write(t, root, project.ManifestFile, "nope: 1\n") },
			msg:   "manifest.yaml: not a valid manifest",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t, tt.init)
			if tt.setup != nil {
				tt.setup(t, proj.Root)
			}
			before := tree(t, proj.Root)
			res, err := Run(proj, tt.opts)
			if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("Run = %+v, %v; want %s with %q", res, err, tt.code, tt.msg)
			}
			if after := tree(t, proj.Root); !maps.Equal(before, after) {
				t.Fatal("the failed run changed the project")
			}
		})
	}
}

func with(o Options, fn func(*Options)) Options {
	fn(&o)
	return o
}

// TestRun_ManifestWriteFails checks a manifest write that fails after the
// page exists: the error names the page.
func TestRun_ManifestWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	isolate(t)
	proj := newProject(t, initverb.Options{})
	lds := filepath.Join(proj.Root, ".lds")
	if err := os.Chmod(lds, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lds, 0o755) })
	_, err := Run(proj, opts("spec", "Login"))
	if err == nil || !strings.Contains(err.Error(), "created before the failure: engineering/specs/login.md") {
		t.Fatalf("Run = %v", err)
	}
	if read(t, proj.Root, "engineering/specs/login.md") == "" {
		t.Fatal("the page is empty")
	}
}
