package newverb

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/verbs/check"
	initverb "github.com/procrastivity/lds/internal/verbs/init"
)

// appendixOpts are the options of `lds new appendix <parent> <title>`,
// run from the folder cwd.
func appendixOpts(cwd, parent, title string) Options {
	o := opts(appendixKind, title)
	o.Parent, o.Cwd = parent, cwd
	return o
}

// findingKeys lists check's findings and skips, without line numbers: a
// line moves when lds new adds the appendix link.
func findingKeys(t *testing.T, proj *project.Project) map[string]bool {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, f := range report.Findings {
		out[f.Path+" "+f.Code+" "+f.Message] = true
	}
	for _, s := range report.Skipped {
		out["skipped "+s.Path+" "+s.Code+" "+s.Reason] = true
	}
	return out
}

// checkAppendix runs check after lds new added the appendix app to the
// parent page: no appendix.* and no link.* finding; the appendix has only
// content.guidance findings; every other finding was there before.
func checkAppendix(t *testing.T, proj *project.Project, before map[string]bool, app string) {
	t.Helper()
	report, err := check.Run(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		switch {
		case strings.HasPrefix(f.Code, "appendix.") || strings.HasPrefix(f.Code, "link."):
		case f.Path == app && f.Code == "content.guidance":
			continue
		case f.Path != app && before[f.Path+" "+f.Code+" "+f.Message]:
			continue
		}
		t.Errorf("%s:%d: %s: %s: %s", f.Path, f.Line, f.Severity, f.Code, f.Message)
	}
	for _, s := range report.Skipped {
		if !before["skipped "+s.Path+" "+s.Code+" "+s.Reason] {
			t.Errorf("skipped: %s:%d: %s: %s", s.Path, s.Line, s.Code, s.Reason)
		}
	}
}

// manifestEntry returns the manifest entry of rel, and false when there
// is none.
func manifestEntry(t *testing.T, root, rel string) (project.Entry, bool) {
	t.Helper()
	for _, e := range loadManifest(t, root).Files {
		if e.Path == rel {
			return e, true
		}
	}
	return project.Entry{}, false
}

// refCLISection is the Appendices section of the reference-cli template:
// a guidance comment and no list.
const refCLISection = "## Appendices\n\n<!-- lds: When a section grows past the size thresholds, move it to an\n"

