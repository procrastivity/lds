package newverb

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
)

// verb is new's name in the messages of package scaffold.
const verb = "new"

// appendixKind is the kind that takes <page> <title>.
const appendixKind = "appendix"

// The codes of the failures that Run raises itself. Package scaffold
// gives scaffold.CodeUnsafePath and scaffold.CodeTemplateInvalid, and
// package project gives project.CodeManifestInvalid.
const (
	// CodeKind is an unknown kind.
	CodeKind = "validation.kind"
	// CodeTitle is a title that is not one usable line, a title that gives
	// no slug, or a --slug that is not valid.
	CodeTitle = "validation.title"
	// CodeDate is a --date that is not YYYY-MM-DD.
	CodeDate = "validation.date"
	// CodeSelection is a --template that the kind cannot use, or a flag
	// that does not apply to the kind.
	CodeSelection = "validation.selection"
	// CodeLayerSkipped is a layer kind whose layer is skip in the config.
	CodeLayerSkipped = "refusal.layer-skipped"
	// CodeNoUserTrack is a user-track kind in a project with no user
	// track.
	CodeNoUserTrack = "refusal.no-user-track"
	// CodePageExists is a page file that exists already.
	CodePageExists = "refusal.page-exists"
	// CodeNumberLimit is a decisions folder that holds ADR 9999: the next
	// number has no four-digit form.
	CodeNumberLimit = "refusal.adr-number-limit"
)

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// README status values of a Result (new plan, item F). ReadmeNone is a
// page in a folder that has no README index: the root README.
const (
	ReadmeNone            = "none"
	ReadmeCreated         = scaffold.IndexCreated
	ReadmeUpdated         = scaffold.IndexUpdated
	ReadmeCurrent         = scaffold.IndexCurrent
	ReadmeKeptModified    = scaffold.IndexKeptModified
	ReadmeKeptUnmanaged   = scaffold.IndexKeptUnmanaged
	ReadmeKeptBaseUnknown = scaffold.IndexKeptBaseUnknown
	ReadmeMissing         = scaffold.IndexMissing
)

// DateLayout is the form of {{date}} and of --date.
const DateLayout = "2006-01-02"

// maxFileName is the longest file name, in bytes, that lds new writes. It
// is the limit of the usual file systems.
const maxFileName = 255

// Options are the arguments and flags of one run.
type Options struct {
	// Kind and Title are the first and the last argument.
	Kind  string
	Title string
	// Parent is the <page> argument of the appendix kind: a path to the
	// parent page, absolute or relative to Cwd. Other kinds do not use it.
	Parent string
	// Cwd is the folder that a relative Parent starts from. "" is the
	// process's current folder.
	Cwd string
	// Template is --template. TemplateSet tells whether the flag was
	// given.
	Template    string
	TemplateSet bool
	// Slug is --slug. SlugSet tells whether the flag was given.
	Slug    string
	SlugSet bool
	// Date is --date. DateSet tells whether the flag was given.
	Date    string
	DateSet bool
	// Now is the clock for the default date. Nil is time.Now.
	Now func() time.Time
}

// Readme is the README part of a Result.
type Readme struct {
	// Path is the README that indexes the page, or "".
	Path string `json:"path"`
	// Status is one of the Readme* values.
	Status string `json:"status"`
	// Warning tells why the README was kept, or that it is missing, and
	// how to link the page. It is "" when the README was updated, was
	// current, or there is none.
	Warning string `json:"warning,omitempty"`
}

// Result is the outcome of one run, and the --json payload.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	Kind          string `json:"kind"`
	// Template is the template name, such as spec-rfc.
	Template string `json:"template"`
	// Source is the asset chain link that gave the template: embedded,
	// default, override or project.
	Source string `json:"source"`
	// Created is the page, relative to the root, with its sha256.
	Created scaffold.Created `json:"created"`
	Readme  Readme           `json:"readme"`
	// Readmes holds all index results when a user page has two indexes.
	// Readme keeps the track root result for existing consumers.
	Readmes []scaffold.IndexResult `json:"readmes,omitempty"`
	// Parent is the page that got a link to the new appendix. It is nil
	// for the other kinds.
	Parent *Parent `json:"parent,omitempty"`
	// Manifest is scaffold.StatusCreated or scaffold.StatusUpdated.
	Manifest string `json:"manifest"`
}

