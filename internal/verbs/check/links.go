package check

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// Finding codes for links.
const (
	codeLinkBroken        = "link.broken"
	codeLinkAnchorMissing = "link.anchor-missing"
	codeLinkUndefinedRef  = "link.undefined-reference"
)

// Skip codes for link targets that check does not resolve.
const (
	skipLinkExternal          = "link.external"
	skipLinkQuery             = "link.query"
	skipLinkAbsolute          = "link.absolute"
	skipLinkOutsideRoot       = "link.outside-root"
	skipLinkSymlink           = "link.symlink"
	skipLinkLineFragment      = "link.line-fragment"
	skipLinkFragmentUnchecked = "link.fragment-unchecked"
	skipLinkAnchorsUnknown    = "link.anchors-unknown"
)

var lineFragment = regexp.MustCompile(`^L[0-9]+(?:-L[0-9]+)?$`)

// linkSeverity is the severity of a link finding in the page rel. A page
// below an other/ folder is history that moved as it was, so its links
// are advisory. The README index of an other/ folder is made by lds, so
// its links stay errors.
func linkSeverity(cfg *project.Config, rel string) Severity {
	if cfg.InOther(rel) && !slices.Contains(cfg.OtherDirs(), path.Dir(rel)) {
		return Advisory
	}
	return Error
}

// checkLinks checks every link in the scanned pages: the target must exist
// below the project root, and a fragment on a Markdown target must name one
// of its heading anchors.
func checkLinks(r *Report, ps *pageSet, cfg *project.Config) error {
	for _, rel := range ps.scanned {
		p, err := ps.get(rel)
		if err != nil {
			return err
		}
		if p.parsed == nil {
			continue
		}
		links, skips := p.parsed.Links()
		for _, s := range skips {
			r.Skip(Skipped{Path: rel, Line: s.Line, Code: s.Code, Reason: s.Reason})
		}
		for _, l := range links {
			if err := checkLink(r, ps, rel, l, linkSeverity(cfg, rel)); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkLink(r *Report, ps *pageSet, source string, l markdown.Link, severity Severity) error {
	skip := func(code, reason string) {
		r.Skip(Skipped{Path: source, Line: l.Line, Code: code, Reason: reason})
	}
	find := func(code, msg string) {
		r.Add(Finding{Code: code, Severity: severity, Path: source, Line: l.Line, Message: msg})
	}

	if l.Kind == markdown.Undefined {
		find(codeLinkUndefinedRef, fmt.Sprintf("reference [%s] has no definition", l.Label))
		return nil
	}

	candidate, fragment, hasFragment, code, reason := localTarget(source, l.Target)
	if code != "" {
		skip(code, reason)
		return nil
	}

	info, err := ps.root.Stat(candidate)
	switch {
	case errors.Is(err, safefs.ErrSymlink):
		skip(skipLinkSymlink, "symlink not followed")
		return nil
	case isNotExist(err):
		find(codeLinkBroken, "link target not found: "+l.Target)
		return nil
	case err != nil:
		return err
	}
	if !hasFragment {
		return nil
	}

	if info.IsDir() || !isMarkdown(candidate) {
		skip(skipLinkFragmentUnchecked, "fragments are checked only on Markdown files")
		return nil
	}
	frag, err := url.PathUnescape(fragment)
	if err != nil || frag == "" || !utf8.ValidString(frag) || strings.IndexFunc(frag, unicode.IsControl) >= 0 {
		skip(skipLinkFragmentUnchecked, "empty or malformed fragment")
		return nil
	}
	if lineFragment.MatchString(frag) {
		skip(skipLinkLineFragment, "line fragments are not checked")
		return nil
	}
	target, err := ps.get(candidate)
	if err != nil {
		return err
	}
	if target.parsed == nil {
		skip(skipLinkAnchorsUnknown, "target page not read: "+target.reason)
		return nil
	}
	anchors, reason := target.parsed.Anchors()
	if reason != "" {
		skip(skipLinkAnchorsUnknown, "target anchors uncertain: "+reason)
		return nil
	}
	if !anchors[frag] {
		find(codeLinkAnchorMissing, fmt.Sprintf("heading anchor #%s not found in %s", frag, candidate))
	}
	return nil
}

// localTarget resolves a link target on the page source to a path below
// the project root, relative to the root with forward slashes. A
// fragment-only target names source itself. When the target is not a
// local path (external, a query, absolute, or outside the root), code and
// reason say why, and candidate is empty.
func localTarget(source, target string) (candidate, fragment string, hasFragment bool, code, reason string) {
	address, fragment, hasFragment := strings.Cut(target, "#")
	switch {
	case strings.Contains(address, ":") || strings.HasPrefix(address, "//"):
		return "", "", false, skipLinkExternal, "external targets are not fetched"
	case strings.Contains(address, "?"):
		return "", "", false, skipLinkQuery, "targets with a query are not checked"
	}
	if decoded, err := url.PathUnescape(address); err == nil {
		address = decoded
	}
	if path.IsAbs(address) || strings.HasPrefix(address, `\`) {
		return "", "", false, skipLinkAbsolute, "absolute paths are not checked"
	}
	candidate = source
	if address != "" {
		candidate = path.Clean(path.Join(path.Dir(source), address))
	}
	if candidate == ".." || strings.HasPrefix(candidate, "../") {
		return "", "", false, skipLinkOutsideRoot, "target is outside the project root"
	}
	return candidate, fragment, hasFragment, "", ""
}

// linkedPaths returns the local paths that page source links to, with the
// fragments dropped. Undefined references and skipped links name no path.
func linkedPaths(source string, p *markdown.Page) map[string]bool {
	out := map[string]bool{}
	for _, l := range localLinks(source, p) {
		out[l.Target] = true
	}
	return out
}

// LocalLink is one link on a page whose target is a path below the
// project root.
type LocalLink struct {
	// Page is the page that holds the link, relative to the root.
	Page string
	// Line is the link's 1-based line on Page.
	Line int
	// Target is the linked path, relative to the root, with the fragment
	// dropped. It need not exist.
	Target string
}

// localLinks returns the links of page source whose target is a local
// path, in the page's order. Undefined references and skipped links are
// not in it.
func localLinks(source string, p *markdown.Page) []LocalLink {
	var out []LocalLink
	links, _ := p.Links()
	for _, l := range links {
		if l.Kind == markdown.Undefined {
			continue
		}
		if candidate, _, _, code, _ := localTarget(source, l.Target); code == "" {
			out = append(out, LocalLink{Page: source, Line: l.Line, Target: candidate})
		}
	}
	return out
}

// PageLinks returns the links of page source whose target is a local
// path, with the same rules as lds check. The survey uses it to find the
// files that an lds page links.
func PageLinks(source string, p *markdown.Page) []LocalLink {
	return localLinks(source, p)
}

// LocalLinks lists the local links of the pages that lds check examines:
// the root README.md, and every .md file below the track roots and the
// layer folders that the config moves outside them. The pages are in
// path order. A page that lds check skips, such as a symlink, gives no
// link. lds shape close uses it to find the links to a deleted source.
func LocalLinks(root *safefs.Root, cfg *project.Config) ([]LocalLink, error) {
	ps, err := scanPages(NewReport(root.Path()), root, cfg)
	if err != nil {
		return nil, err
	}
	var out []LocalLink
	for _, rel := range ps.scanned {
		p, err := ps.get(rel)
		if err != nil {
			return nil, err
		}
		if p.parsed != nil {
			out = append(out, localLinks(rel, p.parsed)...)
		}
	}
	return out, nil
}