func TestRun_Appendix(t *testing.T) {
	isolate(t)
	type step struct {
		title string
		want  string // the appendix, relative to the root
	}
	tests := []struct {
		name   string
		config string // a .lds/config.yaml to init with, or ""
		// setup makes the parent page; it returns its path.
		setup func(t *testing.T, proj *project.Project) string
		// cwd is the folder, below the root, that Run starts from.
		cwd   string
		steps []step
		// wantParent checks the parent page after the last step; before
		// is the page before the first step.
		wantParent func(t *testing.T, before, after string)
	}{
		{
			name: "no Appendices section",
			setup: func(t *testing.T, proj *project.Project) string {
				return mustRun(t, proj, opts("spec", "Login"))
			},
			steps: []step{{"Examples", "engineering/specs/appendices/login/examples.md"}},
			wantParent: func(t *testing.T, before, after string) {
				want := strings.TrimRight(before, "\n") + "\n\n## Appendices\n\n- [Examples](appendices/login/examples.md)\n"
				equal(t, after, want)
			},
		},
		{
			name: "a section with a list",
			setup: func(t *testing.T, proj *project.Project) string {
				write(t, proj.Root, "engineering/specs/login.md",
					"# Login\n\n## Appendices\n\n- Notes on the old flow\n  that run on.\n- Notes on tokens\n\n<!-- a person's note -->\n\n## See Also\n\nNothing.\n")
				return "engineering/specs/login.md"
			},
			steps: []step{{"Examples", "engineering/specs/appendices/login/examples.md"}},
			wantParent: func(t *testing.T, _, after string) {
				equal(t, after, "# Login\n\n## Appendices\n\n- Notes on the old flow\n  that run on.\n- Notes on tokens\n"+
					"- [Examples](appendices/login/examples.md)\n\n<!-- a person's note -->\n\n## See Also\n\nNothing.\n")
			},
		},
		{
			name: "a section with only a guidance comment",
			setup: func(t *testing.T, proj *project.Project) string {
				return mustRun(t, proj, opts("reference", "CLI"))
			},
			cwd:   "engineering/reference",
			steps: []step{{"Error catalog", "engineering/reference/appendices/cli/error-catalog.md"}},
			wantParent: func(t *testing.T, before, after string) {
				if !strings.Contains(before, refCLISection) {
					t.Fatalf("the reference-cli page has no guidance-only Appendices section:\n%s", before)
				}
				equal(t, after, strings.Replace(before, "## Appendices\n\n",
					"## Appendices\n\n- [Error catalog](appendices/cli/error-catalog.md)\n\n", 1))
			},
		},
		{
			name: "an Appendices heading in a code fence",
			setup: func(t *testing.T, proj *project.Project) string {
				write(t, proj.Root, "engineering/specs/login.md", "# Login\n\n```markdown\n## Appendices\n\n- [X](x.md)\n```\n\n\n")
				return "engineering/specs/login.md"
			},
			steps: []step{{"Examples", "engineering/specs/appendices/login/examples.md"}},
			wantParent: func(t *testing.T, _, after string) {
				equal(t, after, "# Login\n\n```markdown\n## Appendices\n\n- [X](x.md)\n```\n\n## Appendices\n\n- [Examples](appendices/login/examples.md)\n")
			},
		},
		{
			name:   "a moved layer",
			config: movedConfig,
			setup: func(t *testing.T, proj *project.Project) string {
				return mustRun(t, proj, opts("spec", "Login"))
			},
			cwd:   "specs",
			steps: []step{{"Examples", "specs/appendices/login/examples.md"}},
			wantParent: func(t *testing.T, _, after string) {
				if !strings.HasSuffix(after, "\n\n## Appendices\n\n- [Examples](appendices/login/examples.md)\n") {
					t.Fatalf("parent:\n%s", after)
				}
			},
		},
		{
			name: "two appendices of one page",
			setup: func(t *testing.T, proj *project.Project) string {
				return mustRun(t, proj, opts("reference", "CLI"))
			},
			steps: []step{
				{"Error catalog", "engineering/reference/appendices/cli/error-catalog.md"},
				{"Shell completion", "engineering/reference/appendices/cli/shell-completion.md"},
			},
			wantParent: func(t *testing.T, before, after string) {
				equal(t, after, strings.Replace(before, "## Appendices\n\n",
					"## Appendices\n\n- [Error catalog](appendices/cli/error-catalog.md)\n- [Shell completion](appendices/cli/shell-completion.md)\n\n", 1))
			},
		},
		{
			name: "a title that is not usable as link text",
			setup: func(t *testing.T, proj *project.Project) string {
				write(t, proj.Root, "engineering/architecture/system.md", "# System\n\nText.")
				return "engineering/architecture/system.md"
			},
			steps: []step{{`Errors [v2]`, "engineering/architecture/appendices/system/errors-v2.md"}},
			wantParent: func(t *testing.T, _, after string) {
				equal(t, after, "# System\n\nText.\n\n## Appendices\n\n- [errors-v2.md](appendices/system/errors-v2.md)\n")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var proj *project.Project
			if tt.config != "" {
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				write(t, root, project.ConfigFile, tt.config)
				proj = initProject(t, root, initverb.Options{})
			} else {
				proj = newProject(t, initverb.Options{})
			}
			parent := tt.setup(t, proj)
			parentFile := filepath.Join(proj.Root, filepath.FromSlash(parent))
			if err := os.Chmod(parentFile, 0o640); err != nil {
				t.Fatal(err)
			}
			before := read(t, proj.Root, parent)
			entryBefore, hadEntry := manifestEntry(t, proj.Root, parent)
			findings := findingKeys(t, proj)
			cwd := filepath.Join(proj.Root, filepath.FromSlash(tt.cwd))
			arg, err := filepath.Rel(cwd, parentFile)
			if err != nil {
				t.Fatal(err)
			}

			for _, s := range tt.steps {
				res, err := Run(proj, appendixOpts(cwd, arg, s.title))
				if err != nil {
					t.Fatal(err)
				}
				want := Result{
					SchemaVersion: 1, Root: proj.Root, Kind: appendixKind, Template: "appendix", Source: "embedded",
					Created: scaffold.Created{Path: s.want, SHA256: templates.Hash([]byte(read(t, proj.Root, s.want)))},
					Readme:  Readme{Status: ReadmeNone}, Manifest: scaffold.StatusUpdated,
				}
				if res.Parent == nil || *res.Parent != (Parent{Path: parent, Status: ParentUpdated}) {
					t.Fatalf("parent = %+v", res.Parent)
				}
				res.Parent = nil
				if !reflect.DeepEqual(*res, want) {
					t.Fatalf("result = %+v\nwant %+v", res, want)
				}

				e := checkRebuild(t, proj.Root, s.want)
				wantVars := map[string]string{
					templates.VarTitle:       s.title,
					templates.VarDate:        today,
					templates.VarParent:      "../../" + path.Base(parent),
					templates.VarParentTitle: scaffold.TitleOf([]byte(before), path.Base(parent)),
				}
				if e.Asset != "templates/appendix.md" || e.Source != "embedded" || !maps.Equal(e.Vars, wantVars) {
					t.Fatalf("entry = %+v, want vars %v", e, wantVars)
				}
				page := read(t, proj.Root, s.want)
				wantHead := "# " + s.title + "\n\n> **Parent**: [" + wantVars[templates.VarParentTitle] + "](../../" + path.Base(parent) + ")\n\n**Date**: " + today + "\n"
				if !strings.HasPrefix(page, wantHead) {
					t.Fatalf("appendix:\n%s\nwant it to start with:\n%s", page, wantHead)
				}
				checkAppendix(t, proj, findings, s.want)
				findings = findingKeys(t, proj)
			}

			tt.wantParent(t, before, read(t, proj.Root, parent))
			info, err := os.Stat(parentFile)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o640 {
				t.Fatalf("parent mode = %v, want 0640", info.Mode().Perm())
			}
			entryAfter, hasEntry := manifestEntry(t, proj.Root, parent)
			if hadEntry != hasEntry || !project.EqualEntry(entryBefore, entryAfter) {
				t.Fatalf("the parent's manifest entry changed: %+v, %v -> %+v, %v", entryBefore, hadEntry, entryAfter, hasEntry)
			}
		})
	}
}

