package newverb

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

// The codes of the appendix kind's own failures.
const (
	// CodeAppendixParent is a <page> that cannot take an appendix: it is
	// outside the root, not a .md page directly in a used engineering
	// layer folder, a README, an appendix, or an ADR.
	CodeAppendixParent = "refusal.appendix-parent"
	// CodePageNotFound is a <page> that does not exist.
	CodePageNotFound = "not-found.page"
)

// ParentUpdated is the status of a parent page that got the link to its
// new appendix.
const ParentUpdated = "updated"

// Parent is the parent page part of a Result. Only the appendix kind has
// one.
type Parent struct {
	// Path is the parent page, relative to the root.
	Path string `json:"path"`
	// Status is ParentUpdated.
	Status string `json:"status"`
}

// appendicesDir is the folder of a layer that holds the appendices of its
// pages, one folder for each parent page (brief, decision 7).
const appendicesDir = "appendices"

// appendicesHeading is the text of the parent's H2 that lists its
// appendices.
const appendicesHeading = "Appendices"

const mdExt = ".md"

// runAppendix makes an appendix of the page opts.Parent, and adds a link
// to it in that page (new plan, step 7). Like Run, it checks everything,
// renders the appendix and computes the parent's new bytes before it
// writes anything. Then it creates the appendix, replaces the parent, and
// writes the manifest with the appendix's entry only (item G: the
// parent's entry, if any, does not change).
func runAppendix(proj *project.Project, k templates.KindInfo, opts Options, slug, date string) (*Result, error) {
	root, err := safefs.New(proj.Root)
	if err != nil {
		return nil, err
	}
	parent, layerDir, err := parentPath(proj, opts)
	if err != nil {
		return nil, err
	}
	data, err := readParent(root, parent)
	if err != nil {
		return nil, err
	}

	name := path.Base(parent)
	base := strings.TrimSuffix(name, mdExt)
	file := slug + k.Ext
	if len(file) > maxFileName {
		return nil, ldserr.New(CodeTitle, fmt.Sprintf("the file name %s is %d bytes, over the limit of %d; pass a shorter --slug", file, len(file), maxFileName))
	}
	link := path.Join(appendicesDir, base, file)
	rel := path.Join(layerDir, link)
	vars := map[string]string{
		templates.VarTitle:       opts.Title,
		templates.VarDate:        date,
		templates.VarParent:      templates.Dest("../../" + name),
		templates.VarParentTitle: scaffold.TitleOf(data, name),
	}
	page, source, err := render(proj.Root, k, k.Template, rel, vars)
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
	// The link text follows the README index rule: the appendix's H1, or
	// its file name when the H1 is not usable as link text.
	item := "- [" + scaffold.TitleOf(page.Data, file) + "](" + templates.Dest(link) + ")"
	linked, err := linkAppendix(parent, string(data), item)
	if err != nil {
		return nil, err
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
			// The appendix appeared after the probe.
			return nil, pageExists(k, rel)
		}
		return nil, err
	}
	w.Entries = append(w.Entries, page.Entry)
	if err := root.ReplaceAtomicKeepMode(parent, []byte(linked)); err != nil {
		return nil, w.Fail(scaffold.WriteError(verb, parent, err))
	}

	// Fail must not write the manifest again after WriteManifest failed.
	w.ManifestStatus = scaffold.StatusCurrent
	status, err := w.WriteManifest()
	if err != nil {
		return nil, withNote(w.Fail(err), "updated before the failure: "+parent)
	}
	return &Result{
		SchemaVersion: SchemaVersion,
		Root:          proj.Root,
		Kind:          k.Name,
		Template:      k.Template,
		Source:        source,
		Created:       w.Created[0],
		Readme:        Readme{Status: ReadmeNone},
		Parent:        &Parent{Path: parent, Status: ParentUpdated},
		Manifest:      status,
	}, nil
}

