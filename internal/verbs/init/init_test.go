package initverb

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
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

// tempRoot returns a new, canonical project folder. With fixture set, it
// holds a copy of testdata/<fixture>.
func tempRoot(t *testing.T, fixture string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if fixture != "" {
		if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", fixture))); err != nil {
			t.Fatal(err)
		}
	}
	return root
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

// tree lists every file and symlink below root, sorted, with forward
// slashes, and the bytes of each regular file.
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

func createdPaths(res *Result) []string {
	var out []string
	for _, c := range res.Created {
		out = append(out, c.Path)
	}
	return out
}

// ldsConfig is lds's own hand-written config, the golden layout.
func ldsConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".lds", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// checkClean runs check on root and fails on any error finding.
func checkClean(t *testing.T, root string) {
	t.Helper()
	cfg, err := project.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := check.Run(&project.Project{Root: root, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		if f.Severity == check.Error {
			t.Errorf("check: %s:%d: %s: %s", f.Path, f.Line, f.Code, f.Message)
		}
	}
}

// checkManifest re-renders each manifest entry from its template, found
// by hash, and its vars: the result must be the file on disk, and its hash
// the recorded one (decision 2: render(template, vars) rebuilds the file).
// Entries from an override are checked against the file's hash only.
// Each entry in edited is a README that init recorded as hand-edited: its
// render must give the recorded hash, and the file must differ from it.
func checkManifest(t *testing.T, root string, edited ...string) *project.Manifest {
	t.Helper()
	m, err := project.ParseManifest(project.ManifestFile, []byte(read(t, root, project.ManifestFile)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(m.Files, func(a, b project.Entry) int { return strings.Compare(a.Path, b.Path) }) {
		t.Error("manifest entries are not sorted by path")
	}
	for _, e := range m.Files {
		file := read(t, root, e.Path)
		hand := slices.Contains(edited, e.Path)
		if got := project.HashPrefix + templates.Hash([]byte(file)); (got != e.Rendered) != hand {
			t.Errorf("%s: file hash %s, manifest rendered %s, hand-edited %v", e.Path, got, e.Rendered, hand)
		}
		if hand {
			file = ""
		}
		if e.Source != "embedded" {
			continue
		}
		tmpl, ok := templates.ByHash(strings.TrimPrefix(e.Template, project.HashPrefix))
		if !ok {
			t.Errorf("%s: template %s not found by hash", e.Path, e.Template)
			continue
		}
		out, err := templates.Render(tmpl, e.Vars)
		if err != nil {
			t.Errorf("%s: %v", e.Path, err)
			continue
		}
		switch {
		case hand && project.HashPrefix+templates.Hash(out) != e.Rendered:
			t.Errorf("%s: render(template, vars) does not give the recorded hash", e.Path)
		case !hand && string(out) != file:
			t.Errorf("%s: render(template, vars) does not rebuild the file:\n%s\nwant:\n%s", e.Path, out, file)
		}
	}
	return m
}

var defaultReadmes = []string{
	"docs/README.md",
	"engineering/README.md",
	"engineering/architecture/README.md",
	"engineering/decisions/README.md",
	"engineering/implementation/README.md",
	"engineering/product/README.md",
	"engineering/reference/README.md",
	"engineering/specs/README.md",
}

func withConfigAndManifest(readmes []string) []string {
	out := append([]string{project.ConfigFile, project.IgnoreFile}, readmes...)
	return append(out, project.ManifestFile)
}

func TestRun_Fresh(t *testing.T) {
	isolate(t)
	tests := []struct {
		name      string
		opts      Options
		config    string // "" means lds's own config
		created   []string
		absent    []string
		behaviors bool
	}{
		{
			name:    "defaults",
			created: withConfigAndManifest(defaultReadmes),
			absent:  []string{"engineering/behaviors"},
		},
		{
			name:      "custom flags and a moved user track",
			behaviors: true,
			opts: Options{
				Layers:      []string{"behaviors=behavior-gherkin", "reference=skip", "specs=spec-rfc", "specs=spec-rfc"},
				Engineering: "eng", EngineeringSet: true,
				User: "site/user docs", UserSet: true,
			},
			config: `version: 1
tracks:
  engineering: eng
  user: "site/user docs"
layers:
  decisions:      {template: adr-madr-minimal}
  product:        {template: prd-lean}
  architecture:   {template: architecture-c4-lite}
  specs:          {template: spec-rfc}
  reference:      skip
  behaviors:      {template: behavior-gherkin}
  implementation: {template: implementation-tech-stack}
thresholds:
  code_block_lines: 50
  table_rows: 20
  list_items: 10
`,
			created: withConfigAndManifest([]string{
				"eng/README.md",
				"eng/architecture/README.md",
				"eng/behaviors/README.md",
				"eng/decisions/README.md",
				"eng/implementation/README.md",
				"eng/product/README.md",
				"eng/specs/README.md",
				"site/user docs/README.md",
			}),
			absent: []string{"eng/reference", "docs", "engineering"},
		},
		{
			name: "no user track",
			opts: Options{NoUserTrack: true, Layers: []string{"product=skip"}},
			config: `version: 1
tracks:
  engineering: engineering
layers:
  decisions:      {template: adr-madr-minimal}
  product:        skip
  architecture:   {template: architecture-c4-lite}
  specs:          {template: spec-feature}
  reference:      {template: reference-cli}
  behaviors:      skip
  implementation: {template: implementation-tech-stack}
thresholds:
  code_block_lines: 50
  table_rows: 20
  list_items: 10
`,
			created: withConfigAndManifest([]string{
				"engineering/README.md",
				"engineering/architecture/README.md",
				"engineering/decisions/README.md",
				"engineering/implementation/README.md",
				"engineering/reference/README.md",
				"engineering/specs/README.md",
			}),
			absent: []string{"docs", "engineering/product"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempRoot(t, "")
			res, err := Run(root, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != StatusCreated || res.Config != StatusCreated || res.Manifest != StatusCreated || len(res.Kept) != 0 || res.Root != root {
				t.Fatalf("result = %+v", res)
			}
			if got := createdPaths(res); !slices.Equal(got, tt.created) {
				t.Fatalf("created = %q\nwant %q", got, tt.created)
			}
			for _, c := range res.Created {
				if c.SHA256 != templates.Hash([]byte(read(t, root, c.Path))) {
					t.Errorf("%s: sha256 %s does not match the file", c.Path, c.SHA256)
				}
			}
			// Nothing else is written: no empty folders, no skipped layers.
			files := tree(t, root)
			if len(files) != len(tt.created) {
				t.Fatalf("files on disk %v, want only the created ones", files)
			}
			for _, rel := range tt.absent {
				if _, err := os.Lstat(filepath.Join(root, rel)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s exists: %v", rel, err)
				}
			}
			want := tt.config
			if want == "" {
				want = ldsConfig(t)
			}
			if got := read(t, root, project.ConfigFile); got != want {
				t.Fatalf("config:\n%s\nwant:\n%s", got, want)
			}
			eng := "engineering"
			if tt.opts.EngineeringSet {
				eng = tt.opts.Engineering
			}
			authority := strings.SplitN(read(t, root, eng+"/README.md"), "## Authority order\n", 2)[1]
			if strings.Contains(authority, "Behaviors") != tt.behaviors {
				t.Fatalf("authority order does not match behaviors selection:\n%s", authority)
			}
			productRank, userRank := "2. Product", "7. The user track"
			if tt.behaviors {
				productRank, userRank = "3. Product", "8. The user track"
				if !strings.Contains(authority, "2. Behaviors, but only when they run in CI and pass.") {
					t.Fatalf("Behaviors lost its authority rule:\n%s", authority)
				}
			}
			if !strings.Contains(authority, productRank) || !strings.Contains(authority, userRank) {
				t.Fatalf("authority order has incorrect ranks:\n%s", authority)
			}
			m := checkManifest(t, root)
			// The manifest records the READMEs: not the config, the
			// ignore file or itself.
			if len(m.Files) != len(tt.created)-3 {
				t.Fatalf("manifest has %d entries, want %d", len(m.Files), len(tt.created)-3)
			}
			checkClean(t, root)

			// A second run is current, and changes nothing.
			again, err := Run(root, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if again.Status != StatusCurrent || again.Config != StatusCurrent || again.Ignore != StatusCurrent || again.Manifest != StatusCurrent || len(again.Created) != 0 {
				t.Fatalf("rerun = %+v", again)
			}
			if !slices.Equal(again.Kept, tt.created[2:len(tt.created)-1]) {
				t.Fatalf("rerun kept %q", again.Kept)
			}
			if after := tree(t, root); !mapsEqual(after, files) {
				t.Fatal("the rerun changed the tree")
			}
		})
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// TestRun_UserReadmeLinksEngineering checks the {{engineering}} value for
// moved tracks: the link resolves, so check finds no broken link.
func TestRun_UserReadmeLinksEngineering(t *testing.T) {
	isolate(t)
	tests := []struct {
		eng, user, want string
	}{
		{"engineering", "docs", "[engineering documentation](../engineering/)"},
		{"docs/engineering", "docs/user", "[engineering documentation](../engineering/)"},
		{"engineering", "site/docs", "[engineering documentation](../../engineering/)"},
		{"design docs", "docs", "[engineering documentation](<../design docs/>)"},
	}
	for _, tt := range tests {
		t.Run(tt.eng+"+"+tt.user, func(t *testing.T) {
			root := tempRoot(t, "")
			_, err := Run(root, Options{Engineering: tt.eng, EngineeringSet: true, User: tt.user, UserSet: true})
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, root, tt.user+"/README.md"); !strings.Contains(got, tt.want) {
				t.Fatalf("user README has no %q:\n%s", tt.want, got)
			}
			checkClean(t, root)
		})
	}
}

// TestRun_MovedLayer checks the engineering README's link to a layer
// folder that the config moves outside the engineering root.
func TestRun_MovedLayer(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	write(t, root, project.ConfigFile, strings.Replace(ldsConfig(t),
		"specs:          {template: spec-feature}", "specs:          {template: spec-feature, path: specs}", 1))
	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(createdPaths(res), "specs/README.md") {
		t.Fatalf("created %q", createdPaths(res))
	}
	if got := read(t, root, "engineering/README.md"); !strings.Contains(got, "- [Specs](../specs/)\n") {
		t.Fatalf("engineering README:\n%s", got)
	}
	checkClean(t, root)
}

// TestRun_AuthorityLink checks the authority order's link to the decisions
// README for each place and state of that README. check fails on a dead
// link, so checkClean proves each one.
func TestRun_AuthorityLink(t *testing.T) {
	const linked = "1. Decisions: the accepted ADRs and their amendments. To change one,\n   follow [Change an accepted ADR]("
	const plain = "1. Decisions: the accepted ADRs and their amendments. To change one, add\n   an amendment or write a new ADR that supersedes it.\n"
	const layer = "decisions:      {template: adr-madr-minimal}"
	moved := func(to string) string {
		return "decisions:      {template: adr-madr-minimal, path: " + to + "}"
	}
	tests := []struct {
		name  string
		layer string
		// readme is the text of a decisions README that exists before init.
		readme string
		want   string
	}{
		{name: "default", want: linked + "decisions/README.md#change-an-accepted-adr).\n"},
		{name: "moved", layer: moved("adr"), want: linked + "../adr/README.md#change-an-accepted-adr).\n"},
		{name: "moved with a space", layer: moved(`"the adr"`), want: linked + "<../the adr/README.md#change-an-accepted-adr>).\n"},
		{name: "moved with a parenthesis", layer: moved(`"adr(1)"`), want: linked + "../adr%281%29/README.md#change-an-accepted-adr).\n"},
		{name: "skip", layer: "decisions:      skip", want: plain},
		{name: "own README without the heading", readme: "# Decisions\n\n## Rules\n", want: plain},
		{name: "own README with the heading", readme: "# Decisions\n\n## Change an accepted ADR\n", want: linked + "decisions/README.md#change-an-accepted-adr).\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			root := tempRoot(t, "")
			config := ldsConfig(t)
			if !strings.Contains(config, layer) {
				t.Fatalf("config has no line %q", layer)
			}
			if tt.layer != "" {
				config = strings.Replace(config, layer, tt.layer, 1)
			}
			write(t, root, project.ConfigFile, config)
			if tt.readme != "" {
				write(t, root, "engineering/decisions/README.md", tt.readme)
			}
			if _, err := Run(root, Options{}); err != nil {
				t.Fatal(err)
			}
			if got := read(t, root, "engineering/README.md"); !strings.Contains(got, tt.want) {
				t.Fatalf("engineering README lacks %q:\n%s", tt.want, got)
			}
			checkClean(t, root)
		})
	}
}

// TestRun_FreshNoFindings checks that a fresh project has no finding of
// any severity, and that its decisions README keeps the headings that
// projects link to.
func TestRun_FreshNoFindings(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := check.Run(&project.Project{Root: root, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 {
		t.Errorf("findings: %+v", report.Findings)
	}
	readme := read(t, root, "engineering/decisions/README.md")
	for _, h := range []string{"Change an accepted ADR", "Write an amendment", "Administrative changes"} {
		if !strings.Contains(readme, "\n## "+h+"\n") {
			t.Errorf("decisions README has no heading %q", h)
		}
	}
}

func TestRun_Index(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "pages")
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	product := read(t, root, "engineering/product/README.md")
	wantIndex := "\n- [compare (old).md](compare%20%28old%29.md)\n" +
		"- [glossary.md](glossary.md)\n" +
		"- [Road map](<road map.md>)\n" +
		"- [Vision](vision.md)\n"
	if !strings.HasSuffix(product, wantIndex) {
		t.Fatalf("product README:\n%s\nwant it to end with:\n%s", product, wantIndex)
	}
	if got := read(t, root, "engineering/decisions/README.md"); !strings.HasSuffix(got, "\n- [Use LDS](0001-use-lds.md)\n") {
		t.Fatalf("decisions README:\n%s", got)
	}
	user := read(t, root, "docs/README.md")
	for _, want := range []string{
		"\n- [Install *lds*](getting-started/install.md)\n",
		"\n- [CLI](reference/cli.md)\n",
		"how to do one task.\n\nNo pages yet.\n",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("user README has no %q:\n%s", want, user)
		}
	}
	if got := read(t, root, "engineering/specs/README.md"); !strings.HasSuffix(got, "\nNo pages yet.\n") {
		t.Fatalf("specs README:\n%s", got)
	}
	checkManifest(t, root)
	checkClean(t, root)
}

// TestRun_IndexFeature indexes the .feature files of the behaviors
// folder, titled from their Feature: line, next to its .md pages. Other
// folders list .md pages only.
func TestRun_IndexFeature(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	write(t, root, "engineering/behaviors/login.feature", "# a comment\n@tag\n  Feature:   Log in  \n\n  Scenario: ok\n")
	write(t, root, "engineering/behaviors/bare.feature", "Scenario: no feature line\n")
	write(t, root, "engineering/behaviors/odd.FEATURE", "Feature: A [b]\n")
	write(t, root, "engineering/behaviors/notes.md", "# Notes\n")
	write(t, root, "engineering/specs/login.feature", "Feature: Log in\n")
	if _, err := Run(root, Options{Layers: []string{"behaviors=behavior-gherkin"}}); err != nil {
		t.Fatal(err)
	}
	wantIndex := "\n- [bare.feature](bare.feature)\n" +
		"- [Log in](login.feature)\n" +
		"- [Notes](notes.md)\n" +
		"- [odd.FEATURE](odd.FEATURE)\n"
	if got := read(t, root, "engineering/behaviors/README.md"); !strings.HasSuffix(got, wantIndex) {
		t.Fatalf("behaviors README:\n%s\nwant it to end with:\n%s", got, wantIndex)
	}
	if got := read(t, root, "engineering/specs/README.md"); !strings.HasSuffix(got, "\nNo pages yet.\n") {
		t.Fatalf("specs README:\n%s", got)
	}
	checkManifest(t, root)
	checkClean(t, root)
}

// TestRun_OddNamesPassCheck indexes pages whose names need a special link
// destination, and runs check: every page is linked, and no link breaks.
func TestRun_OddNamesPassCheck(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	names := []string{"a b.md", "a (1).md", "c#.md", "why?.md", "a:b.md", "100%.md", "<x>.md", "[x].md", "{{y}}.md", "Up.MD"}
	for _, n := range names {
		write(t, root, "engineering/product/"+n, "# T\n")
		write(t, root, "docs/guides/"+n, "# T\n")
	}
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	checkClean(t, root)
	checkManifest(t, root)
}

func TestRun_ExistingConfig(t *testing.T) {
	isolate(t)
	tests := []struct {
		name string
		opts Options
		code string
		msg  string
	}{
		{name: "agrees, no flags"},
		{name: "agrees with each named key", opts: Options{
			Layers:      []string{"decisions=adr-y-statement", "architecture=skip"},
			Engineering: "engineering", EngineeringSet: true,
			User: "docs", UserSet: true,
		}},
		{
			name: "disagrees on a layer", opts: Options{Layers: []string{"specs=spec-rfc"}}, code: CodeConfigDiffers,
			msg: `layers.specs is "spec-feature", but --layer gives "spec-rfc"`,
		},
		{
			name: "disagrees on a skipped layer", opts: Options{Layers: []string{"architecture=architecture-arc42"}}, code: CodeConfigDiffers,
			msg: `layers.architecture is "skip", but --layer gives "architecture-arc42"`,
		},
		{
			name: "disagrees on a default the config does not use", opts: Options{Layers: []string{"decisions=adr-madr-minimal"}}, code: CodeConfigDiffers,
			msg: `layers.decisions is "adr-y-statement", but --layer gives "adr-madr-minimal"`,
		},
		{
			name: "disagrees on the engineering track", opts: Options{Engineering: "eng", EngineeringSet: true}, code: CodeConfigDiffers,
			msg: `tracks.engineering is "engineering", but --engineering gives "eng"`,
		},
		{
			name: "disagrees on the user track", opts: Options{User: "site", UserSet: true}, code: CodeConfigDiffers,
			msg: `tracks.user is "docs", but --user gives "site"`,
		},
		{
			name: "no user track", opts: Options{NoUserTrack: true}, code: CodeConfigDiffers,
			msg: `tracks.user is "docs", but --no-user-track gives no user track`,
		},
		{name: "an invalid flag is checked first", opts: Options{Layers: []string{"specs=nope"}}, code: CodeSelection},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempRoot(t, "existing")
			before := tree(t, root)
			res, err := Run(root, tt.opts)
			if tt.code != "" {
				if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
					t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), tt.code, tt.msg)
				}
				if tt.code == CodeConfigDiffers && !strings.HasPrefix(err.Error(), filepath.Join(root, ".lds", "config.yaml")+": ") {
					t.Fatalf("err = %v, want it to name the file", err)
				}
				if !mapsEqual(tree(t, root), before) {
					t.Fatal("a refused run changed the tree")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := []string{
				project.IgnoreFile,
				"docs/README.md",
				"engineering/README.md",
				"engineering/product/README.md",
				"engineering/reference/README.md",
				"engineering/specs/README.md",
				project.ManifestFile,
			}
			if res.Config != StatusCurrent || res.Status != StatusCreated || !slices.Equal(createdPaths(res), want) {
				t.Fatalf("result = %+v, created %q", res, createdPaths(res))
			}
			if !slices.Equal(res.Kept, []string{"engineering/decisions/README.md"}) {
				t.Fatalf("kept = %q", res.Kept)
			}
			if read(t, root, project.ConfigFile) != before[project.ConfigFile] {
				t.Fatal("init changed the config")
			}
			if read(t, root, "engineering/decisions/README.md") != before["engineering/decisions/README.md"] {
				t.Fatal("init changed a kept README")
			}
			if want := []Recorded{{Path: "engineering/decisions/README.md", Match: scaffold.MatchEdited}}; !slices.Equal(res.Recorded, want) {
				t.Fatalf("recorded = %+v", res.Recorded)
			}
			if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], "engineering/decisions/README.md matches no render of templates/readme-decisions.md, so init recorded it as hand-edited;") {
				t.Fatalf("warnings = %q", res.Warnings)
			}
			checkManifest(t, root, "engineering/decisions/README.md")
			if got := read(t, root, "engineering/README.md"); !strings.Contains(got, "- [Decisions](decisions/)\n- [Product](product/)\n- [Specs](specs/)\n- [Reference](reference/)\n\n") {
				t.Fatalf("engineering README:\n%s", got)
			}
			checkClean(t, root)
		})
	}
}