// mustRun runs lds new with o and returns the created page.
func mustRun(t *testing.T, proj *project.Project, o Options) string {
	t.Helper()
	res, err := Run(proj, o)
	if err != nil {
		t.Fatal(err)
	}
	return res.Created.Path
}

func equal(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestLinkAppendix(t *testing.T) {
	const item = "- [A](appendices/p/a.md)"
	tests := []struct {
		name, in, want string
	}{
		{"empty page", "", "## Appendices\n\n" + item + "\n"},
		{"no newline at the end", "# P\n\nText.", "# P\n\nText.\n\n## Appendices\n\n" + item + "\n"},
		{"blank lines at the end", "# P\n\nText.\n\n  \n\n", "# P\n\nText.\n\n## Appendices\n\n" + item + "\n"},
		{"CRLF", "# P\r\n\r\nText.\r\n", "# P\r\n\r\nText.\r\n\r\n## Appendices\r\n\r\n" + item + "\r\n"},
		{
			"CRLF list", "# P\r\n\r\n## Appendices\r\n\r\n- [B](b.md)\r\n",
			"# P\r\n\r\n## Appendices\r\n\r\n- [B](b.md)\r\n" + item + "\r\n",
		},
		{"heading at the end", "# P\n\n## Appendices", "# P\n\n## Appendices\n\n" + item + "\n"},
		{"heading with blank lines after it", "# P\n\n## Appendices\n\n\n", "# P\n\n## Appendices\n\n" + item + "\n"},
		{
			"heading text without case, closing hashes", "# P\n\n## APPENDICES ##\nText.\n",
			"# P\n\n## APPENDICES ##\n\n" + item + "\n\nText.\n",
		},
		{
			"list with nested items and a fence", "# P\n\n## Appendices\n\n1. [B](b.md)\n   - sub\n\n   ```\n   code\n   ```\n\nAfter.\n",
			"# P\n\n## Appendices\n\n1. [B](b.md)\n   - sub\n\n   ```\n   code\n   ```\n" + item + "\n\nAfter.\n",
		},
		{
			"the last of two lists", "## Appendices\n\n- [B](b.md)\n\nText.\n\n* [C](c.md)\n\n### Sub\n\n## Next\n\n- other\n",
			"## Appendices\n\n- [B](b.md)\n\nText.\n\n* [C](c.md)\n" + item + "\n\n### Sub\n\n## Next\n\n- other\n",
		},
		{
			"a list in an H3 of the section", "## Appendices\n\n### Old\n\n- [B](b.md)\n\n# Next\n",
			"## Appendices\n\n### Old\n\n- [B](b.md)\n" + item + "\n\n# Next\n",
		},
		{
			"a list in the next section is not used", "## Appendices\n\nText.\n\n## Next\n\n- other\n",
			"## Appendices\n\n" + item + "\n\nText.\n\n## Next\n\n- other\n",
		},
		{
			"the first of two sections", "## Appendices\n\n## Appendices\n\n- [B](b.md)\n",
			"## Appendices\n\n" + item + "\n\n## Appendices\n\n- [B](b.md)\n",
		},
		{"H3 Appendices is not the section", "### Appendices\n", "### Appendices\n\n## Appendices\n\n" + item + "\n"},
		{"quoted heading is not the section", "> ## Appendices\n", "> ## Appendices\n\n## Appendices\n\n" + item + "\n"},
		{
			"front matter", "---\ntitle: P\n---\n## Appendices\n",
			"---\ntitle: P\n---\n## Appendices\n\n" + item + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := linkAppendix("p.md", tt.in, item)
			if err != nil {
				t.Fatal(err)
			}
			equal(t, got, tt.want)
		})
	}

	for _, in := range []string{"# P\n\n```\ncode\n", "# P\n\n~~~\n## Appendices\n"} {
		if _, err := linkAppendix("p.md", in, item); codeOf(err) != CodeAppendixParent ||
			!strings.Contains(err.Error(), "in p.md, the appendix link would not be a link that check reads") {
			t.Errorf("linkAppendix(%q) = %v; want %s", in, err, CodeAppendixParent)
		}
	}
}