// parentPath returns the parent page opts.Parent as a path relative to
// the root, and its layer's folder. A relative opts.Parent is relative to
// opts.Cwd, or to the process's current folder. It refuses a path outside
// the root, and a path that is not a .md page directly in a used
// engineering layer folder other than decisions. It does not read the
// file system, except for the current folder.
func parentPath(proj *project.Project, opts Options) (rel, layerDir string, err error) {
	if opts.Parent == "" {
		return "", "", appendixParent("the page path is empty; name the page that takes the appendix")
	}
	abs := filepath.Clean(opts.Parent)
	if !filepath.IsAbs(abs) {
		cwd := opts.Cwd
		if cwd == "" {
			if cwd, err = os.Getwd(); err != nil {
				return "", "", err
			}
		}
		// The root is free of symlinks (project.FindRoot), so make the
		// current folder free of them too.
		if canon, err := filepath.EvalSymlinks(cwd); err == nil {
			cwd = canon
		}
		abs = filepath.Join(cwd, opts.Parent)
	}
	r, err := filepath.Rel(proj.Root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", "", appendixParent(fmt.Sprintf("%s is outside the project root %s", opts.Parent, proj.Root))
	}
	if r == "." {
		return "", "", appendixParent(fmt.Sprintf("%s is the project root, not a page", opts.Parent))
	}
	rel = filepath.ToSlash(r)
	name, dir := path.Base(rel), path.Dir(rel)
	cfg := proj.Config
	switch {
	case path.Ext(name) != mdExt:
		return "", "", appendixParent(fmt.Sprintf("%s is not a Markdown page; the page that takes an appendix is a %s file", rel, mdExt))
	case name == scaffold.ReadmeName:
		return "", "", appendixParent(fmt.Sprintf("%s is a folder's README index; only a page in an engineering layer folder takes appendices", rel))
	case strings.HasPrefix(name, "."):
		return "", "", appendixParent(fmt.Sprintf("%s is a hidden file, and check does not read it as a page; only a page in an engineering layer folder takes appendices", rel))
	}
	for _, l := range cfg.Layers {
		if cfg.LayerDir(l) != dir {
			continue
		}
		switch {
		case l.Name == "decisions":
			return "", "", appendixParent(fmt.Sprintf("%s is an ADR, and ADRs never take appendices; put the detail in the ADR, or in a page of another layer", rel))
		case l.Skip:
			return "", "", ldserr.New(CodeLayerSkipped, fmt.Sprintf(
				"%s is in the folder of layer %s, which is skip in %s; to use the layer, give it a template in the config",
				rel, l.Name, project.ConfigFile))
		}
		return rel, dir, nil
	}
	for _, l := range cfg.Layers {
		if apps := path.Join(cfg.LayerDir(l), appendicesDir); strings.HasPrefix(rel, apps+"/") {
			return "", "", appendixParent(fmt.Sprintf("%s is an appendix (it is in %s/); an appendix takes no appendices of its own", rel, apps))
		}
	}
	if u := cfg.Tracks.User; u != "" && strings.HasPrefix(rel, u+"/") {
		return "", "", appendixParent(fmt.Sprintf("%s is in the user track (%s/); only a page in an engineering layer folder takes appendices", rel, u))
	}
	var dirs []string
	for _, l := range cfg.Layers {
		if !l.Skip && l.Name != "decisions" {
			dirs = append(dirs, cfg.LayerDir(l)+"/")
		}
	}
	return "", "", appendixParent(fmt.Sprintf("%s is not directly in an engineering layer folder; a page that takes appendices is directly in one of: %s",
		rel, strings.Join(dirs, ", ")))
}

// withNote adds "; note" to err's message, and keeps its code.
func withNote(err error, note string) error {
	var lerr *ldserr.Error
	if errors.As(err, &lerr) {
		return ldserr.New(lerr.Code, lerr.Message+"; "+note)
	}
	return fmt.Errorf("%w; %s", err, note)
}

func appendixParent(msg string) error {
	return ldserr.New(CodeAppendixParent, msg)
}

// readParent reads the parent page rel once. A symlink on its path is a
// scaffold.CodeUnsafePath refusal, a missing page is CodePageNotFound,
// and a page over scaffold.MaxPageBytes or not in UTF-8 is
// CodeAppendixParent.
func readParent(root *safefs.Root, rel string) ([]byte, error) {
	present, err := scaffold.Probe(root, verb, rel)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, ldserr.New(CodePageNotFound, fmt.Sprintf("%s does not exist; name an existing page, as a path from the current folder", rel))
	}
	data, err := root.ReadFile(rel, scaffold.MaxPageBytes)
	switch {
	case errors.Is(err, safefs.ErrTooLarge):
		return nil, appendixParent(fmt.Sprintf("%s is over %d bytes; lds new does not change a page that large", rel, scaffold.MaxPageBytes))
	case err != nil:
		// The page changed after the probe.
		if _, perr := scaffold.Probe(root, verb, rel); perr != nil {
			return nil, perr
		}
		return nil, fmt.Errorf("new: reading %s: %w", rel, scaffold.UnwrapPath(err))
	case !utf8.Valid(data):
		return nil, appendixParent(fmt.Sprintf("%s is not UTF-8 text; lds new does not change it", rel))
	}
	return data, nil
}