func TestRun_InvalidState(t *testing.T) {
	isolate(t)
	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
		code  string
		msg   string
	}{
		{
			name:  "invalid config",
			setup: func(t *testing.T, root string) { write(t, root, project.ConfigFile, "version: 2\n") },
			code:  project.CodeConfigInvalid, msg: "version 2 is not supported",
		},
		{
			name:  "empty config",
			setup: func(t *testing.T, root string) { write(t, root, project.ConfigFile, "") },
			code:  project.CodeConfigInvalid, msg: "the file is empty",
		},
		{
			name:  "manifest not YAML",
			setup: func(t *testing.T, root string) { write(t, root, project.ManifestFile, "version: [\n") },
			code:  project.CodeManifestInvalid, msg: "manifest.yaml: not a valid manifest",
		},
		{
			name: "manifest unknown key",
			setup: func(t *testing.T, root string) {
				write(t, root, project.ManifestFile, "version: 1\nfiles: []\nextra: 1\n")
			},
			code: project.CodeManifestInvalid, msg: "field extra not found",
		},
		{
			name:  "manifest version",
			setup: func(t *testing.T, root string) { write(t, root, project.ManifestFile, "version: 3\nfiles: []\n") },
			code:  project.CodeManifestInvalid, msg: "version 3 is not supported",
		},
		{
			name: "manifest bad hash",
			setup: func(t *testing.T, root string) {
				write(t, root, project.ManifestFile, "version: 1\nfiles:\n  - path: a/README.md\n    asset: templates/readme-user.md\n    source: embedded\n    template: abc\n    vars: {}\n    rendered: abc\n")
			},
			code: project.CodeManifestInvalid, msg: `template "abc" is not sha256:`,
		},
		{
			name:  "manifest empty",
			setup: func(t *testing.T, root string) { write(t, root, project.ManifestFile, "") },
			code:  project.CodeManifestInvalid, msg: "the file is empty",
		},
		{
			name: "override with an unknown placeholder",
			setup: func(t *testing.T, root string) {
				if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "override-bad"))); err != nil {
					t.Fatal(err)
				}
			},
			code: scaffold.CodeTemplateInvalid, msg: "lds init has no value for {{owner}}; this README takes {{index}}",
		},
		{
			name: "override with an invalid placeholder",
			setup: func(t *testing.T, root string) {
				write(t, root, ".lds/assets/templates/readme-specs.md", "# Specs\n\n{{a-b}}\n")
			},
			code: scaffold.CodeTemplateInvalid, msg: `invalid placeholder name(s) "a-b"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempRoot(t, "")
			tt.setup(t, root)
			before := tree(t, root)
			_, err := Run(root, Options{})
			if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), tt.code, tt.msg)
			}
			if !mapsEqual(tree(t, root), before) {
				t.Fatal("a failed run changed the tree")
			}
		})
	}
}

func TestRun_Selection(t *testing.T) {
	isolate(t)
	tests := []struct {
		name string
		opts Options
		msg  string
	}{
		{"no equals", Options{Layers: []string{"specs"}}, `--layer "specs": want <layer>=<template> or <layer>=skip`},
		{"empty value", Options{Layers: []string{"specs="}}, `--layer "specs="`},
		{"unknown layer", Options{Layers: []string{"features=x"}}, `unknown layer "features"`},
		{"unknown template", Options{Layers: []string{"specs=adr-madr-minimal"}}, `"adr-madr-minimal" is not a template for layer specs; choose one of: spec-feature, spec-rfc, or skip`},
		{"twice, different", Options{Layers: []string{"specs=spec-rfc", "specs=skip"}}, `--layer gives layer specs twice, as "spec-rfc" and as "skip"`},
		{"user and no user track", Options{UserSet: true, User: "docs", NoUserTrack: true}, "--user and --no-user-track do not go together"},
		{"absolute track", Options{EngineeringSet: true, Engineering: "/eng"}, `--engineering "/eng" must be a clean relative path`},
		{"escaping track", Options{UserSet: true, User: "../docs"}, `--user "../docs" must be a clean relative path`},
		{"unclean track", Options{UserSet: true, User: "docs/"}, `--user "docs/" must be a clean relative path`},
		{"empty track", Options{EngineeringSet: true, Engineering: ""}, "--engineering must not be empty"},
		{"track in .lds", Options{EngineeringSet: true, Engineering: ".lds/eng"}, `--engineering ".lds/eng" must not be inside .lds/`},
		{"overlap", Options{EngineeringSet: true, Engineering: "docs/eng"}, `the engineering track "docs/eng" and the user track "docs" must not overlap`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempRoot(t, "")
			_, err := Run(root, tt.opts)
			if codeOf(err) != CodeSelection || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), CodeSelection, tt.msg)
			}
			if len(tree(t, root)) != 0 {
				t.Fatal("a failed run wrote files")
			}
		})
	}
}

func TestRun_Override(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "override")
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	tmpl := read(t, root, ".lds/assets/templates/readme-decisions.md")
	want, err := templates.Render([]byte(tmpl), map[string]string{"index": templates.EmptyIndex})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "engineering/decisions/README.md"); got != string(want) {
		t.Fatalf("decisions README:\n%s\nwant:\n%s", got, want)
	}
	m := checkManifest(t, root)
	for _, e := range m.Files {
		wantSource := "embedded"
		if e.Path == "engineering/decisions/README.md" {
			wantSource = "project"
			if e.Template != project.HashPrefix+templates.Hash([]byte(tmpl)) {
				t.Errorf("template hash %s is not the override's", e.Template)
			}
		}
		if e.Source != wantSource {
			t.Errorf("%s: source %q, want %q", e.Path, e.Source, wantSource)
		}
	}
	checkClean(t, root)
}

func TestRun_UnsafePath(t *testing.T) {
	isolate(t)
	tests := []struct {
		name  string
		setup func(t *testing.T, root, elsewhere string)
		path  string
		why   string
	}{
		{"symlinked layer folder", func(t *testing.T, root, elsewhere string) {
			mkdir(t, root, "engineering")
			symlink(t, elsewhere, filepath.Join(root, "engineering", "decisions"))
		}, "engineering/decisions", "is a symlink"},
		{"symlinked track root", func(t *testing.T, root, elsewhere string) {
			symlink(t, elsewhere, filepath.Join(root, "docs"))
		}, "docs", "is a symlink"},
		{"symlinked README", func(t *testing.T, root, elsewhere string) {
			mkdir(t, root, "engineering/specs")
			symlink(t, filepath.Join(elsewhere, "x.md"), filepath.Join(root, "engineering", "specs", "README.md"))
		}, "engineering/specs/README.md", "is a symlink"},
		{"symlinked .lds", func(t *testing.T, root, elsewhere string) {
			symlink(t, elsewhere, filepath.Join(root, ".lds"))
		}, ".lds", "is a symlink"},
		{"symlinked config", func(t *testing.T, root, elsewhere string) {
			write(t, elsewhere, "config.yaml", ldsConfig(t))
			mkdir(t, root, ".lds")
			symlink(t, filepath.Join(elsewhere, "config.yaml"), filepath.Join(root, ".lds", "config.yaml"))
		}, ".lds/config.yaml", "is a symlink"},
		{"symlinked manifest", func(t *testing.T, root, elsewhere string) {
			mkdir(t, root, ".lds")
			symlink(t, filepath.Join(elsewhere, "m.yaml"), filepath.Join(root, ".lds", "manifest.yaml"))
		}, ".lds/manifest.yaml", "is a symlink"},
		{"file where a folder goes", func(t *testing.T, root, _ string) {
			write(t, root, "engineering/product", "a file\n")
		}, "engineering/product", "is not a folder"},
		{"folder where a README goes", func(t *testing.T, root, _ string) {
			mkdir(t, root, "engineering/README.md")
		}, "engineering/README.md", "is not a regular file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempRoot(t, "")
			elsewhere := t.TempDir()
			tt.setup(t, root, elsewhere)
			before := tree(t, root)
			_, err := Run(root, Options{})
			if codeOf(err) != scaffold.CodeUnsafePath || err.Error() != tt.path+" "+tt.why+messageTail(tt.why) {
				t.Fatalf("err = %v (%s), want %s: %s %s", err, codeOf(err), scaffold.CodeUnsafePath, tt.path, tt.why)
			}
			if !mapsEqual(tree(t, root), before) {
				t.Fatal("a refused run changed the tree")
			}
			if entries, _ := os.ReadDir(elsewhere); len(entries) > 1 {
				t.Fatal("init wrote through the symlink")
			}
		})
	}
}

func messageTail(why string) string {
	switch why {
	case "is a symlink":
		return "; lds init does not follow a symlink on a path that it writes"
	case "is not a folder":
		return "; lds init needs a folder there"
	default:
		return "; lds init needs a file there"
	}
}

func mkdir(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestRun_ManifestUpdate(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	// A person removes two READMEs, and the manifest gets an entry that
	// init does not own.
	for _, rel := range []string{"engineering/specs/README.md", "docs/README.md"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	m, err := project.ParseManifest(project.ManifestFile, []byte(read(t, root, project.ManifestFile)))
	if err != nil {
		t.Fatal(err)
	}
	other := project.Entry{
		Path: "engineering/product/vision.md", Asset: "templates/prd-lean.md", Source: "embedded",
		Template: project.HashPrefix + strings.Repeat("a", 64), Vars: map[string]string{"title": "Vision"},
		Rendered: project.HashPrefix + strings.Repeat("b", 64),
	}
	write(t, root, "engineering/product/vision.md", "# Vision\n")
	m.Files = append(m.Files, other)
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, project.ManifestFile, string(data))

	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest != StatusCurrent || !slices.Equal(createdPaths(res), []string{"docs/README.md", "engineering/specs/README.md"}) {
		t.Fatalf("result = %+v (same bytes again: the entries are unchanged)", res)
	}

	// Now with a page in specs: the recreated README's index differs, so
	// its entry is replaced, and the manifest is updated in place.
	if err := os.Remove(filepath.Join(root, "engineering", "specs", "README.md")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "engineering/specs/login.md", "# Login\n")
	res, err = Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest != StatusUpdated || res.Status != StatusCreated || !slices.Equal(createdPaths(res), []string{"engineering/specs/README.md"}) {
		t.Fatalf("result = %+v", res)
	}
	m2, err := project.ParseManifest(project.ManifestFile, []byte(read(t, root, project.ManifestFile)))
	if err != nil {
		t.Fatal(err)
	}
	var found, kept bool
	for _, e := range m2.Files {
		if e.Path == "engineering/specs/README.md" {
			found = e.Vars["index"] == "- [Login](login.md)"
		}
		if e.Path == other.Path {
			kept = project.EqualEntry(e, other)
		}
	}
	if !found || !kept {
		t.Fatalf("manifest after update: found=%v kept=%v\n%s", found, kept, read(t, root, project.ManifestFile))
	}
}

func TestRun_PartialFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	isolate(t)
	root := tempRoot(t, "")
	// The product folder exists and is read-only, so its README cannot be
	// created. The READMEs before it in path order are created.
	mkdir(t, root, "engineering/product")
	if err := os.Chmod(filepath.Join(root, "engineering", "product"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "engineering", "product"), 0o755) })

	res, err := Run(root, Options{})
	if err == nil {
		t.Fatal("no error")
	}
	want := []string{
		project.ConfigFile,
		project.IgnoreFile,
		"docs/README.md",
		"engineering/README.md",
		"engineering/architecture/README.md",
		"engineering/decisions/README.md",
		"engineering/implementation/README.md",
		project.ManifestFile,
	}
	if !slices.Equal(createdPaths(res), want) {
		t.Fatalf("created %q, want %q", createdPaths(res), want)
	}
	if !strings.Contains(err.Error(), "init: writing engineering/product/README.md: permission denied") ||
		!strings.HasSuffix(err.Error(), "; created before the failure: "+strings.Join(want, ", ")) {
		t.Fatalf("err = %v", err)
	}
	m := checkManifest(t, root)
	if len(m.Files) != 5 {
		t.Fatalf("manifest has %d entries, want the 5 created READMEs", len(m.Files))
	}
}

func TestFindRoot(t *testing.T) {
	outer := tempRoot(t, "")
	mkdir(t, outer, ".lds")
	mkdir(t, outer, "sub/deeper")
	plain := tempRoot(t, "")
	mkdir(t, plain, "sub")
	file := filepath.Join(plain, "file")
	write(t, plain, "file", "x\n")
	linkDir := filepath.Join(t.TempDir(), "link")
	symlink(t, plain, linkDir)

	tests := []struct {
		name, cwd, override, want, code, msg string
	}{
		{name: "cwd", cwd: plain, want: plain},
		{name: "cwd is a project", cwd: outer, want: outer},
		{name: "override", cwd: outer, override: filepath.Join(plain, "sub"), want: filepath.Join(plain, "sub")},
		{name: "override is canonicalized", cwd: outer, override: linkDir, want: plain},
		{
			name: "nested from cwd", cwd: filepath.Join(outer, "sub", "deeper"), code: CodeNestedProject,
			msg: filepath.Join(outer, "sub", "deeper") + " is inside the LDS project at " + outer + ", which holds .lds/; lds init does not start a project inside another one. To init that project, run lds init --project-root " + outer,
		},
		{name: "nested by override", cwd: plain, override: filepath.Join(outer, "sub"), code: CodeNestedProject, msg: "lds init --project-root " + outer},
		{name: "override missing", cwd: plain, override: filepath.Join(plain, "nope"), code: project.CodeRootNotFound, msg: "--project-root " + filepath.Join(plain, "nope") + ": no such folder"},
		{name: "override is a file", cwd: plain, override: file, code: project.CodeRootNotFound, msg: ": not a folder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindRoot(tt.cwd, tt.override)
			if tt.code != "" {
				if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
					t.Fatalf("err = %v (%s), want %s with %q", err, codeOf(err), tt.code, tt.msg)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("FindRoot = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestRenderConfig_Golden(t *testing.T) {
	sel, err := parseSelection(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(RenderConfig(sel.cfg)), ldsConfig(t); got != want {
		t.Fatalf("lds's selections render:\n%s\nwant lds's .lds/config.yaml:\n%s", got, want)
	}
	// lds's own config loads to the same value that its selections give.
	cfg, err := project.ParseConfig("lds", []byte(ldsConfig(t)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(RenderConfig(cfg), []byte(ldsConfig(t))) {
		t.Fatal("lds's config does not render back to its own bytes")
	}
}

func TestYAMLString(t *testing.T) {
	for _, s := range []string{"docs", "a/b-c_d.e", "true", "yes", "null", "1", "0x1", "1e3", "a b", "a: b", "#x", "-x", "~", "é", `a"b`} {
		out := yamlString(s)
		cfg := ldsConfig(t)
		cfg = strings.Replace(cfg, "user: docs", "user: "+out, 1)
		parsed, err := project.ParseConfig("x", []byte(cfg))
		if err != nil {
			if codeOf(err) == project.CodeConfigInvalid && strings.Contains(err.Error(), "must be a clean relative path") {
				continue // a valid string, but not a valid track
			}
			t.Errorf("yamlString(%q) = %s: %v", s, out, err)
			continue
		}
		if parsed.Tracks.User != s {
			t.Errorf("yamlString(%q) = %s reads back as %q", s, out, parsed.Tracks.User)
		}
	}
}