func TestRun_AppendixFailures(t *testing.T) {
	isolate(t)
	symlinks := func(t *testing.T) {
		t.Helper()
		if err := os.Symlink(t.TempDir(), filepath.Join(t.TempDir(), "probe")); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	spec := func(t *testing.T, root string) { write(t, root, "engineering/specs/login.md", "# Login\n") }
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, outside, "x.md", "# X\n")
	tests := []struct {
		name   string
		setup  func(t *testing.T, root string)
		cwd    string // below the root
		parent string
		title  string
		mod    func(*Options)
		code   string
		msg    string
	}{
		{
			name: "missing page", parent: "engineering/specs/nope.md", code: CodePageNotFound,
			msg: "engineering/specs/nope.md does not exist; name an existing page, as a path from the current folder",
		},
		{
			name: "missing page from a subfolder", cwd: "engineering", parent: "specs/nope.md", code: CodePageNotFound,
			msg: "engineering/specs/nope.md does not exist",
		},
		{name: "empty page path", parent: "", code: CodeAppendixParent, msg: "the page path is empty"},
		{
			name: "outside the root", parent: "../x.md", code: CodeAppendixParent,
			msg: "../x.md is outside the project root",
		},
		{
			name: "absolute path outside the root", parent: filepath.Join(outside, "x.md"), code: CodeAppendixParent,
			msg: "x.md is outside the project root",
		},
		{name: "the root", parent: ".", code: CodeAppendixParent, msg: ". is the project root, not a page"},
		{
			name: "README", parent: "engineering/specs/README.md", code: CodeAppendixParent,
			msg: "engineering/specs/README.md is a folder's README index; only a page in an engineering layer folder takes appendices",
		},
		{
			name: "ADR", parent: "engineering/decisions/0001-use-go.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) {
				write(t, root, "engineering/decisions/0001-use-go.md", "# ADR-0001: Use Go\n")
			},
			msg: "engineering/decisions/0001-use-go.md is an ADR, and ADRs never take appendices",
		},
		{
			name: "an appendix", parent: "engineering/specs/appendices/login/examples.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) {
				spec(t, root)
				write(t, root, "engineering/specs/appendices/login/examples.md", "# Examples\n")
			},
			msg: "engineering/specs/appendices/login/examples.md is an appendix (it is in engineering/specs/appendices/); an appendix takes no appendices of its own",
		},
		{
			name: "user track", parent: "docs/guides/logs.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) { write(t, root, "docs/guides/logs.md", "# Logs\n") },
			msg:   "docs/guides/logs.md is in the user track (docs/); only a page in an engineering layer folder takes appendices",
		},
		{
			name: "a folder below a layer", parent: "engineering/specs/old/login.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/specs/old/login.md", "# Login\n") },
			msg: "engineering/specs/old/login.md is not directly in an engineering layer folder; a page that takes appendices is directly in one of: " +
				"engineering/product/, engineering/architecture/, engineering/specs/, engineering/reference/, engineering/implementation/",
		},
		{
			name: "hidden file", parent: "engineering/specs/.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/specs/.md", "# Hidden\n") },
			msg:   "engineering/specs/.md is a hidden file",
		},
		{
			name: "not a .md file", parent: "engineering/specs/login.txt", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/specs/login.txt", "Login\n") },
			msg:   "engineering/specs/login.txt is not a Markdown page; the page that takes an appendix is a .md file",
		},
		{
			name: "skipped layer", parent: "engineering/behaviors/login.md", code: CodeLayerSkipped,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/behaviors/login.md", "# Login\n") },
			msg:   "engineering/behaviors/login.md is in the folder of layer behaviors, which is skip in .lds/config.yaml",
		},
		{
			name: "symlinked parent", parent: "engineering/specs/login.md", code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				symlinks(t)
				write(t, root, "engineering/specs/real.md", "# Real\n")
				if err := os.Symlink("real.md", filepath.Join(root, "engineering", "specs", "login.md")); err != nil {
					t.Fatal(err)
				}
			},
			msg: "engineering/specs/login.md is a symlink; lds new does not follow a symlink",
		},
		{
			name: "symlinked layer folder", parent: "engineering/specs/login.md", code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				symlinks(t)
				dir := filepath.Join(root, "engineering", "specs")
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				target := t.TempDir()
				write(t, target, "login.md", "# Login\n")
				if err := os.Symlink(target, dir); err != nil {
					t.Fatal(err)
				}
			},
			msg: "engineering/specs is a symlink",
		},
		{
			name: "symlinked appendices folder", parent: "engineering/specs/login.md", code: scaffold.CodeUnsafePath,
			setup: func(t *testing.T, root string) {
				symlinks(t)
				spec(t, root)
				if err := os.Symlink(t.TempDir(), filepath.Join(root, "engineering", "specs", "appendices")); err != nil {
					t.Fatal(err)
				}
			},
			msg: "engineering/specs/appendices is a symlink",
		},
		{
			name: "--template", parent: "engineering/specs/login.md", setup: spec, code: CodeSelection,
			mod: func(o *Options) { o.Template, o.TemplateSet = "appendix", true },
			msg: "--template does not apply to kind appendix: its one template is appendix",
		},
		{
			name: "appendix exists", parent: "engineering/specs/login.md", code: CodePageExists,
			setup: func(t *testing.T, root string) {
				spec(t, root)
				write(t, root, "engineering/specs/appendices/login/examples.md", "# Examples\n")
			},
			msg: "engineering/specs/appendices/login/examples.md exists; lds new never changes a page that exists: choose another title, or pass --slug",
		},
		{
			name: "open code fence at the end", parent: "engineering/specs/login.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) {
				write(t, root, "engineering/specs/login.md", "# Login\n\n```\ncode\n")
			},
			msg: "in engineering/specs/login.md, the appendix link would not be a link that check reads",
		},
		{
			name: "not UTF-8", parent: "engineering/specs/login.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) { write(t, root, "engineering/specs/login.md", "# Login\n\xff\n") },
			msg:   "engineering/specs/login.md is not UTF-8 text",
		},
		{
			name: "too large", parent: "engineering/specs/login.md", code: CodeAppendixParent,
			setup: func(t *testing.T, root string) {
				write(t, root, "engineering/specs/login.md", "# Login\n"+strings.Repeat("x", scaffold.MaxPageBytes))
			},
			msg: "engineering/specs/login.md is over 1048576 bytes",
		},
		{
			name: "invalid title", parent: "engineering/specs/login.md", setup: spec, title: "a\nb", code: CodeTitle,
			msg: "holds the control character U+000A",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proj := newProject(t, initverb.Options{})
			if tt.setup != nil {
				tt.setup(t, proj.Root)
			}
			title := tt.title
			if title == "" {
				title = "Examples"
			}
			o := appendixOpts(filepath.Join(proj.Root, filepath.FromSlash(tt.cwd)), tt.parent, title)
			if tt.mod != nil {
				tt.mod(&o)
			}
			before := tree(t, proj.Root)
			res, err := Run(proj, o)
			if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("Run = %+v, %v; want %s with %q", res, err, tt.code, tt.msg)
			}
			if after := tree(t, proj.Root); !maps.Equal(before, after) {
				t.Fatal("the failed run changed the project")
			}
		})
	}
}