// linkAppendix returns content, the parent page rel, with the list line
// item added (brief, decision 7):
//   - when the page has a "## Appendices" heading outside code (the first
//     one; the text is matched without case), item goes after the last
//     line of the last list in that section. The section ends at the next
//     H1 or H2. When the section has no list, item goes right after the
//     heading, with one blank line before it and one after it, so it is a
//     list of its own; the other lines of the section stay as they are.
//   - else a new section goes at the end: one blank line, the heading, a
//     blank line and item. Blank lines at the end of the page go first.
//
// The new lines use the page's line ending (CRLF when the page has one),
// and the result ends in a newline. It changes no other byte. When the
// result does not hold item as a link that check reads, such as after an
// unclosed code fence, it refuses with CodeAppendixParent.
func linkAppendix(rel, content, item string) (string, error) {
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	terminated := func(l string) string {
		if strings.HasSuffix(l, "\n") {
			return l
		}
		return l + nl
	}
	blank := func(l string) bool { return strings.TrimSpace(l) == "" }

	p := markdown.Parse(content)
	var out []string
	at := 0 // the index of item in out
	h, end := appendicesSection(p)
	switch {
	case h > 0:
		last := 0
		for _, l := range p.Lists() {
			if l.Start > h && l.Start < end {
				last = max(last, min(l.End, end-1))
			}
		}
		if last > 0 {
			out = append(out, lines[:last-1]...)
			out = append(out, terminated(lines[last-1]))
			at = len(out)
			out = append(out, item+nl)
			out = append(out, lines[last:]...)
			break
		}
		out = append(out, lines[:h-1]...)
		out = append(out, terminated(lines[h-1]), nl)
		at = len(out)
		out = append(out, item+nl)
		rest := lines[h:]
		for len(rest) > 0 && blank(rest[0]) {
			rest = rest[1:]
		}
		if len(rest) > 0 {
			out = append(out, nl)
			out = append(out, rest...)
		}
	default:
		body := lines
		for len(body) > 0 && blank(body[len(body)-1]) {
			body = body[:len(body)-1]
		}
		out = append(out, body...)
		if len(out) > 0 {
			out[len(out)-1] = terminated(out[len(out)-1])
			out = append(out, nl)
		}
		out = append(out, "## "+appendicesHeading+nl, nl)
		at = len(out)
		out = append(out, item+nl)
	}
	result := strings.Join(out, "")
	if !holdsLink(result, at+1) {
		return "", appendixParent(fmt.Sprintf(
			"in %s, the appendix link would not be a link that check reads, for example after an open code fence; fix the page, then run lds new again", rel))
	}
	return result, nil
}

// appendicesSection returns the 1-based line of the page's first
// "## Appendices" heading, or 0, and the line where its section ends:
// the next H1 or H2, or one past the last line.
func appendicesSection(p *markdown.Page) (heading, end int) {
	for n := 1; n <= len(p.Lines); n++ {
		level, text, ok := p.ATXHeading(n)
		switch {
		case !ok:
		case heading == 0 && level == 2 && strings.EqualFold(text, appendicesHeading):
			heading = n
		case heading > 0 && level <= 2:
			return heading, n
		}
	}
	return heading, len(p.Lines) + 1
}

// holdsLink reports whether line n (1-based) of content is outside code
// and holds an inline link that check reads.
func holdsLink(content string, n int) bool {
	p := markdown.Parse(content)
	if n > len(p.Lines) || p.Code[n-1] {
		return false
	}
	links, _ := p.Links()
	return slices.ContainsFunc(links, func(l markdown.Link) bool { return l.Line == n && l.Kind == markdown.Inline })
}