// TestReadmeTemplatesAreKnown keeps init's README list in step with the
// templates package: each README init writes has an embedded template.
func TestReadmeTemplatesAreKnown(t *testing.T) {
	cfg, err := parseSelection(Options{Layers: []string{"behaviors=behavior-gherkin"}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := safefsRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	list := scaffold.Readmes(r, cfg.cfg)
	for _, rd := range list {
		if _, err := rootassets.FS.ReadFile(rd.Template.Asset); err != nil {
			t.Errorf("%s: %v", rd.Path, err)
		}
	}
}

func safefsRoot(dir string) (*safefs.Root, error) {
	return safefs.New(dir)
}

// TestRun_IgnoreUpdated checks that init appends the updates/ line to a
// .lds/.gitignore that lacks it, keeps the other lines, and reports the
// run as a write.
func TestRun_IgnoreUpdated(t *testing.T) {
	isolate(t)
	root := tempRoot(t, "")
	if _, err := Run(root, Options{}); err != nil {
		t.Fatal(err)
	}
	write(t, root, project.IgnoreFile, "# mine\nscratch/\n")

	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusCreated || res.Ignore != StatusUpdated || len(res.Created) != 0 || res.Manifest != StatusCurrent {
		t.Fatalf("result = %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(project.IgnoreFile)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# mine\nscratch/\nupdates/\n" {
		t.Fatalf("ignore file = %q", got)
	}
	var out strings.Builder
	if err := WriteText(&out, res); err != nil {
		t.Fatal(err)
	}
	if out.String() != "updated .lds/.gitignore\n" {
		t.Fatalf("text = %q", out.String())
	}

	again, err := Run(root, Options{})
	if err != nil || again.Status != StatusCurrent || again.Ignore != StatusCurrent {
		t.Fatalf("rerun = %+v, %v", again, err)
	}
}