// TestRun_AppendixParentWriteFails checks a parent write that fails after
// the appendix exists: the error names the appendix, the manifest records
// it, and the parent stays as it was.
func TestRun_AppendixParentWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	isolate(t)
	proj := newProject(t, initverb.Options{})
	write(t, proj.Root, "engineering/specs/login.md", "# Login\n")
	specs := filepath.Join(proj.Root, "engineering", "specs")
	if err := os.MkdirAll(filepath.Join(specs, "appendices", "login"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(specs, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(specs, 0o755) })
	_, err := Run(proj, appendixOpts(proj.Root, "engineering/specs/login.md", "Examples"))
	if err == nil || !strings.Contains(err.Error(), "writing engineering/specs/login.md") ||
		!strings.Contains(err.Error(), "created before the failure: engineering/specs/appendices/login/examples.md") {
		t.Fatalf("Run = %v", err)
	}
	if read(t, proj.Root, "engineering/specs/login.md") != "# Login\n" {
		t.Fatal("the parent changed")
	}
	checkRebuild(t, proj.Root, "engineering/specs/appendices/login/examples.md")
	des, err := os.ReadDir(specs)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".") {
			t.Fatalf("scratch file %s is left", de.Name())
		}
	}
}

// TestRun_AppendixManifestWriteFails checks a manifest write that fails
// after the appendix and the parent link exist: the error names both.
func TestRun_AppendixManifestWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	isolate(t)
	proj := newProject(t, initverb.Options{})
	write(t, proj.Root, "engineering/specs/login.md", "# Login\n")
	lds := filepath.Join(proj.Root, ".lds")
	if err := os.Chmod(lds, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lds, 0o755) })
	_, err := Run(proj, appendixOpts(proj.Root, "engineering/specs/login.md", "Examples"))
	if err == nil || !strings.Contains(err.Error(), "created before the failure: engineering/specs/appendices/login/examples.md") ||
		!strings.HasSuffix(err.Error(), "; updated before the failure: engineering/specs/login.md") {
		t.Fatalf("Run = %v", err)
	}
	equal(t, read(t, proj.Root, "engineering/specs/login.md"), "# Login\n\n## Appendices\n\n- [Examples](appendices/login/examples.md)\n")
}
