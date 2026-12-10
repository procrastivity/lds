package check

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/markdown"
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

// checkLinks checks every link in the scanned pages: the target must exist
// below the project root, and a fragment on a Markdown target must name one
// of its heading anchors.
func checkLinks(r *Report, ps *pageSet) error {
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
			if err := checkLink(r, ps, rel, l); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkLink(r *Report, ps *pageSet, source string, l markdown.Link) error {
	skip := func(code, reason string) {
		r.Skip(Skipped{Path: source, Line: l.Line, Code: code, Reason: reason})
	}
	find := func(code, msg string) {
		r.Add(Finding{Code: code, Severity: Error, Path: source, Line: l.Line, Message: msg})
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
	links, _ := p.Links()
	for _, l := range links {
		if l.Kind == markdown.Undefined {
			continue
		}
		if candidate, _, _, code, _ := localTarget(source, l.Target); code == "" {
			out[candidate] = true
		}
	}
	return out
}