// Kinds returns the kinds that lds new makes, in the order of
// templates.Kinds.
func Kinds() []string {
	return templates.Kinds()
}

// Run makes one page in proj. It checks every argument and flag, finds
// the folder, the file name and the template, renders the page, and
// probes its path, all before it writes anything. Then it creates the
// page, adds it to its folder's README index (scaffold.UpdateIndex), and
// writes the manifest once, with the page's entry and the README's. A
// README that it cannot update is kept, with a warning in the Result.
// When the README or manifest write fails, the error names the page that
// Run created, and the manifest records only what is on disk.
//
// The appendix kind makes an appendix of the page opts.Parent, and adds a
// link to it in that page instead of a README index (see runAppendix).
func Run(proj *project.Project, opts Options) (*Result, error) {
	k, err := kind(opts.Kind)
	if err != nil {
		return nil, err
	}
	if err := CheckTitle(opts.Title); err != nil {
		return nil, err
	}
	if err := checkFlags(k, opts); err != nil {
		return nil, err
	}
	var slug string
	if k.Naming != templates.NamingReadme {
		if slug, err = pageSlug(opts); err != nil {
			return nil, err
		}
	}
	var date string
	if slices.Contains(k.Vars, templates.VarDate) {
		if date, err = pageDate(opts); err != nil {
			return nil, err
		}
	}
	if k.Place == templates.PlaceAppendix {
		return runAppendix(proj, k, opts, slug, date)
	}
	cfg := proj.Config
	dir, tmplName, err := place(cfg, k, opts)
	if err != nil {
		return nil, err
	}
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}

	vars := map[string]string{templates.VarTitle: opts.Title}
	if date != "" {
		vars[templates.VarDate] = date
	}
	var file string
	switch k.Naming {
	case templates.NamingNumber:
		n, err := nextNumber(root, dir, path.Join(dir, slug+k.Ext))
		if err != nil {
			return nil, err
		}
		number := fmt.Sprintf("%04d", n)
		vars[templates.VarNumber] = number
		file = number + "-" + slug + k.Ext
	case templates.NamingReadme:
		vars[templates.VarDocumentation] = documentation(cfg)
		file = scaffold.ReadmeName
	default:
		file = slug + k.Ext
	}
	if len(file) > maxFileName {
		return nil, ldserr.New(CodeTitle, fmt.Sprintf("the file name %s is %d bytes, over the limit of %d; pass a shorter --slug", file, len(file), maxFileName))
	}
	rel := path.Join(dir, file)

	page, source, err := render(proj.Root, k, tmplName, rel, vars)
	if err != nil {
		return nil, err
	}
	present, err := scaffold.Probe(root, verb, rel)
	if err != nil {
		return nil, err
	}
	if present {
		return nil, pageExists(k, rel)
	}
	manifest, manifestPresent, err := scaffold.LoadManifest(root, verb)
	if err != nil {
		return nil, err
	}

	w := &scaffold.Writer{Root: root, Verb: verb, Manifest: manifest, ManifestPresent: manifestPresent}
	if err := templates.SaveBase(root, project.BasesDir, page.Template); err != nil {
		return nil, scaffold.WriteError(verb, project.BasesDir, err)
	}
	if err := w.Create(rel, page.Data); err != nil {
		var lerr *ldserr.Error
		if !errors.As(err, &lerr) && errors.Is(err, fs.ErrExist) {
			// The page appeared after the probe.
			return nil, pageExists(k, rel)
		}
		return nil, err
	}
	w.Entries = append(w.Entries, page.Entry)

	readme := Readme{Status: ReadmeNone}
	indexes, err := scaffold.UpdateIndexes(w, cfg, []string{rel}, scaffold.PagesAdded)
	if err != nil {
		return nil, w.Fail(err)
	}
	if len(indexes) > 0 {
		u := indexes[0]
		readme = Readme{Path: u.Path, Status: u.Status, Warning: u.Warning}
	}
	if len(indexes) < 2 {
		indexes = nil
	}

	// Fail must not write the manifest again after WriteManifest failed.
	w.ManifestStatus = scaffold.StatusCurrent
	status, err := w.WriteManifest()
	if err != nil {
		return nil, w.Fail(err)
	}
	return &Result{
		SchemaVersion: SchemaVersion,
		Root:          proj.Root,
		Kind:          k.Name,
		Template:      tmplName,
		Source:        source,
		Created:       w.Created[0],
		Readme:        readme,
		Readmes:       indexes,
		Manifest:      status,
	}, nil
}

// kind returns the kind called name. An unknown kind is a CodeKind
// failure that lists the kinds.
func kind(name string) (templates.KindInfo, error) {
	k, ok := templates.Kind(name)
	if !ok {
		return templates.KindInfo{}, ldserr.New(CodeKind, fmt.Sprintf("unknown kind %q; choose one of: %s", name, strings.Join(Kinds(), ", ")))
	}
	return k, nil
}

// checkFlags refuses a flag that does not apply to the kind: --template on
// a kind with one template, and --slug and --date on the root README,
// which has a fixed file name and no date.
func checkFlags(k templates.KindInfo, opts Options) error {
	switch {
	case opts.TemplateSet && k.Template != "":
		return ldserr.New(CodeSelection, fmt.Sprintf("--template does not apply to kind %s: its one template is %s", k.Name, k.Template))
	case opts.SlugSet && k.Naming == templates.NamingReadme:
		return ldserr.New(CodeSelection, fmt.Sprintf("--slug does not apply to kind %s: its file is always %s", k.Name, scaffold.ReadmeName))
	case opts.DateSet && !slices.Contains(k.Vars, templates.VarDate):
		return ldserr.New(CodeSelection, fmt.Sprintf("--date does not apply to kind %s: its template has no date", k.Name))
	}
	return nil
}

// pageDate is --date, or today in local time.
func pageDate(opts Options) (string, error) {
	if !opts.DateSet {
		now := opts.Now
		if now == nil {
			now = time.Now
		}
		return now().Format(DateLayout), nil
	}
	t, err := time.Parse(DateLayout, opts.Date)
	if err != nil || t.Format(DateLayout) != opts.Date {
		return "", ldserr.New(CodeDate, fmt.Sprintf("--date %q is not a date in the form YYYY-MM-DD", opts.Date))
	}
	return opts.Date, nil
}

// place returns the page's folder below the root ("" for the root) and
// its template name. It refuses a skipped layer, a user kind with no user
// track, and a --template that is not in the layer's catalog.
func place(cfg *project.Config, k templates.KindInfo, opts Options) (dir, tmpl string, err error) {
	switch k.Place {
	case templates.PlaceLayer:
		l, ok := cfg.Layer(k.Folder)
		if !ok {
			return "", "", fmt.Errorf("new: the config has no layer %s", k.Folder)
		}
		if l.Skip {
			return "", "", ldserr.New(CodeLayerSkipped, fmt.Sprintf(
				"layer %s is skip in %s, so the project has no %s folder; to use the layer, give it a template in the config",
				l.Name, project.ConfigFile, l.Name))
		}
		tmpl = k.Template
		if tmpl == "" {
			tmpl = l.Template
			if opts.TemplateSet {
				if !templates.Known(l.Name, opts.Template) {
					return "", "", ldserr.New(CodeSelection, fmt.Sprintf("--template %q is not a template for layer %s; choose one of: %s",
						opts.Template, l.Name, strings.Join(templates.Options(l.Name), ", ")))
				}
				tmpl = opts.Template
			}
		}
		return cfg.LayerDir(l), tmpl, nil
	case templates.PlaceUser:
		if cfg.Tracks.User == "" {
			return "", "", ldserr.New(CodeNoUserTrack, fmt.Sprintf(
				"the project has no user track (%s sets no tracks.user), and a %s page goes in the user track",
				project.ConfigFile, k.Name))
		}
		return path.Join(cfg.Tracks.User, k.Folder), k.Template, nil
	case templates.PlaceRoot:
		return "", k.Template, nil
	default:
		return "", "", fmt.Errorf("new: kind %s has the place %s, which this version does not make", k.Name, k.Place)
	}
}

// nextNumber returns the next ADR number in the folder dir: the highest
// NNNN- prefix of its entries, plus one. A folder that does not exist
// gives 1, and so does a folder with only 0000- entries. It does not fill
// a gap. probe is a path in dir: when dir cannot be read because of a
// symlink or a file on its way, Probe on probe names that path.
func nextNumber(root *safefs.Root, dir, probe string) (int, error) {
	des, err := root.ReadDir(dir)
	switch {
	case errors.Is(err, safefs.ErrSymlink), errors.Is(err, syscall.ENOTDIR):
		if _, perr := scaffold.Probe(root, verb, probe); perr != nil {
			return 0, perr
		}
		return 0, scaffold.WriteError(verb, dir, err)
	case errors.Is(err, fs.ErrNotExist):
		return 1, nil
	case err != nil:
		return 0, fmt.Errorf("new: reading %s: %w", dir, scaffold.UnwrapPath(err))
	}
	highest := 0
	for _, de := range des {
		if n, ok := adrPrefix(de.Name()); ok && n > highest {
			highest = n
		}
	}
	if highest >= 9999 {
		return 0, ldserr.New(CodeNumberLimit, fmt.Sprintf(
			"%s holds ADR 9999, and an ADR number has four digits; lds new cannot number another ADR", dir))
	}
	return highest + 1, nil
}

// adrPrefix returns the number of a name that starts with four digits
// and "-".
func adrPrefix(name string) (int, bool) {
	if len(name) < 5 || name[4] != '-' {
		return 0, false
	}
	n := 0
	for _, c := range []byte(name[:4]) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// documentation is the root README's VarDocumentation value: one list
// line for each track that the project has, the user track first.
func documentation(cfg *project.Config) string {
	var lines []string
	if u := cfg.Tracks.User; u != "" {
		lines = append(lines, "- [User documentation]("+templates.Dest(u+"/")+")")
	}
	lines = append(lines, "- [Engineering documentation]("+templates.Dest(cfg.Tracks.Engineering+"/")+")")
	return strings.Join(lines, "\n")
}

// render resolves the template name through the asset chain, so a project
// or user override applies, checks that its placeholders are exactly the
// kind's vars, and renders it. It returns the page with its manifest
// entry at rel, and the asset source.
func render(rootPath string, k templates.KindInfo, name, rel string, vars map[string]string) (scaffold.Pending, string, error) {
	asset := templates.Asset(name)
	resolved, err := assetverb.Resolve(rootPath, asset)
	if err != nil {
		return scaffold.Pending{}, "", err
	}
	tmpl := resolved.Bytes()
	where := asset
	if resolved.Path != "" {
		where += " (" + resolved.Path + ")"
	}
	names, err := templates.Placeholders(tmpl)
	if err != nil {
		return scaffold.Pending{}, "", ldserr.New(scaffold.CodeTemplateInvalid, fmt.Sprintf("%s: %s", where, strings.TrimPrefix(err.Error(), "template: ")))
	}
	if !slices.Equal(names, k.Vars) {
		var problems []string
		if extra := without(names, k.Vars); len(extra) > 0 {
			problems = append(problems, "lds new has no value for "+braces(extra))
		}
		if missing := without(k.Vars, names); len(missing) > 0 {
			problems = append(problems, "the template does not use "+braces(missing))
		}
		return scaffold.Pending{}, "", ldserr.New(scaffold.CodeTemplateInvalid, fmt.Sprintf("%s: %s; a %s page takes exactly %s",
			where, strings.Join(problems, ", and "), k.Name, braces(k.Vars)))
	}
	out, err := templates.Render(tmpl, vars)
	if err != nil {
		return scaffold.Pending{}, "", fmt.Errorf("new: rendering %s: %w", where, err)
	}
	return scaffold.Pending{Data: out, Template: tmpl, Entry: project.Entry{
		Path:     rel,
		Asset:    asset,
		Source:   resolved.Source.String(),
		Template: project.HashPrefix + templates.Hash(tmpl),
		Vars:     vars,
		Rendered: project.HashPrefix + templates.Hash(out),
	}}, resolved.Source.String(), nil
}

// without returns the names in a that are not in b.
func without(a, b []string) []string {
	var out []string
	for _, n := range a {
		if !slices.Contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}

// braces writes names as "{{a}}, {{b}}".
func braces(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = "{{" + n + "}}"
	}
	return strings.Join(q, ", ")
}

// pageExists is the CodePageExists refusal for the page rel.
func pageExists(k templates.KindInfo, rel string) error {
	msg := rel + " exists; lds new never changes a page that exists"
	if k.Naming != templates.NamingReadme {
		msg += ": choose another title, or pass --slug"
	}
	return ldserr.New(CodePageExists, msg)
}
